package httpapi

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

func (s *Server) handleHub(w http.ResponseWriter, r *http.Request) {
	section := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "section")))
	genre := strings.TrimSpace(r.URL.Query().Get("genre"))

	switch section {
	case "movies", "shows":
		resp, err := s.tmdb.FetchHub(r.Context(), section, genre)
		if err != nil {
			slog.Warn("tmdb hub fetch failed", "section", section, "genre", genre, "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "hub unavailable"})
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=900")
		writeJSON(w, http.StatusOK, resp)
	case "anime":
		resp, err := s.anilist.FetchHub(r.Context(), genre)
		if err != nil {
			slog.Warn("anilist hub fetch failed", "genre", genre, "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "anime hub unavailable"})
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=900")
		writeJSON(w, http.StatusOK, resp)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown hub section"})
	}
}
