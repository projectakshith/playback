package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/images"
	"github.com/playback/backend/internal/model"
)

var apiBases = []string{
	"https://api.themoviedb.org/3",
	"https://api.tmdb.org/3",
}

// Client fetches trending/popular catalog metadata server-side so TMDB keys never leak to browsers.
type Client struct {
	readToken string
	apiKey    string
	resolver  *images.Resolver
	http      *http.Client
	ttl       time.Duration

	mu                sync.RWMutex
	cached            []model.MediaTitle
	expiresAt         time.Time
	detailCache       map[string]cachedDetail
	seasonCache       map[string]cachedSeason
	externalCache     map[string]cachedExternal
	personCache       map[int]cachedPerson
	searchCache       map[string]cachedSearch
	logoCache         map[string]cachedLogo
	hubCache          map[string]cachedHub
	regionalShelves   []model.Shelf
	regionalProviders []model.ProviderSummary
	regionalExpiresAt time.Time
}

type cachedHub struct {
	data      *model.HubResponse
	expiresAt time.Time
}

type cachedDetail struct {
	data      *model.TitleDetailResponse
	expiresAt time.Time
}

type cachedSeason struct {
	data      []model.EpisodeSummary
	expiresAt time.Time
}

type cachedExternal struct {
	imdbID    string
	expiresAt time.Time
}

type cachedPerson struct {
	data      *model.PersonDetail
	expiresAt time.Time
}

type cachedSearch struct {
	data      []model.MediaTitle
	expiresAt time.Time
}

type cachedLogo struct {
	logo      *model.Logo
	filePath  string
	expiresAt time.Time
}

func NewClient(readToken, apiKey string, resolver *images.Resolver, ttl time.Duration) *Client {
	return &Client{
		readToken:     readToken,
		apiKey:        apiKey,
		resolver:      resolver,
		http:          &http.Client{Timeout: 10 * time.Second},
		ttl:           ttl,
		detailCache:   make(map[string]cachedDetail),
		seasonCache:   make(map[string]cachedSeason),
		externalCache: make(map[string]cachedExternal),
		personCache:   make(map[int]cachedPerson),
		searchCache:   make(map[string]cachedSearch),
		logoCache:     make(map[string]cachedLogo),
		hubCache:      make(map[string]cachedHub),
	}
}

func (c *Client) Enabled() bool {
	return c.readToken != "" || c.apiKey != ""
}

type listResponse struct {
	Results []listItem `json:"results"`
}

type listItem struct {
	ID               int     `json:"id"`
	MediaType        string  `json:"media_type"`
	Title            string  `json:"title"`
	Name             string  `json:"name"`
	OriginalLanguage string  `json:"original_language"`
	Overview         string  `json:"overview"`
	PosterPath       string  `json:"poster_path"`
	BackdropPath     string  `json:"backdrop_path"`
	ReleaseDate      string  `json:"release_date"`
	FirstAirDate     string  `json:"first_air_date"`
	GenreIDs         []int   `json:"genre_ids"`
	VoteAverage      float64 `json:"vote_average"`
	VoteCount        int     `json:"vote_count"`
	Popularity       float64 `json:"popularity"`
}

var genreNames = map[int]string{
	28: "Action", 12: "Adventure", 16: "Animation", 35: "Comedy",
	80: "Crime", 99: "Documentary", 18: "Drama", 10751: "Family",
	14: "Fantasy", 36: "History", 27: "Horror", 9648: "Mystery",
	10749: "Romance", 878: "Sci-fi", 53: "Thriller", 10759: "Action",
	10765: "Sci-fi",
}

// FetchCatalog returns cached trending movies + series mapped into Playback's image-slot model.
func (c *Client) FetchCatalog(ctx context.Context) ([]model.MediaTitle, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("tmdb credentials not configured")
	}

	c.mu.RLock()
	if len(c.cached) > 0 && time.Now().Before(c.expiresAt) {
		out := make([]model.MediaTitle, len(c.cached))
		copy(out, c.cached)
		c.mu.RUnlock()
		return out, nil
	}
	c.mu.RUnlock()

	movies, err := c.fetchTrending(ctx, "movie")
	if err != nil {
		return nil, err
	}
	shows, err := c.fetchTrending(ctx, "tv")
	if err != nil {
		return nil, err
	}

	combined := append(movies, shows...)
	c.attachHeroLogos(ctx, combined, 12)

	c.mu.Lock()
	c.cached = combined
	c.expiresAt = time.Now().Add(c.ttl)
	c.mu.Unlock()

	out := make([]model.MediaTitle, len(combined))
	copy(out, combined)
	return out, nil
}

func (c *Client) doGET(ctx context.Context, path string, extra url.Values) (*http.Response, error) {
	var lastErr error
	for _, base := range apiBases {
		parsed, _ := url.Parse(base + path)
		q := url.Values{}
		for k, vals := range extra {
			for _, v := range vals {
				q.Add(k, v)
			}
		}
		if c.readToken == "" && c.apiKey != "" {
			q.Set("api_key", c.apiKey)
		}
		parsed.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("tmdb build request %s: %w", path, err)
		}
		req.Header.Set("Accept", "application/json")
		if c.readToken != "" {
			req.Header.Set("Authorization", "Bearer "+c.readToken)
		}

		resp, err := c.http.Do(req)
		if err != nil {
			// Strip query params so api_key is never logged.
			lastErr = fmt.Errorf("tmdb request %s%s failed", base, path)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("tmdb %s returned status %d", path, resp.StatusCode)
		}
		return resp, nil
	}
	return nil, lastErr
}

func (c *Client) fetchTrending(ctx context.Context, kind string) ([]model.MediaTitle, error) {
	q := url.Values{"language": {"en-US"}}
	resp, err := c.doGET(ctx, fmt.Sprintf("/trending/%s/week", kind), q)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var payload listResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	mediaKind := model.KindMovie
	prefix := "movie"
	if kind == "tv" {
		mediaKind = model.KindSeries
		prefix = "tv"
	}

	out := make([]model.MediaTitle, 0, len(payload.Results))
	for _, item := range payload.Results {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			title = strings.TrimSpace(item.Name)
		}
		if title == "" || item.PosterPath == "" || item.BackdropPath == "" {
			continue
		}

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
			genres = []string{"Drama"}
		}

		imgSet := c.resolver.BuildTMDBSet(item.PosterPath, item.BackdropPath, "")
		out = append(out, model.MediaTitle{
			ID:          fmt.Sprintf("%s-%d", prefix, item.ID),
			TMDBID:      item.ID,
			Title:       title,
			Kind:        mediaKind,
			Year:        year,
			ReleaseDate: release,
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
	}

	return out, nil
}
