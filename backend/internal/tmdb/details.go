package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/playback/backend/internal/images"
	"github.com/playback/backend/internal/model"
)

const detailTTL = 24 * time.Hour

type rawTitleDetail struct {
	ID               int    `json:"id"`
	Title            string `json:"title"`
	Name             string `json:"name"`
	Tagline          string `json:"tagline"`
	Overview         string `json:"overview"`
	Status           string `json:"status"`
	Homepage         string `json:"homepage"`
	OriginalLanguage string `json:"original_language"`
	Budget           int64  `json:"budget"`
	Revenue          int64  `json:"revenue"`
	Runtime          int    `json:"runtime"`
	EpisodeRunTime   []int  `json:"episode_run_time"`
	NumberOfSeasons  int    `json:"number_of_seasons"`
	NumberOfEpisodes int    `json:"number_of_episodes"`
	Seasons          []struct {
		SeasonNumber int    `json:"season_number"`
		Name         string `json:"name"`
		EpisodeCount int    `json:"episode_count"`
		AirDate      string `json:"air_date"`
		PosterPath   string `json:"poster_path"`
		Overview     string `json:"overview"`
	} `json:"seasons"`
	ReleaseDate         string   `json:"release_date"`
	FirstAirDate        string   `json:"first_air_date"`
	PosterPath          string   `json:"poster_path"`
	BackdropPath        string   `json:"backdrop_path"`
	VoteAverage         float64  `json:"vote_average"`
	VoteCount           int      `json:"vote_count"`
	Popularity          float64  `json:"popularity"`
	Genres              []rawTag `json:"genres"`
	ProductionCompanies []rawTag `json:"production_companies"`
	CreatedBy           []struct {
		ID          int    `json:"id"`
		Name        string `json:"name"`
		ProfilePath string `json:"profile_path"`
	} `json:"created_by"`
	Credits struct {
		Cast []struct {
			ID          int    `json:"id"`
			Name        string `json:"name"`
			Character   string `json:"character"`
			ProfilePath string `json:"profile_path"`
			Order       int    `json:"order"`
		} `json:"cast"`
		Crew []struct {
			ID          int    `json:"id"`
			Name        string `json:"name"`
			Job         string `json:"job"`
			ProfilePath string `json:"profile_path"`
		} `json:"crew"`
	} `json:"credits"`
	Videos struct {
		Results []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Site     string `json:"site"`
			Key      string `json:"key"`
			Type     string `json:"type"`
			Official bool   `json:"official"`
		} `json:"results"`
	} `json:"videos"`
	Images struct {
		Backdrops []struct {
			FilePath    string  `json:"file_path"`
			VoteAverage float64 `json:"vote_average"`
		} `json:"backdrops"`
		Posters []struct {
			FilePath    string  `json:"file_path"`
			VoteAverage float64 `json:"vote_average"`
		} `json:"posters"`
		Logos []logoAsset `json:"logos"`
	} `json:"images"`
	Recommendations struct {
		Results []listItem `json:"results"`
	} `json:"recommendations"`
	ReleaseDates struct {
		Results []struct {
			ISO31661     string `json:"iso_3166_1"`
			ReleaseDates []struct {
				Certification string `json:"certification"`
			} `json:"release_dates"`
		} `json:"results"`
	} `json:"release_dates"`
	ContentRatings struct {
		Results []struct {
			ISO31661 string `json:"iso_3166_1"`
			Rating   string `json:"rating"`
		} `json:"results"`
	} `json:"content_ratings"`
	Keywords struct {
		Keywords []rawTag `json:"keywords"`
		Results  []rawTag `json:"results"`
	} `json:"keywords"`
	ExternalIDs struct {
		IMDbID      string `json:"imdb_id"`
		InstagramID string `json:"instagram_id"`
		TwitterID   string `json:"twitter_id"`
		WikidataID  string `json:"wikidata_id"`
	} `json:"external_ids"`
	WatchProviders struct {
		Results map[string]struct {
			Flatrate []struct {
				ProviderID   int    `json:"provider_id"`
				ProviderName string `json:"provider_name"`
				LogoPath     string `json:"logo_path"`
			} `json:"flatrate"`
		} `json:"results"`
	} `json:"watch/providers"`
}

