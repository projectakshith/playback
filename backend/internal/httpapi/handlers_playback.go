package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

func parsePlaybackRequest(r *http.Request) playback.ResolveRequest {
	id := chi.URLParam(r, "id")
	q := r.URL.Query()
	season, _ := strconv.Atoi(q.Get("season"))
	episode, _ := strconv.Atoi(q.Get("episode"))
	year, _ := strconv.Atoi(q.Get("year"))
	runtime, _ := strconv.Atoi(q.Get("runtime"))
	req := playback.ParseTitleID(id, q.Get("title"), year, season, episode)
	req.RuntimeMinutes = runtime
	return req
}

// enrichPlaybackRequest adds the IMDb id used by external subtitle sources.
// TMDB caches external ids for 24h, so this is a cheap lookup after the first
// request for a title.
func (s *Server) enrichPlaybackRequest(ctx context.Context, req playback.ResolveRequest) playback.ResolveRequest {
	if req.IMDbID != "" || (req.Kind != "movie" && req.Kind != "tv") {
		return req
	}
	if imdb, err := s.tmdb.ExternalIMDB(ctx, req.Kind, req.ID); err == nil && strings.HasPrefix(imdb, "tt") {
		req.IMDbID = imdb
	}
	return req
}

func (s *Server) handlePlaybackPlan(w http.ResponseWriter, r *http.Request) {
	req := s.enrichPlaybackRequest(r.Context(), parsePlaybackRequest(r))
	plan := s.playback.Plan(r.Context(), req)
	s.wrapPlanSources(&plan)

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, plan)
}

type playbackProgressLine struct {
	Type      string              `json:"type"`
	Provider  string              `json:"provider,omitempty"`
	Status    string              `json:"status,omitempty"`
	Sources   int                 `json:"sources,omitempty"`
	LatencyMs int64               `json:"latencyMs,omitempty"`
	Error     string              `json:"error,omitempty"`
	Plan      *model.PlaybackPlan `json:"plan,omitempty"`
}

// handlePlaybackEvents streams NDJSON progress lines for a playback lookup:
// one line per provider state change (querying / ok / empty / error / skipped)
// followed by a final {"type":"done","plan":...} line. The player uses this to
// show exactly which providers are being tried in real time.
func (s *Server) handlePlaybackEvents(w http.ResponseWriter, r *http.Request) {
	req := s.enrichPlaybackRequest(r.Context(), parsePlaybackRequest(r))
	flusher, canFlush := w.(http.Flusher)

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	encoder := json.NewEncoder(w)
	writeLine := func(line playbackProgressLine) {
		_ = encoder.Encode(line)
		if canFlush {
			flusher.Flush()
		}
	}

	plan := s.playback.PlanWithProgress(r.Context(), req, func(event playback.ProviderEvent) {
		writeLine(playbackProgressLine{
			Type:      "provider",
			Provider:  event.Provider,
			Status:    event.Status,
			Sources:   event.Sources,
			LatencyMs: event.LatencyMs,
			Error:     event.Error,
		})
	})
	s.wrapPlanSources(&plan)
	writeLine(playbackProgressLine{Type: "done", Plan: &plan})
}

// wrapPlanSources replaces raw upstream URLs with signed stream-proxy URLs and
// strips per-source headers from the client response. The proxy re-applies
// those headers upstream on every manifest and segment request.
func (s *Server) wrapPlanSources(plan *model.PlaybackPlan) {
	for i := range plan.Sources {
		source := &plan.Sources[i]
		if source.Demo {
			continue
		}
		headers := source.Headers
		if wrapped := s.streamProxy.Wrap(source.URL, headers); wrapped != "" {
			source.URL = wrapped
		}
		source.Headers = nil

		for j := range source.Subtitles {
			sub := &source.Subtitles[j]
			if sub.URL == "" || strings.HasPrefix(sub.URL, "blob:") {
				continue
			}
			// External subtitle tracks already point at the local WebVTT
			// proxy (which also converts SRT); don't wrap them again.
			if strings.HasPrefix(sub.URL, s.cfg.PublicBaseURL+"/api/subtitles/") {
				sub.Headers = nil
				continue
			}
			subHeaders := sub.Headers
			if len(subHeaders) == 0 {
				subHeaders = headers
			}
			if wrapped := s.streamProxy.Wrap(sub.URL, subHeaders); wrapped != "" {
				sub.URL = wrapped
			}
			sub.Headers = nil
		}
	}
}

func (s *Server) handlePlaybackProviders(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"providers": s.playback.ProviderHealth(),
	})
}

func (s *Server) handleStreamProxy(w http.ResponseWriter, r *http.Request) {
	// Media requests are long-lived and range-heavy; do not let the API
	// middleware's timeout or compression wrap them.
	s.streamProxy.ServeHTTP(w, r)
}
