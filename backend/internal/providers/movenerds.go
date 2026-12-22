package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const movenerdsBase = "https://api.movenerds.space"

// Movenerds aggregates multiple upstream providers (CineJoy, VidRock/VidPrime,
// VidNest/FlixHQ, VidZee) behind its own /api/proxy/master.m3u8 relay. The API
// and relay both expect the Movenerds Origin/Referer.
type Movenerds struct {
	client *http.Client
}

func NewMovenerds() *Movenerds { return &Movenerds{client: newHTTPClient()} }

func (m *Movenerds) Name() string { return "movenerds" }

func (m *Movenerds) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	params := url.Values{}
	params.Set("tmdbId", fmt.Sprint(req.ID))
	if req.Kind == "tv" {
		params.Set("type", "tv")
		params.Set("season", fmt.Sprint(req.Season))
		params.Set("episode", fmt.Sprint(req.Episode))
	} else {
		params.Set("type", "movie")
	}
	if req.Title != "" {
		params.Set("title", req.Title)
	}
	params.Set("language", "en")
	if req.Year > 0 {
		params.Set("year", strconv.Itoa(req.Year))
	}
	endpoint := movenerdsBase + "/api/stream?" + params.Encode()

	var payload struct {
		Success        bool   `json:"success"`
		ActiveProvider string `json:"activeProvider"`
		PrimarySources []struct {
			ID      string            `json:"id"`
			Name    string            `json:"name"`
			URL     string            `json:"url"`
			Type    string            `json:"type"`
			Quality string            `json:"quality"`
			Is4K    bool              `json:"is4K"`
			Headers map[string]string `json:"headers"`
		} `json:"primarySources"`
		AllProviders json.RawMessage `json:"allProviders"`
		Subtitles    []struct {
			ID       string `json:"id"`
			URL      string `json:"url"`
			Language string `json:"language"`
			Label    string `json:"label"`
			Format   string `json:"format"`
		} `json:"subtitles"`
	}
	headers := map[string]string{
		"Origin":  "https://movenerds.space",
		"Referer": "https://movenerds.space/",
	}
	if err := getJSON(ctx, m.client, endpoint, headers, &payload); err != nil {
		return nil, nil, err
	}
	if !payload.Success {
		return nil, nil, fmt.Errorf("%w: movenerds reported failure", playback.ErrNoSources)
	}

	entries := payload.PrimarySources
	if len(entries) == 0 {
		return nil, nil, fmt.Errorf("%w: empty response", playback.ErrNoSources)
	}

	sources := make([]model.StreamSource, 0, len(entries))
	for i, src := range entries {
		if src.URL == "" {
			continue
		}
		label := "Movenerds"
		if src.Name != "" {
			label = "Movenerds · " + src.Name
		}
		// The relay URL needs the Movenerds origin; upstream headers are
		// already encoded in its url=/headers= query parameters.
		sources = append(sources, model.StreamSource{
			ID:      fmt.Sprintf("movenerds-%d", i),
			Label:   label,
			Type:    normalizeType(src.Type, src.URL),
			URL:     src.URL,
			Quality: qualityLabel(src.Quality),
			Headers: copyHeaders(headers),
		})
	}
	if len(sources) == 0 {
		return nil, nil, fmt.Errorf("%w: no usable sources", playback.ErrNoSources)
	}
	return sources, nil, nil
}
