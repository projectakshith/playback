package playback

import (
	"context"

	"github.com/playback/backend/internal/model"
)

// SourceResolver defines a pluggable adapter that returns authorized HLS/MP4 sources for a title ID.
type SourceResolver interface {
	Resolve(ctx context.Context, titleID string) ([]model.StreamSource, []model.SkipSegment, error)
}

// Service aggregates pluggable resolvers into a normalized PlaybackPlan.
type Service struct {
	resolvers []SourceResolver
}

func NewService(resolvers ...SourceResolver) *Service {
	return &Service{resolvers: resolvers}
}

// Plan resolves sources across registered adapters, falling back to public adaptive HLS demo streams
// so the custom ad-free player can be exercised end-to-end without third-party embeds or ads.
func (s *Service) Plan(ctx context.Context, titleID string) model.PlaybackPlan {
	sources := make([]model.StreamSource, 0)
	segments := make([]model.SkipSegment, 0)

	for _, resolver := range s.resolvers {
		found, skips, err := resolver.Resolve(ctx, titleID)
		if err != nil {
			continue
		}
		sources = append(sources, found...)
		segments = append(segments, skips...)
	}

	if len(sources) > 0 {
		return model.PlaybackPlan{
			TitleID:      titleID,
			Mode:         "live",
			Sources:      sources,
			SkipSegments: segments,
		}
	}

	return model.PlaybackPlan{
		TitleID: titleID,
		Mode:    "preview",
		Sources: demoSources(),
		SkipSegments: []model.SkipSegment{
			{Type: "intro", StartMs: 5000, EndMs: 28000, Source: "demo"},
			{Type: "credits", StartMs: 540000, EndMs: 596000, Source: "demo"},
		},
	}
}

func demoSources() []model.StreamSource {
	return []model.StreamSource{
		{
			ID:      "mux-hls-demo",
			Label:   "Big Buck Bunny · Adaptive HLS",
			Type:    "hls",
			URL:     "https://test-streams.mux.dev/x36xhzz/x36xhzz.m3u8",
			Quality: "Auto (up to 1080p)",
			Demo:    true,
		},
		{
			ID:      "w3c-mp4-demo",
			Label:   "Sintel Trailer · Progressive MP4",
			Type:    "mp4",
			URL:     "https://media.w3.org/2010/05/sintel/trailer.mp4",
			Quality: "MP4",
			Demo:    true,
		},
	}
}
