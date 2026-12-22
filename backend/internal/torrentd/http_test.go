package torrentd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type stubEngine struct {
	data                  []byte
	t                     TorrentInfo
	openErr               error
	reads, closes         int
	lastStart, lastLength int64
	selected              int
	deleted               bool
}

func newStub() *stubEngine {
	data := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	return &stubEngine{data: data, t: TorrentInfo{ID: "fixture", InfoHash: strings.Repeat("a", 40), Files: []FileInfo{{Index: 0, Name: "movie.mkv", Length: int64(len(data)), IsVideo: true}}, SelectedFile: 0}}
}
func (s *stubEngine) Open(_ context.Context, _ OpenRequest) (TorrentInfo, error) {
	return s.t, s.openErr
}
func (s *stubEngine) List() []TorrentInfo { return []TorrentInfo{s.t} }
func (s *stubEngine) Get(id string) (TorrentInfo, error) {
	if id != s.t.ID {
		return TorrentInfo{}, ErrNotFound
	}
	return s.t, nil
}
func (s *stubEngine) Select(id string, i int) (TorrentInfo, error) {
	if id != s.t.ID {
		return TorrentInfo{}, ErrNotFound
	}
	s.selected = i
	return s.t, nil
}
func (s *stubEngine) Delete(id string) error {
	if id != s.t.ID {
		return ErrNotFound
	}
	s.deleted = true
	return nil
}
func (s *stubEngine) File(id string, index *int) (FileInfo, error) {
	if id != s.t.ID || index != nil && *index != 0 {
		return FileInfo{}, ErrNotFound
	}
	return s.t.Files[0], nil
}
func (s *stubEngine) Reader(ctx context.Context, id string, index int, start, length int64) (io.ReadCloser, error) {
	s.reads++
	s.lastStart, s.lastLength = start, length
	return &streamReader{Reader: bytes.NewReader(s.data[start : start+length]), onClose: func() error { s.closes++; return nil }}, nil
}

func call(h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestStreamRanges(t *testing.T) {
	for _, tc := range []struct {
		method, path, header, body, contentRange string
		status                                   int
		wantRead                                 bool
	}{
		{"GET", "/stream/fixture/0", "bytes=2-6", "23456", "bytes 2-6/36", 206, true},
		{"GET", "/torrents/fixture/stream", "bytes=-3", "xyz", "bytes 33-35/36", 206, true},
		{"GET", "/stream/fixture/0", "bytes=33-", "xyz", "bytes 33-35/36", 206, true},
		{"GET", "/stream/fixture/0", "", "0123456789abcdefghijklmnopqrstuvwxyz", "", 200, true},
		{"HEAD", "/stream/fixture/0", "bytes=2-6", "", "bytes 2-6/36", 206, false},
		{"HEAD", "/torrents/fixture/stream", "", "", "", 200, false},
		{"GET", "/stream/fixture/0", "bytes=36-", "", "bytes */36", 416, false},
		{"GET", "/stream/fixture/0", "bytes=0-1,3-4", "", "bytes */36", 416, false},
	} {
		t.Run(tc.method+tc.header+tc.path, func(t *testing.T) {
			s := newStub()
			h := NewHandler(s, Config{}, nil)
			headers := map[string]string{}
			if tc.header != "" {
				headers["Range"] = tc.header
			}
			w := call(h, tc.method, tc.path, "", headers)
			if w.Code != tc.status || w.Header().Get("Content-Range") != tc.contentRange || w.Header().Get("Accept-Ranges") != "bytes" {
				t.Fatalf("response status=%d headers=%v", w.Code, w.Header())
			}
			if tc.status < 400 && w.Body.String() != tc.body {
				t.Fatalf("body = %q", w.Body.String())
			}
			if tc.status < 400 && w.Header().Get("Content-Type") != "video/x-matroska" {
				t.Fatal("wrong content type")
			}
			if tc.wantRead {
				if s.reads != 1 || s.closes != 1 || s.lastLength != int64(len(tc.body)) {
					t.Fatalf("reader counts=%d closings=%d length=%d", s.reads, s.closes, s.lastLength)
				}
			} else if s.reads != 0 {
				t.Fatal("HEAD or invalid Range opened reader")
			}
		})
	}
}

func TestHTTPJSONAndOperations(t *testing.T) {
	s := newStub()
	h := NewHandler(s, Config{}, nil)
	for _, tc := range []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/health", "", 200}, {"GET", "/torrents", "", 200}, {"GET", "/torrents/fixture", "", 200},
		{"GET", "/torrents/invalid", "", 404}, {"POST", "/open", `{"infohash":"abc"}`, 200},
		{"POST", "/open", `{}`, 400}, {"POST", "/open", `{"magnet":"x","unknown":"y"}`, 400},
		{"POST", "/open", `{"magnet":"x"}{}`, 400}, {"POST", "/open", `{"magnet":` + `"` + strings.Repeat("x", maxRequestBytes) + `"}`, 413},
		{"POST", "/torrents/fixture/select", `{"fileIdx":0}`, 200}, {"POST", "/torrents/fixture/select", `{}`, 400},
		{"DELETE", "/torrents/fixture", "", 200},
	} {
		w := call(h, tc.method, tc.path, tc.body, nil)
		if w.Code != tc.code {
			t.Fatalf("%s %s: %d want %d", tc.method, tc.path, w.Code, tc.code)
		}
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result["ok"] != (tc.code < 400) {
			t.Fatalf("malformed envelope %s", w.Body.String())
		}
	}
	if !s.deleted {
		t.Fatal("delete not dispatched")
	}
	s.openErr = ErrMetadataTimeout
	if w := call(h, "POST", "/open", `{"magnet":"x"}`, nil); w.Code != 504 {
		t.Fatalf("metadata timeout = %d", w.Code)
	}
}

func TestTokenAndOrigins(t *testing.T) {
	s := newStub()
	h := NewHandler(s, Config{Token: "token", AllowedOrigins: []string{"http://localhost:3000"}}, nil)
	if w := call(h, "GET", "/health", "", nil); w.Code != 200 {
		t.Fatal("health needs auth")
	}
	for _, endpoint := range []struct{ method, path string }{{"GET", "/torrents"}, {"POST", "/open"}, {"GET", "/stream/fixture/0"}} {
		if w := call(h, endpoint.method, endpoint.path, "", nil); w.Code != 401 {
			t.Fatalf("unauthenticated %s: %d", endpoint.path, w.Code)
		}
	}
	for _, headers := range []map[string]string{{"Authorization": "Bearer token"}, {"X-Torrentd-Token": "token"}} {
		if w := call(h, "GET", "/torrents", "", headers); w.Code != 200 {
			t.Fatal("valid token rejected")
		}
	}
	w := call(h, "OPTIONS", "/open", "", map[string]string{"Origin": "http://localhost:3000"})
	if w.Code != 204 || w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatal("allowed preflight rejected")
	}
	w = call(h, "GET", "/torrents", "", map[string]string{"Origin": "https://example.com", "Authorization": "Bearer token"})
	if w.Code != 403 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unknown origin accepted")
	}
}

func TestStreamReaderCloseOnce(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	r := &streamReader{Reader: strings.NewReader("x"), onClose: func() error { mu.Lock(); defer mu.Unlock(); calls++; return nil }}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = r.Close() }()
	}
	wg.Wait()
	if calls != 1 {
		t.Fatalf("close ran %d times", calls)
	}
}
