package providers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const playAPIBase = "https://tmdb-embed-api.stayawayx.workers.dev/api/streams"

// PlayAPI fronts CastleTV and OneTouchTV. CastleTV returns HLS streams on
// img1.fcxmb.com / img1.hscow.com with per-stream headers.
type PlayAPI struct {
	client *http.Client
}

func NewPlayAPI() *PlayAPI { return &PlayAPI{client: newHTTPClient()} }

func (p *PlayAPI) Name() string { return "playapi" }

type playAPIStream struct {
	Name      string            `json:"name"`
	URL       string            `json:"url"`
	Quality   string            `json:"quality"`
	Provider  string            `json:"provider"`
	Headers   map[string]string `json:"headers"`
	Subtitles []struct {
		URL  string `json:"url"`
		Lang string `json:"lang"`
		ID   string `json:"id"`
	} `json:"subtitles"`
}

func (p *PlayAPI) fetchProvider(ctx context.Context, provider string, req playback.ResolveRequest) ([]model.StreamSource, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var endpoint string
	if req.Kind == "tv" {
		endpoint = fmt.Sprintf("%s/%s/tv/%d?s=%d&e=%d", playAPIBase, provider, req.ID, req.Season, req.Episode)
	} else {
		endpoint = fmt.Sprintf("%s/%s/movie/%d", playAPIBase, provider, req.ID)
	}

	var payload struct {
		Success bool            `json:"success"`
		Streams []playAPIStream `json:"streams"`
	}
	if err := getJSON(ctx, p.client, endpoint, nil, &payload); err != nil {
		return nil, err
	}
	if !payload.Success || len(payload.Streams) == 0 {
		return nil, nil
	}

	sources := make([]model.StreamSource, 0, len(payload.Streams))
	for i, stream := range payload.Streams {
		if stream.URL == "" {
			continue
		}
		display := stream.Provider
		if display == "" {
			display = provider
		}
		label := "PlayAPI · " + display
		if stream.Name != "" {
			label = "PlayAPI · " + stream.Name
		}
		var subs []model.SubtitleTrack
		for j, sub := range stream.Subtitles {
			if sub.URL == "" {
				continue
			}
			lang := sub.Lang
			if lang == "" {
				lang = "und"
			}
			subs = append(subs, model.SubtitleTrack{
				ID:       fmt.Sprintf("playapi-%s-sub-%d", provider, j),
				Label:    strings.ToUpper(lang),
				Language: lang,
				URL:      sub.URL,
				Format:   "vtt",
				Headers:  copyHeaders(stream.Headers),
			})
		}
		sources = append(sources, model.StreamSource{
			ID:        fmt.Sprintf("playapi-%s-%d", sanitizeID(provider), i),
			Label:     label,
			Type:      normalizeType("", stream.URL),
			URL:       stream.URL,
			Quality:   qualityLabel(stream.Quality),
			Headers:   copyHeaders(stream.Headers),
			Subtitles: subs,
		})
	}
	return sources, nil
}

func (p *PlayAPI) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	providers := []string{"castletv", "onetouchtv"}
	results := make([][]model.StreamSource, len(providers))
	errs := make([]error, len(providers))
	var wg sync.WaitGroup
	for i, provider := range providers {
		wg.Add(1)
		go func(index int, name string) {
			defer wg.Done()
			results[index], errs[index] = p.fetchProvider(ctx, name, req)
		}(i, provider)
	}
	wg.Wait()

	merged := make([]model.StreamSource, 0)
	for _, list := range results {
		merged = append(merged, list...)
	}
	if len(merged) == 0 {
		for _, err := range errs {
			if err != nil {
				return nil, nil, err
			}
		}
		return nil, nil, fmt.Errorf("%w: empty response", playback.ErrNoSources)
	}
	return merged, nil, nil
}
