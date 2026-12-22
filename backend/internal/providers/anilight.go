package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const (
	aniLightBase   = "https://api.anilight.live/api"
	aniLightOrigin = "https://anilight.live"
)

// AniLight is an anime-only provider addressed by AniList id. It resolves a
// slug, opens a short-lived source session, then fetches Sub and Dub sources
// plus VTT caption tracks. Quality variants are direct progressive MP4s.
type AniLight struct {
	client *http.Client
}

func NewAniLight() *AniLight {
	return &AniLight{client: newHTTPClient()}
}

func (a *AniLight) Name() string { return "anilight" }

// AnimeOnly marks this resolver as handling only anime title ids.
func (a *AniLight) AnimeOnly() bool { return true }

type aniLightPayload struct {
	Provider      string   `json:"provider"`
	StreamProxies []string `json:"streamProxies"`
	Sources       []struct {
		URL     json.RawMessage `json:"url"`
		Type    string          `json:"type"`
		Quality string          `json:"quality"`
	} `json:"sources"`
	Tracks []struct {
		Kind  string `json:"kind"`
		Lang  string `json:"lang"`
		Label string `json:"label"`
		URL   string `json:"url"`
		File  string `json:"file"`
	} `json:"tracks"`
}

func (a *AniLight) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	if req.Kind != "anime" {
		return nil, nil, fmt.Errorf("%w: anilight is anime only", playback.ErrNoSources)
	}
	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()

	slug, err := a.findSlug(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	if slug == "" {
		return nil, nil, fmt.Errorf("%w: title not in AniLight", playback.ErrNoSources)
	}

	sessionToken, err := a.createSession(ctx)
	if err != nil {
		return nil, nil, err
	}
	if sessionToken == "" {
		return nil, nil, fmt.Errorf("anilight returned no session token")
	}

	episode := req.Episode
	if episode <= 0 {
		episode = 1
	}

	type langResult struct {
		lang    string
		payload *aniLightPayload
		err     error
	}
	results := make([]langResult, 2)
	var wg sync.WaitGroup
	for i, lang := range []string{"sub", "dub"} {
		wg.Add(1)
		go func(index int, language string) {
			defer wg.Done()
			payload, err := a.fetchSources(ctx, slug, episode, language, sessionToken)
			results[index] = langResult{lang: language, payload: payload, err: err}
		}(i, lang)
	}
	wg.Wait()

	headers := map[string]string{
		"Origin":  aniLightOrigin,
		"Referer": aniLightOrigin + "/",
	}

	sources := make([]model.StreamSource, 0, 8)
	var firstErr error
	for _, result := range results {
		if result.err != nil {
			if firstErr == nil {
				firstErr = result.err
			}
			continue
		}
		if result.payload == nil {
			continue
		}
		parsed := a.buildSources(result.lang, result.payload, headers)
		sources = append(sources, parsed...)
	}
	if len(sources) == 0 {
		if firstErr != nil {
			return nil, nil, firstErr
		}
		return nil, nil, fmt.Errorf("%w: no playable anime sources", playback.ErrNoSources)
	}

	sort.SliceStable(sources, func(i, j int) bool {
		hi, hj := qualityHeight(sources[i].Quality), qualityHeight(sources[j].Quality)
		if hi != hj {
			return hi > hj
		}
		// Prefer Sub over Dub when both are available at the same quality.
		dubI := strings.Contains(sources[i].Label, "· Dub")
		dubJ := strings.Contains(sources[j].Label, "· Dub")
		if dubI != dubJ {
			return !dubI
		}
		return sources[i].Label < sources[j].Label
	})
	return sources, nil, nil
}

