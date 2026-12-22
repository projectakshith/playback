package images

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/playback/backend/internal/model"
)

const (
	tmdbBase    = "https://image.tmdb.org/t/p"
	anilistHost = "s4.anilist.co"
)

// Slot sizes matching the reference image specification.
const (
	SizePosterTiny   = "w92"
	SizePosterSmall  = "w185"
	SizePosterCard   = "w342"
	SizeLogoSmall    = "w154"
	SizeLogoInline   = "w300"
	SizeLogo         = "w500"
	SizeProviderLogo = "w154"
	SizeProfileSmall = "w185"
	SizeProfileMid   = "w300"
	SizeProfile      = "h632"
	SizeBackdropCard = "w780"
	SizeEpisodeStill = "w780"
	SizeHero         = "w1280"
	SizeOriginal     = "original"
)

var (
	allowedSizes = map[string]bool{
		"w92": true, "w154": true, "w185": true, "w300": true,
		"w342": true, "w500": true, "h632": true, "w780": true,
		"w1280": true, "original": true,
	}
	safeFilePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,120}\.(jpg|jpeg|png|webp|avif)$`)
	safeAniListPath = regexp.MustCompile(`^/file/anilistcdn/media/anime/(banner|cover)/[A-Za-z0-9/_-]+\.(jpg|jpeg|png|webp)$`)
)

// Resolver builds direct or backend-proxied image URLs per UI slot.
type Resolver struct {
	ProxyEnabled bool
	BaseURL      string
	Client       *http.Client
	cache        *imageCache
}

func NewResolver(proxyEnabled bool, baseURL string) *Resolver {
	return &Resolver{
		ProxyEnabled: proxyEnabled,
		BaseURL:      strings.TrimRight(baseURL, "/"),
		Client:       &http.Client{Timeout: 10 * time.Second},
		cache:        newImageCache(defaultCacheMaxBytes),
	}
}

// TMDBURL returns either the proxied URL or direct TMDB CDN URL for a slot size.
func (r *Resolver) TMDBURL(size, filePath string) string {
	file := strings.TrimPrefix(strings.TrimSpace(filePath), "/")
	if file == "" || !allowedSizes[size] || !safeFilePattern.MatchString(file) {
		return ""
	}
	if r.ProxyEnabled {
		return fmt.Sprintf("%s/api/images/tmdb/%s/%s", r.BaseURL, size, file)
	}
	return fmt.Sprintf("%s/%s/%s", tmdbBase, size, file)
}

// AniListURL returns either the proxied URL or direct AniList banner/cover URL.
func (r *Resolver) AniListURL(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Scheme != "https" || parsed.Host != anilistHost || !safeAniListPath.MatchString(parsed.Path) {
		return ""
	}
	if r.ProxyEnabled {
		return fmt.Sprintf("%s/api/images/anilist?url=%s", r.BaseURL, url.QueryEscape(parsed.String()))
	}
	return parsed.String()
}

// BuildTMDBSet populates crisp Retina-friendly URLs for every UI slot.
func (r *Resolver) BuildTMDBSet(posterPath, backdropPath, logoPath string) model.ImageSet {
	set := model.ImageSet{}
	if posterPath != "" {
		set.Poster = r.TMDBURL(SizeLogo, posterPath) // w500 for crisp Retina poster cards
		set.PosterSmall = r.TMDBURL(SizePosterCard, posterPath)
		set.PosterTiny = r.TMDBURL(SizePosterSmall, posterPath)
	}
	if backdropPath != "" {
		set.Backdrop = r.TMDBURL(SizeBackdropCard, backdropPath) // w780 exact 2x Retina for landscape cards
		set.Hero = r.TMDBURL(SizeHero, backdropPath)             // w1280 sharp & fast on slow networks
		set.HeroOriginal = r.TMDBURL(SizeOriginal, backdropPath)
		set.EpisodeStill = r.TMDBURL(SizeEpisodeStill, backdropPath)
	}
	if logoPath != "" {
		set.Logo = r.TMDBURL(SizeLogo, logoPath) // w500 avoids multi-MB original PNG logos
		set.LogoInline = r.TMDBURL(SizeLogoInline, logoPath)
		set.LogoSmall = r.TMDBURL(SizeLogoSmall, logoPath)
	}
	return set
}

// BuildLocalSet mirrors the slot contract for local /artwork assets when TMDB isn't configured.
func (r *Resolver) BuildLocalSet(poster, backdrop, hero, logo string) model.ImageSet {
	return model.ImageSet{
		Poster:       poster,
		PosterSmall:  poster,
		PosterTiny:   poster,
		Backdrop:     backdrop,
		Hero:         hero,
		HeroOriginal: hero,
		Logo:         logo,
		LogoInline:   logo,
		LogoSmall:    logo,
		EpisodeStill: backdrop,
	}
}
