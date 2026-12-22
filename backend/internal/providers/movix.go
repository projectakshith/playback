package providers

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const movixBase = "https://api.movix.tokyo"

// Movix exposes JSON streams for movies via /api/purstream/movie/<tmdb>/stream.
// Only the movie route has been observed to return sources; TV requests return
// an error so the resolver reports it as a miss.
type Movix struct {
	client *http.Client
}

func NewMovix() *Movix { return &Movix{client: newHTTPClient()} }

func (m *Movix) Name() string { return "movix" }

var movixQualityPattern = regexp.MustCompile(`(?i)(\d{3,4})p|4k`)

func (m *Movix) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if req.Kind != "movie" {
		return nil, nil, fmt.Errorf("%w: movix has no verified TV endpoint", playback.ErrNoSources)
	}
	endpoint := fmt.Sprintf("%s/api/purstream/movie/%d/stream", movixBase, req.ID)

	var payload struct {
		PurstreamID int `json:"purstream_id"`
		Sources     []struct {
			URL    string `json:"url"`
			Name   string `json:"name"`
			Format string `json:"format"`
		} `json:"sources"`
	}
	if err := getJSON(ctx, m.client, endpoint, nil, &payload); err != nil {
		return nil, nil, err
	}
	if len(payload.Sources) == 0 {
		return nil, nil, fmt.Errorf("%w: empty response", playback.ErrNoSources)
	}

	sources := make([]model.StreamSource, 0, len(payload.Sources))
	for i, src := range payload.Sources {
		if src.URL == "" {
			continue
		}
		label := "Movix"
		if src.Name != "" {
			label = "Movix · " + src.Name
		}
		quality := ""
		if match := movixQualityPattern.FindString(src.Name); match != "" {
			if len(match) == 2 {
				quality = "2160p"
			} else {
				quality = match
			}
		}
		sources = append(sources, model.StreamSource{
			ID:      fmt.Sprintf("movix-%d", i),
			Label:   label,
			Type:    normalizeType(src.Format, src.URL),
			URL:     src.URL,
			Quality: qualityLabel(quality),
		})
	}
	if len(sources) == 0 {
		return nil, nil, fmt.Errorf("%w: no usable sources", playback.ErrNoSources)
	}
	return sources, nil, nil
}
