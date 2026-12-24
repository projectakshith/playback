package subtitles

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestToVTTConvertsSRT(t *testing.T) {
	input := "\xEF\xBB\xBF1\r\n00:00:52,119 --> 00:00:56,658\r\n<i>Hello</i>\r\n\r\n2\r\n00:01:02,119 --> 00:01:04,000\r\nWorld\r\n"
	got := string(ToVTT([]byte(input)))
	if !strings.HasPrefix(got, "WEBVTT\n\n") {
		t.Fatalf("missing WEBVTT header: %q", got[:20])
	}
	if !strings.Contains(got, "00:00:52.119 --> 00:00:56.658") || !strings.Contains(got, "00:01:02.119 --> 00:01:04.000") {
		t.Fatalf("timestamps not converted:\n%s", got)
	}
	if strings.Contains(got, "\r") {
		t.Fatalf("carriage returns were not normalized: %q", got)
	}
	if !strings.Contains(got, "<i>Hello</i>") {
		t.Fatalf("subtitle markup should be preserved:\n%s", got)
	}
}

func TestToVTTLeavesWebVTTAlone(t *testing.T) {
	input := "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHi\n"
	got := string(ToVTT([]byte(input)))
	if got != input {
		t.Fatalf("existing WEBVTT changed: %q", got)
	}
}

func TestExternalSubtitlesUsesSignedProxyURL(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/subtitles/movie/tt15239678.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"subtitles": []map[string]any{
					{"id": "1", "url": "https://subs.example/one.srt", "lang": "spa", "subtitleFileName": "Dune.es.srt"},
					{"id": "2", "url": "https://subs.example/two.srt", "lang": "eng", "subtitleFileName": "Dune.HI.srt"},
					{"id": "3", "url": "https://subs.example/three.srt", "lang": "eng", "subtitleFileName": "Dune.en2.srt"},
					{"id": "4", "url": "file:///etc/passwd", "lang": "fra", "subtitleFileName": "bad.srt"},
				},
			})
		case "/subs/two.srt":
			_, _ = io.WriteString(w, "1\n00:00:01,000 --> 00:00:02,500\nHello there\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	oldBase := openSubtitlesV3Base
	openSubtitlesV3Base = upstream.URL + "/subtitles"
	defer func() { openSubtitlesV3Base = oldBase }()

	subsenseStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer subsenseStub.Close()
	oldSubsense := subsenseBase
	subsenseBase = subsenseStub.URL
	defer func() { subsenseBase = oldSubsense }()

	service := New("http://backend.local")
	// Swap the upstream translation table only for this test by pointing the
	// downloaded URL at the test server through a custom proxy call. The
	// OpenSubtitles request itself already points at the httptest server.
	tracks := service.ExternalSubtitles(context.Background(), "movie", "tt15239678", 0, 0)
	if len(tracks) != 2 {
		t.Fatalf("expected one English and one Spanish track, got %+v", tracks)
	}
	if tracks[0].Language != "eng" || tracks[0].Label != "OpenSubtitles · English · HI" {
		t.Fatalf("expected English first with HI suffix, got %+v", tracks[0])
	}
	if tracks[1].Language != "spa" || tracks[1].Label != "OpenSubtitles · Spanish" {
		t.Fatalf("unexpected second track: %+v", tracks[1])
	}
	for _, track := range tracks {
		if !strings.HasPrefix(track.URL, "http://backend.local/api/subtitles/proxy?t=") {
			t.Fatalf("expected local signed proxy URL, got %q", track.URL)
		}
		if track.Format != "vtt" || track.Headers != nil {
			t.Fatalf("unexpected track metadata: %+v", track)
		}
	}
	if tracks[0].URL == tracks[1].URL {
		t.Fatal("distinct subtitles should have distinct proxy URLs")
	}
}

