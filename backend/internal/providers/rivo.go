package providers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const rivoBase = "https://f.rivo.st"

// Rivo serves ephemeral HLS sources per server slot (1..6). The API is browser
// session gated and URLs expire quickly, so failures are expected; the circuit
// breaker in the playback service keeps it from slowing normal lookups.
type Rivo struct {
	client *http.Client
}

func NewRivo() *Rivo { return &Rivo{client: newHTTPClient()} }

func (r *Rivo) Name() string { return "rivo" }

func (r *Rivo) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	headers := map[string]string{
		"Origin":  "https://f.rivo.st",
		"Referer": "https://f.rivo.st/",
	}

	sources := make([]model.StreamSource, 0, 6)
	var lastErr error
	for server := 1; server <= 3; server++ {
		endpoint := fmt.Sprintf("%s/api/source/movie/%d?server=%d", rivoBase, req.ID, server)
		if req.Kind == "tv" {
			endpoint = fmt.Sprintf("%s/api/source/tv/%d?season=%d&episode=%d&server=%d", rivoBase, req.ID, req.Season, req.Episode, server)
		}
		var payload struct {
			Provider string `json:"provider"`
			Server   string `json:"server"`
			Sources  []struct {
				URL     string `json:"url"`
				Quality string `json:"quality"`
				Kind    string `json:"kind"`
			} `json:"sources"`
			Subtitles []struct {
				URL      string `json:"url"`
				Language string `json:"language"`
				Label    string `json:"label"`
			} `json:"subtitles"`
		}
		if err := getJSON(ctx, r.client, endpoint, headers, &payload); err != nil {
			lastErr = err
			continue
		}
		var subs []model.SubtitleTrack
		for i, sub := range payload.Subtitles {
			if sub.URL == "" {
				continue
			}
			label := sub.Label
			if label == "" {
				label = sub.Language
			}
			subs = append(subs, model.SubtitleTrack{
				ID:       fmt.Sprintf("rivo-sub-%d", i),
				Label:    label,
				Language: sub.Language,
				URL:      sub.URL,
				Format:   "vtt",
			})
		}
		for i, src := range payload.Sources {
			if src.URL == "" {
				continue
			}
			label := "Rivo"
			if payload.Server != "" {
				label = "Rivo · " + payload.Server
			}
			sources = append(sources, model.StreamSource{
				ID:        fmt.Sprintf("rivo-%d-%d", server, i),
				Label:     label,
				Type:      normalizeType(src.Kind, src.URL),
				URL:       src.URL,
				Quality:   qualityLabel(src.Quality),
				Headers:   copyHeaders(headers),
				Subtitles: subs,
			})
		}
	}
	if len(sources) == 0 {
		if lastErr != nil {
			return nil, nil, lastErr
		}
		return nil, nil, fmt.Errorf("%w: empty response", playback.ErrNoSources)
	}
	return sources, nil, nil
}
