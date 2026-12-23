package streamproxy

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func pngChunk(chunkType string, payload []byte) []byte {
	var buf bytes.Buffer
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(payload)))
	buf.Write(length[:])
	buf.WriteString(chunkType)
	buf.Write(payload)
	buf.Write([]byte{0, 0, 0, 0}) // CRC is ignored by the unwrapper.
	return buf.Bytes()
}

func TestUnwrapPNGTS(t *testing.T) {
	ts := bytes.Repeat([]byte{0x47, 0x40, 0x00, 0x10}, 47)
	var body bytes.Buffer
	body.Write(pngSignature)
	body.Write(pngChunk("IHDR", make([]byte, 13)))
	body.Write(pngChunk("IDAT", make([]byte, 11)))
	body.Write(pngChunk("tsDa", ts))
	body.Write(pngChunk("IEND", nil))

	got, ok := unwrapPNGTS(body.Bytes())
	if !ok {
		t.Fatal("expected PNG tsDa payload to be unwrapped")
	}
	if !bytes.Equal(got, ts) {
		t.Fatalf("unwrapped payload mismatch: got %d bytes, want %d", len(got), len(ts))
	}

	if _, ok := unwrapPNGTS([]byte("not a png")); ok {
		t.Fatal("random bytes must not unwrap")
	}
	plain := bytes.Repeat([]byte{0x47}, 188)
	plain = append(pngSignature, pngChunk("IDAT", plain)...)
	if _, ok := unwrapPNGTS(append([]byte{}, plain...)); ok {
		t.Fatal("PNG without tsDa/TSDA must not unwrap")
	}
}

func TestRewritePlaylistRoutesEveryReference(t *testing.T) {
	base, err := url.Parse("https://cdn.example/hls/master.m3u8")
	if err != nil {
		t.Fatal(err)
	}
	input := strings.Join([]string{
		"#EXTM3U",
		"#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"audio\",NAME=\"English\",URI=\"audio/en.m3u8\"",
		"#EXT-X-STREAM-INF:BANDWIDTH=5000000,RESOLUTION=1920x1080",
		"1080p/index.m3u8",
		"#EXT-X-MAP:URI=\"init.mp4\"",
		"",
	}, "\n")

	output := RewritePlaylist(base, []byte(input), func(abs string) string {
		return "PROXY(" + abs + ")"
	})
	text := string(output)
	for _, want := range []string{
		`URI="PROXY(https://cdn.example/hls/audio/en.m3u8)"`,
		"PROXY(https://cdn.example/hls/1080p/index.m3u8)",
		`URI="PROXY(https://cdn.example/hls/init.mp4)"`,
		"#EXT-X-STREAM-INF:BANDWIDTH=5000000,RESOLUTION=1920x1080",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rewritten playlist missing %q\n%s", want, text)
		}
	}
}

func proxyRequest(t *testing.T, p *Proxy, proxyURL string) *httptest.ResponseRecorder {
	t.Helper()
	parsed, err := url.Parse(proxyURL)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, parsed.RequestURI(), nil)
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	return rec
}

