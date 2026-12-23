// Package streamproxy exposes a signed, header-aware HLS/MP4 relay.
//
// Provider CDNs commonly require a specific Origin/Referer or send restrictive
// CORS headers, which browsers cannot set on media requests. The proxy wraps
// an upstream URL and its headers into an HMAC-signed token, fetches upstream
// server-side, and rewrites HLS playlists so every nested reference routes back
// through the same token. It is the same architecture as P-Stream's
// a/b/c.pee.st proxy, reduced to a single process.
package streamproxy

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultUserAgent           = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	maxManifestBytes           = 8 << 20  // 8 MiB cap for rewritten playlists.
	manifestCacheMaxEntryBytes = 4 << 20  // Full-length VOD playlists can be ~2 MiB after URL rewriting.
	manifestCacheMaxBytes      = 32 << 20 // Bounded total so long-running proxies cannot grow without limit.
	manifestCacheMaxEntries    = 256
	masterManifestTTL          = 60 * time.Second
	vodManifestTTL             = 30 * time.Second
	proxyPath                  = "/api/playback/proxy"
)

var hopByHopHeaders = map[string]bool{
	"Connection":          true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailer":             true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
}

type ticket struct {
	URL     string            `json:"u"`
	Headers map[string]string `json:"h,omitempty"`
}

type manifestCacheEntry struct {
	body      []byte
	expiresAt time.Time
	maxAge    int
}

type manifestFlight struct {
	done chan struct{}
}

// Proxy is an http.Handler that relays a signed upstream media URL and applies
// the headers captured in its token to every manifest and segment request.
// Completed master and VOD playlists are briefly cached and concurrent
// identical manifest requests are coalesced; live/EVENT playlists always pass
// through uncached.
type Proxy struct {
	baseURL string
	secret  []byte
	client  *http.Client

	cacheMu         sync.Mutex
	manifestCache   map[string]manifestCacheEntry
	manifestBytes   int64
	manifestFlights map[string]*manifestFlight
}

// New creates a Proxy whose public URLs are rooted at baseURL.
func New(baseURL string) *Proxy {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		panic("streamproxy: unable to generate signing secret: " + err.Error())
	}
	return &Proxy{
		baseURL:         strings.TrimRight(baseURL, "/"),
		secret:          secret,
		manifestCache:   make(map[string]manifestCacheEntry),
		manifestFlights: make(map[string]*manifestFlight),
		client: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				ForceAttemptHTTP2:     true,
				MaxIdleConns:          64,
				MaxIdleConnsPerHost:   16,
				IdleConnTimeout:       90 * time.Second,
				ResponseHeaderTimeout: 20 * time.Second,
			},
		},
	}
}

// Wrap returns a signed proxy URL for rawURL with the given upstream headers.
// Empty URLs return an empty string. The token is deterministic for the same
// URL + headers so repeated plan responses stay stable.
func (p *Proxy) Wrap(rawURL string, headers map[string]string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}

	payload, err := json.Marshal(ticket{URL: rawURL, Headers: sanitizeHeaders(headers)})
	if err != nil {
		return ""
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	return p.baseURL + proxyPath + "?t=" + encoded + "." + p.sign(encoded)
}

// ServeHTTP implements http.Handler for GET/HEAD requests carrying a valid token.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	token := r.URL.Query().Get("t")
	t, ok := p.open(token)
	if !ok {
		http.Error(w, "invalid or expired stream token", http.StatusBadRequest)
		return
	}

	key := manifestCacheKey(token)
	if entry, hit := p.getCachedManifest(key); hit {
		serveCachedManifest(w, r, entry)
		return
	}

	flight, leader := p.startManifestFlight(key)
	if !leader {
		select {
		case <-flight.done:
		case <-r.Context().Done():
			return
		}
		if entry, hit := p.getCachedManifest(key); hit {
			serveCachedManifest(w, r, entry)
			return
		}
		// The leader did not cache a manifest (live/EVENT playlist or an
		// error); fetch this request independently.
		p.forward(w, r, t, key, false)
		return
	}
	defer p.finishManifestFlight(key, flight)
	p.forward(w, r, t, key, true)
}

func manifestCacheKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return string(sum[:])
}

func (p *Proxy) getCachedManifest(key string) (manifestCacheEntry, bool) {
	p.cacheMu.Lock()
	defer p.cacheMu.Unlock()
	entry, ok := p.manifestCache[key]
	if !ok {
		return manifestCacheEntry{}, false
	}
	if !time.Now().Before(entry.expiresAt) {
		p.manifestBytes -= int64(len(entry.body))
		delete(p.manifestCache, key)
		return manifestCacheEntry{}, false
	}
	return entry, true
}

