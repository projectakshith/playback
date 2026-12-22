package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

const externalTTL = 24 * time.Hour

// ExternalIMDB returns the IMDb id for a TMDB movie or TV title (cached 24h).
func (c *Client) ExternalIMDB(ctx context.Context, kind string, tmdbID int) (string, error) {
	if !c.Enabled() {
		return "", fmt.Errorf("tmdb credentials not configured")
	}
	if kind != "movie" && kind != "tv" {
		return "", fmt.Errorf("unsupported media kind %q", kind)
	}
	cacheKey := fmt.Sprintf("%s-%d", kind, tmdbID)
	c.mu.RLock()
	if hit, ok := c.externalCache[cacheKey]; ok && time.Now().Before(hit.expiresAt) {
		c.mu.RUnlock()
		return hit.imdbID, nil
	}
	c.mu.RUnlock()

	resp, err := c.doGET(ctx, fmt.Sprintf("/%s/%d/external_ids", kind, tmdbID), nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var payload struct {
		IMDbID string `json:"imdb_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	c.mu.Lock()
	c.externalCache[cacheKey] = cachedExternal{imdbID: payload.IMDbID, expiresAt: time.Now().Add(externalTTL)}
	c.mu.Unlock()
	return payload.IMDbID, nil
}
