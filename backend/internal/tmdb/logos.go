package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"sync"

	"github.com/playback/backend/internal/images"
	"github.com/playback/backend/internal/model"
)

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

// attachHeroLogos enriches up to limit movies with proxied TMDB PNG title logos (w500).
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
			logo, path := c.fetchBestLogo(ctx, "movie", items[i].TMDBID)
			if logo == nil {
				return
			}
			items[i].Logo = logo
			items[i].Images.Logo = c.resolver.TMDBURL(images.SizeOriginal, path)
			items[i].Images.LogoInline = c.resolver.TMDBURL(images.SizeLogo, path)
			items[i].Images.LogoSmall = c.resolver.TMDBURL(images.SizeLogoInline, path)
		}(idx)
	}
	wg.Wait()
}

func (c *Client) fetchBestLogo(ctx context.Context, kind string, id int) (*model.Logo, string) {
	q := url.Values{"include_image_language": {"en,null"}}
	resp, err := c.doGET(ctx, fmt.Sprintf("/%s/%d/images", kind, id), q)
	if err != nil {
		return nil, ""
	}
	defer resp.Body.Close()

	var payload imagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil || len(payload.Logos) == 0 {
		return nil, ""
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
		return &model.Logo{Src: src, Width: w, Height: h}, asset.FilePath
	}

	return nil, ""
}