func (p *Proxy) storeCachedManifest(key string, body []byte, ttl time.Duration) {
	if key == "" || len(body) == 0 || len(body) > manifestCacheMaxEntryBytes {
		return
	}
	now := time.Now()
	p.cacheMu.Lock()
	defer p.cacheMu.Unlock()
	if p.manifestCache == nil {
		p.manifestCache = make(map[string]manifestCacheEntry)
	}
	if old, ok := p.manifestCache[key]; ok {
		p.manifestBytes -= int64(len(old.body))
		delete(p.manifestCache, key)
	}
	for existingKey, entry := range p.manifestCache {
		if !now.Before(entry.expiresAt) {
			p.manifestBytes -= int64(len(entry.body))
			delete(p.manifestCache, existingKey)
		}
	}
	for len(p.manifestCache) >= manifestCacheMaxEntries || p.manifestBytes+int64(len(body)) > manifestCacheMaxBytes {
		oldestKey := ""
		var oldest time.Time
		for existingKey, entry := range p.manifestCache {
			if oldestKey == "" || entry.expiresAt.Before(oldest) {
				oldestKey, oldest = existingKey, entry.expiresAt
			}
		}
		if oldestKey == "" {
			break
		}
		p.manifestBytes -= int64(len(p.manifestCache[oldestKey].body))
		delete(p.manifestCache, oldestKey)
	}
	stored := append([]byte(nil), body...)
	p.manifestCache[key] = manifestCacheEntry{body: stored, expiresAt: now.Add(ttl), maxAge: int(ttl / time.Second)}
	p.manifestBytes += int64(len(stored))
}

func (p *Proxy) startManifestFlight(key string) (*manifestFlight, bool) {
	p.cacheMu.Lock()
	defer p.cacheMu.Unlock()
	if p.manifestFlights == nil {
		p.manifestFlights = make(map[string]*manifestFlight)
	}
	if existing, ok := p.manifestFlights[key]; ok {
		return existing, false
	}
	flight := &manifestFlight{done: make(chan struct{})}
	p.manifestFlights[key] = flight
	return flight, true
}

func (p *Proxy) finishManifestFlight(key string, flight *manifestFlight) {
	p.cacheMu.Lock()
	if p.manifestFlights[key] == flight {
		delete(p.manifestFlights, key)
	}
	p.cacheMu.Unlock()
	close(flight.done)
}

