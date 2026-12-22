package providers

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const (
	aniDapRESTBase = "https://chad.anidap.lol/rest/api"
	aniDapGraphQL  = "https://graphql.anidap.lol/graphql"
	aniDapOrigin   = "https://anidap.lol"
)

// AniDap is an anime-only provider addressed by AniList id. It resolves a
// slug through AniDap's GraphQL catalog, reads sub/dub server slots for the
// requested episode, and turns each slot into a proxied HLS source with the
// subtitle tracks that slot returned.
type AniDap struct {
	client *http.Client
}

func NewAniDap() *AniDap {
	return &AniDap{client: newHTTPClient()}
}

func (a *AniDap) Name() string { return "anidap" }

// AnimeOnly marks this resolver as handling only anime title ids.
func (a *AniDap) AnimeOnly() bool { return true }

type aniDapServerSlot struct {
	ID      string
	Default bool
	Tip     string
}

type aniDapServerEntry struct {
	aniDapServerSlot
}

func (e *aniDapServerEntry) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil
	}
	if trimmed[0] == '"' {
		var id string
		if err := json.Unmarshal(trimmed, &id); err != nil {
			return err
		}
		e.ID = strings.TrimSpace(id)
		return nil
	}
	var obj struct {
		ID      string `json:"id"`
		Default bool   `json:"default"`
		Tip     string `json:"tip"`
	}
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return err
	}
	e.ID = strings.TrimSpace(obj.ID)
	e.Default = obj.Default
	e.Tip = obj.Tip
	return nil
}

type aniDapSourcesPayload struct {
	Sources []struct {
		URL     string `json:"url"`
		Quality string `json:"quality"`
		Type    string `json:"type"`
	} `json:"sources"`
	Tracks []struct {
		URL   string `json:"url"`
		Lang  string `json:"lang"`
		Label string `json:"label"`
		Kind  string `json:"kind"`
	} `json:"tracks"`
	Subtitles []struct {
		URL   string `json:"url"`
		Lang  string `json:"lang"`
		Label string `json:"label"`
		Kind  string `json:"kind"`
	} `json:"subtitles"`
	Headers map[string]string `json:"headers"`
}

func (a *AniDap) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	if req.Kind != "anime" {
		return nil, nil, fmt.Errorf("%w: anidap is anime only", playback.ErrNoSources)
	}
	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()

	slug, err := a.findSlug(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	if slug == "" {
		return nil, nil, fmt.Errorf("%w: title not in AniDap", playback.ErrNoSources)
	}
	episode := req.Episode
	if episode <= 0 {
		episode = 1
	}

	subProviders, dubProviders, err := a.fetchServers(ctx, slug, episode)
	if err != nil {
		return nil, nil, err
	}

	type slot struct {
		mode     string // "sub" or "dub"
		provider string
	}
	slots := make([]slot, 0, 8)
	for i, provider := range subProviders {
		if i >= 4 {
			break
		}
		slots = append(slots, slot{mode: "sub", provider: provider})
	}
	for i, provider := range dubProviders {
		if i >= 3 {
			break
		}
		slots = append(slots, slot{mode: "dub", provider: provider})
	}
	if len(slots) == 0 {
		return nil, nil, fmt.Errorf("%w: no AniDap servers for episode %d", playback.ErrNoSources, episode)
	}

	type payloadResult struct {
		index   int
		payload *aniDapSourcesPayload
		err     error
	}
	resultCh := make(chan payloadResult, len(slots))
	var wg sync.WaitGroup
	for i, s := range slots {
		wg.Add(1)
		go func(index int, s slot) {
			defer wg.Done()
			query := url.Values{
				"id":         {slug},
				"epNum":      {fmt.Sprintf("%d", episode)},
				"type":       {s.mode},
				"providerId": {s.provider},
			}
			slotCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
			defer cancel()
			var payload aniDapSourcesPayload
			err := getJSON(slotCtx, a.client, aniDapRESTBase+"/sources?"+query.Encode(), aniDapHeaders(), &payload)
			resultCh <- payloadResult{index: index, payload: &payload, err: err}
		}(i, s)
	}
	wg.Wait()
	close(resultCh)

	ordered := make([]*aniDapSourcesPayload, len(slots))
	for res := range resultCh {
		if res.err == nil && res.payload != nil {
			ordered[res.index] = res.payload
		}
	}

	sources := make([]model.StreamSource, 0, len(slots))
	seenURLs := make(map[string]bool)
	for i, payload := range ordered {
		if payload == nil {
			continue
		}
		s := slots[i]
		modeLabel := "Sub"
		if s.mode == "dub" {
			modeLabel = "Dub"
		}
		subs := buildAniDapSubtitles(payload, s.mode, s.provider)
		for _, src := range payload.Sources {
			raw := strings.TrimSpace(src.URL)
			if raw == "" || strings.Contains(raw, ":///") {
				continue
			}
			mediaURL := transformAniDapURL(raw, s.provider)
			if !strings.HasPrefix(mediaURL, "http://") && !strings.HasPrefix(mediaURL, "https://") {
				continue
			}
			if seenURLs[mediaURL] {
				continue
			}
			seenURLs[mediaURL] = true
			kind := normalizeType(src.Type, mediaURL)
			if kind == "dash" {
				// The player is HLS/MP4 only; skip DASH manifests.
				continue
			}
			quality := strings.TrimSpace(src.Quality)
			label := fmt.Sprintf("AniDap · %s · %s", modeLabel, s.provider)
			if quality != "" && !strings.EqualFold(quality, "auto") {
				label += " · " + quality
			}
			sources = append(sources, model.StreamSource{
				ID:        fmt.Sprintf("anidap-%s-%s-%d", s.mode, s.provider, len(sources)),
				Label:     label,
				Type:      kind,
				URL:       mediaURL,
				Quality:   quality,
				Headers:   copyHeaders(payload.Headers),
				Subtitles: append([]model.SubtitleTrack(nil), subs...),
			})
		}
	}
	if len(sources) == 0 {
		return nil, nil, fmt.Errorf("%w: no playable AniDap sources", playback.ErrNoSources)
	}
	sort.SliceStable(sources, func(i, j int) bool {
		// Keep sub sources before dub at the same quality, and higher
		// qualities first when a provider exposes more than one.
		hi, hj := qualityHeight(sources[i].Quality), qualityHeight(sources[j].Quality)
		if hi != hj {
			return hi > hj
		}
		iDub := strings.Contains(sources[i].ID, "anidap-dub")
		jDub := strings.Contains(sources[j].ID, "anidap-dub")
		if iDub != jDub {
			return !iDub
		}
		return false
	})
	return sources, nil, nil
}

