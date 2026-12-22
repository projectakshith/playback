package subtitles

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
