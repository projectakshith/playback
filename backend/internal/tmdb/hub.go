package tmdb

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/model"
)

type hubGenre struct {
	label   string
	movieID string
	tvID    string
}

var movieHubGenres = []hubGenre{
	{label: "Action", movieID: "28"},
	{label: "Sci-fi", movieID: "878"},
	{label: "Thriller", movieID: "53"},
	{label: "Drama", movieID: "18"},
	{label: "Comedy", movieID: "35"},
	{label: "Horror", movieID: "27"},
	{label: "Adventure", movieID: "12"},
	{label: "Animation", movieID: "16"},
	{label: "Crime", movieID: "80"},
	{label: "Fantasy", movieID: "14"},
	{label: "Mystery", movieID: "9648"},
	{label: "Romance", movieID: "10749"},
}

var tvHubGenres = []hubGenre{
	{label: "Drama", tvID: "18"},
	{label: "Sci-fi", tvID: "10765"},
	{label: "Crime", tvID: "80"},
	{label: "Mystery", tvID: "9648"},
	{label: "Action", tvID: "10759"},
	{label: "Comedy", tvID: "35"},
	{label: "Animation", tvID: "16"},
	{label: "Documentary", tvID: "99"},
	{label: "Family", tvID: "10751"},
}

type hubShelfSpec struct {
	id     string
	title  string
	kind   string // "ranked" | "landscape" | "poster"
	params url.Values
}

func cloneValues(base url.Values, extra map[string]string) url.Values {
	out := make(url.Values, len(base)+len(extra))
	for k, v := range base {
		cp := make([]string, len(v))
		copy(cp, v)
		out[k] = cp
	}
	for k, v := range extra {
		out.Set(k, v)
	}
	return out
}

// FetchHub returns a rich, TTL-cached curated hub for "movies" or "shows" (optionally scoped to a genre).
func (c *Client) FetchHub(ctx context.Context, section, genre string) (*model.HubResponse, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("tmdb credentials not configured")
	}

	section = strings.ToLower(strings.TrimSpace(section))
	if section != "movies" && section != "shows" {
		return nil, fmt.Errorf("unsupported hub section: %s", section)
	}

	mediaType := "movie"
	genreList := movieHubGenres
	if section == "shows" {
		mediaType = "tv"
		genreList = tvHubGenres
	}

	canonicalGenre := ""
	genreID := ""
	rawGenre := strings.TrimSpace(genre)
	if rawGenre != "" && !strings.EqualFold(rawGenre, "all") {
		for _, g := range genreList {
			if strings.EqualFold(g.label, rawGenre) {
				canonicalGenre = g.label
				if mediaType == "movie" {
					genreID = g.movieID
				} else {
					genreID = g.tvID
				}
				break
			}
		}
	}

	cacheKey := section + "|" + strings.ToLower(canonicalGenre)
	c.mu.RLock()
	if hit, ok := c.hubCache[cacheKey]; ok && time.Now().Before(hit.expiresAt) {
		c.mu.RUnlock()
		return hit.data, nil
	}
	c.mu.RUnlock()

	now := time.Now()
	today := now.Format("2006-01-02")
	recentStart := now.AddDate(-1, 0, 0).Format("2006-01-02")

	var specs []hubShelfSpec
	if genreID == "" {
		specs = defaultHubSpecs(mediaType, recentStart, today)
	} else {
		specs = genreHubSpecs(mediaType, canonicalGenre, genreID, recentStart, today)
	}

	shelves := make([]model.Shelf, len(specs))
	var wg sync.WaitGroup
	for i, spec := range specs {
		wg.Add(1)
		go func(idx int, s hubShelfSpec) {
			defer wg.Done()
			limit := 16
			if s.kind == "ranked" {
				limit = 10
			}
			titles := c.fetchDiscover(ctx, mediaType, s.params, limit)
			if len(titles) == 0 {
				return
			}
			shelves[idx] = model.Shelf{
				ID:     s.id,
				Title:  s.title,
				Kind:   s.kind,
				Reason: canonicalGenre,
				Titles: titles,
			}
		}(i, spec)
	}
	wg.Wait()

	nonEmpty := make([]model.Shelf, 0, len(shelves))
	for _, shelf := range shelves {
		if len(shelf.Titles) >= 4 {
			nonEmpty = append(nonEmpty, shelf)
		}
	}

	if len(nonEmpty) == 0 {
		return nil, fmt.Errorf("no hub titles returned for %s", cacheKey)
	}

	hero := make([]model.MediaTitle, 0, 5)
	seenHero := make(map[string]bool)
	for _, shelf := range nonEmpty {
		for _, item := range shelf.Titles {
			if seenHero[item.ID] || item.Images.Hero == "" {
				continue
			}
			seenHero[item.ID] = true
			hero = append(hero, item)
			if len(hero) == 5 {
				break
			}
		}
		if len(hero) == 5 {
			break
		}
	}
	c.AttachLogos(ctx, hero)

	labels := make([]string, 0, len(genreList))
	for _, g := range genreList {
		labels = append(labels, g.label)
	}

	resp := &model.HubResponse{
		Section: section,
		Genre:   canonicalGenre,
		Source:  "tmdb",
		Genres:  labels,
		Hero:    hero,
		Shelves: nonEmpty,
	}

	c.mu.Lock()
	c.hubCache[cacheKey] = cachedHub{data: resp, expiresAt: time.Now().Add(c.ttl)}
	c.mu.Unlock()

	return resp, nil
}

