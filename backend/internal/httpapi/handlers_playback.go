package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (s *Server) handlePlaybackPlan(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	plan := s.playback.Plan(r.Context(), id)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, plan)
}
