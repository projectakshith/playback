package images

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

const maxBodySize = 12 << 20 // 12 MiB cap for proxied images.

var allowedContentType = map[string]bool{
	"image/jpeg": true, "image/png": true, "image/webp": true, "image/avif": true,
}

// ProxyTMDB streams a validated TMDB image asset so clients never expose their IP to TMDB.
func (r *Resolver) ProxyTMDB(w http.ResponseWriter, req *http.Request, size, file string) {
	cleanFile := path.Base(strings.TrimSpace(file))
	if !allowedSizes[size] || !safeFilePattern.MatchString(cleanFile) {
		http.Error(w, "invalid image size or filename", http.StatusBadRequest)
		return
	}
	r.streamImage(w, req, fmt.Sprintf("%s/%s/%s", tmdbBase, size, cleanFile))
}

// ProxyAniList streams a validated s4.anilist.co banner or cover image.
func (r *Resolver) ProxyAniList(w http.ResponseWriter, req *http.Request, rawURL string) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Scheme != "https" || parsed.Host != anilistHost || !safeAniListPath.MatchString(parsed.Path) {
		http.Error(w, "invalid anilist image url", http.StatusBadRequest)
		return
	}
	r.streamImage(w, req, parsed.String())
}

func (r *Resolver) streamImage(w http.ResponseWriter, req *http.Request, upstreamURL string) {
	upReq, err := http.NewRequestWithContext(req.Context(), http.MethodGet, upstreamURL, nil)
	if err != nil {
		http.Error(w, "invalid upstream request", http.StatusBadRequest)
		return
	}
	upReq.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,*/*")

	resp, err := r.Client.Do(upReq)
	if err != nil {
		http.Error(w, "image upstream unreachable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		status := http.StatusBadGateway
		if resp.StatusCode == http.StatusNotFound {
			status = http.StatusNotFound
		}
		http.Error(w, "image not available", status)
		return
	}

	contentType := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	if !allowedContentType[contentType] {
		http.Error(w, "unsupported image content type", http.StatusBadGateway)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=14400, stale-while-revalidate=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Image-Proxy", "playback")
	if etag := resp.Header.Get("ETag"); etag != "" {
		w.Header().Set("ETag", etag)
	}
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	w.WriteHeader(http.StatusOK)
	if req.Method == http.MethodHead {
		return
	}

	_, _ = io.Copy(w, io.LimitReader(resp.Body, maxBodySize))
}
