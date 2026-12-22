package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"sync"
	"time"

	"github.com/playback/backend/internal/images"
	"github.com/playback/backend/internal/model"
)

const emptyLogoTTL = 2 * time.Minute

type imagesResponse struct {
	Logos []logoAsset `json:"logos"`
}

type logoAsset struct {
	FilePath    string  `json:"file_path"`
	ISO6391     string  `json:"iso_639_1"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	VoteAverage float64 `json:"vote_average"`
	AspectRatio float64 `json:"aspect_ratio"`
}

// AttachLogos enriches any movie or series item missing a logo using cached full-resolution TMDB PNG logos.
func (c *Client) AttachLogos(ctx context.Context, items []model.MediaTitle) {
	if !c.Enabled() || len(items) == 0 {
		return
	}

	var wg sync.WaitGroup
	for i := range items {
		if items[i].Logo != nil || items[i].TMDBID <= 0 {
			continue
		}
		mediaKind := "movie"
		if items[i].Kind == model.KindSeries {
			mediaKind = "tv"
		}
		wg.Add(1)
		go func(idx int, kind string, tmdbID int) {
			defer wg.Done()
			logo, path := c.fetchBestLogoCached(ctx, kind, tmdbID)
			if logo == nil {
				return
			}
			c.applyLogo(&items[idx], logo, path)
		}(i, mediaKind, items[i].TMDBID)
	}
	wg.Wait()
}

// attachHeroLogos warms logo cache for up to limit trending movies.
func (c *Client) attachHeroLogos(ctx context.Context, items []model.MediaTitle, limit int) {
	targets := make([]int, 0, limit)
	for i := range items {
		if items[i].Kind == model.KindMovie && items[i].TMDBID > 0 {
			targets = append(targets, i)
			if len(targets) == limit {
				break
			}
		}
	}

	var wg sync.WaitGroup
	for _, idx := range targets {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			logo, path := c.fetchBestLogoCached(ctx, "movie", items[i].TMDBID)
			if logo == nil {
				return
			}
			c.applyLogo(&items[i], logo, path)
		}(idx)
	}
	wg.Wait()
}

func (c *Client) applyLogo(item *model.MediaTitle, logo *model.Logo, path string) {
	item.Logo = logo
	item.Images.Logo = c.resolver.TMDBURL(images.SizeOriginal, path)
	item.Images.LogoInline = c.resolver.TMDBURL(images.SizeLogo, path)
	item.Images.LogoSmall = c.resolver.TMDBURL(images.SizeLogoInline, path)
}

func (c *Client) fetchBestLogoCached(ctx context.Context, kind string, id int) (*model.Logo, string) {
	key := fmt.Sprintf("%s-%d", kind, id)
	now := time.Now()

	c.mu.RLock()
	entry, ok := c.logoCache[key]
	c.mu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		return entry.logo, entry.filePath
	}

	logo, path, fetched := c.fetchBestLogo(ctx, kind, id)
	if !fetched {
		// Transient HTTP or decode error: don't cache so the next request retries.
		return nil, ""
	}

	ttl := c.ttl
	if logo == nil {
		ttl = emptyLogoTTL
	}
	c.mu.Lock()
	c.logoCache[key] = cachedLogo{
		logo:      logo,
		filePath:  path,
		expiresAt: now.Add(ttl),
	}
	c.mu.Unlock()

	return logo, path
}

func (c *Client) fetchBestLogo(ctx context.Context, kind string, id int) (*model.Logo, string, bool) {
	q := url.Values{"include_image_language": {"en,null"}}
	resp, err := c.doGET(ctx, fmt.Sprintf("/%s/%d/images", kind, id), q)
	if err != nil {
		return nil, "", false
	}
	defer resp.Body.Close()

	var payload imagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, "", false
	}
	if len(payload.Logos) == 0 {
		return nil, "", true
	}

	// Prefer English high-rated wide logos that look great centered over backdrops.
	sort.SliceStable(payload.Logos, func(i, j int) bool {
		a, b := payload.Logos[i], payload.Logos[j]
		aEn, bEn := a.ISO6391 == "en", b.ISO6391 == "en"
		if aEn != bEn {
			return aEn
		}
		return a.VoteAverage > b.VoteAverage
	})

	for _, asset := range payload.Logos {
		src := c.resolver.TMDBURL(images.SizeOriginal, asset.FilePath)
		if src == "" {
			continue
		}
		w, h := asset.Width, asset.Height
		if w <= 0 || h <= 0 {
			w, h = 500, 180
		}
		return &model.Logo{Src: src, Width: w, Height: h}, asset.FilePath, true
	}

	return nil, "", true
}
