package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/playback/backend/internal/feed"
)

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	source := "local"
	if s.tmdb.Enabled() {
		source = "tmdb"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"source":      source,
		"proxyImages": s.cfg.ProxyImages,
	})
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	items, source := s.loadCatalog(r.Context())
	seed := strings.TrimSpace(r.URL.Query().Get("seed"))
	resp := feed.BuildHome(items, source, s.cfg.ProxyImages, seed, time.Now())

	if source == "tmdb" {
		s.tmdb.AttachLogos(r.Context(), resp.Hero)
		regional, providers := s.tmdb.FetchRegionalShelves(r.Context())
		if len(regional) > 0 {
			resp.Feed = append(resp.Feed, regional...)
		}
		if len(providers) > 0 {
			resp.Providers = providers
		}
	}

	w.Header().Set("Cache-Control", "public, max-age=120, stale-while-revalidate=600")
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleFeed(w http.ResponseWriter, r *http.Request) {
	items, source := s.loadCatalog(r.Context())
	q := r.URL.Query()
	seed := strings.TrimSpace(q.Get("seed"))
	cursor, _ := strconv.Atoi(q.Get("cursor"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	seen := make(map[string]bool)
	if rawSeen := strings.TrimSpace(q.Get("seen")); rawSeen != "" {
		for _, id := range strings.Split(rawSeen, ",") {
			if trimmed := strings.TrimSpace(id); trimmed != "" {
				seen[trimmed] = true
			}
		}
	}

	resp := feed.BuildFeedPage(items, source, seed, cursor, limit, seen, time.Now())
	w.Header().Set("Cache-Control", "public, max-age=60, stale-while-revalidate=300")
	writeJSON(w, http.StatusOK, resp)
}
