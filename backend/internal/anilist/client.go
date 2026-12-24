package anilist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/images"
	"github.com/playback/backend/internal/model"
)

const endpoint = "https://graphql.anilist.co"

var htmlTagPattern = regexp.MustCompile(`<[^>]+>`)

// Client fetches trending anime from AniList GraphQL with in-memory TTL caching.
type Client struct {
	resolver *images.Resolver
	http     *http.Client
	ttl      time.Duration

	mu        sync.RWMutex
	cached    []model.MediaTitle
	expiresAt time.Time
	hubCache  map[string]cachedAnimeHub
}

type cachedAnimeHub struct {
	data      *model.HubResponse
	expiresAt time.Time
}

func NewClient(resolver *images.Resolver, ttl time.Duration) *Client {
	return &Client{
		resolver: resolver,
		http:     &http.Client{Timeout: 8 * time.Second},
		ttl:      ttl,
		hubCache: make(map[string]cachedAnimeHub),
	}
}

type animeMedia struct {
	ID           int      `json:"id"`
	SeasonYear   int      `json:"seasonYear"`
	Episodes     int      `json:"episodes"`
	AverageScore int      `json:"averageScore"`
	Popularity   int      `json:"popularity"`
	Genres       []string `json:"genres"`
	Description  string   `json:"description"`
	BannerImage  string   `json:"bannerImage"`
	Title        struct {
		English string `json:"english"`
		Romaji  string `json:"romaji"`
	} `json:"title"`
	CoverImage struct {
		ExtraLarge string `json:"extraLarge"`
		Large      string `json:"large"`
	} `json:"coverImage"`
}

type graphQLResponse struct {
	Data struct {
		Page struct {
			Media []animeMedia `json:"media"`
		} `json:"Page"`
	} `json:"data"`
}

type byIDResponse struct {
	Data struct {
		Media *animeMedia `json:"Media"`
	} `json:"data"`
}

const trendingQuery = `
query {
  Page(page: 1, perPage: 24) {
    media(type: ANIME, sort: TRENDING_DESC, isAdult: false) {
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

// FetchTrending returns trending anime mapped to Playback's MediaTitle shape with proxied AniList images.
func (c *Client) FetchTrending(ctx context.Context) ([]model.MediaTitle, error) {
	c.mu.RLock()
	if len(c.cached) > 0 && time.Now().Before(c.expiresAt) {
		out := make([]model.MediaTitle, len(c.cached))
		copy(out, c.cached)
		c.mu.RUnlock()
		return out, nil
	}
	c.mu.RUnlock()

	body, err := json.Marshal(map[string]string{"query": trendingQuery})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("anilist returned status %d", resp.StatusCode)
	}

	var payload graphQLResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	out := make([]model.MediaTitle, 0, len(payload.Data.Page.Media))
	for _, item := range payload.Data.Page.Media {
		if mapped, ok := c.mapMedia(item); ok {
			out = append(out, mapped)
		}
	}

	c.mu.Lock()
	c.cached = out
	c.expiresAt = time.Now().Add(c.ttl)
	c.mu.Unlock()

	copyOut := make([]model.MediaTitle, len(out))
	copy(copyOut, out)
	return copyOut, nil
}

func (c *Client) mapMedia(item animeMedia) (model.MediaTitle, bool) {
	title := strings.TrimSpace(item.Title.English)
	if title == "" {
		title = strings.TrimSpace(item.Title.Romaji)
	}
	if title == "" {
		return model.MediaTitle{}, false
	}

	rawCover := item.CoverImage.ExtraLarge
	if rawCover == "" {
		rawCover = item.CoverImage.Large
	}
	cover := c.resolver.AniListURL(rawCover)
	banner := c.resolver.AniListURL(item.BannerImage)
	if cover == "" && banner == "" {
		return model.MediaTitle{}, false
	}
	if banner == "" {
		banner = cover
	}
	if cover == "" {
		cover = banner
	}

	genres := item.Genres
	if len(genres) > 2 {
		genres = genres[:2]
	}
	if len(genres) == 0 {
		genres = []string{"Anime"}
	}

	synopsis := strings.TrimSpace(htmlTagPattern.ReplaceAllString(item.Description, ""))
	duration := ""
	if item.Episodes > 0 {
		duration = fmt.Sprintf("%d eps", item.Episodes)
	}

	return model.MediaTitle{
		ID:          fmt.Sprintf("anime-%d", item.ID),
		Title:       title,
		Kind:        model.KindSeries,
		Year:        item.SeasonYear,
		Duration:    duration,
		Genres:      genres,
		Synopsis:    synopsis,
		Artwork:     banner,
		Backdrop:    banner,
		Poster:      cover,
		VoteAverage: float64(item.AverageScore) / 10.0,
		Popularity:  float64(item.Popularity),
		Source:      "anilist",
		Images: model.ImageSet{
			Poster:       cover,
			PosterSmall:  cover,
			PosterTiny:   cover,
			Backdrop:     banner,
			Hero:         banner,
			HeroOriginal: banner,
		},
	}, true
}

const byIDQuery = `
query ($id: Int) {
  Media(id: $id, type: ANIME) {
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
}`

// FetchByID loads a single anime from AniList by AniList id.
func (c *Client) FetchByID(ctx context.Context, id int) (*model.MediaTitle, error) {
	body, err := json.Marshal(map[string]any{"query": byIDQuery, "variables": map[string]int{"id": id}})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("anilist returned status %d", resp.StatusCode)
	}
	var payload byIDResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Data.Media == nil {
		return nil, fmt.Errorf("anime not found")
	}
	mapped, ok := c.mapMedia(*payload.Data.Media)
	if !ok {
		return nil, fmt.Errorf("anime has no artwork")
	}
	return &mapped, nil
}
