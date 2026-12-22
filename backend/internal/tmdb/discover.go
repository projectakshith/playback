package tmdb

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/images"
	"github.com/playback/backend/internal/model"
)

type regionalShelfSpec struct {
	id     string
	title  string
	kind   string
	reason string
	params url.Values
}

var regionalSpecs = []regionalShelfSpec{
	{
		id:     "popular-in-india",
		title:  "Popular in India",
		kind:   "region",
		reason: "region:IN",
		params: url.Values{
			"language":     {"en-US"},
			"region":       {"IN"},
			"watch_region": {"IN"},
			"sort_by":      {"popularity.desc"},
		},
	},
	{
		id:     "hindi-cinema",
		title:  "Hindi favorites",
		kind:   "language",
		reason: "language:hi",
		params: url.Values{
			"language":               {"en-US"},
			"with_original_language": {"hi"},
			"sort_by":                {"popularity.desc"},
			"vote_count.gte":         {"25"},
		},
	},
	{
		id:     "tamil-cinema",
		title:  "Tamil favorites",
		kind:   "language",
		reason: "language:ta",
		params: url.Values{
			"language":               {"en-US"},
			"with_original_language": {"ta"},
			"sort_by":                {"popularity.desc"},
			"vote_count.gte":         {"20"},
		},
	},
	{
		id:     "telugu-cinema",
		title:  "Telugu favorites",
		kind:   "language",
		reason: "language:te",
		params: url.Values{
			"language":               {"en-US"},
			"with_original_language": {"te"},
			"sort_by":                {"popularity.desc"},
			"vote_count.gte":         {"15"},
		},
	},
	{
		id:     "malayalam-cinema",
		title:  "Malayalam favorites",
		kind:   "language",
		reason: "language:ml",
		params: url.Values{
			"language":               {"en-US"},
			"with_original_language": {"ml"},
			"sort_by":                {"popularity.desc"},
			"vote_count.gte":         {"10"},
		},
	},
	{
		id:     "kannada-cinema",
		title:  "Kannada favorites",
		kind:   "language",
		reason: "language:kn",
		params: url.Values{
			"language":               {"en-US"},
			"with_original_language": {"kn"},
			"sort_by":                {"popularity.desc"},
			"vote_count.gte":         {"10"},
		},
	},
	{
		id:     "bengali-cinema",
		title:  "Bengali favorites",
		kind:   "language",
		reason: "language:bn",
		params: url.Values{
			"language":               {"en-US"},
			"with_original_language": {"bn"},
			"sort_by":                {"popularity.desc"},
			"vote_count.gte":         {"10"},
		},
	},
	{
		id:     "marathi-cinema",
		title:  "Marathi favorites",
		kind:   "language",
		reason: "language:mr",
		params: url.Values{
			"language":               {"en-US"},
			"with_original_language": {"mr"},
			"sort_by":                {"popularity.desc"},
			"vote_count.gte":         {"10"},
		},
	},
	{
		id:     "punjabi-cinema",
		title:  "Punjabi favorites",
		kind:   "language",
		reason: "language:pa",
		params: url.Values{
			"language":               {"en-US"},
			"with_original_language": {"pa"},
			"sort_by":                {"popularity.desc"},
			"vote_count.gte":         {"10"},
		},
	},
	{
		id:     "provider-netflix",
		title:  "On Netflix",
		kind:   "provider",
		reason: "provider:netflix",
		params: url.Values{
			"language":             {"en-US"},
			"watch_region":         {"IN"},
			"with_watch_providers": {"8"},
			"sort_by":              {"popularity.desc"},
		},
	},
	{
		id:     "provider-prime",
		title:  "On Prime Video",
		kind:   "provider",
		reason: "provider:prime",
		params: url.Values{
			"language":             {"en-US"},
			"watch_region":         {"IN"},
			"with_watch_providers": {"119"},
			"sort_by":              {"popularity.desc"},
		},
	},
	{
		id:     "provider-apple",
		title:  "On Apple TV+",
		kind:   "provider",
		reason: "provider:apple",
		params: url.Values{
			"language":             {"en-US"},
			"watch_region":         {"IN"},
			"with_watch_providers": {"350"},
			"sort_by":              {"popularity.desc"},
		},
	},
	{
		id:     "provider-hotstar",
		title:  "On JioHotstar",
		kind:   "provider",
		reason: "provider:hotstar",
		params: url.Values{
			"language":             {"en-US"},
			"watch_region":         {"IN"},
			"with_watch_providers": {"2336"},
			"sort_by":              {"popularity.desc"},
		},
	},
	{
		id:     "provider-zee5",
		title:  "On ZEE5",
		kind:   "provider",
		reason: "provider:zee5",
		params: url.Values{
			"language":             {"en-US"},
			"watch_region":         {"IN"},
			"with_watch_providers": {"232"},
			"sort_by":              {"popularity.desc"},
		},
	},
	{
		id:     "provider-sonyliv",
		title:  "On Sony LIV",
		kind:   "provider",
		reason: "provider:sonyliv",
		params: url.Values{
			"language":             {"en-US"},
			"watch_region":         {"IN"},
			"with_watch_providers": {"237"},
			"sort_by":              {"popularity.desc"},
		},
	},
}

