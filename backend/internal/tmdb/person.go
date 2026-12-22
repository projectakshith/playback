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

type rawPerson struct {
	ID                 int    `json:"id"`
	Name               string `json:"name"`
	Biography          string `json:"biography"`
	KnownForDepartment string `json:"known_for_department"`
	Birthday           string `json:"birthday"`
	Deathday           string `json:"deathday"`
	PlaceOfBirth       string `json:"place_of_birth"`
	ProfilePath        string `json:"profile_path"`
	CombinedCredits    struct {
		Cast []rawPersonCredit `json:"cast"`
		Crew []rawPersonCredit `json:"crew"`
	} `json:"combined_credits"`
	ExternalIDs struct {
		IMDbID      string `json:"imdb_id"`
		InstagramID string `json:"instagram_id"`
		TwitterID   string `json:"twitter_id"`
		WikidataID  string `json:"wikidata_id"`
	} `json:"external_ids"`
}

type rawPersonCredit struct {
	ID           int     `json:"id"`
	MediaType    string  `json:"media_type"`
	Title        string  `json:"title"`
	Name         string  `json:"name"`
	Character    string  `json:"character"`
	Department   string  `json:"department"`
	Job          string  `json:"job"`
	ReleaseDate  string  `json:"release_date"`
	FirstAirDate string  `json:"first_air_date"`
	EpisodeCount int     `json:"episode_count"`
	PosterPath   string  `json:"poster_path"`
	Popularity   float64 `json:"popularity"`
	VoteCount    int     `json:"vote_count"`
}

// FetchPerson retrieves a person profile, Known For posters, and full filmography timeline.
func (c *Client) FetchPerson(ctx context.Context, personID int) (*model.PersonDetail, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("tmdb credentials not configured")
	}

	c.mu.RLock()
	if hit, ok := c.personCache[personID]; ok && time.Now().Before(hit.expiresAt) {
		c.mu.RUnlock()
		return hit.data, nil
	}
	c.mu.RUnlock()

	q := url.Values{
		"language":           {"en-US"},
		"append_to_response": {"combined_credits,external_ids"},
	}
	resp, err := c.doGET(ctx, fmt.Sprintf("/person/%d", personID), q)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var raw rawPerson
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	credits := c.mapPersonCredits(raw)
	knownFor := pickKnownFor(credits, 8)

	person := &model.PersonDetail{
		ID:           raw.ID,
		Name:         raw.Name,
		Biography:    strings.TrimSpace(raw.Biography),
		KnownForDept: raw.KnownForDepartment,
		Birthday:     raw.Birthday,
		Deathday:     raw.Deathday,
		PlaceOfBirth: raw.PlaceOfBirth,
		Profile:      c.resolver.TMDBURL(images.SizeProfile, raw.ProfilePath),
		CreditCount:  len(raw.CombinedCredits.Cast) + len(raw.CombinedCredits.Crew),
		KnownFor:     knownFor,
		Credits:      credits,
		Links: model.ExternalLinks{
			IMDbID:    raw.ExternalIDs.IMDbID,
			Instagram: raw.ExternalIDs.InstagramID,
			Twitter:   raw.ExternalIDs.TwitterID,
			Wikidata:  raw.ExternalIDs.WikidataID,
		},
	}

	c.mu.Lock()
	c.personCache[personID] = cachedPerson{data: person, expiresAt: time.Now().Add(detailTTL)}
	c.mu.Unlock()

	return person, nil
}

func (c *Client) mapPersonCredits(raw rawPerson) []model.PersonCredit {
	source := raw.CombinedCredits.Cast
	isCrew := false
	if raw.KnownForDepartment != "Acting" && len(raw.CombinedCredits.Crew) > len(raw.CombinedCredits.Cast) {
		source = raw.CombinedCredits.Crew
		isCrew = true
	}

	out := make([]model.PersonCredit, 0, len(source))
	for _, entry := range source {
		if entry.MediaType != "movie" && entry.MediaType != "tv" {
			continue
		}
		title := strings.TrimSpace(entry.Title)
		if title == "" {
			title = strings.TrimSpace(entry.Name)
		}
		if title == "" {
			continue
		}
		release := entry.ReleaseDate
		if release == "" {
			release = entry.FirstAirDate
		}
		year := 0
		if len(release) >= 4 {
			year, _ = strconv.Atoi(release[:4])
		}

		credit := model.PersonCredit{
			ID:          fmt.Sprintf("%s-%d", entry.MediaType, entry.ID),
			TMDBID:      entry.ID,
			Kind:        entry.MediaType,
			Title:       title,
			Character:   strings.TrimSpace(entry.Character),
			Department:  entry.Department,
			Job:         entry.Job,
			Year:        year,
			ReleaseDate: release,
			EpisodeCnt:  entry.EpisodeCount,
			Poster:      c.resolver.TMDBURL(images.SizeLogo, entry.PosterPath),
			Popularity:  entry.Popularity,
			VoteCount:   entry.VoteCount,
		}
		if isCrew && credit.Character == "" {
			credit.Character = credit.Job
		}
		out = append(out, credit)
	}

	// Sort upcoming/undated first or year descending matching TMDB acting timeline.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Year == 0 && out[j].Year != 0 {
			return true
		}
		if out[i].Year != 0 && out[j].Year == 0 {
			return false
		}
		if out[i].Year != out[j].Year {
			return out[i].Year > out[j].Year
		}
		return out[i].Popularity > out[j].Popularity
	})

	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

func pickKnownFor(credits []model.PersonCredit, limit int) []model.PersonCredit {
	seen := make(map[string]bool)
	candidates := make([]model.PersonCredit, 0)
	for _, c := range credits {
		if seen[c.ID] || c.Poster == "" {
			continue
		}
		seen[c.ID] = true
		candidates = append(candidates, c)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		si := float64(candidates[i].VoteCount)*0.01 + candidates[i].Popularity
		sj := float64(candidates[j].VoteCount)*0.01 + candidates[j].Popularity
		return si > sj
	})
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return candidates
}