func TestServeProxyVerifiesTokenAndConverts(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/up.srt" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, "1\n00:00:02,000 --> 00:00:03,000\nHi\n")
	}))
	defer upstream.Close()

	service := New("http://backend.local")
	proxyURL := service.proxyURL(upstream.URL + "/up.srt")
	token := strings.SplitN(proxyURL, "t=", 2)[1]

	req := httptest.NewRequest(http.MethodGet, "/api/subtitles/proxy?t="+token, nil)
	rec := httptest.NewRecorder()
	service.ServeProxy(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/vtt") {
		t.Fatalf("unexpected content type %q", ct)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "WEBVTT\n\n") || !strings.Contains(body, "00:00:02.000 --> 00:00:03.000") {
		t.Fatalf("unexpected VTT body:\n%s", body)
	}

	badReq := httptest.NewRequest(http.MethodGet, "/api/subtitles/proxy?t="+token+"tampered", nil)
	badRec := httptest.NewRecorder()
	service.ServeProxy(badRec, badReq)
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for tampered token, got %d", badRec.Code)
	}
}

func TestExternalSubtitlesMergesTrustedSubSenseSources(t *testing.T) {
	osStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"subtitles": []map[string]any{}})
	}))
	defer osStub.Close()

	var requestedPath string
	subsenseStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPath = r.URL.EscapedPath()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"subtitles": []map[string]any{
				{"id": "os-1", "url": "https://subs.example/os.srt", "lang": "eng", "source": "opensubtitles", "fileName": "os.srt"},
				{"id": "ai-1", "url": "https://subs.example/ai.vtt", "lang": "eng", "source": "ai", "fileName": "ai.vtt"},
				{"id": "y1", "url": "https://subs.example/yts.srt", "lang": "eng", "source": "yts-subs", "fileName": "Dune.2024.en.srt"},
				{"id": "y2", "url": "https://subs.example/yts2.srt", "lang": "eng", "source": "yts-subs", "fileName": "Dune.2024.en2.srt"},
				{"id": "sd1", "url": "https://subs.example/subdl-en.srt", "lang": "eng", "source": "subdl", "fileName": "Dune.2024.en.srt"},
				{"id": "g1", "url": "https://subs.example/gestdown-en.srt", "lang": "eng", "source": "gestdown", "fileName": "Dune.2024.en.srt"},
				{"id": "sc1", "url": "https://subs.example/subcat-en.srt", "lang": "eng", "source": "subtitlecat", "fileName": "Dune.2024.HI.srt"},
				{"id": "sd2", "url": "https://subs.example/subdl-es.srt", "lang": "spa", "source": "subdl", "fileName": "Dune.2024.es.srt"},
				{"id": "bs1", "url": "https://subs.example/beta-fr.srt", "lang": "fre", "source": "betaseries", "fileName": "Dune.2024.fr.srt"},
				{"id": "bad", "url": "file:///etc/passwd", "lang": "eng", "source": "subdl", "fileName": "bad.srt"},
			},
		})
	}))
	defer subsenseStub.Close()

	oldOS := openSubtitlesV3Base
	openSubtitlesV3Base = osStub.URL
	defer func() { openSubtitlesV3Base = oldOS }()
	oldSubsense := subsenseBase
	subsenseBase = subsenseStub.URL
	defer func() { subsenseBase = oldSubsense }()

	service := New("http://backend.local")
	tracks := service.ExternalSubtitles(context.Background(), "movie", "tt15239678", 0, 0)
	if !strings.Contains(requestedPath, "/playback-") || !strings.Contains(requestedPath, "/subtitles/movie/tt15239678.json") {
		t.Fatalf("unexpected SubSense path %q", requestedPath)
	}
	wantLabels := []string{
		"YTS Subs · English",
		"SubDL · English",
		"Gestdown · English",
		"SubtitleCat · English · HI",
		"SubDL · Spanish",
		"BetaSeries · French",
	}
	if len(tracks) != len(wantLabels) {
		t.Fatalf("expected %d tracks, got %d: %+v", len(wantLabels), len(tracks), tracks)
	}
	wantLang := []string{"eng", "eng", "eng", "eng", "spa", "fre"}
	seenIDs := map[string]bool{}
	for i, track := range tracks {
		if track.Label != wantLabels[i] {
			t.Fatalf("track %d: want label %q, got %q", i, wantLabels[i], track.Label)
		}
		if track.Language != wantLang[i] {
			t.Fatalf("track %d: want language %q, got %q", i, wantLang[i], track.Language)
		}
		if !strings.HasPrefix(track.ID, "subsense-") {
			t.Fatalf("track %d: unexpected id %q", i, track.ID)
		}
		if seenIDs[track.ID] {
			t.Fatalf("duplicate track id %q", track.ID)
		}
		seenIDs[track.ID] = true
		if !strings.Contains(track.URL, "/api/subtitles/proxy?t=") {
			t.Fatalf("track %d: expected signed proxy URL, got %q", i, track.URL)
		}
		if strings.Contains(track.URL, "subs.example") {
			t.Fatalf("track %d: upstream URL leaked: %q", i, track.URL)
		}
	}
}

