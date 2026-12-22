package providers

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const novaHDBase = "https://novahd.cc"

// NovaHD returns a small list of Falcon HLS streams through its own signed
// /api/hls/index.m3u8 redirector. Movies use type=movie; shows use type=show
// plus season and episode.
type NovaHD struct {
	client *http.Client
}

func NewNovaHD() *NovaHD { return &NovaHD{client: newHTTPClient()} }

func (n *NovaHD) Name() string { return "novahd" }

func (n *NovaHD) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	params := url.Values{}
	if req.Kind == "tv" {
		params.Set("type", "show")
		params.Set("tmdbId", fmt.Sprint(req.ID))
		params.Set("season", fmt.Sprint(req.Season))
		params.Set("episode", fmt.Sprint(req.Episode))
	} else {
		params.Set("type", "movie")
		params.Set("tmdbId", fmt.Sprint(req.ID))
	}
	endpoint := novaHDBase + "/api/sources?" + params.Encode()

	var payload struct {
		Sources []struct {
			URL      string            `json:"url"`
			Quality  string            `json:"quality"`
			Type     string            `json:"type"`
			Provider string            `json:"provider"`
			Language string            `json:"language"`
			Name     string            `json:"name"`
			Headers  map[string]string `json:"headers"`
		} `json:"sources"`
		Subtitles []struct {
			URL      string `json:"url"`
			Language string `json:"language"`
			Label    string `json:"label"`
		} `json:"subtitles"`
	}
	if err := getJSON(ctx, n.client, endpoint, nil, &payload); err != nil {
		return nil, nil, err
	}
	if len(payload.Sources) == 0 {
		return nil, nil, fmt.Errorf("%w: empty response", playback.ErrNoSources)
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
			ID:       fmt.Sprintf("novahd-sub-%d", i),
			Label:    label,
			Language: sub.Language,
			URL:      sub.URL,
			Format:   "vtt",
		})
	}

	sources := make([]model.StreamSource, 0, len(payload.Sources))
	for i, src := range payload.Sources {
		if src.URL == "" {
			continue
		}
		label := "NovaHD"
		if src.Name != "" {
			label = "NovaHD · " + src.Name
		} else if src.Provider != "" {
			label = "NovaHD · " + src.Provider
		}
		sources = append(sources, model.StreamSource{
			ID:        fmt.Sprintf("novahd-%d", i),
			Label:     label,
			Type:      normalizeType(src.Type, src.URL),
			URL:       src.URL,
			Quality:   qualityLabel(src.Quality),
			Headers:   copyHeaders(src.Headers),
			Subtitles: subs,
		})
	}
	if len(sources) == 0 {
		return nil, nil, fmt.Errorf("%w: no usable sources", playback.ErrNoSources)
	}
	return sources, nil, nil
}
