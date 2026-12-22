package httpapi

import (
	"net/http"
)

type sportsChannelResponse struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Country   string   `json:"country,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Streams   []string `json:"streams"`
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
		if len(streams) == 0 {
			continue
		}
		channels = append(channels, sportsChannelResponse{
			ID:        channel.ID,
			Name:      channel.Name,
			Country:   channel.Country,
			Languages: channel.Languages,
			Streams:   streams,
		})
	}

	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, map[string]any{
		"events":     snapshot.Events,
		"categories": snapshot.Categories,
		"channels":   channels,
		"updatedAt":  snapshot.UpdatedAt,
		"warnings":   snapshot.Warnings,
	})
}