func TestExternalSubtitlesSurvivesSubSenseFailure(t *testing.T) {
	osStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"subtitles": []map[string]any{
				{"id": "1", "url": "https://subs.example/en.srt", "lang": "eng", "subtitleFileName": "Movie.en.srt"},
			},
		})
	}))
	defer osStub.Close()
	subsenseStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer subsenseStub.Close()
	oldOS := openSubtitlesV3Base
	openSubtitlesV3Base = osStub.URL
	defer func() { openSubtitlesV3Base = oldOS }()
	oldSubsense := subsenseBase
	subsenseBase = subsenseStub.URL
	defer func() { subsenseBase = oldSubsense }()

	tracks := New("http://backend.local").ExternalSubtitles(context.Background(), "tv", "tt0903747", 1, 2)
	if len(tracks) != 1 || tracks[0].Label != "OpenSubtitles · English" || tracks[0].ID != "opensub-eng-0" {
		t.Fatalf("expected OpenSubtitles track when SubSense fails, got %+v", tracks)
	}
}

func TestExternalSubtitlesCachesTrackLists(t *testing.T) {
	var osHits atomic.Int32
	osStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		osHits.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"subtitles": []map[string]any{
				{"id": "1", "url": "https://subs.example/en.srt", "lang": "eng", "subtitleFileName": "Movie.en.srt"},
			},
		})
	}))
	defer osStub.Close()
	subsenseStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"subtitles": []map[string]any{}})
	}))
	defer subsenseStub.Close()
	oldOS := openSubtitlesV3Base
	openSubtitlesV3Base = osStub.URL
	defer func() { openSubtitlesV3Base = oldOS }()
	oldSubsense := subsenseBase
	subsenseBase = subsenseStub.URL
	defer func() { subsenseBase = oldSubsense }()

	service := New("http://backend.local")
	first := service.ExternalSubtitles(context.Background(), "tv", "tt0903747", 1, 1)
	if len(first) != 1 {
		t.Fatalf("expected 1 track, got %+v", first)
	}
	// Mutating a returned slice must not corrupt the cached copy.
	first[0].Label = "mutated"
	second := service.ExternalSubtitles(context.Background(), "tv", "tt0903747", 1, 1)
	if len(second) != 1 || second[0].Label != "OpenSubtitles · English" {
		t.Fatalf("expected cached label, got %+v", second)
	}
	if got := osHits.Load(); got != 1 {
		t.Fatalf("expected 1 upstream lookup, got %d", got)
	}
	// Different episode keys are cached independently.
	_ = service.ExternalSubtitles(context.Background(), "tv", "tt0903747", 1, 2)
	if got := osHits.Load(); got != 2 {
		t.Fatalf("expected new lookup for next episode, got %d", got)
	}
}

