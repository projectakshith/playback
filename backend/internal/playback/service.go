package playback

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/model"
)

const (
	defaultResolverTimeout  = 15 * time.Second
	defaultPlanTTL          = 5 * time.Minute
	defaultSoftDeadline     = 4 * time.Second
	defaultSoftMinProviders = 2
	defaultSoftGrace        = 2500 * time.Millisecond
	defaultSubtitleTimeout  = 6 * time.Second
	defaultSubtitleGrace    = 2500 * time.Millisecond
	defaultIMDbTimeout      = 2 * time.Second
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

// SubtitleResolver optionally adds external subtitle tracks (for example
// OpenSubtitles) to every source in a plan.
type SubtitleResolver interface {
	ExternalSubtitles(ctx context.Context, kind, imdbID string, season, episode int) []model.SubtitleTrack
}

// IMDbResolver looks up the IMDb id for a TMDB movie/TV title. When configured,
// the lookup runs concurrently with provider resolution so external subtitles
// do not delay the provider fan-out.
type IMDbResolver interface {
	ExternalIMDB(ctx context.Context, kind string, id int) (string, error)
}

// Service aggregates pluggable resolvers into a normalized PlaybackPlan.
type Service struct {
	resolvers []SourceResolver
	subtitles SubtitleResolver
	imdb      IMDbResolver
	timeout   time.Duration
	ttl       time.Duration
	now       func() time.Time
	health    *healthTracker

	// Resolution budgets. Once at least softMinProviders returned sources, slow
	// stragglers get at most softGrace more; softDeadline caps the whole wait
	// from launch. External subtitles get at most subtitleGrace after providers
	// finish (and subtitleTimeout overall).
	softDeadline     time.Duration
	softMinProviders int
	softGrace        time.Duration
	subtitleTimeout  time.Duration
	subtitleGrace    time.Duration
	imdbTimeout      time.Duration

	mu    sync.Mutex
	cache map[string]cachedPlan
}

// NewService builds a playback service from the given provider adapters in
// priority order (the first resolver's sources come first in the plan).
func NewService(resolvers ...SourceResolver) *Service {
	s := &Service{
		resolvers:        resolvers,
		timeout:          defaultResolverTimeout,
		ttl:              defaultPlanTTL,
		now:              time.Now,
		health:           newHealthTracker(),
		softDeadline:     defaultSoftDeadline,
		softMinProviders: defaultSoftMinProviders,
		softGrace:        defaultSoftGrace,
		subtitleTimeout:  defaultSubtitleTimeout,
		subtitleGrace:    defaultSubtitleGrace,
		imdbTimeout:      defaultIMDbTimeout,
		cache:            make(map[string]cachedPlan),
	}
	for i, resolver := range resolvers {
		s.health.register(resolver.Name(), i)
	}
	return s
}

// SetIMDbResolver attaches an optional TMDB external-ID lookup used for
// external subtitle discovery.
func (s *Service) SetIMDbResolver(resolver IMDbResolver) {
	s.imdb = resolver
}

// SetSubtitleResolver attaches an optional external subtitle source. It is
// invoked in parallel with providers for movie/TV requests that carry an
// IMDb id; failures are ignored and never block playback.
func (s *Service) SetSubtitleResolver(resolver SubtitleResolver) {
	s.subtitles = resolver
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
		return emptyPlan(req.TitleID)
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
		return emptyPlan(req.TitleID)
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
	ok       bool
}

type providerOutcome struct {
	index  int
	result resolveResult
}

func (s *Service) resolveAll(ctx context.Context, req ResolveRequest, emit func(ProviderEvent)) ([]model.StreamSource, []model.SkipSegment) {
	if len(s.resolvers) == 0 {
		return nil, nil
	}

	softDeadline := s.softDeadline
	if softDeadline <= 0 {
		softDeadline = defaultSoftDeadline
	}
	softMin := s.softMinProviders
	if softMin <= 0 {
		softMin = defaultSoftMinProviders
	}
	softGrace := s.softGrace
	if softGrace <= 0 {
		softGrace = defaultSoftGrace
	}
	subTimeout := s.subtitleTimeout
	if subTimeout <= 0 {
		subTimeout = defaultSubtitleTimeout
	}
	subGrace := s.subtitleGrace
	if subGrace <= 0 {
		subGrace = defaultSubtitleGrace
	}
	imdbTimeout := s.imdbTimeout
	if imdbTimeout <= 0 {
		imdbTimeout = defaultIMDbTimeout
	}

	now := s.now()
	var emitMu sync.Mutex
	eventsStopped := false
	notify := func(event ProviderEvent) {
		if emit == nil {
			return
		}
		emitMu.Lock()
		defer emitMu.Unlock()
		if eventsStopped {
			return
		}
		emit(event)
	}
	stopEvents := func() {
		emitMu.Lock()
		eventsStopped = true
		emitMu.Unlock()
	}

	// External subtitle discovery runs alongside providers. When the caller
	// did not supply an IMDb id, resolve it here instead of blocking provider
	// fan-out on the TMDB external-id lookup.
	subsCh := make(chan []model.SubtitleTrack, 1)
	subCtx, cancelSubs := context.WithCancel(ctx)
	defer cancelSubs()
	wantSubs := s.subtitles != nil && (req.Kind == "movie" || req.Kind == "tv") && (req.IMDbID != "" || s.imdb != nil)
	if wantSubs {
		go func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					slog.Warn("subtitle resolver panicked", "title", req.TitleID, "panic", recovered)
					subsCh <- nil
				}
			}()
			imdbID := req.IMDbID
			if imdbID == "" && s.imdb != nil {
				lookupCtx, cancelLookup := context.WithTimeout(subCtx, imdbTimeout)
				id, err := s.imdb.ExternalIMDB(lookupCtx, req.Kind, req.ID)
				cancelLookup()
				if err == nil && strings.HasPrefix(id, "tt") {
					imdbID = id
				}
			}
			if imdbID == "" {
				subsCh <- nil
				return
			}
			fetchCtx, cancelFetch := context.WithTimeout(subCtx, subTimeout)
			defer cancelFetch()
			subsCh <- s.subtitles.ExternalSubtitles(fetchCtx, req.Kind, imdbID, req.Season, req.Episode)
		}()
	}

	batchCtx, cancelBatch := context.WithCancel(ctx)
	defer cancelBatch()
	doneCh := make(chan providerOutcome, len(s.resolvers))
	launched := 0

	for i, resolver := range s.resolvers {
		if checker, ok := resolver.(interface{ Enabled() bool }); ok && !checker.Enabled() {
			continue
		}
		animeOnly := false
		if marker, ok := resolver.(interface{ AnimeOnly() bool }); ok {
			animeOnly = marker.AnimeOnly()
		}
		if req.Kind == "anime" && !animeOnly {
			continue
		}
		if req.Kind != "anime" && animeOnly {
			continue
		}
		if !s.health.allow(resolver.Name(), now) {
			slog.Debug("playback provider circuit open, skipping", "provider", resolver.Name(), "title", req.TitleID)
			notify(ProviderEvent{Provider: resolver.Name(), Status: "skipped"})
			continue
		}
		notify(ProviderEvent{Provider: resolver.Name(), Status: "querying"})
		launched++
		go func(index int, adapter SourceResolver) {
			started := time.Now()
			outcome := providerOutcome{index: index}
			defer func() {
				if recovered := recover(); recovered != nil {
					slog.Error("playback resolver panicked", "provider", adapter.Name(), "title", req.TitleID, "panic", recovered)
					if batchCtx.Err() == nil {
						s.health.record(adapter.Name(), errPanic, false, time.Since(started), s.now())
						notify(ProviderEvent{
							Provider:  adapter.Name(),
							Status:    "error",
							LatencyMs: time.Since(started).Milliseconds(),
							Error:     "resolver panicked",
						})
					}
				}
				doneCh <- outcome
			}()

			adapterCtx, cancel := context.WithTimeout(batchCtx, s.timeout)
			defer cancel()

			sources, segments, err := adapter.Resolve(adapterCtx, req)
			latency := time.Since(started)
			canceledByPlan := batchCtx.Err() != nil
			if !canceledByPlan {
				s.health.record(adapter.Name(), err, len(sources) > 0, latency, s.now())
			}

			event := ProviderEvent{Provider: adapter.Name(), LatencyMs: latency.Milliseconds()}
			switch {
			case err == nil:
				event.Status = "ok"
				event.Sources = len(sources)
				outcome.result = resolveResult{sources: sources, segments: segments, ok: true}
			case errors.Is(err, ErrNoSources):
				event.Status = "empty"
				slog.Debug("playback provider has no sources", "provider", adapter.Name(), "title", req.TitleID, "reason", err)
			default:
				if canceledByPlan {
					// The plan already completed without this slow provider;
					// do not report an error or open its circuit breaker.
					event = ProviderEvent{}
				} else {
					event.Status = "error"
					event.Error = err.Error()
					slog.Warn("playback resolver failed", "provider", adapter.Name(), "title", req.TitleID, "error", err)
				}
			}
			if event.Status != "" {
				notify(event)
			}
		}(i, resolver)
	}

	completed := make([]resolveResult, len(s.resolvers))
	completedOK := make([]bool, len(s.resolvers))
	pending := launched
	successfulProviders := 0
	if launched > 0 {
		softTimer := time.NewTimer(softDeadline)
		defer softTimer.Stop()
		softC := softTimer.C
		var graceTimer *time.Timer
		var graceC <-chan time.Time
		defer func() {
			if graceTimer != nil {
				graceTimer.Stop()
			}
		}()
		armGrace := func() {
			if graceC != nil {
				return
			}
			graceTimer = time.NewTimer(softGrace)
			graceC = graceTimer.C
		}
		for pending > 0 {
			select {
			case outcome := <-doneCh:
				pending--
				if outcome.result.ok {
					completed[outcome.index] = outcome.result
					completedOK[outcome.index] = true
					if len(outcome.result.sources) > 0 {
						successfulProviders++
						if successfulProviders >= softMin {
							// Enough providers have answered; give remaining
							// stragglers a bounded grace window, then finish.
							armGrace()
						}
					}
				}
			case <-graceC:
				pending = 0
			case <-softC:
				softC = nil
				if successfulProviders >= softMin {
					pending = 0
				}
			case <-ctx.Done():
				pending = 0
			}
		}
	}
	stopEvents()
	cancelBatch()

	merged := make([]model.StreamSource, 0)
	segments := make([]model.SkipSegment, 0)
	seenURLs := make(map[string]bool)
	ordered := make([]resolveResult, 0, launched)

	// Results are merged in resolver priority order regardless of completion
	// order so provider ranking is preserved.
	for i := range completed {
		if !completedOK[i] {
			continue
		}
		result := completed[i]
		ordered = append(ordered, result)
		for _, source := range result.sources {
			if source.URL == "" || seenURLs[source.URL] {
				continue
			}
			seenURLs[source.URL] = true
			merged = append(merged, source)
		}
		segments = append(segments, result.segments...)
	}

	if len(merged) == 0 {
		cancelSubs()
		return merged, segments
	}

	// Give external subtitles a short grace window after providers finish so
	// a slow subtitle site never holds up playback startup. Later lookups are
	// served from the subtitle service's own cache.
	var externalSubs []model.SubtitleTrack
	if wantSubs {
		graceTimer := time.NewTimer(subGrace)
		select {
		case externalSubs = <-subsCh:
		case <-graceTimer.C:
			cancelSubs()
		case <-ctx.Done():
			cancelSubs()
		}
		graceTimer.Stop()
	}

	// Share every provider's subtitle tracks and the external subtitle lookup
	// across all sources so switching sources (or Sub/Dub variants) keeps the
	// full caption library. Each track carries the headers its own CDN needs
	// (wrapped by the proxy later), except external tracks which already use
	// the local WebVTT proxy URL.
	allSubs := make([]model.SubtitleTrack, 0)
	seenSubURLs := make(map[string]bool)
	seenSubIDs := make(map[string]bool)
	addShared := func(sub model.SubtitleTrack, sourceHeaders map[string]string) {
		if sub.URL == "" || seenSubURLs[sub.URL] {
			return
		}
		seenSubURLs[sub.URL] = true
		if len(sub.Headers) == 0 && len(sourceHeaders) > 0 {
			sub.Headers = copyHeaderMap(sourceHeaders)
		}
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
		allSubs = append(allSubs, sub)
	}
	for _, result := range ordered {
		for _, source := range result.sources {
			for _, sub := range source.Subtitles {
				addShared(sub, source.Headers)
			}
		}
	}
	for _, sub := range externalSubs {
		addShared(sub, nil)
	}
	if len(allSubs) > 0 {
		for i := range merged {
			own := merged[i].Subtitles
			combined := make([]model.SubtitleTrack, 0, len(own)+len(allSubs))
			seenInSource := make(map[string]bool, len(own)+len(allSubs))
			idsInSource := make(map[string]bool, len(own)+len(allSubs))
			appendOne := func(sub model.SubtitleTrack) {
				if sub.URL == "" || seenInSource[sub.URL] {
					return
				}
				baseID := sub.ID
				if baseID == "" {
					baseID = "subtitle"
				}
				id := baseID
				for suffix := 2; idsInSource[id]; suffix++ {
					id = fmt.Sprintf("%s-%d", baseID, suffix)
				}
				seenInSource[sub.URL] = true
				idsInSource[id] = true
				sub.ID = id
				combined = append(combined, sub)
			}
			for _, sub := range own {
				appendOne(sub)
			}
			for _, sub := range allSubs {
				if sub.Headers != nil {
					sub.Headers = copyHeaderMap(sub.Headers)
				}
				appendOne(sub)
			}
			merged[i].Subtitles = combined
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

func emptyPlan(titleID string) model.PlaybackPlan {
	return model.PlaybackPlan{
		TitleID:      titleID,
		Mode:         "unavailable",
		Sources:      []model.StreamSource{},
		SkipSegments: []model.SkipSegment{},
	}
}
