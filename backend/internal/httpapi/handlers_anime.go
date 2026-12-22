package httpapi

import (
	"log/slog"
	"net/http"
)

func (s *Server) handleAnime(w http.ResponseWriter, r *http.Request) {
	items, err := s.anilist.FetchTrending(r.Context())
	if err != nil {
		slog.Warn("anilist fetch failed", "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "anime feed unavailable"})
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=3600")
	writeJSON(w, http.StatusOK, map[string]any{
		"source": "anilist",
		"total":  len(items),
		"titles": items,
	})
}
