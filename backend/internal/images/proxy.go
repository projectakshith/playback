package images

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
)

const (
	maxBodySize        = 12 << 20 // 12 MiB cap for proxied images.
	immutableCacheCtrl = "public, max-age=31536000, immutable"
)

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

func computeETag(body []byte) string {
	sum := sha1.Sum(body)
	return `"` + hex.EncodeToString(sum[:10]) + `"`
}

func (r *Resolver) serveCached(w http.ResponseWriter, req *http.Request, hit *cachedImage) {
	w.Header().Set("Content-Type", hit.contentType)
	w.Header().Set("Cache-Control", immutableCacheCtrl)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Image-Proxy", "playback")
	w.Header().Set("X-Image-Cache", "HIT")
	if hit.etag != "" {
		w.Header().Set("ETag", hit.etag)
		if req.Header.Get("If-None-Match") == hit.etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(hit.body)))
	w.WriteHeader(http.StatusOK)
	if req.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(hit.body)
}

func (r *Resolver) streamImage(w http.ResponseWriter, req *http.Request, upstreamURL string) {
	if r.cache != nil {
		if hit, ok := r.cache.get(upstreamURL); ok {
			r.serveCached(w, req, hit)
			return
		}
	}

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

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
	if err != nil {
		http.Error(w, "failed reading image upstream", http.StatusBadGateway)
		return
	}

	etag := strings.TrimSpace(resp.Header.Get("ETag"))
	if etag == "" {
		etag = computeETag(body)
	}

	if r.cache != nil {
		r.cache.set(upstreamURL, body, contentType, etag)
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", immutableCacheCtrl)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Image-Proxy", "playback")
	w.Header().Set("X-Image-Cache", "MISS")
	w.Header().Set("ETag", etag)
	if req.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if req.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}