type rawTag struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// FetchTitleDetail loads full metadata, credits, trailers, media, and recommendations server-side.
func (c *Client) FetchTitleDetail(ctx context.Context, kind string, tmdbID int) (*model.TitleDetailResponse, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("tmdb credentials not configured")
	}
	if kind != "movie" && kind != "tv" {
		return nil, fmt.Errorf("unsupported media kind %q", kind)
	}

	cacheKey := fmt.Sprintf("%s-%d", kind, tmdbID)
	c.mu.RLock()
	if hit, ok := c.detailCache[cacheKey]; ok && time.Now().Before(hit.expiresAt) {
		c.mu.RUnlock()
		return hit.data, nil
	}
	c.mu.RUnlock()

	q := url.Values{
		"language":               {"en-US"},
		"include_image_language": {"en,null"},
		"append_to_response":     {"credits,videos,images,recommendations,release_dates,content_ratings,external_ids,keywords,watch/providers"},
	}
	resp, err := c.doGET(ctx, fmt.Sprintf("/%s/%d", kind, tmdbID), q)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var raw rawTitleDetail
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	result := c.mapTitleDetail(ctx, kind, raw)

	c.mu.Lock()
	c.detailCache[cacheKey] = cachedDetail{data: result, expiresAt: time.Now().Add(detailTTL)}
	c.mu.Unlock()

	return result, nil
}

func (c *Client) mapTitleDetail(ctx context.Context, kind string, raw rawTitleDetail) *model.TitleDetailResponse {
	titleText := strings.TrimSpace(raw.Title)
	if titleText == "" {
		titleText = strings.TrimSpace(raw.Name)
	}
	release := raw.ReleaseDate
	if release == "" {
		release = raw.FirstAirDate
	}
	year := 0
	if len(release) >= 4 {
		year, _ = strconv.Atoi(release[:4])
	}

	genres := make([]string, 0, len(raw.Genres))
	for _, g := range raw.Genres {
		if g.Name != "" {
			genres = append(genres, g.Name)
		}
	}

	// Best English logo (original resolution).
	var logo *model.Logo
	logoPath := ""
	if len(raw.Images.Logos) > 0 {
		logos := raw.Images.Logos
		sort.SliceStable(logos, func(i, j int) bool {
			aEn, bEn := logos[i].ISO6391 == "en", logos[j].ISO6391 == "en"
			if aEn != bEn {
				return aEn
			}
			return logos[i].VoteAverage > logos[j].VoteAverage
		})
		for _, l := range logos {
			if src := c.resolver.TMDBURL(images.SizeOriginal, l.FilePath); src != "" {
				w, h := l.Width, l.Height
				if w <= 0 || h <= 0 {
					w, h = 500, 180
				}
				logo = &model.Logo{Src: src, Width: w, Height: h}
				logoPath = l.FilePath
				break
			}
		}
	}

	imgSet := c.resolver.BuildTMDBSet(raw.PosterPath, raw.BackdropPath, logoPath)
	runtime := raw.Runtime
	if runtime == 0 && len(raw.EpisodeRunTime) > 0 {
		runtime = raw.EpisodeRunTime[0]
	}

	durationText := ""
	if runtime > 0 {
		if runtime >= 60 {
			durationText = fmt.Sprintf("%dh %dm", runtime/60, runtime%60)
		} else {
			durationText = fmt.Sprintf("%dm", runtime)
		}
	} else if raw.NumberOfSeasons > 0 {
		if raw.NumberOfSeasons == 1 {
			durationText = "1 season"
		} else {
			durationText = fmt.Sprintf("%d seasons", raw.NumberOfSeasons)
		}
	}

	mediaKind := model.KindMovie
	if kind == "tv" {
		mediaKind = model.KindSeries
	}

	title := model.MediaTitle{
		ID:          fmt.Sprintf("%s-%d", kind, raw.ID),
		TMDBID:      raw.ID,
		Title:       titleText,
		Kind:        mediaKind,
		Year:        year,
		ReleaseDate: release,
		Duration:    durationText,
		Genres:      genres,
		Synopsis:    strings.TrimSpace(raw.Overview),
		Artwork:     imgSet.Hero,
		Backdrop:    imgSet.Hero,
		Poster:      imgSet.Poster,
		Logo:        logo,
		VoteAverage: raw.VoteAverage,
		VoteCount:   raw.VoteCount,
		Popularity:  raw.Popularity,
		Source:      "tmdb",
		Images:      imgSet,
	}

	details := &model.TitleDetails{
		Tagline:          strings.TrimSpace(raw.Tagline),
		Status:           raw.Status,
		Certification:    pickCertification(kind, raw),
		OriginalLanguage: strings.ToUpper(raw.OriginalLanguage),
		Budget:           raw.Budget,
		Revenue:          raw.Revenue,
		RuntimeMinutes:   runtime,
		Seasons:          raw.NumberOfSeasons,
		Episodes:         raw.NumberOfEpisodes,
		SeasonList:       c.mapSeasons(raw),
		Studios:          pickNames(raw.ProductionCompanies, 4),
		Keywords:         pickKeywords(raw),
		Crew:             c.pickCrew(raw),
		Cast:             c.pickCast(raw),
		Media:            c.pickMedia(raw),
		Providers:        c.pickProviders(raw),
		Links: model.ExternalLinks{
			Homepage:  raw.Homepage,
			IMDbID:    raw.ExternalIDs.IMDbID,
			Instagram: raw.ExternalIDs.InstagramID,
			Twitter:   raw.ExternalIDs.TwitterID,
			Wikidata:  raw.ExternalIDs.WikidataID,
		},
	}

	related := c.pickSmartRelated(ctx, kind, raw, 8)
	return &model.TitleDetailResponse{
		Title:   title,
		Details: details,
		Related: related,
		Source:  "tmdb",
	}
}

