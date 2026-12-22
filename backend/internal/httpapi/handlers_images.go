package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (s *Server) handleTMDBImage(w http.ResponseWriter, r *http.Request) {
	s.resolver.ProxyTMDB(w, r, chi.URLParam(r, "size"), chi.URLParam(r, "file"))
}

func (s *Server) handleAniListImage(w http.ResponseWriter, r *http.Request) {
	s.resolver.ProxyAniList(w, r, r.URL.Query().Get("url"))
}