type providerListResponse struct {
	Results []struct {
		ProviderID      int    `json:"provider_id"`
		ProviderName    string `json:"provider_name"`
		LogoPath        string `json:"logo_path"`
		DisplayPriority int    `json:"display_priority"`
	} `json:"results"`
}

// FetchRegionalShelves fetches cached India regional & streaming-provider rails in parallel.
func (c *Client) FetchRegionalShelves(ctx context.Context) ([]model.Shelf, []model.ProviderSummary) {
	if !c.Enabled() {
		return nil, nil
	}

	c.mu.RLock()
	if len(c.regionalShelves) > 0 && time.Now().Before(c.regionalExpiresAt) {
		shelves := make([]model.Shelf, len(c.regionalShelves))
		copy(shelves, c.regionalShelves)
		providers := make([]model.ProviderSummary, len(c.regionalProviders))
		copy(providers, c.regionalProviders)
		c.mu.RUnlock()
		return shelves, providers
	}
	c.mu.RUnlock()

	results := make([]model.Shelf, len(regionalSpecs))
	var providers []model.ProviderSummary
	var wg sync.WaitGroup

	for i, spec := range regionalSpecs {
		wg.Add(1)
		go func(idx int, s regionalShelfSpec) {
			defer wg.Done()
			titles := c.fetchDiscoverMovies(ctx, s.params, 12)
			if len(titles) == 0 {
				return
			}
			results[idx] = model.Shelf{
				ID:     s.id,
				Title:  s.title,
				Kind:   s.kind,
				Reason: s.reason,
				Titles: titles,
			}
		}(i, spec)
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		providers = c.fetchIndiaProviders(ctx)
	}()

	wg.Wait()

	shelves := make([]model.Shelf, 0, len(results))
	for _, shelf := range results {
		if len(shelf.Titles) > 0 {
			shelves = append(shelves, shelf)
		}
	}

	c.mu.Lock()
	c.regionalShelves = shelves
	c.regionalProviders = providers
	c.regionalExpiresAt = time.Now().Add(c.ttl)
	c.mu.Unlock()

	return shelves, providers
}

func (c *Client) fetchDiscoverMovies(ctx context.Context, params url.Values, limit int) []model.MediaTitle {
	resp, err := c.doGET(ctx, "/discover/movie", params)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	var payload listResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil
	}

	out := make([]model.MediaTitle, 0, min(limit, len(payload.Results)))
	for _, item := range payload.Results {
		title := strings.TrimSpace(item.Title)
		if title == "" || item.PosterPath == "" || item.BackdropPath == "" {
			continue
		}
		year := 0
		if len(item.ReleaseDate) >= 4 {
			year, _ = strconv.Atoi(item.ReleaseDate[:4])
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
			genres = []string{"Movie"}
		}

		imgSet := c.resolver.BuildTMDBSet(item.PosterPath, item.BackdropPath, "")
		out = append(out, model.MediaTitle{
			ID:          "movie-" + strconv.Itoa(item.ID),
			TMDBID:      item.ID,
			Title:       title,
			Kind:        model.KindMovie,
			Year:        year,
			ReleaseDate: item.ReleaseDate,
			Genres:      genres,
			Synopsis:    strings.TrimSpace(item.Overview),
			Artwork:     imgSet.Hero,
			Backdrop:    imgSet.Hero,
			Poster:      imgSet.Poster,
			VoteAverage: item.VoteAverage,
			VoteCount:   item.VoteCount,
			Popularity:  item.Popularity,
			Source:      "tmdb",
			Images:      imgSet,
		})
		if len(out) == limit {
			break
		}
	}
	return out
}

func (c *Client) fetchIndiaProviders(ctx context.Context) []model.ProviderSummary {
	q := url.Values{
		"language":     {"en-US"},
		"watch_region": {"IN"},
	}
	resp, err := c.doGET(ctx, "/watch/providers/movie", q)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	var payload providerListResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil
	}

	// Highlight major streaming platforms available in India with proxied w154 logos.
	wanted := map[int]string{
		8: "provider-netflix", 119: "provider-prime", 350: "provider-apple",
		122: "provider-hotstar", 2336: "provider-hotstar", 237: "provider-sonyliv",
		220: "provider-jiocinema", 232: "provider-zee5",
	}

	out := make([]model.ProviderSummary, 0, 8)
	seen := make(map[string]bool)
	for _, p := range payload.Results {
		targetShelf, ok := wanted[p.ProviderID]
		if !ok || seen[p.ProviderName] {
			continue
		}
		seen[p.ProviderName] = true
		out = append(out, model.ProviderSummary{
			ID:   targetShelf,
			Name: p.ProviderName,
			Logo: c.resolver.TMDBURL(images.SizeProviderLogo, p.LogoPath),
		})
		if len(out) == 8 {
			break
		}
	}
	return out
}
