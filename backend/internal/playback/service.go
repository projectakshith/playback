package playback

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/playback/backend/internal/model"
)

const (
	defaultResolverTimeout = 15 * time.Second
	defaultPlanTTL         = 5 * time.Minute
)

// SourceResolver is a pluggable provider adapter that returns normalized
// HLS/MP4 sources for a title. Adapters must be safe for concurrent use.
type SourceResolver interface {
	Name() string
	Resolve(ctx context.Context, req ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error)
}

type cachedPlan struct {
	plan      model.PlaybackPlan
	expiresAt time.Time
}

// Service aggregates pluggable resolvers into a normalized PlaybackPlan,
// falling back to public demo streams when no provider returns a source.
type Service struct {
	resolvers []SourceResolver
	timeout   time.Duration
	ttl       time.Duration
	now       func() time.Time
	health    *healthTracker

	mu    sync.Mutex
	cache map[string]cachedPlan
}

// NewService builds a playback service from the given provider adapters in
// priority order (the first resolver's sources come first in the plan).
func NewService(resolvers ...SourceResolver) *Service {
	s := &Service{
		resolvers: resolvers,
		timeout:   defaultResolverTimeout,
		ttl:       defaultPlanTTL,
		now:       time.Now,
		health:    newHealthTracker(),
		cache:     make(map[string]cachedPlan),
	}
	for i, resolver := range resolvers {
		s.health.register(resolver.Name(), i)
	}
	return s
}

// ResolverNames lists the registered provider adapters in priority order.
func (s *Service) ResolverNames() []string {
	names := make([]string, 0, len(s.resolvers))
	for _, resolver := range s.resolvers {
		names = append(names, resolver.Name())
	}
	return names
}

// ProviderHealth returns a snapshot of provider circuit breakers and latency.
func (s *Service) ProviderHealth() []ProviderHealth {
	return s.health.snapshot(s.now())
}