// pickSmartRelated keeps non-English titles matched to their original language (e.g. Malayalam -> Malayalam)
// by prioritizing same-language TMDB recommendations and filling with language + genre discovery.
func (c *Client) pickSmartRelated(ctx context.Context, kind string, raw rawTitleDetail, limit int) []model.MediaTitle {
	lang := strings.ToLower(strings.TrimSpace(raw.OriginalLanguage))
	if lang == "" || lang == "en" {
		return c.mapRecommendations(kind, raw.Recommendations.Results, limit)
	}

	seen := map[int]bool{raw.ID: true}
	sameLang := make([]listItem, 0, limit)
	for _, item := range raw.Recommendations.Results {
		if seen[item.ID] {
			continue
		}
		if strings.ToLower(strings.TrimSpace(item.OriginalLanguage)) == lang {
			seen[item.ID] = true
			sameLang = append(sameLang, item)
		}
	}

	if len(sameLang) < limit {
		genreIDs := make([]string, 0, 2)
		for _, g := range raw.Genres {
			if g.ID > 0 {
				genreIDs = append(genreIDs, strconv.Itoa(g.ID))
				if len(genreIDs) == 2 {
					break
				}
			}
		}

		if len(genreIDs) > 0 {
			q := url.Values{
				"language":               {"en-US"},
				"with_original_language": {lang},
				"with_genres":            {strings.Join(genreIDs, "|")},
				"sort_by":                {"popularity.desc"},
				"vote_count.gte":         {"5"},
			}
			for _, item := range c.fetchDiscoverRaw(ctx, kind, q) {
				if seen[item.ID] || item.PosterPath == "" || item.BackdropPath == "" {
					continue
				}
				seen[item.ID] = true
				sameLang = append(sameLang, item)
				if len(sameLang) >= limit {
					break
				}
			}
		}

		if len(sameLang) < limit {
			q := url.Values{
				"language":               {"en-US"},
				"with_original_language": {lang},
				"sort_by":                {"popularity.desc"},
				"vote_count.gte":         {"5"},
			}
			for _, item := range c.fetchDiscoverRaw(ctx, kind, q) {
				if seen[item.ID] || item.PosterPath == "" || item.BackdropPath == "" {
					continue
				}
				seen[item.ID] = true
				sameLang = append(sameLang, item)
				if len(sameLang) >= limit {
					break
				}
			}
		}
	}

	// Only fall back to cross-language TMDB recs if still short.
	if len(sameLang) < limit {
		for _, item := range raw.Recommendations.Results {
			if seen[item.ID] {
				continue
			}
			seen[item.ID] = true
			sameLang = append(sameLang, item)
			if len(sameLang) >= limit {
				break
			}
		}
	}

	return c.mapRecommendations(kind, sameLang, limit)
}

func (c *Client) fetchDiscoverRaw(ctx context.Context, kind string, params url.Values) []listItem {
	resp, err := c.doGET(ctx, fmt.Sprintf("/discover/%s", kind), params)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	var payload listResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil
	}
	return payload.Results
}

func pickCertification(kind string, raw rawTitleDetail) string {
	preferred := []string{"IN", "US", "GB"}
	if kind == "movie" {
		for _, region := range preferred {
			for _, entry := range raw.ReleaseDates.Results {
				if entry.ISO31661 != region {
					continue
				}
				for _, rd := range entry.ReleaseDates {
					if cert := strings.TrimSpace(rd.Certification); cert != "" {
						return cert
					}
				}
			}
		}
		return ""
	}
	for _, region := range preferred {
		for _, entry := range raw.ContentRatings.Results {
			if entry.ISO31661 == region && strings.TrimSpace(entry.Rating) != "" {
				return strings.TrimSpace(entry.Rating)
			}
		}
	}
	return ""
}