func (a *AniLight) buildSources(language string, payload *aniLightPayload, headers map[string]string) []model.StreamSource {
	languageLabel := "Sub"
	if language == "dub" {
		languageLabel = "Dub"
	}

	subs := make([]model.SubtitleTrack, 0, len(payload.Tracks))
	for i, track := range payload.Tracks {
		if track.Kind == "thumbnails" {
			continue
		}
		value := strings.TrimSpace(track.URL)
		if value == "" {
			value = strings.TrimSpace(track.File)
		}
		if value == "" {
			continue
		}
		captionURL := value
		if !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
			captionURL = aniLightBase + "/proxy/captions?token=" + url.QueryEscape(value)
		}
		label := track.Label
		if label == "" {
			label = track.Lang
		}
		subs = append(subs, model.SubtitleTrack{
			ID:       fmt.Sprintf("anilight-%s-sub-%d", language, i),
			Label:    label,
			Language: track.Lang,
			URL:      captionURL,
			Format:   "vtt",
			Headers:  copyHeaders(headers),
		})
	}

	proxies := make([]string, 0, len(payload.StreamProxies))
	for _, proxy := range payload.StreamProxies {
		if strings.HasPrefix(proxy, "https://") || strings.HasPrefix(proxy, "http://") {
			proxies = append(proxies, strings.TrimRight(proxy, "/"))
		}
	}

	provider := strings.TrimSpace(payload.Provider)
	if provider == "" {
		provider = "anilight"
	}

	out := make([]model.StreamSource, 0, len(payload.Sources))
	seen := make(map[string]bool)
	for _, src := range payload.Sources {
		rawURLs := decodeStringList(src.URL)
		for _, raw := range rawURLs {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			var mediaURL string
			if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
				mediaURL = raw
			} else {
				for _, proxy := range proxies {
					candidate := proxy + "/e/" + raw
					if seen[candidate] {
						continue
					}
					seen[candidate] = true
					kind := normalizeType(src.Type, candidate)
					quality := strings.TrimSpace(src.Quality)
					label := "AniLight"
					label += " · " + languageLabel
					if provider != "" && provider != "anilight" {
						label += " · " + strings.ToUpper(provider[:1]) + provider[1:]
					}
					if quality != "" {
						label += " · " + quality
					}
					out = append(out, model.StreamSource{
						ID:        fmt.Sprintf("anilight-%s-%d", language, len(out)),
						Label:     label,
						Type:      kind,
						URL:       candidate,
						Quality:   quality,
						Headers:   copyHeaders(headers),
						Subtitles: append([]model.SubtitleTrack(nil), subs...),
					})
					break
				}
				continue
			}
			if seen[mediaURL] {
				continue
			}
			seen[mediaURL] = true
			kind := normalizeType(src.Type, mediaURL)
			quality := strings.TrimSpace(src.Quality)
			label := "AniLight · " + languageLabel
			if quality != "" {
				label += " · " + quality
			}
			out = append(out, model.StreamSource{
				ID:        fmt.Sprintf("anilight-%s-%d", language, len(out)),
				Label:     label,
				Type:      kind,
				URL:       mediaURL,
				Quality:   quality,
				Headers:   copyHeaders(headers),
				Subtitles: append([]model.SubtitleTrack(nil), subs...),
			})
		}
	}
	return out
}

func decodeStringList(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		return []string{single}
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}
	return nil
}

func qualityHeight(quality string) int {
	lower := strings.ToLower(quality)
	lower = strings.TrimSuffix(lower, "p")
	lower = strings.TrimSuffix(lower, "hd")
	if n, err := strconv.Atoi(strings.TrimSpace(lower)); err == nil {
		return n
	}
	if strings.Contains(lower, "4k") {
		return 2160
	}
	return 0
}

func (a *AniLight) findSlug(ctx context.Context, req playback.ResolveRequest) (string, error) {
	headers := map[string]string{
		"Origin":  aniLightOrigin,
		"Referer": aniLightOrigin + "/",
	}
	var exists struct {
		Exists bool   `json:"exists"`
		Slug   string `json:"slug"`
	}
	checkURL := fmt.Sprintf("%s/anime/check-exists?anilistId=%d", aniLightBase, req.ID)
	if err := getJSON(ctx, a.client, checkURL, headers, &exists); err != nil {
		return "", err
	}
	if exists.Exists && strings.TrimSpace(exists.Slug) != "" {
		return exists.Slug, nil
	}

	query := strings.TrimSpace(req.Title)
	if query == "" {
		return "", nil
	}
	var rows []struct {
		Slug      string `json:"slug"`
		AniListID int    `json:"anilistId"`
		Title     struct {
			English string `json:"english"`
			Romaji  string `json:"romaji"`
		} `json:"title"`
	}
	searchURL := aniLightBase + "/search?q=" + url.QueryEscape(query) + "&hideAdult=true"
	if err := getJSON(ctx, a.client, searchURL, headers, &rows); err != nil {
		return "", err
	}
	for _, row := range rows {
		if row.AniListID == req.ID && row.Slug != "" {
			return row.Slug, nil
		}
	}
	want := strings.ToLower(strings.TrimSpace(query))
	for _, row := range rows {
		if row.Slug == "" {
			continue
		}
		if strings.ToLower(strings.TrimSpace(row.Title.English)) == want || strings.ToLower(strings.TrimSpace(row.Title.Romaji)) == want {
			return row.Slug, nil
		}
	}
	return "", nil
}

func (a *AniLight) createSession(ctx context.Context) (string, error) {
	headers := map[string]string{
		"Origin":       aniLightOrigin,
		"Referer":      aniLightOrigin + "/",
		"Content-Type": "application/json",
	}
	var session struct {
		SessionToken string `json:"sessionToken"`
	}
	if err := postJSON(ctx, a.client, aniLightBase+"/sources/session", headers, []byte("{}"), &session); err != nil {
		return "", err
	}
	return session.SessionToken, nil
}

func (a *AniLight) fetchSources(ctx context.Context, slug string, episode int, language, sessionToken string) (*aniLightPayload, error) {
	headers := map[string]string{
		"Origin":           aniLightOrigin,
		"Referer":          aniLightOrigin + "/",
		"x-source-session": sessionToken,
	}
	sourceURL := fmt.Sprintf("%s/sources?slug=%s&episode=%d&language=%s", aniLightBase, url.QueryEscape(slug), episode, language)
	var payload aniLightPayload
	if err := getJSON(ctx, a.client, sourceURL, headers, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

func postJSON(ctx context.Context, client *http.Client, rawURL string, headers map[string]string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}