func defaultHubSpecs(mediaType, recentStart, today string) []hubShelfSpec {
	base := url.Values{
		"language":      {"en-US"},
		"include_adult": {"false"},
	}
	if mediaType == "movie" {
		return []hubShelfSpec{
			{
				id:    "popular-movies",
				title: "Trending now",
				kind:  "ranked",
				params: cloneValues(base, map[string]string{
					"sort_by":        "popularity.desc",
					"vote_count.gte": "80",
				}),
			},
			{
				id:    "new-movies",
				title: "New releases",
				kind:  "landscape",
				params: cloneValues(base, map[string]string{
					"sort_by":                  "popularity.desc",
					"primary_release_date.gte": recentStart,
					"primary_release_date.lte": today,
					"vote_count.gte":           "25",
				}),
			},
			{
				id:    "top-rated-movies",
				title: "Top rated cinema",
				kind:  "poster",
				params: cloneValues(base, map[string]string{
					"sort_by":        "vote_average.desc",
					"vote_count.gte": "1500",
				}),
			},
			{
				id:    "action-movies",
				title: "Action & adrenaline",
				kind:  "poster",
				params: cloneValues(base, map[string]string{
					"with_genres":    "28",
					"sort_by":        "popularity.desc",
					"vote_count.gte": "150",
				}),
			},
			{
				id:    "scifi-movies",
				title: "Sci-fi worlds",
				kind:  "landscape",
				params: cloneValues(base, map[string]string{
					"with_genres":    "878",
					"sort_by":        "popularity.desc",
					"vote_count.gte": "150",
				}),
			},
			{
				id:    "thriller-movies",
				title: "Thrillers & suspense",
				kind:  "poster",
				params: cloneValues(base, map[string]string{
					"with_genres":    "53",
					"sort_by":        "popularity.desc",
					"vote_count.gte": "150",
				}),
			},
			{
				id:    "drama-movies",
				title: "Acclaimed drama",
				kind:  "poster",
				params: cloneValues(base, map[string]string{
					"with_genres":    "18",
					"sort_by":        "vote_average.desc",
					"vote_count.gte": "900",
				}),
			},
			{
				id:    "comedy-movies",
				title: "Comedy picks",
				kind:  "poster",
				params: cloneValues(base, map[string]string{
					"with_genres":    "35",
					"sort_by":        "popularity.desc",
					"vote_count.gte": "150",
				}),
			},
			{
				id:    "horror-movies",
				title: "After dark",
				kind:  "poster",
				params: cloneValues(base, map[string]string{
					"with_genres":    "27",
					"sort_by":        "popularity.desc",
					"vote_count.gte": "120",
				}),
			},
		}
	}

	return []hubShelfSpec{
		{
			id:    "popular-shows",
			title: "Trending series",
			kind:  "ranked",
			params: cloneValues(base, map[string]string{
				"sort_by":        "popularity.desc",
				"vote_count.gte": "60",
			}),
		},
		{
			id:    "new-shows",
			title: "Fresh this year",
			kind:  "landscape",
			params: cloneValues(base, map[string]string{
				"sort_by":            "popularity.desc",
				"first_air_date.gte": recentStart,
				"first_air_date.lte": today,
				"vote_count.gte":     "15",
			}),
		},
		{
			id:    "top-rated-shows",
			title: "All-time best TV",
			kind:  "poster",
			params: cloneValues(base, map[string]string{
				"sort_by":        "vote_average.desc",
				"vote_count.gte": "600",
			}),
		},
		{
			id:    "crime-shows",
			title: "Crime & noir",
			kind:  "poster",
			params: cloneValues(base, map[string]string{
				"with_genres":    "80",
				"sort_by":        "popularity.desc",
				"vote_count.gte": "100",
			}),
		},
		{
			id:    "scifi-shows",
			title: "Sci-fi & fantasy",
			kind:  "landscape",
			params: cloneValues(base, map[string]string{
				"with_genres":    "10765",
				"sort_by":        "popularity.desc",
				"vote_count.gte": "100",
			}),
		},
		{
			id:    "mystery-shows",
			title: "Mystery & twists",
			kind:  "poster",
			params: cloneValues(base, map[string]string{
				"with_genres":    "9648",
				"sort_by":        "popularity.desc",
				"vote_count.gte": "80",
			}),
		},
		{
			id:    "drama-shows",
			title: "Prestige drama",
			kind:  "poster",
			params: cloneValues(base, map[string]string{
				"with_genres":    "18",
				"sort_by":        "vote_average.desc",
				"vote_count.gte": "400",
			}),
		},
		{
			id:    "comedy-shows",
			title: "Sharp comedies",
			kind:  "poster",
			params: cloneValues(base, map[string]string{
				"with_genres":    "35",
				"sort_by":        "popularity.desc",
				"vote_count.gte": "120",
			}),
		},
	}
}

