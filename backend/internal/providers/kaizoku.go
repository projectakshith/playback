package providers

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

var kaizokuBase = "https://api.kaizoku.site"

// kaizokuProviders lists the Kaizoku engine lanes queried in parallel. The
// first four routinely return 1080p/4K masters; the last two are 720p
// fallbacks. Neptune is omitted because its endpoint returns 404.
var kaizokuProviders = []struct {
	alias string
	name  string
}{
	{"polaris", "Polaris"},
	{"asteria", "Asteria"},
	{"rigel", "Rigel"},
	{"enceladus", "Enceladus"},
	{"apollo", "Apollo"},
	{"spica", "Spica"},
}

type kaizokuResponse struct {
	Success bool `json:"success"`
	Data    struct {
		Provider  string            `json:"provider"`
		Sources   []kaizokuSource   `json:"sources"`
		Subtitles []kaizokuSubtitle `json:"subtitles"`
	} `json:"data"`
}

type kaizokuSource struct {
	SourceID          string `json:"sourceId"`
	URL               string `json:"url"`
	IsM3U8            bool   `json:"isM3U8"`
	Type              string `json:"type"`
	Quality           string `json:"quality"`
	Server            string `json:"server"`
	MaxVerifiedHeight int    `json:"maxVerifiedHeight"`
}

type kaizokuSubtitle struct {
	Label  string `json:"label"`
	File   string `json:"file"`
	Type   string `json:"type"`
	Source string `json:"source"`
}

// Kaizoku (P-Stream engine id "kaizoku") exposes per-provider stream JSON.
// Each source URL is a RailDock HLS proxy token that rewrites every child
// playlist and segment back through the same proxy, so the browser can stream
// it through our signed stream proxy without extra upstream headers.
type Kaizoku struct {
	client *http.Client
}

func NewKaizoku() *Kaizoku { return &Kaizoku{client: newHTTPClient()} }

func (k *Kaizoku) Name() string { return "kaizoku" }

func (k *Kaizoku) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	if req.Kind != "movie" && req.Kind != "tv" {
		return nil, nil, fmt.Errorf("%w: unsupported kind %q", playback.ErrNoSources, req.Kind)
	}
	if req.Kind == "tv" && (req.Season <= 0 || req.Episode <= 0) {
		return nil, nil, fmt.Errorf("%w: missing season or episode", playback.ErrNoSources)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	headers := map[string]string{
		"Origin":  "https://kaizoku.site",
		"Referer": "https://kaizoku.site/",
	}

	type laneResult struct {
		sources []model.StreamSource
		ok      bool
		err     error
	}
	results := make([]laneResult, len(kaizokuProviders))
	var wg sync.WaitGroup
	for i, prov := range kaizokuProviders {
		wg.Add(1)
		go func(index int, alias, name string) {
			defer wg.Done()
			query := url.Values{}
			query.Set("type", req.Kind)
			query.Set("provider", alias)
			if req.Kind == "tv" {
				query.Set("season", strconv.Itoa(req.Season))
				query.Set("episode", strconv.Itoa(req.Episode))
			}
			endpoint := fmt.Sprintf("%s/api/streams/movies/sources/%d?%s", kaizokuBase, req.ID, query.Encode())
			var payload kaizokuResponse
			if err := getJSON(ctx, k.client, endpoint, headers, &payload); err != nil {
				results[index] = laneResult{err: err}
				return
			}
			if !payload.Success {
				results[index] = laneResult{ok: true}
				return
			}
			results[index] = laneResult{ok: true, sources: buildKaizokuSources(alias, name, payload, headers)}
		}(i, prov.alias, prov.name)
	}
	wg.Wait()

	sources := make([]model.StreamSource, 0, 8)
	successes := 0
	var lastErr error
	for _, res := range results {
		if res.ok {
			successes++
		}
		if res.err != nil {
			lastErr = res.err
			continue
		}
		sources = append(sources, res.sources...)
	}
	if len(sources) == 0 {
		if successes == 0 && lastErr != nil {
			return nil, nil, lastErr
		}
		return nil, nil, fmt.Errorf("%w: no Kaizoku lanes returned streams", playback.ErrNoSources)
	}
	return sources, nil, nil
}

