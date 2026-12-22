package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/playback/backend/internal/model"
)

const searchTTL = 10 * time.Minute

// Search queries TMDB /search/multi for movies and TV series with short-lived caching.
func (c *Client) Search(ctx context.Context, rawQuery string) ([]model.MediaTitle, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("tmdb credentials not configured")
	}
	query := strings.TrimSpace(rawQuery)
	if query == "" {
		return nil, nil
	}

	cacheKey := strings.ToLower(query)
	c.mu.RLock()
	if hit, ok := c.searchCache[cacheKey]; ok && time.Now().Before(hit.expiresAt) {
		out := make([]model.MediaTitle, len(hit.data))
		copy(out, hit.data)
		c.mu.RUnlock()
		return out, nil
	}
	c.mu.RUnlock()

	q := url.Values{
		"query":         {query},
		"language":      {"en-US"},
		"include_adult": {"false"},
		"page":          {"1"},
	}

	resp, err := c.doGET(ctx, "/search/multi", q)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var payload listResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	out := make([]model.MediaTitle, 0, min(24, len(payload.Results)))
	seen := make(map[string]bool)

	for _, item := range payload.Results {
		if item.MediaType != "movie" && item.MediaType != "tv" {
			continue
		}
		title := strings.TrimSpace(item.Title)
		if title == "" {
			title = strings.TrimSpace(item.Name)
		}
		if title == "" || (item.PosterPath == "" && item.BackdropPath == "") {
			continue
		}

		id := item.MediaType + "-" + strconv.Itoa(item.ID)
		if seen[id] {
			continue
		}
		seen[id] = true

		release := item.ReleaseDate
		if release == "" {
			release = item.FirstAirDate
		}
		year := 0
		if len(release) >= 4 {
			year, _ = strconv.Atoi(release[:4])
		}

		genres := make([]string, 0, 2)
		for _, gid := range item.GenreIDs {
			if name, ok := genreNames[gid]; ok {
				genres = append(genres, name)
				if len(genres) == 2 {
					break
				}
			}
		}
		if len(genres) == 0 {
			if item.MediaType == "tv" {
				genres = []string{"Series"}
			} else {
				genres = []string{"Movie"}
			}
		}

		mediaKind := model.KindMovie
		if item.MediaType == "tv" {
			mediaKind = model.KindSeries
		}

		imgSet := c.resolver.BuildTMDBSet(item.PosterPath, item.BackdropPath, "")
		artwork := imgSet.Hero
		if artwork == "" {
			artwork = imgSet.Poster
		}
		poster := imgSet.Poster
		if poster == "" {
			poster = artwork
		}

		out = append(out, model.MediaTitle{
			ID:          id,
			TMDBID:      item.ID,
			Title:       title,
			Kind:        mediaKind,
			Year:        year,
			ReleaseDate: release,
			Genres:      genres,
			Synopsis:    strings.TrimSpace(item.Overview),
			Artwork:     artwork,
			Backdrop:    artwork,
			Poster:      poster,
			VoteAverage: item.VoteAverage,
			VoteCount:   item.VoteCount,
			Popularity:  item.Popularity,
			Source:      "tmdb",
			Images:      imgSet,
		})
	}

	c.mu.Lock()
	c.searchCache[cacheKey] = cachedSearch{data: out, expiresAt: time.Now().Add(searchTTL)}
	c.mu.Unlock()

	return out, nil
}
