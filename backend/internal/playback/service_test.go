package playback

import (
	"context"
	"errors"
	"testing"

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
