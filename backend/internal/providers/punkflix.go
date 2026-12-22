package providers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const punkflixBase = "https://punkflix.net"

// Punkflix serves direct JSON for movies and episodes and is one of the few
// providers returning genuine 4K H.264 masters (up to ~29 Mbps). Both the JSON
// API and the media CDN require the Cinezo player Origin/Referer.
type Punkflix struct {
	client *http.Client
}

func NewPunkflix() *Punkflix { return &Punkflix{client: newHTTPClient()} }

func (p *Punkflix) Name() string { return "punkflix" }

func (p *Punkflix) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	endpoint := fmt.Sprintf("%s/movie/%d.json", punkflixBase, req.ID)
	if req.Kind == "tv" {
		endpoint = fmt.Sprintf("%s/tv/%d/%d/%d.json", punkflixBase, req.ID, req.Season, req.Episode)
	}
	headers := map[string]string{
		"Origin":  "https://player.cinezo.live",
		"Referer": "https://player.cinezo.live/",
	}

	var payload struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Year    int    `json:"year"`
		Type    string `json:"type"`
		Series  string `json:"series"`
		Season  int    `json:"season"`
		Episode int    `json:"episode"`
		Quality struct {
			Resolution       string  `json:"resolution"`
			VideoCodec       string  `json:"video_codec"`
			VideoBitrateKbps float64 `json:"video_bitrate_kbps"`
			HDR              string  `json:"hdr"`
		} `json:"quality"`
		Stream struct {
			Original string `json:"original"`
			HLS      string `json:"hls"`
		} `json:"stream"`
		Subtitles []struct {
			Language string `json:"language"`
			Title    string `json:"title"`
			URL      string `json:"url"`
		} `json:"subtitles"`
	}
	if err := getJSON(ctx, p.client, endpoint, headers, &payload); err != nil {
		return nil, nil, err
	}
	streamURL := payload.Stream.HLS
	if streamURL == "" {
		streamURL = payload.Stream.Original
	}
	if streamURL == "" {
		return nil, nil, fmt.Errorf("%w: missing stream URL", playback.ErrNoSources)
	}

	label := "Punkflix"
	if payload.Type == "Episode" || payload.Series != "" {
		series := payload.Series
		if series == "" {
			series = payload.Title
		}
		if series != "" {
			label = fmt.Sprintf("Punkflix · %s S%02dE%02d", series, payload.Season, payload.Episode)
		}
	} else if payload.Title != "" {
		label = "Punkflix · " + payload.Title
	}

	parts := make([]string, 0, 2)
	if payload.Quality.Resolution != "" {
		parts = append(parts, payload.Quality.Resolution)
	}
	if payload.Quality.VideoCodec != "" {
		parts = append(parts, stringsUpper(payload.Quality.VideoCodec))
	}

	var subs []model.SubtitleTrack
	for i, sub := range payload.Subtitles {
		if sub.URL == "" {
			continue
		}
		label := sub.Title
		if label == "" {
			label = sub.Language
		}
		subs = append(subs, model.SubtitleTrack{
			ID:       fmt.Sprintf("punkflix-sub-%d", i),
			Label:    label,
			Language: sub.Language,
			URL:      sub.URL,
			Format:   "vtt",
			Headers:  copyHeaders(headers),
		})
	}

	source := model.StreamSource{
		ID:        "punkflix-" + sanitizeID(payload.ID),
		Label:     label,
		Type:      normalizeType("", streamURL),
		URL:       streamURL,
		Quality:   qualityLabel(joinNonEmpty(" ", parts...)),
		Headers:   copyHeaders(headers),
		Subtitles: subs,
	}
	if source.ID == "punkflix-" {
		source.ID = "punkflix-0"
	}
	return []model.StreamSource{source}, nil, nil
}

func stringsUpper(s string) string {
	out := []byte(s)
	for i, c := range out {
		if c >= 'a' && c <= 'z' {
			out[i] = c - 32
		}
	}
	return string(out)
}