func pickNames(tags []rawTag, limit int) []string {
	out := make([]string, 0, min(limit, len(tags)))
	for _, t := range tags {
		if t.Name != "" {
			out = append(out, t.Name)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

func pickKeywords(raw rawTitleDetail) []string {
	list := raw.Keywords.Keywords
	if len(list) == 0 {
		list = raw.Keywords.Results
	}
	return pickNames(list, 12)
}

func (c *Client) pickCrew(raw rawTitleDetail) []model.CrewMember {
	important := map[string]int{
		"Director": 1, "Creator": 1, "Screenplay": 2, "Writer": 2, "Story": 3, "Characters": 4,
	}
	out := make([]model.CrewMember, 0, 8)
	seen := make(map[string]bool)

	for _, creator := range raw.CreatedBy {
		key := fmt.Sprintf("%d:Creator", creator.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, model.CrewMember{
			ID:      creator.ID,
			Name:    creator.Name,
			Job:     "Creator",
			Profile: c.resolver.TMDBURL(images.SizeProfileMid, creator.ProfilePath),
		})
	}

	type rankedCrew struct {
		member model.CrewMember
		rank   int
	}
	ranked := make([]rankedCrew, 0)
	for _, member := range raw.Credits.Crew {
		rank, ok := important[member.Job]
		if !ok {
			continue
		}
		key := fmt.Sprintf("%d:%s", member.ID, member.Job)
		if seen[key] {
			continue
		}
		seen[key] = true
		ranked = append(ranked, rankedCrew{
			rank: rank,
			member: model.CrewMember{
				ID:      member.ID,
				Name:    member.Name,
				Job:     member.Job,
				Profile: c.resolver.TMDBURL(images.SizeProfileMid, member.ProfilePath),
			},
		})
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].rank < ranked[j].rank })
	for _, item := range ranked {
		out = append(out, item.member)
		if len(out) >= 8 {
			break
		}
	}
	return out
}

func (c *Client) pickCast(raw rawTitleDetail) []model.CastMember {
	limit := min(16, len(raw.Credits.Cast))
	out := make([]model.CastMember, 0, limit)
	for i := 0; i < limit; i++ {
		member := raw.Credits.Cast[i]
		out = append(out, model.CastMember{
			ID:        member.ID,
			Name:      member.Name,
			Character: member.Character,
			Profile:   c.resolver.TMDBURL(images.SizeProfileMid, member.ProfilePath),
			Order:     member.Order,
		})
	}
	return out
}

func (c *Client) pickMedia(raw rawTitleDetail) model.MediaGallery {
	videos := make([]model.VideoItem, 0, 8)
	for _, v := range raw.Videos.Results {
		if v.Site != "YouTube" || v.Key == "" {
			continue
		}
		videos = append(videos, model.VideoItem{
			ID:       v.ID,
			Name:     v.Name,
			Site:     v.Site,
			Key:      v.Key,
			Type:     v.Type,
			Official: v.Official,
		})
	}
	sort.SliceStable(videos, func(i, j int) bool {
		score := func(v model.VideoItem) int {
			s := 0
			if v.Type == "Trailer" {
				s += 4
			} else if v.Type == "Teaser" {
				s += 2
			}
			if v.Official {
				s += 2
			}
			return s
		}
		return score(videos[i]) > score(videos[j])
	})
	if len(videos) > 8 {
		videos = videos[:8]
	}

	backdrops := make([]string, 0, 10)
	for _, b := range raw.Images.Backdrops {
		if src := c.resolver.TMDBURL(images.SizeHero, b.FilePath); src != "" {
			backdrops = append(backdrops, src)
			if len(backdrops) == 10 {
				break
			}
		}
	}

	posters := make([]string, 0, 10)
	for _, p := range raw.Images.Posters {
		if src := c.resolver.TMDBURL(images.SizeLogo, p.FilePath); src != "" {
			posters = append(posters, src)
			if len(posters) == 10 {
				break
			}
		}
	}

	return model.MediaGallery{
		Videos:    videos,
		Backdrops: backdrops,
		Posters:   posters,
	}
}

func (c *Client) pickProviders(raw rawTitleDetail) []model.WatchProvider {
	for _, region := range []string{"IN", "US"} {
		entry, ok := raw.WatchProviders.Results[region]
		if !ok || len(entry.Flatrate) == 0 {
			continue
		}
		out := make([]model.WatchProvider, 0, len(entry.Flatrate))
		for _, p := range entry.Flatrate {
			out = append(out, model.WatchProvider{
				ID:   p.ProviderID,
				Name: p.ProviderName,
				Logo: c.resolver.TMDBURL(images.SizeProviderLogo, p.LogoPath),
			})
		}
		return out
	}
	return nil
}

func (c *Client) mapRecommendations(fallbackKind string, items []listItem, limit int) []model.MediaTitle {
	out := make([]model.MediaTitle, 0, min(limit, len(items)))
	for _, item := range items {
		kind := fallbackKind
		if item.MediaType == "movie" || item.MediaType == "tv" {
			kind = item.MediaType
		}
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

		mediaKind := model.KindMovie
		if kind == "tv" {
			mediaKind = model.KindSeries
		}
		imgSet := c.resolver.BuildTMDBSet(item.PosterPath, item.BackdropPath, "")
		out = append(out, model.MediaTitle{
			ID:          fmt.Sprintf("%s-%d", kind, item.ID),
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
		if len(out) == limit {
			break
		}
	}
	return out
}

func (c *Client) mapSeasons(raw rawTitleDetail) []model.SeasonSummary {
	if len(raw.Seasons) == 0 {
		return nil
	}
	seasons := make([]model.SeasonSummary, 0, len(raw.Seasons))
	for _, season := range raw.Seasons {
		if season.SeasonNumber <= 0 {
			continue
		}
		poster := c.resolver.TMDBURL(images.SizePosterCard, season.PosterPath)
		name := strings.TrimSpace(season.Name)
		if name == "" {
			name = fmt.Sprintf("Season %d", season.SeasonNumber)
		}
		seasons = append(seasons, model.SeasonSummary{
			SeasonNumber: season.SeasonNumber,
			Name:         name,
			EpisodeCount: season.EpisodeCount,
			AirDate:      season.AirDate,
			Poster:       poster,
			Overview:     strings.TrimSpace(season.Overview),
		})
	}
	sort.SliceStable(seasons, func(i, j int) bool {
		return seasons[i].SeasonNumber < seasons[j].SeasonNumber
	})
	return seasons
}

const seasonTTL = 6 * time.Hour

// FetchSeason loads the episode list for one TV season from TMDB.
func (c *Client) FetchSeason(ctx context.Context, tmdbID, seasonNumber int) ([]model.EpisodeSummary, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("tmdb credentials not configured")
	}
	if seasonNumber < 0 {
		return nil, fmt.Errorf("invalid season")
	}
	cacheKey := fmt.Sprintf("%d-%d", tmdbID, seasonNumber)
	c.mu.RLock()
	if hit, ok := c.seasonCache[cacheKey]; ok && time.Now().Before(hit.expiresAt) {
		out := make([]model.EpisodeSummary, len(hit.data))
		copy(out, hit.data)
		c.mu.RUnlock()
		return out, nil
	}
	c.mu.RUnlock()

	q := url.Values{"language": {"en-US"}}
	resp, err := c.doGET(ctx, fmt.Sprintf("/tv/%d/season/%d", tmdbID, seasonNumber), q)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var raw struct {
		Episodes []struct {
			EpisodeNumber int     `json:"episode_number"`
			SeasonNumber  int     `json:"season_number"`
			Name          string  `json:"name"`
			Overview      string  `json:"overview"`
			StillPath     string  `json:"still_path"`
			AirDate       string  `json:"air_date"`
			Runtime       int     `json:"runtime"`
			VoteAverage   float64 `json:"vote_average"`
		} `json:"episodes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	episodes := make([]model.EpisodeSummary, 0, len(raw.Episodes))
	for _, ep := range raw.Episodes {
		name := strings.TrimSpace(ep.Name)
		if name == "" {
			name = fmt.Sprintf("Episode %d", ep.EpisodeNumber)
		}
		episodes = append(episodes, model.EpisodeSummary{
			EpisodeNumber:  ep.EpisodeNumber,
			SeasonNumber:   seasonNumber,
			Name:           name,
			Overview:       strings.TrimSpace(ep.Overview),
			Still:          c.resolver.TMDBURL(images.SizeEpisodeStill, ep.StillPath),
			AirDate:        ep.AirDate,
			RuntimeMinutes: ep.Runtime,
			VoteAverage:    ep.VoteAverage,
		})
	}
	sort.SliceStable(episodes, func(i, j int) bool {
		return episodes[i].EpisodeNumber < episodes[j].EpisodeNumber
	})

	c.mu.Lock()
	c.seasonCache[cacheKey] = cachedSeason{data: episodes, expiresAt: time.Now().Add(seasonTTL)}
	c.mu.Unlock()
	return episodes, nil
}
