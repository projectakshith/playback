package playback

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/playback/backend/internal/model"
)

type fakeResolver struct {
	name    string
	sources []model.StreamSource
}

func (f fakeResolver) Name() string { return f.name }
func (f fakeResolver) Resolve(context.Context, ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	if len(f.sources) == 0 {
		return nil, nil, errors.Join(ErrNoSources)
	}
	return f.sources, nil, nil
}

type fakeSubtitles struct {
	tracks []model.SubtitleTrack
	called bool
}

func (f *fakeSubtitles) ExternalSubtitles(_ context.Context, kind, imdbID string, season, episode int) []model.SubtitleTrack {
	f.called = true
	return f.tracks
}

func TestPlanSharesAllProviderAndExternalSubtitles(t *testing.T) {
	subs := &fakeSubtitles{tracks: []model.SubtitleTrack{
		{ID: "opensub-eng-0", Label: "OpenSubtitles · English", Language: "eng", URL: "http://localhost:8080/api/subtitles/proxy?t=ext", Format: "vtt"},
	}}
	service := NewService(
		fakeResolver{name: "one", sources: []model.StreamSource{{
			ID: "one-1", Label: "One", Type: "hls", URL: "https://cdn.one/master.m3u8",
			Headers: map[string]string{"Referer": "https://one.example/"},
			Subtitles: []model.SubtitleTrack{
				{ID: "subtitle", Label: "English", Language: "en", URL: "https://cdn.one/en.vtt", Format: "vtt"},
			},
		}}},
		fakeResolver{name: "two", sources: []model.StreamSource{{
			ID: "two-1", Label: "Two", Type: "hls", URL: "https://cdn.two/master.m3u8",
			Headers: map[string]string{"Referer": "https://two.example/"},
			Subtitles: []model.SubtitleTrack{
				{ID: "subtitle", Label: "Spanish", Language: "es", URL: "https://cdn.two/es.vtt", Format: "vtt"},
			},
		}}},
	)
	service.SetSubtitleResolver(subs)
	plan := service.Plan(context.Background(), ResolveRequest{
		TitleID: "movie-693134", Kind: "movie", ID: 693134, IMDbID: "tt15239678",
	})
	if !subs.called {
		t.Fatal("expected external subtitles to be queried")
	}
	if len(plan.Sources) != 2 {
		t.Fatalf("expected 2 sources, got %d", len(plan.Sources))
	}
	for _, source := range plan.Sources {
		urls := map[string]model.SubtitleTrack{}
		ids := map[string]bool{}
		for _, sub := range source.Subtitles {
			if ids[sub.ID] {
				t.Fatalf("duplicate subtitle id %q in source %s", sub.ID, source.ID)
			}
			ids[sub.ID] = true
			urls[sub.URL] = sub
		}
		for _, want := range []string{"https://cdn.one/en.vtt", "https://cdn.two/es.vtt", "http://localhost:8080/api/subtitles/proxy?t=ext"} {
			if _, ok := urls[want]; !ok {
				t.Fatalf("source %s missing subtitle %q; got %+v", source.ID, want, source.Subtitles)
			}
		}
		if source.ID == "two-1" {
			// Cross-provider tracks keep the headers their own CDN needs.
			if got := urls["https://cdn.one/en.vtt"].Headers["Referer"]; got != "https://one.example/" {
				t.Fatalf("expected provider one headers on the shared subtitle, got %q", got)
			}
		}
		if source.ID == "one-1" {
			if got := urls["https://cdn.two/es.vtt"].Headers["Referer"]; got != "https://two.example/" {
				t.Fatalf("expected provider two headers on the shared subtitle, got %q", got)
			}
		}
		if got := urls["http://localhost:8080/api/subtitles/proxy?t=ext"].Headers; len(got) != 0 {
			t.Fatalf("external subtitle should not inherit provider headers, got %+v", got)
		}
	}
}

type fakeIMDb struct {
	id    string
	delay time.Duration
}

func (f *fakeIMDb) ExternalIMDB(ctx context.Context, kind string, id int) (string, error) {
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return f.id, nil
}

type ctxSubtitles struct {
	tracks   []model.SubtitleTrack
	slow     bool
	gotIMDb  chan string
	canceled chan struct{}
}

func (f *ctxSubtitles) ExternalSubtitles(ctx context.Context, kind, imdbID string, season, episode int) []model.SubtitleTrack {
	if f.gotIMDb != nil {
		f.gotIMDb <- imdbID
	}
	if f.slow {
		<-ctx.Done()
		if f.canceled != nil {
			close(f.canceled)
		}
		return nil
	}
	return f.tracks
}

type slowResolver struct {
	name   string
	delay  time.Duration
	source model.StreamSource
}

func (r slowResolver) Name() string { return r.name }
func (r slowResolver) Resolve(ctx context.Context, _ ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	timer := time.NewTimer(r.delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	case <-timer.C:
		return []model.StreamSource{r.source}, nil, nil
	}
}

