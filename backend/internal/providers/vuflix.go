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

const vuflixBase = "https://www.chillflix.pw"

// Vuflix (chillflix.pw) returns Cineverse HLS/MP4 sources. Media requests need
// clientPlaybackHeaders (Referer https://www.chillflix.pw/).
type Vuflix struct {
	client *http.Client
}

func NewVuflix() *Vuflix { return &Vuflix{client: newHTTPClient()} }

func (v *Vuflix) Name() string { return "vuflix" }

func (v *Vuflix) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	params := url.Values{}
	params.Set("type", "movie")
	if req.Kind == "tv" {
		params.Set("type", "tv")
		params.Set("season", fmt.Sprint(req.Season))
		params.Set("episode", fmt.Sprint(req.Episode))
	}
	params.Set("tmdbId", fmt.Sprint(req.ID))
	params.Set("fresh", "1")
	endpoint := vuflixBase + "/api/cinepro/sources?" + params.Encode()

	var payload struct {
		Sources []struct {
			URL      string `json:"url"`
			Type     string `json:"type"`
			Quality  string `json:"quality"`
			Provider struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"provider"`
			ClientPlaybackHeaders map[string]string `json:"clientPlaybackHeaders"`
		} `json:"sources"`
		Subtitles []struct {
			URL      string `json:"url"`
			Language string `json:"language"`
			Label    string `json:"label"`
		} `json:"subtitles"`
	}
	if err := getJSON(ctx, v.client, endpoint, nil, &payload); err != nil {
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
			ID:       fmt.Sprintf("vuflix-sub-%d", i),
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
		label := "Vuflix"
		if src.Provider.Name != "" {
			label = "Vuflix · " + src.Provider.Name
		}
		sources = append(sources, model.StreamSource{
			ID:        fmt.Sprintf("vuflix-%d", i),
			Label:     label,
			Type:      normalizeType(src.Type, src.URL),
			URL:       src.URL,
			Quality:   qualityLabel(src.Quality),
			Headers:   copyHeaders(src.ClientPlaybackHeaders),
			Subtitles: subs,
		})
	}
	if len(sources) == 0 {
		return nil, nil, fmt.Errorf("%w: no usable sources", playback.ErrNoSources)
	}
	return sources, nil, nil
}
