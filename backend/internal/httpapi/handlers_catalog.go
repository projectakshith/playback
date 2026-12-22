package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/playback/backend/internal/catalog"
	"github.com/playback/backend/internal/feed"
	"github.com/playback/backend/internal/model"
)

func (s *Server) handleTitles(w http.ResponseWriter, r *http.Request) {
	items, source := s.loadCatalog(r.Context())
	q := r.URL.Query()

	ranked := feed.Rank(items, time.Now())
	filtered := catalog.Filter(ranked, "", q.Get("kind"), q.Get("genre"))

	writeJSON(w, http.StatusOK, map[string]any{
		"source": source,
		"total":  len(filtered),
		"titles": filtered,
	})
}

func (s *Server) handleTitleDetail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	items, source := s.loadCatalog(r.Context())
	now := time.Now()

	for _, item := range items {
		if item.ID == id {
			item.Score = feed.Score(item, now)
			writeJSON(w, http.StatusOK, model.TitleDetailResponse{
				Title:   item,
				Related: feed.Related(item, items, 4, now),
				Source:  source,
			})
			return
		}
	}

	writeJSON(w, http.StatusNotFound, map[string]string{"error": "title not found"})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	items, source := s.loadCatalog(r.Context())
	q := r.URL.Query()
	query := strings.ToLower(strings.TrimSpace(q.Get("q")))

	ranked := feed.Rank(items, time.Now())
	results := catalog.Filter(ranked, query, q.Get("kind"), q.Get("genre"))

	writeJSON(w, http.StatusOK, map[string]any{
		"source": source,
		"query":  query,
		"total":  len(results),
		"titles": results,
	})
}
