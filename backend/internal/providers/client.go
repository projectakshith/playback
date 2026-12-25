// Package providers contains adapters for the streaming providers verified during
// research (see /Users/akshithrajesh/Documents/pstream-re/docs/28-provider-apis.md).
//
// Each adapter implements playback.SourceResolver: it fetches one provider's JSON
// API, normalizes the response into model.StreamSource values carrying the raw
// upstream URLs and the request headers those URLs need, and returns them to the
// playback Service. URL signing / proxying happens later in the HTTP layer.
package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/playback/backend/internal/playback"
)

const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

const maxAPIResponseBytes = 12 << 20 // 12 MiB; Cyneva/Movenerds responses can be large.

func newHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          32,
			MaxIdleConnsPerHost:   8,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
		},
	}
}

// getJSON performs a GET request and decodes a JSON body into out. It returns a
// descriptive error for non-2xx responses or HTML challenge pages so the
// playback service can treat that provider as unhealthy.
func getJSON(ctx context.Context, client *http.Client, rawURL string, headers map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	if len(body) > maxAPIResponseBytes {
		return fmt.Errorf("response too large")
	}
	if resp.StatusCode == http.StatusNotFound {
		// Provider JSON APIs use 404 for "title/episode not in this catalogue"
		// (for example punkflix's "movie not found"). That is a normal miss:
		// report ErrNoSources so the circuit breaker is not opened and healthy
		// providers are not skipped for other titles during a cooldown.
		return fmt.Errorf("%w: upstream HTTP 404", playback.ErrNoSources)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return fmt.Errorf("empty response")
	}
	if strings.HasPrefix(trimmed, "<") {
		return fmt.Errorf("upstream returned HTML instead of JSON")
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}

func absoluteURL(base, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if strings.HasPrefix(raw, "/") {
		return strings.TrimRight(base, "/") + raw
	}
	return raw
}

func copyHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func mergeHeaders(sets ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, set := range sets {
		for key, value := range set {
			if strings.TrimSpace(key) != "" && strings.TrimSpace(value) != "" {
				out[key] = strings.TrimSpace(value)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeType(kind, rawURL string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "hls", "m3u8", "application/vnd.apple.mpegurl":
		return "hls"
	case "dash", "mpd":
		return "dash"
	case "mp4", "video", "progressive":
		return "mp4"
	}
	lower := strings.ToLower(rawURL)
	switch {
	case strings.Contains(lower, ".m3u8"):
		return "hls"
	case strings.Contains(lower, ".mpd"):
		return "dash"
	default:
		return "mp4"
	}
}

func qualityLabel(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	return raw
}