func genreHubSpecs(mediaType, label, genreID, recentStart, today string) []hubShelfSpec {
	base := url.Values{
		"language":      {"en-US"},
		"include_adult": {"false"},
		"with_genres":   {genreID},
	}
	dateKey := "primary_release_date"
	classicVotes := "800"
	topVotes := "350"
	gemMin, gemMax := "120", "1400"
	if mediaType == "tv" {
		dateKey = "first_air_date"
		classicVotes = "250"
		topVotes = "150"
		gemMin, gemMax = "50", "550"
	}

	slug := strings.ToLower(strings.ReplaceAll(label, " ", "-"))
	return []hubShelfSpec{
		{
			id:    slug + "-popular",
			title: "Popular in " + label,
			kind:  "ranked",
			params: cloneValues(base, map[string]string{
				"sort_by":        "popularity.desc",
				"vote_count.gte": "40",
			}),
		},
		{
			id:    slug + "-new",
			title: "New & recent",
			kind:  "landscape",
			params: cloneValues(base, map[string]string{
				"sort_by":        "popularity.desc",
				dateKey + ".gte": recentStart,
				dateKey + ".lte": today,
				"vote_count.gte": "10",
			}),
		},
		{
			id:    slug + "-top-rated",
			title: "Highest rated",
			kind:  "poster",
			params: cloneValues(base, map[string]string{
				"sort_by":        "vote_average.desc",
				"vote_count.gte": topVotes,
			}),
		},
		{
			id:    slug + "-classics",
			title: "Modern classics",
			kind:  "poster",
			params: cloneValues(base, map[string]string{
				"sort_by":        "vote_average.desc",
				dateKey + ".lte": "2018-12-31",
				"vote_count.gte": classicVotes,
			}),
		},
		{
			id:    slug + "-gems",
			title: "Hidden gems",
			kind:  "landscape",
			params: cloneValues(base, map[string]string{
				"sort_by":          "vote_average.desc",
				"vote_average.gte": "7.2",
				"vote_count.gte":   gemMin,
				"vote_count.lte":   gemMax,
			}),
		},
	}
}