func TestPlanResolvesIMDbConcurrentlyWithProviders(t *testing.T) {
	subs := &ctxSubtitles{
		tracks:  []model.SubtitleTrack{{ID: "opensub-eng-0", Label: "OpenSubtitles · English", Language: "eng", URL: "http://localhost:8080/api/subtitles/proxy?t=ext", Format: "vtt"}},
		gotIMDb: make(chan string, 1),
	}
	service := NewService(fakeResolver{name: "one", sources: []model.StreamSource{{
		ID: "one-1", Label: "One", Type: "hls", URL: "https://cdn.one/master.m3u8",
	}}})
	service.SetSubtitleResolver(subs)
	service.SetIMDbResolver(&fakeIMDb{id: "tt0133093", delay: 40 * time.Millisecond})

	started := time.Now()
	plan := service.Plan(context.Background(), ResolveRequest{TitleID: "movie-603", Kind: "movie", ID: 603})
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("plan took %v with an IMDb lookup; subtitles should not serialize planning", elapsed)
	}
	select {
	case id := <-subs.gotIMDb:
		if id != "tt0133093" {
			t.Fatalf("subtitle lookup got IMDb id %q", id)
		}
	default:
		t.Fatal("subtitle resolver was not called with the resolved IMDb id")
	}
	if len(plan.Sources) != 1 || len(plan.Sources[0].Subtitles) != 1 {
		t.Fatalf("expected merged external subtitle, got %+v", plan.Sources)
	}
}

func TestPlanCompletesAtSoftDeadlineOnceEnoughProvidersRespond(t *testing.T) {
	service := NewService(
		fakeResolver{name: "one", sources: []model.StreamSource{{ID: "one-1", Label: "One", Type: "hls", URL: "https://cdn.one/1.m3u8"}}},
		fakeResolver{name: "two", sources: []model.StreamSource{{ID: "two-1", Label: "Two", Type: "hls", URL: "https://cdn.two/1.m3u8"}}},
		slowResolver{name: "slow", delay: 2 * time.Second, source: model.StreamSource{ID: "slow-1", Label: "Slow", Type: "hls", URL: "https://cdn.slow/1.m3u8"}},
	)
	service.softDeadline = 40 * time.Millisecond
	service.softMinProviders = 2

	started := time.Now()
	plan := service.Plan(context.Background(), ResolveRequest{TitleID: "movie-1", Kind: "movie", ID: 1})
	if elapsed := time.Since(started); elapsed > 600*time.Millisecond {
		t.Fatalf("plan waited %v for slow provider despite soft deadline", elapsed)
	}
	if len(plan.Sources) != 2 {
		t.Fatalf("expected 2 fast sources, got %+v", plan.Sources)
	}
	for _, health := range service.ProviderHealth() {
		if health.Name == "slow" && health.Failures != 0 {
			t.Fatalf("slow provider canceled by soft deadline was marked failed: %+v", health)
		}
	}
}

func TestPlanWaitsForThresholdBeforeSoftExit(t *testing.T) {
	service := NewService(
		fakeResolver{name: "one", sources: []model.StreamSource{{ID: "one-1", Label: "One", Type: "hls", URL: "https://cdn.one/1.m3u8"}}},
		slowResolver{name: "two", delay: 120 * time.Millisecond, source: model.StreamSource{ID: "two-1", Label: "Two", Type: "hls", URL: "https://cdn.two/1.m3u8"}},
	)
	service.softDeadline = 25 * time.Millisecond
	service.softMinProviders = 2

	plan := service.Plan(context.Background(), ResolveRequest{TitleID: "movie-1", Kind: "movie", ID: 1})
	if len(plan.Sources) != 2 {
		t.Fatalf("expected plan to wait for the second provider, got %+v", plan.Sources)
	}
}

func TestPlanDoesNotWaitLongForSlowSubtitles(t *testing.T) {
	canceled := make(chan struct{})
	service := NewService(fakeResolver{name: "one", sources: []model.StreamSource{{ID: "one-1", Label: "One", Type: "hls", URL: "https://cdn.one/1.m3u8"}}})
	service.SetSubtitleResolver(&ctxSubtitles{slow: true, canceled: canceled})
	service.subtitleGrace = 40 * time.Millisecond

	started := time.Now()
	plan := service.Plan(context.Background(), ResolveRequest{TitleID: "movie-1", Kind: "movie", ID: 1, IMDbID: "tt0133093"})
	if elapsed := time.Since(started); elapsed > 600*time.Millisecond {
		t.Fatalf("plan waited %v for slow subtitles", elapsed)
	}
	if len(plan.Sources) != 1 || len(plan.Sources[0].Subtitles) != 0 {
		t.Fatalf("expected source without external subtitles, got %+v", plan.Sources)
	}
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("slow subtitle fetch was not canceled after grace window")
	}
}

func TestPlanDropsStragglersAfterSoftGrace(t *testing.T) {
	service := NewService(
		fakeResolver{name: "one", sources: []model.StreamSource{{ID: "one-1", Label: "One", Type: "hls", URL: "https://cdn.one/1.m3u8"}}},
		fakeResolver{name: "two", sources: []model.StreamSource{{ID: "two-1", Label: "Two", Type: "hls", URL: "https://cdn.two/1.m3u8"}}},
		slowResolver{name: "slow", delay: 3 * time.Second, source: model.StreamSource{ID: "slow-1", Label: "Slow", Type: "hls", URL: "https://cdn.slow/1.m3u8"}},
	)
	// Keep the flat deadline longer than the grace window so the test proves
	// the grace timer fires first.
	service.softDeadline = 2 * time.Second
	service.softMinProviders = 2
	service.softGrace = 50 * time.Millisecond

	started := time.Now()
	plan := service.Plan(context.Background(), ResolveRequest{TitleID: "movie-2", Kind: "movie", ID: 2})
	if elapsed := time.Since(started); elapsed > 800*time.Millisecond {
		t.Fatalf("plan waited %v after reaching softMinProviders, want grace exit", elapsed)
	}
	if len(plan.Sources) != 2 {
		t.Fatalf("expected 2 sources before straggler, got %+v", plan.Sources)
	}
}