func buildKaizokuSources(alias, name string, payload kaizokuResponse, headers map[string]string) []model.StreamSource {
	subs := make([]model.SubtitleTrack, 0, len(payload.Data.Subtitles))
	seenSubURLs := make(map[string]bool)
	for _, sub := range payload.Data.Subtitles {
		file := strings.TrimSpace(sub.File)
		if !strings.HasPrefix(file, "https://") && !strings.HasPrefix(file, "http://") {
			continue
		}
		if seenSubURLs[file] {
			continue
		}
		seenSubURLs[file] = true
		lang, label := kaizokuSubtitleMeta(sub.Label)
		subs = append(subs, model.SubtitleTrack{
			ID:       fmt.Sprintf("kaizoku-%s-sub-%d", alias, len(subs)),
			Label:    "Kaizoku · " + name + " · " + label,
			Language: lang,
			URL:      file,
			Format:   "vtt",
		})
	}

	out := make([]model.StreamSource, 0, len(payload.Data.Sources))
	for _, src := range payload.Data.Sources {
		streamURL := strings.TrimSpace(src.URL)
		if !strings.HasPrefix(streamURL, "https://") && !strings.HasPrefix(streamURL, "http://") {
			continue
		}
		quality := kaizokuQuality(src)
		label := "Kaizoku · " + name
		kind := "hls"
		if src.Type != "" {
			kind = src.Type
		}
		out = append(out, model.StreamSource{
			ID:        fmt.Sprintf("kaizoku-%s-%d", alias, len(out)),
			Label:     label,
			Type:      normalizeType(kind, streamURL),
			URL:       streamURL,
			Quality:   quality,
			Headers:   copyHeaders(headers),
			Subtitles: subs,
		})
	}
	return out
}

func kaizokuQuality(src kaizokuSource) string {
	raw := strings.TrimSpace(src.Quality)
	lower := strings.ToLower(raw)
	if raw == "" || lower == "auto" {
		switch {
		case src.MaxVerifiedHeight >= 2160:
			return "4K"
		case src.MaxVerifiedHeight >= 1080:
			return "1080p"
		case src.MaxVerifiedHeight >= 720:
			return "720p"
		default:
			return "Auto"
		}
	}
	// Extract an "<n>p" token (e.g. "1080P" or "HD 720P") and normalize it.
	for i := 0; i < len(lower); i++ {
		if lower[i] < '0' || lower[i] > '9' {
			continue
		}
		j := i
		for j < len(lower) && lower[j] >= '0' && lower[j] <= '9' {
			j++
		}
		if j < len(lower) && lower[j] == 'p' {
			digits := lower[i:j]
			if digits == "2160" {
				return "4K"
			}
			return digits + "p"
		}
		i = j - 1
	}
	return raw
}

func kaizokuSubtitleMeta(raw string) (lang, label string) {
	code := strings.ToLower(strings.TrimSpace(raw))
	switch code {
	case "en", "eng", "english":
		return "eng", "English"
	case "es", "spa", "spanish":
		return "spa", "Spanish"
	case "fr", "fre", "fra", "french":
		return "fre", "French"
	case "de", "ger", "deu", "german":
		return "ger", "German"
	case "it", "ita", "italian":
		return "ita", "Italian"
	case "pt", "por", "pob", "portuguese":
		return "por", "Portuguese"
	case "ru", "rus", "russian":
		return "rus", "Russian"
	case "ar", "ara", "arabic":
		return "ara", "Arabic"
	case "hi", "hin", "hindi":
		return "hin", "Hindi"
	case "ta", "tam", "tamil":
		return "tam", "Tamil"
	case "te", "tel", "telugu":
		return "tel", "Telugu"
	case "ja", "jpn", "japanese":
		return "jpn", "Japanese"
	case "ko", "kor", "korean":
		return "kor", "Korean"
	case "zh", "chi", "zho", "chinese":
		return "chi", "Chinese"
	case "pl", "pol", "polish":
		return "pol", "Polish"
	case "tr", "tur", "turkish":
		return "tur", "Turkish"
	case "id", "ind", "indonesian":
		return "ind", "Indonesian"
	case "th", "tha", "thai":
		return "tha", "Thai"
	}
	if raw == "" {
		return "und", "Subtitles"
	}
	return code, strings.ToUpper(raw[:1]) + raw[1:]
}