func TestProxyCachesMasterAndVodButNotLivePlaylists(t *testing.T) {
	var mu sync.Mutex
	hits := map[string]int{}
	var referer string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		referer = r.Header.Get("Referer")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		switch r.URL.Path {
		case "/master.m3u8":
			_, _ = io.WriteString(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1000000\nvariant.m3u8\n")
		case "/vod.m3u8":
			_, _ = io.WriteString(w, "#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4.0,\nseg0.ts\n#EXT-X-ENDLIST\n")
		default:
			_, _ = io.WriteString(w, "#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4.0,\nseg0.ts\n")
		}
	}))
	defer upstream.Close()

	p := New("http://backend.local")

	master := p.Wrap(upstream.URL+"/master.m3u8", map[string]string{"Referer": "https://ref.example/"})
	first := proxyRequest(t, p, master)
	second := proxyRequest(t, p, master)
	if first.Code != http.StatusOK || second.Code != http.StatusOK {
		t.Fatalf("unexpected statuses %d/%d", first.Code, second.Code)
	}
	if got := first.Header().Get("X-Stream-Proxy-Cache"); got != "MISS" {
		t.Fatalf("first master cache header = %q, want MISS", got)
	}
	if got := second.Header().Get("X-Stream-Proxy-Cache"); got != "HIT" {
		t.Fatalf("second master cache header = %q, want HIT", got)
	}
	if second.Body.String() != first.Body.String() || !strings.Contains(second.Body.String(), "http://backend.local/api/playback/proxy?t=") {
		t.Fatalf("unexpected cached master body: %q", second.Body.String())
	}
	mu.Lock()
	masterHits, gotReferer := hits["/master.m3u8"], referer
	mu.Unlock()
	if masterHits != 1 {
		t.Fatalf("master fetched %d times, want 1", masterHits)
	}
	if gotReferer != "https://ref.example/" {
		t.Fatalf("upstream referer = %q", gotReferer)
	}

	vod := p.Wrap(upstream.URL+"/vod.m3u8", nil)
	_ = proxyRequest(t, p, vod)
	vodSecond := proxyRequest(t, p, vod)
	if got := vodSecond.Header().Get("X-Stream-Proxy-Cache"); got != "HIT" {
		t.Fatalf("second vod cache header = %q, want HIT", got)
	}
	if cc := vodSecond.Header().Get("Cache-Control"); !strings.Contains(cc, "private, max-age=30") {
		t.Fatalf("vod cache-control = %q", cc)
	}
	mu.Lock()
	vodHits := hits["/vod.m3u8"]
	mu.Unlock()
	if vodHits != 1 {
		t.Fatalf("vod fetched %d times, want 1", vodHits)
	}

	live := p.Wrap(upstream.URL+"/live.m3u8", nil)
	_ = proxyRequest(t, p, live)
	liveSecond := proxyRequest(t, p, live)
	if got := liveSecond.Header().Get("X-Stream-Proxy-Cache"); got != "MISS" {
		t.Fatalf("live cache header = %q, want MISS", got)
	}
	if cc := liveSecond.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("live cache-control = %q, want no-store", cc)
	}
	mu.Lock()
	liveHits := hits["/live.m3u8"]
	mu.Unlock()
	if liveHits != 2 {
		t.Fatalf("live fetched %d times, want 2", liveHits)
	}
}

func TestProxyCoalescesConcurrentManifestRequests(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		once.Do(func() { close(started) })
		time.Sleep(150 * time.Millisecond)
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		_, _ = io.WriteString(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1000000\nvariant.m3u8\n")
	}))
	defer upstream.Close()

	p := New("http://backend.local")
	master := p.Wrap(upstream.URL+"/master.m3u8", nil)

	results := make(chan *httptest.ResponseRecorder, 2)
	go func() { results <- proxyRequest(t, p, master) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream request did not start")
	}
	go func() { results <- proxyRequest(t, p, master) }()
	for i := 0; i < 2; i++ {
		select {
		case rec := <-results:
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "#EXTM3U") {
				t.Fatalf("unexpected response %d: %q", rec.Code, rec.Body.String())
			}
		case <-time.After(2 * time.Second):
			t.Fatal("proxy request did not finish")
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("upstream fetched %d times, want 1", got)
	}
}

func TestProxyCachesLargeVodPlaylist(t *testing.T) {
	var hits atomic.Int32
	var body strings.Builder
	body.WriteString("#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-PLAYLIST-TYPE:VOD\n")
	for i := 0; i < 4000; i++ {
		// Long query strings mirror signed CDN segment URLs (~500 bytes each),
		// so the rewritten playlist exceeds a megabyte.
		body.WriteString("#EXTINF:6.006,\nhttps://cdn.example.invalid/video/segment-")
		body.WriteString(strconv.Itoa(i))
		body.WriteString("?token=")
		body.WriteString(strings.Repeat("a", 480))
		body.WriteString("\n")
	}
	body.WriteString("#EXT-X-ENDLIST\n")
	playlist := body.String()
	if len(playlist) < 1<<20 {
		t.Fatalf("test playlist too small: %d bytes", len(playlist))
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		_, _ = io.WriteString(w, playlist)
	}))
	defer upstream.Close()

	p := New("http://backend.local")
	vod := p.Wrap(upstream.URL+"/movie.m3u8", nil)
	first := proxyRequest(t, p, vod)
	second := proxyRequest(t, p, vod)
	if first.Code != http.StatusOK || second.Code != http.StatusOK {
		t.Fatalf("unexpected statuses %d/%d", first.Code, second.Code)
	}
	if got := first.Header().Get("X-Stream-Proxy-Cache"); got != "MISS" {
		t.Fatalf("first cache header = %q, want MISS", got)
	}
	if got := second.Header().Get("X-Stream-Proxy-Cache"); got != "HIT" {
		t.Fatalf("second cache header = %q, want HIT (playlist %d bytes)", got, len(playlist))
	}
	if second.Body.Len() != first.Body.Len() {
		t.Fatalf("cached body length %d, want %d", second.Body.Len(), first.Body.Len())
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("upstream fetched %d times, want 1", got)
	}
}
