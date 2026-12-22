package model

// CastMember represents a credited actor on a title.
type CastMember struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Character string `json:"character,omitempty"`
	Profile   string `json:"profile,omitempty"`
	Order     int    `json:"order"`
}

// CrewMember represents a key behind-the-scenes credit (director, writer, creator).
type CrewMember struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Job     string `json:"job"`
	Profile string `json:"profile,omitempty"`
}

// VideoItem represents a trailer or teaser video (e.g. YouTube).
type VideoItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Site     string `json:"site"`
	Key      string `json:"key"`
	Type     string `json:"type"`
	Official bool   `json:"official"`
}

// MediaGallery groups backdrops, posters, and videos for the Media section.
type MediaGallery struct {
	Videos    []VideoItem `json:"videos"`
	Backdrops []string    `json:"backdrops"`
	Posters   []string    `json:"posters"`
}

// ExternalLinks holds public social/IMDb/homepage links.
type ExternalLinks struct {
	Homepage  string `json:"homepage,omitempty"`
	IMDbID    string `json:"imdbId,omitempty"`
	Instagram string `json:"instagram,omitempty"`
	Twitter   string `json:"twitter,omitempty"`
	Wikidata  string `json:"wikidataId,omitempty"`
}

// WatchProvider represents a streaming/rent/buy service badge.
type WatchProvider struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Logo string `json:"logo,omitempty"`
}

// SeasonSummary describes one season of a series for the season picker.
type SeasonSummary struct {
	SeasonNumber int    `json:"seasonNumber"`
	Name         string `json:"name"`
	EpisodeCount int    `json:"episodeCount"`
	AirDate      string `json:"airDate,omitempty"`
	Poster       string `json:"poster,omitempty"`
	Overview     string `json:"overview,omitempty"`
}

// EpisodeSummary describes one episode inside a season.
type EpisodeSummary struct {
	EpisodeNumber  int     `json:"episodeNumber"`
	SeasonNumber   int     `json:"seasonNumber"`
	Name           string  `json:"name"`
	Overview       string  `json:"overview,omitempty"`
	Still          string  `json:"still,omitempty"`
	AirDate        string  `json:"airDate,omitempty"`
	RuntimeMinutes int     `json:"runtimeMinutes,omitempty"`
	VoteAverage    float64 `json:"voteAverage,omitempty"`
}

// TitleDetails holds rich TMDB metadata fetched server-side per title.
type TitleDetails struct {
	Tagline          string          `json:"tagline,omitempty"`
	Status           string          `json:"status,omitempty"`
	Certification    string          `json:"certification,omitempty"`
	OriginalLanguage string          `json:"originalLanguage,omitempty"`
	Budget           int64           `json:"budget,omitempty"`
	Revenue          int64           `json:"revenue,omitempty"`
	RuntimeMinutes   int             `json:"runtimeMinutes,omitempty"`
	Seasons          int             `json:"seasons,omitempty"`
	Episodes         int             `json:"episodes,omitempty"`
	SeasonList       []SeasonSummary `json:"seasonList,omitempty"`
	Studios          []string        `json:"studios,omitempty"`
	Keywords         []string        `json:"keywords,omitempty"`
	Crew             []CrewMember    `json:"crew,omitempty"`
	Cast             []CastMember    `json:"cast,omitempty"`
	Media            MediaGallery    `json:"media"`
	Providers        []WatchProvider `json:"providers,omitempty"`
	Links            ExternalLinks   `json:"links,omitempty"`
}

// PersonCredit represents one acting/crew credit in a person's filmography.
type PersonCredit struct {
	ID          string  `json:"id"`
	TMDBID      int     `json:"tmdbId"`
	Kind        string  `json:"kind"`
	Title       string  `json:"title"`
	Character   string  `json:"character,omitempty"`
	Department  string  `json:"department,omitempty"`
	Job         string  `json:"job,omitempty"`
	Year        int     `json:"year,omitempty"`
	ReleaseDate string  `json:"releaseDate,omitempty"`
	EpisodeCnt  int     `json:"episodeCount,omitempty"`
	Poster      string  `json:"poster,omitempty"`
	Popularity  float64 `json:"popularity,omitempty"`
	VoteCount   int     `json:"voteCount,omitempty"`
}

// PersonDetail powers the /person/[id] profile and filmography page.
type PersonDetail struct {
	ID           int            `json:"id"`
	Name         string         `json:"name"`
	Biography    string         `json:"biography,omitempty"`
	KnownForDept string         `json:"knownForDepartment,omitempty"`
	Birthday     string         `json:"birthday,omitempty"`
	Deathday     string         `json:"deathday,omitempty"`
	PlaceOfBirth string         `json:"placeOfBirth,omitempty"`
	Profile      string         `json:"profile,omitempty"`
	CreditCount  int            `json:"creditCount"`
	KnownFor     []PersonCredit `json:"knownFor"`
	Credits      []PersonCredit `json:"credits"`
	Links        ExternalLinks  `json:"links,omitempty"`
}