// ProviderEvent reports per-provider progress during a playback lookup.
type ProviderEvent struct {
	Provider  string `json:"provider"`
	Status    string `json:"status"` // querying, ok, empty, error, skipped
	Sources   int    `json:"sources,omitempty"`
	LatencyMs int64  `json:"latencyMs,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Plan resolves sources across all available registered adapters in parallel
// and merges them in adapter priority order. Only live results are cached, so
// a transient failure never pins a title to the preview fallback.
func (s *Service) Plan(ctx context.Context, req ResolveRequest) model.PlaybackPlan {
	return s.PlanWithProgress(ctx, req, nil)
}

// PlanWithProgress is Plan plus an optional callback invoked serially for each
// provider starting and finishing (and when a provider is skipped by its
// circuit breaker). Used by the NDJSON progress endpoint.
func (s *Service) PlanWithProgress(ctx context.Context, req ResolveRequest, onEvent func(ProviderEvent)) model.PlaybackPlan {
	if !req.Resolvable() {
		return previewPlan(req.TitleID)
	}

	emit := func(event ProviderEvent) {
		if onEvent != nil {
			onEvent(event)
		}
	}

	key := req.CacheKey()
	if plan, ok := s.cached(key); ok {
		return plan
	}

	sources, segments := s.resolveAll(ctx, req, emit)
	if len(sources) == 0 {
		return previewPlan(req.TitleID)
	}

	plan := model.PlaybackPlan{
		TitleID:      req.TitleID,
		Mode:         "live",
		Sources:      sources,
		SkipSegments: segments,
	}
	s.store(key, plan)
	return clonePlan(plan)
}

type resolveResult struct {
	sources  []model.StreamSource
	segments []model.SkipSegment
}

func (s *Service) resolveAll(ctx context.Context, req ResolveRequest, emit func(ProviderEvent)) ([]model.StreamSource, []model.SkipSegment) {
	if len(s.resolvers) == 0 {
		return nil, nil
	}

	now := s.now()
	results := make([]resolveResult, len(s.resolvers))
	var wg sync.WaitGroup
	var emitMu sync.Mutex
	notify := func(event ProviderEvent) {
		if emit == nil {
			return
		}
		emitMu.Lock()
		defer emitMu.Unlock()
		emit(event)
	}

	for i, resolver := range s.resolvers {
		if !s.health.allow(resolver.Name(), now) {
			slog.Debug("playback provider circuit open, skipping", "provider", resolver.Name(), "title", req.TitleID)
			notify(ProviderEvent{Provider: resolver.Name(), Status: "skipped"})
			continue
		}
		notify(ProviderEvent{Provider: resolver.Name(), Status: "querying"})
		wg.Add(1)
		go func(index int, adapter SourceResolver) {
			defer wg.Done()
			started := time.Now()
			defer func() {
				if recovered := recover(); recovered != nil {
					slog.Error("playback resolver panicked", "provider", adapter.Name(), "title", req.TitleID, "panic", recovered)
					s.health.record(adapter.Name(), errPanic, false, time.Since(started), s.now())
					notify(ProviderEvent{
						Provider:  adapter.Name(),
						Status:    "error",
						LatencyMs: time.Since(started).Milliseconds(),
						Error:     "resolver panicked",
					})
				}
			}()

			adapterCtx, cancel := context.WithTimeout(ctx, s.timeout)
			defer cancel()

			sources, segments, err := adapter.Resolve(adapterCtx, req)
			latency := time.Since(started)
			s.health.record(adapter.Name(), err, len(sources) > 0, latency, s.now())

			event := ProviderEvent{Provider: adapter.Name(), LatencyMs: latency.Milliseconds()}
			switch {
			case err == nil:
				event.Status = "ok"
				event.Sources = len(sources)
				results[index] = resolveResult{sources: sources, segments: segments}
			case errors.Is(err, ErrNoSources):
				event.Status = "empty"
				slog.Debug("playback provider has no sources", "provider", adapter.Name(), "title", req.TitleID, "reason", err)
			default:
				event.Status = "error"
				event.Error = err.Error()
				slog.Warn("playback resolver failed", "provider", adapter.Name(), "title", req.TitleID, "error", err)
			}
			notify(event)
		}(i, resolver)
	}
	wg.Wait()

	merged := make([]model.StreamSource, 0)
	segments := make([]model.SkipSegment, 0)
	seenURLs := make(map[string]bool)

	// Results are indexed by resolver priority, so merging in order preserves
	// provider ranking.
	for _, result := range results {
		for _, source := range result.sources {
			if source.URL == "" || seenURLs[source.URL] {
				continue
			}
			seenURLs[source.URL] = true
			merged = append(merged, source)
		}
		segments = append(segments, result.segments...)
	}

	// Share the subtitle tracks that came with any working provider across all
	// sources so switching sources never loses captions. Each track carries the
	// headers its own CDN needs (wrapped by the proxy later).
	sharedSubs := make([]model.SubtitleTrack, 0)
	seenSubURLs := make(map[string]bool)
	seenSubIDs := make(map[string]bool)
	for _, result := range results {
		for _, source := range result.sources {
			for _, sub := range source.Subtitles {
				if sub.URL == "" || seenSubURLs[sub.URL] {
					continue
				}
				seenSubURLs[sub.URL] = true
				if len(sub.Headers) == 0 && len(source.Headers) > 0 {
					sub.Headers = copyHeaderMap(source.Headers)
				}
				// Subtitle ids are only unique per provider/source; two sources
				// from the same provider can reuse an id for different files.
				// De-duplicate ids so React track keys and menu ids stay unique.
				baseID := sub.ID
				if baseID == "" {
					baseID = "subtitle"
				}
				id := baseID
				for suffix := 2; seenSubIDs[id]; suffix++ {
					id = fmt.Sprintf("%s-%d", baseID, suffix)
				}
				seenSubIDs[id] = true
				sub.ID = id
				sharedSubs = append(sharedSubs, sub)
			}
		}
	}
	if len(sharedSubs) > 0 {
		for i := range merged {
			if len(merged[i].Subtitles) == 0 {
				merged[i].Subtitles = make([]model.SubtitleTrack, len(sharedSubs))
				for j, sub := range sharedSubs {
					if sub.Headers != nil {
						sub.Headers = copyHeaderMap(sub.Headers)
					}
					merged[i].Subtitles[j] = sub
				}
			}
		}
	}

	return merged, segments
}

func copyHeaderMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

var errPanic = &panicError{}

type panicError struct{}

func (*panicError) Error() string { return "resolver panicked" }

func (s *Service) cached(key string) (model.PlaybackPlan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.cache[key]
	if !ok || s.now().After(entry.expiresAt) {
		return model.PlaybackPlan{}, false
	}
	return clonePlan(entry.plan), true
}

func (s *Service) store(key string, plan model.PlaybackPlan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache[key] = cachedPlan{plan: clonePlan(plan), expiresAt: s.now().Add(s.ttl)}
}

// clonePlan deep-copies the mutable parts of a plan so cached entries are never
// mutated by HTTP-layer rewrites (for example, stream proxy URL wrapping).
func clonePlan(plan model.PlaybackPlan) model.PlaybackPlan {
	out := plan
	out.Sources = make([]model.StreamSource, len(plan.Sources))
	for i, source := range plan.Sources {
		copied := source
		if source.Headers != nil {
			copied.Headers = make(map[string]string, len(source.Headers))
			for k, v := range source.Headers {
				copied.Headers[k] = v
			}
		}
		if source.Subtitles != nil {
			copied.Subtitles = make([]model.SubtitleTrack, len(source.Subtitles))
			for j, sub := range source.Subtitles {
				if sub.Headers != nil {
					sub.Headers = copyHeaderMap(sub.Headers)
				}
				copied.Subtitles[j] = sub
			}
		}
		out.Sources[i] = copied
	}
	if plan.SkipSegments != nil {
		// Preserve an empty-but-non-nil slice so JSON stays [] instead of null.
		out.SkipSegments = append(make([]model.SkipSegment, 0, len(plan.SkipSegments)), plan.SkipSegments...)
	}
	return out
}

func previewPlan(titleID string) model.PlaybackPlan {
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
