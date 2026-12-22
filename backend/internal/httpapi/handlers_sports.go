package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/playback/backend/internal/sports"
)

type sportsChannelResponse struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Country    string   `json:"country,omitempty"`
	Languages  []string `json:"languages,omitempty"`
	Streams    []string `json:"streams"`
	Poster     string   `json:"poster,omitempty"`
	Source     string   `json:"source,omitempty"`
	Resolvable bool     `json:"resolvable,omitempty"`
}

// handleSports returns live fixtures and public live sports channels. Channel
// stream URLs are wrapped through the signed stream proxy like VOD sources.
func (s *Server) handleSports(w http.ResponseWriter, r *http.Request) {
	bypass := r.URL.Query().Get("refresh") == "1"
	snapshot, err := s.sports.Snapshot(r.Context(), bypass)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "sports feeds unavailable"})
		return
	}

	channels := make([]sportsChannelResponse, 0, len(snapshot.Channels))
	for _, channel := range snapshot.Channels {
		streams := make([]string, 0, len(channel.Streams))
		for _, raw := range channel.Streams {
			if wrapped := s.streamProxy.Wrap(raw, nil); wrapped != "" {
				streams = append(streams, wrapped)
			}
		}
		if len(streams) == 0 && !channel.Resolvable {
			continue
		}
		channels = append(channels, sportsChannelResponse{
			ID:         channel.ID,
			Name:       channel.Name,
			Country:    channel.Country,
			Languages:  channel.Languages,
			Streams:    streams,
			Poster:     channel.Poster,
			Source:     channel.Source,
			Resolvable: channel.Resolvable,
		})
	}

	events := make([]sports.Event, len(snapshot.Events))
	for i, event := range snapshot.Events {
		if len(event.Streams) > 0 {
			wrapped := make([]string, 0, len(event.Streams))
			for _, raw := range event.Streams {
				if url := s.streamProxy.Wrap(raw, nil); url != "" {
					wrapped = append(wrapped, url)
				}
			}
			event.Streams = wrapped
		}
		events[i] = event
	}

	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, map[string]any{
		"events":     events,
		"categories": snapshot.Categories,
		"channels":   channels,
		"updatedAt":  snapshot.UpdatedAt,
		"warnings":   snapshot.Warnings,
	})
}

// handleSportsStreams resolves direct HLS mirrors for one on-demand sports
// event or channel (Nuvio catalog ids) and wraps them through the stream
// proxy like any other provider source.
func (s *Server) handleSportsStreams(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	streams, err := s.sports.ResolveStreams(r.Context(), id)
	if err != nil {
		if errors.Is(err, sports.ErrInvalidStreamID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid sports stream id"})
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "sports streams unavailable"})
		return
	}
	wrapped := make([]string, 0, len(streams))
	for _, raw := range streams {
		if url := s.streamProxy.Wrap(raw, nil); url != "" {
			wrapped = append(wrapped, url)
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{
		"id":      id,
		"streams": wrapped,
	})
}
