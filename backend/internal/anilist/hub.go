package anilist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/model"
)

var animeHubGenres = []string{
	"Action",
	"Adventure",
	"Fantasy",
	"Drama",
	"Sci-Fi",
	"Mystery",
	"Comedy",
	"Romance",
	"Slice of Life",
	"Psychological",
}

type animeShelfSpec struct {
	id         string
	title      string
	kind       string // "ranked" | "landscape" | "poster"
	sort       string
	genre      string
	minYear    int
	maxYear    int
	perPage    int
}

const hubQuery = `
query ($page: Int, $perPage: Int, $sort: [MediaSort], $genre: String, $yearStart: FuzzyDateInt, $yearEnd: FuzzyDateInt) {
  Page(page: $page, perPage: $perPage) {
    media(type: ANIME, sort: $sort, genre: $genre, startDate_greater: $yearStart, startDate_lesser: $yearEnd, isAdult: false) {
      id
      seasonYear
      episodes
      averageScore
      popularity
      genres
      description(asHtml: false)
      bannerImage
      title {
        english
        romaji
      }
      coverImage {
        extraLarge
        large
      }
    }
  }
}`

func (c *Client) fetchList(ctx context.Context, spec animeShelfSpec) []model.MediaTitle {
	vars := map[string]any{
		"page":    1,
		"perPage": spec.perPage,
		"sort":    []string{spec.sort},
	}
	if spec.genre != "" {
		vars["genre"] = spec.genre
	}
	if spec.minYear > 0 {
		vars["yearStart"] = spec.minYear*10000 + 101
	}
	if spec.maxYear > 0 {
		vars["yearEnd"] = spec.maxYear*10000 + 1231
	}

	body, err := json.Marshal(map[string]any{
		"query":     hubQuery,
		"variables": vars,
	})
	if err != nil {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var payload graphQLResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil
	}

	out := make([]model.MediaTitle, 0, len(payload.Data.Page.Media))
	for _, item := range payload.Data.Page.Media {
		if mapped, ok := c.mapMedia(item); ok {
			out = append(out, mapped)
		}
	}
	return out
}

// FetchHub returns a rich, TTL-cached anime hub (overall or scoped to a specific genre).
func (c *Client) FetchHub(ctx context.Context, genre string) (*model.HubResponse, error) {
	canonicalGenre := ""
	raw := strings.TrimSpace(genre)
	if raw != "" && !strings.EqualFold(raw, "all") {
		for _, g := range animeHubGenres {
			if strings.EqualFold(g, raw) {
				canonicalGenre = g
				break
			}
		}
	}

	cacheKey := strings.ToLower(canonicalGenre)
	c.mu.RLock()
	if hit, ok := c.hubCache[cacheKey]; ok && time.Now().Before(hit.expiresAt) {
		c.mu.RUnlock()
		return hit.data, nil
	}
	c.mu.RUnlock()

	thisYear := time.Now().Year()
	var specs []animeShelfSpec
	if canonicalGenre == "" {
		specs = []animeShelfSpec{
			{id: "anime-trending", title: "Trending now", kind: "ranked", sort: "TRENDING_DESC", perPage: 10},
			{id: "anime-recent", title: "New seasons", kind: "landscape", sort: "POPULARITY_DESC", minYear: thisYear - 1, perPage: 16},
			{id: "anime-top", title: "All-time favorites", kind: "poster", sort: "SCORE_DESC", perPage: 16},
			{id: "anime-action", title: "Shonen & action", kind: "poster", sort: "POPULARITY_DESC", genre: "Action", perPage: 16},
			{id: "anime-fantasy", title: "Fantasy worlds", kind: "landscape", sort: "POPULARITY_DESC", genre: "Fantasy", perPage: 16},
			{id: "anime-romance", title: "Romance & drama", kind: "poster", sort: "SCORE_DESC", genre: "Romance", perPage: 16},
			{id: "anime-mystery", title: "Mystery & psychological", kind: "poster", sort: "SCORE_DESC", genre: "Mystery", perPage: 16},
		}
	} else {
		slug := strings.ToLower(strings.ReplaceAll(canonicalGenre, " ", "-"))
		specs = []animeShelfSpec{
			{id: slug + "-trending", title: "Trending in " + canonicalGenre, kind: "ranked", sort: "TRENDING_DESC", genre: canonicalGenre, perPage: 10},
			{id: slug + "-recent", title: "Recent releases", kind: "landscape", sort: "POPULARITY_DESC", genre: canonicalGenre, minYear: thisYear - 2, perPage: 16},
			{id: slug + "-top", title: "Highest rated", kind: "poster", sort: "SCORE_DESC", genre: canonicalGenre, perPage: 16},
			{id: slug + "-popular", title: "Essential classics", kind: "poster", sort: "POPULARITY_DESC", genre: canonicalGenre, maxYear: 2019, perPage: 16},
		}
	}

	results := make([]model.Shelf, len(specs))
	var wg sync.WaitGroup
	for i, spec := range specs {
		wg.Add(1)
		go func(idx int, s animeShelfSpec) {
			defer wg.Done()
			items := c.fetchList(ctx, s)
			if len(items) == 0 {
				return
			}
			results[idx] = model.Shelf{
				ID:     s.id,
				Title:  s.title,
				Kind:   s.kind,
				Reason: canonicalGenre,
				Titles: items,
			}
		}(i, spec)
	}
	wg.Wait()

	shelves := make([]model.Shelf, 0, len(results))
	for _, s := range results {
		if len(s.Titles) >= 4 {
			shelves = append(shelves, s)
		}
	}
	if len(shelves) == 0 {
		return nil, fmt.Errorf("anime hub unavailable")
	}

	hero := make([]model.MediaTitle, 0, 5)
	seen := make(map[string]bool)
	for _, s := range shelves {
		for _, item := range s.Titles {
			if seen[item.ID] || item.Images.Hero == "" || item.Images.Hero == item.Images.Poster {
				continue
			}
			seen[item.ID] = true
			hero = append(hero, item)
			if len(hero) == 5 {
				break
			}
		}
		if len(hero) == 5 {
			break
		}
	}
	if len(hero) == 0 {
		for _, item := range shelves[0].Titles {
			hero = append(hero, item)
			if len(hero) == 5 {
				break
			}
		}
	}

	resp := &model.HubResponse{
		Section: "anime",
		Genre:   canonicalGenre,
		Source:  "anilist",
		Genres:  animeHubGenres,
		Hero:    hero,
		Shelves: shelves,
	}

	c.mu.Lock()
	c.hubCache[cacheKey] = cachedAnimeHub{data: resp, expiresAt: time.Now().Add(c.ttl)}
	c.mu.Unlock()

	return resp, nil
}