func serveCachedManifest(w http.ResponseWriter, r *http.Request, entry manifestCacheEntry) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "private, max-age="+strconv.Itoa(entry.maxAge))
	w.Header().Set("X-Stream-Proxy-Cache", "HIT")
	w.Header().Set("Content-Length", strconv.Itoa(len(entry.body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(entry.body)
	}
}

// manifestCacheTTL reports whether a valid HLS playlist is immutable enough to
// cache. Master playlists and completed VOD media playlists are stable; live,
// EVENT and LL-HLS part playlists change continuously and stay uncached.
func manifestCacheTTL(body []byte) (time.Duration, bool) {
	text := string(body)
	if strings.Contains(text, "#EXT-X-PART:") || strings.Contains(text, "#EXT-X-PRELOAD-HINT:") {
		return 0, false
	}
	if strings.Contains(text, "#EXT-X-STREAM-INF:") {
		return masterManifestTTL, true
	}
	if strings.Contains(text, "#EXT-X-ENDLIST") {
		return vodManifestTTL, true
	}
	return 0, false
}

func (p *Proxy) forward(w http.ResponseWriter, r *http.Request, t ticket, cacheKey string, allowStore bool) {
	upReq, err := http.NewRequestWithContext(r.Context(), r.Method, t.URL, nil)
	if err != nil {
		http.Error(w, "invalid upstream request", http.StatusBadRequest)
		return
	}
	for key, value := range t.Headers {
		upReq.Header.Set(key, value)
	}
	if upReq.Header.Get("User-Agent") == "" {
		upReq.Header.Set("User-Agent", defaultUserAgent)
	}
	upReq.Header.Set("Accept-Encoding", "identity")
	if rng := r.Header.Get("Range"); rng != "" {
		upReq.Header.Set("Range", rng)
	}
	if ifRange := r.Header.Get("If-Range"); ifRange != "" {
		upReq.Header.Set("If-Range", ifRange)
	}

	resp, err := p.client.Do(upReq)
	if err != nil {
		slog.Warn("stream proxy upstream request failed", "error", err)
		http.Error(w, "stream upstream unreachable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		slog.Warn("stream proxy upstream error", "status", resp.StatusCode, "host", hostOf(t.URL))
		http.Error(w, "stream upstream returned an error", http.StatusBadGateway)
		return
	}

	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if isManifestURL(t.URL, resp.Header.Get("Content-Type")) {
		p.serveManifest(w, r, t, resp, cacheKey, allowStore)
		return
	}
	if looksLikePNG(t.URL, resp.Header.Get("Content-Type")) {
		p.serveMaybeDisguisedTS(w, r, resp)
		return
	}
	serveBody(w, r, resp)
}

const maxUnwrapBytes = 64 << 20 // 64 MiB cap for disguised PNG segments.

func looksLikePNG(rawURL, contentType string) bool {
	lowerType := strings.ToLower(contentType)
	if strings.Contains(lowerType, "image/png") {
		return true
	}
	lowerURL := strings.ToLower(rawURL)
	if idx := strings.Index(lowerURL, "?"); idx >= 0 {
		lowerURL = lowerURL[:idx]
	}
	return strings.HasSuffix(lowerURL, ".png")
}

// serveMaybeDisguisedTS unwraps PNG-wrapped MPEG-TS segments and falls back to
// passing the original body through unchanged when the payload is a real image.
func (p *Proxy) serveMaybeDisguisedTS(w http.ResponseWriter, r *http.Request, resp *http.Response) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUnwrapBytes+1))
	if err != nil {
		http.Error(w, "unable to read upstream segment", http.StatusBadGateway)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if len(body) <= maxUnwrapBytes {
		if ts, ok := unwrapPNGTS(body); ok {
			w.Header().Set("Content-Type", "video/mp2t")
			w.Header().Set("Content-Length", strconv.Itoa(len(ts)))
			w.Header().Set("Cache-Control", "private, max-age=600")
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(ts)
			}
			return
		}
	}

	w.Header().Set("Content-Type", contentTypeOr(resp.Header.Get("Content-Type"), "image/png"))
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "private, max-age=600")
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func (p *Proxy) serveManifest(w http.ResponseWriter, r *http.Request, t ticket, resp *http.Response, cacheKey string, allowStore bool) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err != nil {
		http.Error(w, "unable to read stream manifest", http.StatusBadGateway)
		return
	}
	if len(body) > maxManifestBytes {
		http.Error(w, "stream manifest too large", http.StatusBadGateway)
		return
	}

	// Some CDNs return an HTML challenge with a 200; pass non-playlists through
	// untouched so the player surfaces a real decode error instead of a fake manifest.
	if !bytes.HasPrefix(bytes.TrimSpace(body), []byte("#EXTM3U")) {
		w.Header().Set("Content-Type", contentTypeOr(resp.Header.Get("Content-Type"), "application/octet-stream"))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(resp.StatusCode)
		if r.Method != http.MethodHead {
			_, _ = w.Write(body)
		}
		return
	}

	// Redirectors (e.g. jmp2.uk FAST-TV links) move manifests to another CDN
	// host; resolve relative segment/variant references against the final URL
	// rather than the original redirecting URL.
	manifestURL := t.URL
	if resp.Request != nil && resp.Request.URL != nil {
		manifestURL = resp.Request.URL.String()
	}
	base, err := url.Parse(manifestURL)
	if err != nil {
		http.Error(w, "invalid manifest base url", http.StatusBadGateway)
		return
	}
	rewritten := RewritePlaylist(base, body, func(abs string) string {
		return p.Wrap(abs, t.Headers)
	})

	cacheControl := "no-store"
	if ttl, cacheable := manifestCacheTTL(body); cacheable {
		cacheControl = "private, max-age=" + strconv.Itoa(int(ttl/time.Second))
		if allowStore {
			p.storeCachedManifest(cacheKey, rewritten, ttl)
		}
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("X-Stream-Proxy-Cache", "MISS")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(rewritten)
	}
}

func serveBody(w http.ResponseWriter, r *http.Request, resp *http.Response) {
	w.Header().Set("Content-Type", contentTypeOr(resp.Header.Get("Content-Type"), "application/octet-stream"))
	if length := resp.Header.Get("Content-Length"); length != "" {
		w.Header().Set("Content-Length", length)
	}
	if contentRange := resp.Header.Get("Content-Range"); contentRange != "" {
		w.Header().Set("Content-Range", contentRange)
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, max-age=600")
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func (p *Proxy) sign(encoded string) string {
	mac := hmac.New(sha256.New, p.secret)
	mac.Write([]byte(encoded))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (p *Proxy) open(token string) (ticket, bool) {
	encoded, sig, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok || encoded == "" || sig == "" {
		return ticket{}, false
	}
	expected := p.sign(encoded)
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return ticket{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return ticket{}, false
	}
	var t ticket
	if err := json.Unmarshal(payload, &t); err != nil {
		return ticket{}, false
	}
	parsed, err := url.Parse(t.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ticket{}, false
	}
	return t, true
}

func sanitizeHeaders(headers map[string]string) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	clean := make(map[string]string, len(headers))
	for key, value := range headers {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" || hopByHopHeaders[http.CanonicalHeaderKey(key)] {
			continue
		}
		clean[key] = value
	}
	if len(clean) == 0 {
		return nil
	}
	return clean
}

func isManifestURL(rawURL, contentType string) bool {
	lowerType := strings.ToLower(contentType)
	if strings.Contains(lowerType, "mpegurl") || strings.Contains(lowerType, "m3u8") {
		return true
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return strings.HasSuffix(strings.ToLower(parsed.Path), ".m3u8") || strings.HasSuffix(strings.ToLower(parsed.Path), ".m3u")
}

func contentTypeOr(value, fallback string) string {
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		return trimmed
	}
	return fallback
}

func hostOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return parsed.Host
}
