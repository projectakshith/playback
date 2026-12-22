package playback

import (
	"strconv"
	"strings"
)

// ResolveRequest describes the title a SourceResolver should look up.
// Kind is "movie" or "tv" for TMDB-backed titles; "anime" (AniList) is not
// resolvable yet and falls through to the preview plan.
type ResolveRequest struct {
	TitleID string
	Kind    string
	ID      int
	Season  int
	Episode int
	Title   string
	Year    int
}

// Resolvable reports whether any provider adapter can handle this request.
func (r ResolveRequest) Resolvable() bool {
	return (r.Kind == "movie" || r.Kind == "tv" || r.Kind == "anime") && r.ID > 0
}

// CacheKey uniquely identifies a playback lookup for plan caching.
func (r ResolveRequest) CacheKey() string {
	if r.Kind == "tv" {
		return "tv:" + strconv.Itoa(r.ID) + ":" + strconv.Itoa(r.Season) + ":" + strconv.Itoa(r.Episode)
	}
	return r.Kind + ":" + strconv.Itoa(r.ID)
}

// ParseTitleID turns Playback's "movie-<tmdb>" / "tv-<tmdb>" ids plus optional
// season/episode/title/year hints into a ResolveRequest. TV requests default to
// season 1, episode 1 when no episode is supplied.
func ParseTitleID(rawID, title string, year, season, episode int) ResolveRequest {
	req := ResolveRequest{
		TitleID: strings.TrimSpace(rawID),
		Title:   strings.TrimSpace(title),
		Year:    year,
		Season:  season,
		Episode: episode,
	}

	kind, idPart, ok := strings.Cut(req.TitleID, "-")
	if !ok || (kind != "movie" && kind != "tv" && kind != "anime") {
		return req
	}
	id, err := strconv.Atoi(idPart)
	if err != nil || id <= 0 {
		return req
	}

	req.Kind = kind
	req.ID = id
	if kind == "tv" || kind == "anime" {
		if req.Season <= 0 {
			req.Season = 1
		}
		if req.Episode <= 0 {
			req.Episode = 1
		}
	}
	return req
}