func TestExternalSubtitlesCoalescesConcurrentLookups(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var hits atomic.Int32
	osStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		once.Do(func() { close(started) })
		<-release
		_ = json.NewEncoder(w).Encode(map[string]any{
			"subtitles": []map[string]any{
				{"id": "1", "url": "https://subs.example/en.srt", "lang": "eng", "subtitleFileName": "Movie.en.srt"},
			},
		})
	}))
	defer osStub.Close()
	subsenseStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"subtitles": []map[string]any{}})
	}))
	defer subsenseStub.Close()
	oldOS := openSubtitlesV3Base
	openSubtitlesV3Base = osStub.URL
	defer func() { openSubtitlesV3Base = oldOS }()
	oldSubsense := subsenseBase
	subsenseBase = subsenseStub.URL
	defer func() { subsenseBase = oldSubsense }()

	service := New("http://backend.local")
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() {
			results <- len(service.ExternalSubtitles(context.Background(), "movie", "tt15239678", 0, 0))
		}()
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("lookup did not start")
	}
	time.Sleep(30 * time.Millisecond)
	close(release)
	for i := 0; i < 2; i++ {
		select {
		case n := <-results:
			if n != 1 {
				t.Fatalf("expected 1 track, got %d", n)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("lookup did not finish")
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected coalesced single upstream lookup, got %d", got)
	}
}

func TestServeProxyCachesConvertedVTT(t *testing.T) {
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, "1\n00:00:02,000 --> 00:00:03,000\nHi\n")
	}))
	defer upstream.Close()

	service := New("http://backend.local")
	proxyURL := service.proxyURL(upstream.URL + "/up.srt")
	token := strings.SplitN(proxyURL, "t=", 2)[1]

	for i, want := range []string{"MISS", "HIT"} {
		rec := httptest.NewRecorder()
		service.ServeProxy(rec, httptest.NewRequest(http.MethodGet, "/api/subtitles/proxy?t="+token, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("call %d: expected 200, got %d", i, rec.Code)
		}
		if got := rec.Header().Get("X-Subtitle-Cache"); got != want {
			t.Fatalf("call %d: expected cache %q, got %q", i, want, got)
		}
		if !strings.Contains(rec.Body.String(), "00:00:02.000 --> 00:00:03.000") {
			t.Fatalf("call %d: unexpected body %q", i, rec.Body.String())
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 1 upstream fetch, got %d", got)
	}

	head := httptest.NewRecorder()
	service.ServeProxy(head, httptest.NewRequest(http.MethodHead, "/api/subtitles/proxy?t="+token, nil))
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") == "" {
		t.Fatalf("unexpected HEAD response: code=%d len=%d headers=%v", head.Code, head.Body.Len(), head.Header())
	}
}

func TestOpenSubtitlesChoosesHighResolutionEpisodeMatch(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"subtitles": []map[string]any{
			{"id": "cam", "url": "https://subs.example/cam.srt", "lang": "eng", "subtitleFileName": "Show.S01E01.HDTS.srt", "season": 1, "episode": 1},
			{"id": "old", "url": "https://subs.example/720.srt", "lang": "eng", "subtitleFileName": "Show.S01E01.720p.WEBRip.srt", "season": 1, "episode": 1},
			{"id": "best", "url": "https://subs.example/2160.srt", "lang": "eng", "subtitleFileName": "Show.S01E01.2160p.WEB-DL.DDP5.1.HDR.H.265.srt", "season": 1, "episode": 1},
			{"id": "wrong-ep", "url": "https://subs.example/wrong.srt", "lang": "eng", "subtitleFileName": "Show.S01E02.2160p.WEB-DL.srt", "season": 1, "episode": 2},
			{"id": "spa-cam", "url": "https://subs.example/spa-cam.srt", "lang": "spa", "subtitleFileName": "Show.S01E01.1080p.WEB-DL.srt", "season": 1, "episode": 1},
			{"id": "spa-best", "url": "https://subs.example/spa-2160.srt", "lang": "spa", "subtitleFileName": "Show.S01E01.2160p.WEB-DL.srt", "season": 1, "episode": 1},
		}})
	}))
	defer upstream.Close()
	oldBase := openSubtitlesV3Base
	openSubtitlesV3Base = upstream.URL
	defer func() { openSubtitlesV3Base = oldBase }()

	service := New("http://backend.local")
	got := service.fetchOpenSubtitles(context.Background(), "series/tt0000001:1:1", 1, 1)
	if len(got) != 2 {
		t.Fatalf("got %d candidates, want 2: %+v", len(got), got)
	}
	// Language order is applied later; lookup keeps first-seen language order.
	byLang := map[string]externalCandidate{}
	for _, cand := range got {
		byLang[cand.lang] = cand
	}
	if byLang["eng"].fileName != "Show.S01E01.2160p.WEB-DL.DDP5.1.HDR.H.265.srt" {
		t.Fatalf("English chose %q, want 2160p WEB-DL match", byLang["eng"].fileName)
	}
	if byLang["spa"].fileName != "Show.S01E01.2160p.WEB-DL.srt" {
		t.Fatalf("Spanish chose %q, want 2160p WEB-DL match", byLang["spa"].fileName)
	}
}