func aniDapHeaders() map[string]string {
	return map[string]string{
		"Accept":  "application/json, text/plain, */*",
		"Origin":  aniDapOrigin,
		"Referer": aniDapOrigin + "/",
	}
}

func (a *AniDap) postGraphQL(ctx context.Context, query string, variables map[string]any, out any) error {
	payload := map[string]any{"query": query, "variables": variables}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, aniDapGraphQL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Content-Type", "application/json")
	for key, value := range aniDapHeaders() {
		req.Header.Set(key, value)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("anidap graphql request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
	if err != nil {
		return fmt.Errorf("anidap graphql read failed: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("anidap graphql HTTP %d", resp.StatusCode)
	}
	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("anidap graphql decode failed: %w", err)
	}
	if len(envelope.Errors) > 0 {
		return fmt.Errorf("anidap graphql error: %s", envelope.Errors[0].Message)
	}
	if len(envelope.Data) == 0 {
		return fmt.Errorf("anidap graphql returned no data")
	}
	return json.Unmarshal(envelope.Data, out)
}

const aniDapAnimeFields = "id anilistId malId titleRomaji titleEnglish episodeCount seasonYear"

type aniDapAnimeNode struct {
	ID           string `json:"id"`
	AniListID    int    `json:"anilistId"`
	TitleRomaji  string `json:"titleRomaji"`
	TitleEnglish string `json:"titleEnglish"`
	SeasonYear   int    `json:"seasonYear"`
}

func (a *AniDap) findSlug(ctx context.Context, req playback.ResolveRequest) (string, error) {
	if req.ID > 0 {
		var data struct {
			Anime *aniDapAnimeNode `json:"anime"`
		}
		query := fmt.Sprintf("query($value:Int!){ anime(anilistId:$value){ %s } }", aniDapAnimeFields)
		err := a.postGraphQL(ctx, query, map[string]any{"value": req.ID}, &data)
		if err == nil && data.Anime != nil && strings.TrimSpace(data.Anime.ID) != "" {
			return strings.TrimSpace(data.Anime.ID), nil
		}
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return "", nil
	}
	var data struct {
		SearchAnime struct {
			Items []aniDapAnimeNode `json:"items"`
		} `json:"searchAnime"`
	}
	query := fmt.Sprintf("query($q:String!){ searchAnime(query:$q,limit:20,includeAdult:false){ items{ %s } } }", aniDapAnimeFields)
	if err := a.postGraphQL(ctx, query, map[string]any{"q": title}, &data); err != nil {
		return "", err
	}
	bestSlug := ""
	bestScore := 0
	needle := normalizeTitle(title)
	for _, item := range data.SearchAnime.Items {
		if strings.TrimSpace(item.ID) == "" {
			continue
		}
		score := 0
		for _, candidate := range []string{item.TitleRomaji, item.TitleEnglish} {
			norm := normalizeTitle(candidate)
			if norm == "" {
				continue
			}
			if norm == needle {
				score = max(score, 100)
			} else if strings.Contains(norm, needle) || strings.Contains(needle, norm) {
				score = max(score, 60)
			}
		}
		if req.Year > 0 && item.SeasonYear == req.Year {
			score += 15
		}
		if score > bestScore {
			bestScore = score
			bestSlug = strings.TrimSpace(item.ID)
		}
	}
	if bestScore < 60 {
		return "", nil
	}
	return bestSlug, nil
}

func normalizeTitle(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func (a *AniDap) fetchServers(ctx context.Context, slug string, episode int) (sub []string, dub []string, err error) {
	query := url.Values{
		"id":    {slug},
		"epNum": {fmt.Sprintf("%d", episode)},
	}
	var payload struct {
		SubProviders []aniDapServerEntry `json:"subProviders"`
		DubProviders []aniDapServerEntry `json:"dubProviders"`
	}
	if err := getJSON(ctx, a.client, aniDapRESTBase+"/servers?"+query.Encode(), aniDapHeaders(), &payload); err != nil {
		return nil, nil, err
	}
	seen := make(map[string]bool)
	for _, entry := range payload.SubProviders {
		id := strings.ToLower(strings.TrimSpace(entry.ID))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		sub = append(sub, id)
	}
	seen = make(map[string]bool)
	for _, entry := range payload.DubProviders {
		id := strings.ToLower(strings.TrimSpace(entry.ID))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		dub = append(dub, id)
	}
	return sub, dub, nil
}

func buildAniDapSubtitles(payload *aniDapSourcesPayload, mode, provider string) []model.SubtitleTrack {
	type rawTrack struct {
		URL   string
		Lang  string
		Label string
		Kind  string
	}
	raw := make([]rawTrack, 0, len(payload.Tracks)+len(payload.Subtitles))
	for _, t := range payload.Tracks {
		raw = append(raw, rawTrack{URL: t.URL, Lang: t.Lang, Label: t.Label, Kind: t.Kind})
	}
	for _, t := range payload.Subtitles {
		raw = append(raw, rawTrack{URL: t.URL, Lang: t.Lang, Label: t.Label, Kind: t.Kind})
	}
	subs := make([]model.SubtitleTrack, 0, len(raw))
	seen := make(map[string]bool)
	for _, t := range raw {
		u := strings.TrimSpace(t.URL)
		if u == "" || strings.Contains(u, ":///") || seen[u] {
			continue
		}
		if strings.EqualFold(t.Kind, "thumbnails") || strings.Contains(strings.ToLower(u), "thumbnails") {
			continue
		}
		if strings.EqualFold(t.Lang, "thumbnails") || strings.EqualFold(t.Label, "thumbnails") {
			continue
		}
		seen[u] = true
		label := strings.TrimSpace(t.Label)
		if label == "" {
			label = strings.TrimSpace(t.Lang)
		}
		if label == "" {
			label = fmt.Sprintf("Subtitle %d", len(subs)+1)
		}
		subs = append(subs, model.SubtitleTrack{
			ID:       fmt.Sprintf("anidap-%s-%s-%d", mode, provider, len(subs)),
			Label:    label,
			Language: strings.TrimSpace(t.Lang),
			URL:      u,
			Format:   "vtt",
		})
	}
	return subs
}

// transformAniDapURL mirrors the URL reshuffles AniDap's player performs for
// the servers that return relative or obfuscated URLs.
func transformAniDapURL(raw, provider string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "shiro" && (strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://")) {
		return "https://hls.dramavideo.se/media/" + xorHex(raw, 137) + "&origin=https://kem.clvd.xyz/"
	}
	out := raw
	if strings.Contains(out, "vivibebe.site/public/stream/") {
		out = strings.Replace(out, "https://vivibebe.site/public/stream/", "https://hawk.aniwatchtv.site/media/", 1)
	}
	if strings.HasPrefix(out, "https://playeng.animeapps.top/r2/") {
		rest := strings.TrimPrefix(out, "https://playeng.animeapps.top/r2")
		out = "https://bd.aniwatchtv.site/media" + strings.Replace(rest, "/r2", "", 1)
	}
	if provider == "mochi" {
		out = strings.ReplaceAll(out, "https://tools.fast4speed.rsvp", "https://mp4.24stream.xyz/storage")
	}
	if provider == "beep" {
		lower := strings.ToLower(out)
		if strings.HasPrefix(lower, "https://bd.24stream.xyz/media") || strings.HasPrefix(lower, "https://bd.aniwatchtv.site/media") {
			return out
		}
		if strings.HasPrefix(out, "/") {
			return "https://bd.aniwatchtv.site/media" + strings.ReplaceAll(out, "/r2", "")
		}
		if strings.HasPrefix(out, "http://") || strings.HasPrefix(out, "https://") {
			parsed, err := url.Parse(out)
			if err == nil {
				return "https://bd.aniwatchtv.site/media" + strings.ReplaceAll(parsed.RequestURI(), "/r2", "")
			}
		}
	}
	return out
}

func xorHex(value string, key byte) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		b.WriteString(hex.EncodeToString([]byte{value[i] ^ key}))
	}
	return b.String()
}
