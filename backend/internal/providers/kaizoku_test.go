package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/playback/backend/internal/playback"
)

func TestKaizokuResolveParsesLanes(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/streams/movies/sources/693134" || r.URL.Query().Get("type") != "movie" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Origin") != "https://kaizoku.site" {
			t.Errorf("missing kaizoku origin header: %q", r.Header.Get("Origin"))
		}
		var payload map[string]any
		switch r.URL.Query().Get("provider") {
		case "polaris":
			payload = map[string]any{
				"success": true,
				"data": map[string]any{
					"provider": "polaris",
					"sources": []map[string]any{
						{"sourceId": "p1", "url": "https://oppai.raildock.dev/polaris.m3u8", "isM3U8": true, "type": "hls", "quality": "Auto", "maxVerifiedHeight": 2160},
						{"sourceId": "p2", "url": "javascript:alert(1)", "isM3U8": true, "type": "hls", "quality": "720p"},
					},
					"subtitles": []map[string]any{
						{"label": "en", "file": "https://oppai.raildock.dev/en.sub", "type": "vtt"},
						{"label": "en", "file": "https://oppai.raildock.dev/en.sub", "type": "vtt"},
					},
				},
			}
		case "asteria":
			payload = map[string]any{
				"success": true,
				"data": map[string]any{
					"provider": "asteria",
					"sources": []map[string]any{
						{"url": "https://oppai.raildock.dev/asteria-1080.m3u8", "type": "hls", "quality": "1080p"},
						{"url": "https://oppai.raildock.dev/asteria-2160.m3u8", "type": "hls", "quality": "2160p"},
					},
				},
			}
		default:
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer upstream.Close()
	oldBase := kaizokuBase
	kaizokuBase = upstream.URL
	defer func() { kaizokuBase = oldBase }()

	sources, segments, err := NewKaizoku().Resolve(context.Background(), playback.ResolveRequest{Kind: "movie", ID: 693134})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if len(segments) != 0 {
		t.Fatalf("unexpected skip segments: %+v", segments)
	}
	if len(sources) != 3 {
		t.Fatalf("expected 3 sources (polaris + asteria 1080p/4K), got %d: %+v", len(sources), sources)
	}
	want := []struct {
		id      string
		label   string
		quality string
		url     string
	}{
		{"kaizoku-polaris-0", "Kaizoku · Polaris", "4K", "https://oppai.raildock.dev/polaris.m3u8"},
		{"kaizoku-asteria-0", "Kaizoku · Asteria", "1080p", "https://oppai.raildock.dev/asteria-1080.m3u8"},
		{"kaizoku-asteria-1", "Kaizoku · Asteria", "4K", "https://oppai.raildock.dev/asteria-2160.m3u8"},
	}
	for i, w := range want {
		src := sources[i]
		if src.ID != w.id || src.Label != w.label || src.Quality != w.quality || src.URL != w.url {
			t.Fatalf("source %d mismatch: %+v", i, src)
		}
		if src.Type != "hls" {
			t.Fatalf("source %d should be hls, got %q", i, src.Type)
		}
		if src.Headers["Origin"] != "https://kaizoku.site" || src.Headers["Referer"] != "https://kaizoku.site/" {
			t.Fatalf("source %d missing headers: %+v", i, src.Headers)
		}
	}
	for i := range sources {
		if sources[i].ID == "kaizoku-polaris-0" {
			subs := sources[i].Subtitles
			if len(subs) != 1 {
				t.Fatalf("expected one deduped subtitle, got %+v", subs)
			}
			if subs[0].Label != "Kaizoku · Polaris · English" || subs[0].Language != "eng" || subs[0].Format != "vtt" || subs[0].URL != "https://oppai.raildock.dev/en.sub" {
				t.Fatalf("unexpected subtitle: %+v", subs[0])
			}
			if subs[0].ID != "kaizoku-polaris-sub-0" {
				t.Fatalf("unexpected subtitle id: %q", subs[0].ID)
			}
		}
	}
}

func TestKaizokuResolveTVQuery(t *testing.T) {
	var gotQuery string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("provider") != "polaris" {
			http.NotFound(w, r)
			return
		}
		gotQuery = r.URL.RawQuery
		if r.URL.Path != "/api/streams/movies/sources/1396" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": map[string]any{
				"provider": "polaris",
				"sources": []map[string]any{
					{"url": "https://oppai.raildock.dev/tv.m3u8", "type": "hls", "quality": "Auto", "maxVerifiedHeight": 1080},
				},
				"subtitles": []map[string]any{{"label": "English", "file": "https://oppai.raildock.dev/tv-sub.sub", "type": "vtt"}},
			},
		})
	}))
	defer upstream.Close()
	oldBase := kaizokuBase
	kaizokuBase = upstream.URL
	defer func() { kaizokuBase = oldBase }()

	sources, _, err := NewKaizoku().Resolve(context.Background(), playback.ResolveRequest{Kind: "tv", ID: 1396, Season: 1, Episode: 2})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	for _, want := range []string{"type=tv", "season=1", "episode=2", "provider=polaris"} {
		if !strings.Contains(gotQuery, want) {
			t.Fatalf("TV query %q missing %q", gotQuery, want)
		}
	}
	if len(sources) != 1 || sources[0].Quality != "1080p" {
		t.Fatalf("unexpected TV sources: %+v", sources)
	}
	if len(sources[0].Subtitles) != 1 || sources[0].Subtitles[0].Label != "Kaizoku · Polaris · English" {
		t.Fatalf("unexpected TV subtitles: %+v", sources[0].Subtitles)
	}

	if _, _, err := NewKaizoku().Resolve(context.Background(), playback.ResolveRequest{Kind: "tv", ID: 1396}); err == nil {
		t.Fatal("expected error for TV request without season/episode")
	}
	if _, _, err := NewKaizoku().Resolve(context.Background(), playback.ResolveRequest{Kind: "anime", ID: 1396}); err == nil {
		t.Fatal("expected error for unsupported kind")
	}
}

func TestKaizokuResolveAllLanesFail(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer upstream.Close()
	oldBase := kaizokuBase
	kaizokuBase = upstream.URL
	defer func() { kaizokuBase = oldBase }()

	sources, _, err := NewKaizoku().Resolve(context.Background(), playback.ResolveRequest{Kind: "movie", ID: 1})
	if err == nil || len(sources) != 0 {
		t.Fatalf("expected failure with no sources, got sources=%+v err=%v", sources, err)
	}
}

func TestKaizokuQuality(t *testing.T) {
	cases := []struct {
		quality string
		height  int
		want    string
	}{
		{"Auto", 2160, "4K"},
		{"Auto", 1080, "1080p"},
		{"auto", 720, "720p"},
		{"Auto", 0, "Auto"},
		{"1080P", 0, "1080p"},
		{"HD 720P", 0, "720p"},
		{"2160p", 0, "4K"},
		{"480P", 0, "480p"},
		{"", 0, "Auto"},
	}
	for _, tc := range cases {
		if got := kaizokuQuality(kaizokuSource{Quality: tc.quality, MaxVerifiedHeight: tc.height}); got != tc.want {
			t.Errorf("quality(%q,%d) = %q, want %q", tc.quality, tc.height, got, tc.want)
		}
	}
}
