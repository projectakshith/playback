package feed

import (
	"sort"
	"strings"
	"time"

	"github.com/playback/backend/internal/catalog"
	"github.com/playback/backend/internal/model"
)

// BuildHome builds the /api/app/home payload: {hero, continue, top, providers, feed}.
func BuildHome(titles []model.MediaTitle, source string, proxied bool, seed string, now time.Time) model.HomeResponse {
	if seed == "" {
		seed = DailySeed(now)
	}
	ranked := Rank(titles, now)

	hero := make([]model.MediaTitle, 0, 4)
	for _, item := range ranked {
		if item.Kind == model.KindMovie && item.Artwork != "" {
			hero = append(hero, item)
			if len(hero) == 4 {
				break
			}
		}
	}
	if len(hero) == 0 && len(ranked) > 0 {
		hero = ranked[:min(4, len(ranked))]
	}

	top := ranked
	if len(top) > 10 {
		top = top[:10]
	}

	shelves := BuildShelves(ranked, seed, nil, now)
	if len(shelves) > 4 {
		shelves = shelves[:4]
	}

	providers := []model.ProviderSummary{{ID: "catalog", Name: "Playback Curated"}}
	if source == "tmdb" {
		providers = append(providers, model.ProviderSummary{ID: "tmdb", Name: "TMDB Trending"})
	}

	return model.HomeResponse{
		Seed:      seed,
		Source:    source,
		Proxied:   proxied,
		Hero:      hero,
		Continue:  []model.MediaTitle{},
		Top:       top,
		Providers: providers,
		Feed:      shelves,
	}
}

// BuildFeedPage builds a cursor-paginated /api/feed response with seen deduplication.
func BuildFeedPage(titles []model.MediaTitle, source, seed string, cursor, limit int, seen map[string]bool, now time.Time) model.FeedResponse {
	if seed == "" {
		seed = DailySeed(now)
	}
	if cursor < 0 {
		cursor = 0
	}
	if limit <= 0 || limit > 8 {
		limit = 3
	}

	allShelves := BuildShelves(Rank(titles, now), seed, seen, now)
	if cursor >= len(allShelves) {
		return model.FeedResponse{Seed: seed, Source: source, Cursor: cursor, Shelves: []model.Shelf{}}
	}

	end := min(len(allShelves), cursor+limit)
	var nextCursor *int
	if end < len(allShelves) {
		n := end
		nextCursor = &n
	}

	return model.FeedResponse{
		Seed:       seed,
		Source:     source,
		Cursor:     cursor,
		NextCursor: nextCursor,
		Shelves:    allShelves[cursor:end],
	}
}

// BuildShelves constructs template shelves matching the feed specification.
func BuildShelves(ranked []model.MediaTitle, seed string, seen map[string]bool, now time.Time) []model.Shelf {
	filterSeen := func(in []model.MediaTitle) []model.MediaTitle {
		if len(seen) == 0 {
			return in
		}
		out := make([]model.MediaTitle, 0, len(in))
		for _, item := range in {
			if !seen[item.ID] {
				out = append(out, item)
			}
		}
		return out
	}

	hiddenGems := make([]model.MediaTitle, 0)
	retro := make([]model.MediaTitle, 0)
	acclaimed := make([]model.MediaTitle, 0)
	for _, item := range ranked {
		if item.VoteAverage >= 7.8 && item.VoteCount < 3000 {
			hiddenGems = append(hiddenGems, item)
		}
		if item.Year > 0 && now.Year()-item.Year >= 8 {
			retro = append(retro, item)
		}
		if item.VoteAverage >= 8.2 {
			acclaimed = append(acclaimed, item)
		}
	}

	candidates := []model.Shelf{
		{ID: "discover-shows", Title: "Discover TV shows", Kind: "series", Href: "/shows", Reason: "ranked", Titles: filterSeen(catalog.Filter(ranked, "", string(model.KindSeries), ""))},
		{ID: "explore-movies", Title: "Explore movies", Kind: "movies", Href: "/movies", Reason: "ranked", Titles: filterSeen(catalog.Filter(ranked, "", string(model.KindMovie), ""))},
		{ID: "trending", Title: "Trending now", Kind: "trending", Reason: "popularity", Titles: filterSeen(DeterministicShuffle(ranked, seed+":trending"))},
		{ID: "hidden-gems", Title: "Hidden gems", Kind: "hiddenGems", Reason: "high rating, lower volume", Titles: filterSeen(hiddenGems)},
		{ID: "acclaimed", Title: "Critically acclaimed", Kind: "acclaimed", Reason: "bayesian rating", Titles: filterSeen(acclaimed)},
		{ID: "retro-rewind", Title: "Retro rewind", Kind: "retroRewind", Reason: "classic favorites", Titles: filterSeen(retro)},
	}

	for _, genre := range []string{"Sci-fi", "Thriller", "Adventure", "Action"} {
		matches := catalog.Filter(ranked, "", "", genre)
		if len(matches) >= 2 {
			candidates = append(candidates, model.Shelf{
				ID:     "genre-" + strings.ToLower(strings.ReplaceAll(genre, " ", "-")),
				Title:  genre + " favorites",
				Kind:   "genre",
				Reason: "genre template",
				Titles: filterSeen(DeterministicShuffle(matches, seed+":"+genre)),
			})
		}
	}

	shelves := make([]model.Shelf, 0, len(candidates))
	for _, shelf := range candidates {
		if len(shelf.Titles) == 0 {
			continue
		}
		if len(shelf.Titles) > 12 {
			shelf.Titles = shelf.Titles[:12]
		}
		shelves = append(shelves, shelf)
	}
	return shelves
}

// Related returns genre-overlapping recommendations sorted by rank score.
func Related(target model.MediaTitle, all []model.MediaTitle, limit int, now time.Time) []model.MediaTitle {
	if limit <= 0 {
		limit = 4
	}
	targetGenres := make(map[string]bool, len(target.Genres))
	for _, g := range target.Genres {
		targetGenres[strings.ToLower(g)] = true
	}

	type scored struct {
		item    model.MediaTitle
		overlap int
		score   float64
	}
	candidates := make([]scored, 0, len(all))
	for _, item := range all {
		if item.ID == target.ID {
			continue
		}
		overlap := 0
		for _, g := range item.Genres {
			if targetGenres[strings.ToLower(g)] {
				overlap++
			}
		}
		candidates = append(candidates, scored{
			item:    item,
			overlap: overlap,
			score:   Score(item, now),
		})
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].overlap != candidates[j].overlap {
			return candidates[i].overlap > candidates[j].overlap
		}
		return candidates[i].score > candidates[j].score
	})

	out := make([]model.MediaTitle, 0, min(limit, len(candidates)))
	for i := 0; i < len(candidates) && i < limit; i++ {
		c := candidates[i].item
		c.Score = candidates[i].score
		out = append(out, c)
	}
	return out
}
