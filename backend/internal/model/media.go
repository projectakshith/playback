package model

// MediaKind identifies whether a title is a movie or series.
type MediaKind string

const (
	KindMovie  MediaKind = "movie"
	KindSeries MediaKind = "series"
)

// Logo describes a title treatment logo image.
type Logo struct {
	Src    string `json:"src"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// ImageSet maps every UI slot to its sized URL (proxied or direct).
type ImageSet struct {
	Poster       string `json:"poster,omitempty"`
	PosterSmall  string `json:"posterSmall,omitempty"`
	PosterTiny   string `json:"posterTiny,omitempty"`
	Backdrop     string `json:"backdrop,omitempty"`
	Hero         string `json:"hero,omitempty"`
	HeroOriginal string `json:"heroOriginal,omitempty"`
	Logo         string `json:"logo,omitempty"`
	LogoInline   string `json:"logoInline,omitempty"`
	LogoSmall    string `json:"logoSmall,omitempty"`
	ProviderLogo string `json:"providerLogo,omitempty"`
	Profile      string `json:"profile,omitempty"`
	ProfileSmall string `json:"profileSmall,omitempty"`
	EpisodeStill string `json:"episodeStill,omitempty"`
}

// MediaTitle matches the frontend catalog shape and adds ranking/image metadata.
type MediaTitle struct {
	ID                string    `json:"id"`
	TMDBID            int       `json:"tmdbId,omitempty"`
	Title             string    `json:"title"`
	Kind              MediaKind `json:"kind"`
	Year              int       `json:"year"`
	ReleaseDate       string    `json:"releaseDate,omitempty"`
	Duration          string    `json:"duration,omitempty"`
	Genres            []string  `json:"genres"`
	Synopsis          string    `json:"synopsis"`
	Artwork           string    `json:"artwork"`
	Backdrop          string    `json:"backdrop,omitempty"`
	TransitionArtwork string    `json:"transitionArtwork,omitempty"`
	Poster            string    `json:"poster,omitempty"`
	Logo              *Logo     `json:"logo,omitempty"`
	ArtworkPosition   string    `json:"artworkPosition,omitempty"`
	VoteAverage       float64   `json:"voteAverage,omitempty"`
	VoteCount         int       `json:"voteCount,omitempty"`
	Popularity        float64   `json:"popularity,omitempty"`
	Score             float64   `json:"score,omitempty"`
	Source            string    `json:"source,omitempty"`
	Images            ImageSet  `json:"images,omitempty"`
}

// Shelf represents a home or feed rail.
type Shelf struct {
	ID     string       `json:"id"`
	Title  string       `json:"title"`
	Kind   string       `json:"kind,omitempty"`
	Href   string       `json:"href,omitempty"`
	Reason string       `json:"reason,omitempty"`
	Titles []MediaTitle `json:"titles"`
}

// ProviderSummary is a lightweight display-only catalog provider pill.
type ProviderSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Logo string `json:"logo,omitempty"`
}

// HomeResponse matches /api/app/home → {hero, continue, top, providers, feed}.
type HomeResponse struct {
	Seed      string            `json:"seed"`
	Source    string            `json:"source"`
	Proxied   bool              `json:"proxied"`
	Hero      []MediaTitle      `json:"hero"`
	Continue  []MediaTitle      `json:"continue"`
	Top       []MediaTitle      `json:"top"`
	Providers []ProviderSummary `json:"providers"`
	Feed      []Shelf           `json:"feed"`
}

// FeedResponse is returned by /api/feed with cursor pagination and seen dedupe.
type FeedResponse struct {
	Seed       string  `json:"seed"`
	Source     string  `json:"source"`
	Cursor     int     `json:"cursor"`
	NextCursor *int    `json:"nextCursor"`
	Shelves    []Shelf `json:"shelves"`
}

// TitleDetailResponse wraps a title with rich metadata and related recommendations.
type TitleDetailResponse struct {
	Title   MediaTitle    `json:"title"`
	Details *TitleDetails `json:"details,omitempty"`
	Related []MediaTitle  `json:"related"`
	Source  string        `json:"source"`
}

// HubResponse powers the immersive Movies, TV Shows, and Anime pages (plus genre sub-hubs).
type HubResponse struct {
	Section string       `json:"section"`
	Genre   string       `json:"genre,omitempty"`
	Source  string       `json:"source"`
	Genres  []string     `json:"genres"`
	Hero    []MediaTitle `json:"hero"`
	Shelves []Shelf      `json:"shelves"`
}
