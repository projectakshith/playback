package providers

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const (
	anikotoBase    = "https://anikototv.bz"
	anikotoReferer = "https://anikototv.bz/"
	anilistGraphQL = "https://graphql.anilist.co"
	megaPlayOrigin = "https://megaplay.buzz"
)

// Anikoto resolves anime by AniList id. It searches Anikoto, matches the
// AniList/MAL id on the episode list, resolves the episode's Sub/Dub servers,
// and turns the MegaPlay mirrors into direct HLS masters with their VTT
// subtitle tracks.
type Anikoto struct {
	client *http.Client

	mu    sync.Mutex
	shows map[int]anikotoCachedShow
}

type anikotoCachedShow struct {
	watchURL string
	animeID  string
	idMal    int
	episodes []anikotoEpisode
	expires  time.Time
}

type anikotoEpisode struct {
	num    int
	mal    int
	ids    string
	sub    bool
	dub    bool
	number string
}

type anikotoSearchItem struct {
	href  string
	name  string
	jp    string
	meta  []string
	score int
}

type anikotoTitles struct {
	id       int
	idMal    int
	romaji   string
	english  string
	native   string
	synonyms []string
	year     int
	format   string
	episodes int
}

func NewAnikoto() *Anikoto {
	return &Anikoto{
		client: newHTTPClient(),
		shows:  make(map[int]anikotoCachedShow),
	}
}

func (a *Anikoto) Name() string { return "anikoto" }

// AnimeOnly marks this resolver as handling only anime title ids.
func (a *Anikoto) AnimeOnly() bool { return true }

func (a *Anikoto) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	if req.Kind != "anime" {
		return nil, nil, fmt.Errorf("%w: anikoto is anime only", playback.ErrNoSources)
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	titles, err := a.fetchAniList(ctx, req.ID)
	if err != nil {
		return nil, nil, err
	}
	episodeNum := req.Episode
	if episodeNum <= 0 {
		episodeNum = 1
	}

	show, episode, err := a.findEpisode(ctx, titles, episodeNum)
	if err != nil {
		return nil, nil, err
	}
	if show.animeID == "" || episode.ids == "" {
		return nil, nil, fmt.Errorf("%w: anikoto episode not found", playback.ErrNoSources)
	}

	sources, segments, err := a.resolveServers(ctx, show, episode)
	if err != nil {
		// Cached tokens can go stale; refresh once before giving up.
		if show.watchURL != "" {
			a.forgetShow(req.ID)
			refreshed, ep, ferr := a.findEpisode(ctx, titles, episodeNum)
			if ferr == nil && refreshed.animeID != "" {
				if retry, retrySegments, rerr := a.resolveServers(ctx, refreshed, ep); rerr == nil {
					return retry, retrySegments, nil
				}
			}
		}
		return nil, nil, err
	}
	return sources, segments, nil
}

func (a *Anikoto) forgetShow(anilistID int) {
	a.mu.Lock()
	delete(a.shows, anilistID)
	a.mu.Unlock()
}

func (a *Anikoto) cachedShow(anilistID int) (anikotoCachedShow, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	entry, ok := a.shows[anilistID]
	if !ok || time.Now().After(entry.expires) {
		if ok {
			delete(a.shows, anilistID)
		}
		return anikotoCachedShow{}, false
	}
	entry.episodes = append([]anikotoEpisode(nil), entry.episodes...)
	return entry, true
}

func (a *Anikoto) storeShow(anilistID int, show anikotoCachedShow) {
	show.episodes = append([]anikotoEpisode(nil), show.episodes...)
	show.expires = time.Now().Add(5 * time.Minute)
	a.mu.Lock()
	if len(a.shows) >= 96 {
		a.shows = make(map[int]anikotoCachedShow)
	}
	a.shows[anilistID] = show
	a.mu.Unlock()
}

func (a *Anikoto) findEpisode(ctx context.Context, titles anikotoTitles, episodeNum int) (anikotoCachedShow, anikotoEpisode, error) {
	if cached, ok := a.cachedShow(titles.id); ok {
		if ep, found := pickAnikotoEpisode(cached.episodes, episodeNum); found {
			return cached, ep, nil
		}
	}

	candidates, err := a.searchCandidates(ctx, titles)
	if err != nil {
		return anikotoCachedShow{}, anikotoEpisode{}, err
	}
	if len(candidates) == 0 {
		return anikotoCachedShow{}, anikotoEpisode{}, fmt.Errorf("%w: anikoto title not found", playback.ErrNoSources)
	}
	if len(candidates) > 6 {
		candidates = candidates[:6]
	}

	var (
		matched   anikotoCachedShow
		matchedEp anikotoEpisode
		matchedOK bool
		lastErr   error
	)
	for _, candidate := range candidates {
		watchURL := candidate.href
		animeID, err := a.fetchAnimeID(ctx, watchURL)
		if err != nil || animeID == "" {
			if err != nil {
				lastErr = err
			}
			continue
		}
		episodes, err := a.fetchEpisodes(ctx, animeID, watchURL)
		if err != nil || len(episodes) == 0 {
			if err != nil {
				lastErr = err
			}
			continue
		}
		// The MAL id on every episode anchor is the strongest title check and
		// avoids confusing a sequel/spin-off with the requested AniList entry.
		malMatches := titles.idMal > 0 && anyAnikotoMALMatches(episodes, titles.idMal)
		if titles.idMal > 0 && !malMatches {
			continue
		}
		ep, found := pickAnikotoEpisode(episodes, episodeNum)
		if !found {
			continue
		}
		matched = anikotoCachedShow{
			watchURL: watchURL,
			animeID:  animeID,
			idMal:    titles.idMal,
			episodes: episodes,
		}
		matchedEp = ep
		matchedOK = true
		break
	}
	if !matchedOK {
		if lastErr != nil {
			return anikotoCachedShow{}, anikotoEpisode{}, lastErr
		}
		return anikotoCachedShow{}, anikotoEpisode{}, fmt.Errorf("%w: anikoto has no matching episode %d", playback.ErrNoSources, episodeNum)
	}
	a.storeShow(titles.id, matched)
	return matched, matchedEp, nil
}

func anyAnikotoMALMatches(episodes []anikotoEpisode, idMal int) bool {
	for _, ep := range episodes {
		if ep.mal == idMal {
			return true
		}
	}
	return false
}

func pickAnikotoEpisode(episodes []anikotoEpisode, episodeNum int) (anikotoEpisode, bool) {
	for _, ep := range episodes {
		if ep.num == episodeNum && ep.ids != "" {
			return ep, true
		}
	}
	for _, ep := range episodes {
		if ep.number == strconv.Itoa(episodeNum) && ep.ids != "" {
			return ep, true
		}
	}
	return anikotoEpisode{}, false
}

func (a *Anikoto) fetchAniList(ctx context.Context, id int) (anikotoTitles, error) {
	query := `query($id:Int!){Media(id:$id,type:ANIME){id idMal title{romaji english native} synonyms seasonYear format episodes}}`
	body, err := json.Marshal(map[string]any{
		"query":     query,
		"variables": map[string]any{"id": id},
	})
	if err != nil {
		return anikotoTitles{}, err
	}
	raw, err := a.fetch(ctx, http.MethodPost, anilistGraphQL, body, map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json",
	})
	if err != nil {
		return anikotoTitles{}, fmt.Errorf("anilist lookup: %w", err)
	}
	var payload struct {
		Data struct {
			Media *struct {
				ID    int `json:"id"`
				IDMal int `json:"idMal"`
				Title struct {
					Romaji  string `json:"romaji"`
					English string `json:"english"`
					Native  string `json:"native"`
				} `json:"title"`
				Synonyms   []string `json:"synonyms"`
				SeasonYear int      `json:"seasonYear"`
				Format     string   `json:"format"`
				Episodes   int      `json:"episodes"`
			} `json:"Media"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return anikotoTitles{}, fmt.Errorf("anilist decode: %w", err)
	}
	if len(payload.Errors) > 0 {
		return anikotoTitles{}, fmt.Errorf("anilist error: %s", payload.Errors[0].Message)
	}
	if payload.Data.Media == nil {
		return anikotoTitles{}, fmt.Errorf("%w: anilist title not found", playback.ErrNoSources)
	}
	m := payload.Data.Media
	if m.ID == 0 {
		m.ID = id
	}
	return anikotoTitles{
		id:       m.ID,
		idMal:    m.IDMal,
		romaji:   strings.TrimSpace(m.Title.Romaji),
		english:  strings.TrimSpace(m.Title.English),
		native:   strings.TrimSpace(m.Title.Native),
		synonyms: m.Synonyms,
		year:     m.SeasonYear,
		format:   m.Format,
		episodes: m.Episodes,
	}, nil
}

func (a *Anikoto) searchCandidates(ctx context.Context, titles anikotoTitles) ([]anikotoSearchItem, error) {
	queries := make([]string, 0, 4)
	seenQueries := make(map[string]bool)
	for _, q := range []string{titles.english, titles.romaji, titles.native} {
		q = strings.TrimSpace(q)
		key := strings.ToLower(q)
		if q == "" || seenQueries[key] {
			continue
		}
		seenQueries[key] = true
		queries = append(queries, q)
	}
	if len(queries) == 0 {
		return nil, fmt.Errorf("%w: missing anime title", playback.ErrNoSources)
	}

	seenHref := make(map[string]bool)
	items := make([]anikotoSearchItem, 0)
	var (
		mu       sync.Mutex
		firstErr error
		wg       sync.WaitGroup
	)
	for _, q := range queries {
		wg.Add(1)
		go func(keyword string) {
			defer wg.Done()
			found, err := a.search(ctx, keyword)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return
			}
			for _, item := range found {
				if item.href == "" || seenHref[item.href] {
					continue
				}
				seenHref[item.href] = true
				items = append(items, item)
			}
		}(q)
	}
	wg.Wait()
	if len(items) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, nil
	}
	for i := range items {
		items[i].score = scoreAnikotoCandidate(items[i], titles)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].score != items[j].score {
			return items[i].score > items[j].score
		}
		return items[i].href < items[j].href
	})
	return items, nil
}

var (
	anikotoItemRe   = regexp.MustCompile(`(?s)<a class="item" href="([^"]+)">(.*?)</a>`)
	anikotoNameRe   = regexp.MustCompile(`(?s)class="name[^"]*"[^>]*>([^<]+)<`)
	anikotoJPRe     = regexp.MustCompile(`data-jp="([^"]*)"`)
	anikotoMetaRe   = regexp.MustCompile(`<span class="dot[^"]*">(.*?)</span>`)
	anikotoTagRe    = regexp.MustCompile(`<[^>]+>`)
	anikotoWatchID  = regexp.MustCompile(`id="watch-main"[^>]*\bdata-id="(\d+)"`)
	anikotoAnyID    = regexp.MustCompile(`\bdata-id="(\d+)"`)
	anikotoAnchorRe = regexp.MustCompile(`(?s)<a\b([^>]*)>`)
	anikotoAttrRe   = regexp.MustCompile(`data-([a-z-]+)="([^"]*)"`)
	anikotoTypeRe   = regexp.MustCompile(`(?s)<div class="type" data-type="([^"]+)">(.*?)</ul>`)
	anikotoLiRe     = regexp.MustCompile(`(?s)data-sv-id="([^"]*)" data-link-id="([^"]+)">([^<]+)</li>`)
	anikotoDataIDRe = regexp.MustCompile(`data-id="(\d+)"`)
)

func (a *Anikoto) search(ctx context.Context, keyword string) ([]anikotoSearchItem, error) {
	endpoint := anikotoBase + "/ajax/anime/search?keyword=" + url.QueryEscape(keyword)
	raw, err := a.fetch(ctx, http.MethodGet, endpoint, nil, map[string]string{
		"X-Requested-With": "XMLHttpRequest",
		"Referer":          anikotoReferer,
		"Accept":           "application/json, text/javascript, */*; q=0.01",
	})
	if err != nil {
		return nil, fmt.Errorf("anikoto search: %w", err)
	}
	var payload struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("anikoto search decode: %w", err)
	}
	var result string
	if len(payload.Result) > 0 {
		var obj struct {
			HTML string `json:"html"`
		}
		if err := json.Unmarshal(payload.Result, &obj); err == nil && obj.HTML != "" {
			result = obj.HTML
		} else {
			_ = json.Unmarshal(payload.Result, &result)
		}
	}
	items := make([]anikotoSearchItem, 0)
	for _, match := range anikotoItemRe.FindAllStringSubmatch(result, -1) {
		block := match[2]
		item := anikotoSearchItem{
			href: strings.TrimSpace(html.UnescapeString(match[1])),
		}
		if name := anikotoNameRe.FindStringSubmatch(block); len(name) > 1 {
			item.name = strings.TrimSpace(html.UnescapeString(anikotoTagRe.ReplaceAllString(name[1], "")))
		}
		if jp := anikotoJPRe.FindStringSubmatch(block); len(jp) > 1 {
			item.jp = strings.TrimSpace(html.UnescapeString(jp[1]))
		}
		for _, meta := range anikotoMetaRe.FindAllStringSubmatch(block, -1) {
			item.meta = append(item.meta, strings.TrimSpace(html.UnescapeString(anikotoTagRe.ReplaceAllString(meta[1], ""))))
		}
		if item.href != "" {
			items = append(items, item)
		}
	}
	return items, nil
}

func scoreAnikotoCandidate(item anikotoSearchItem, titles anikotoTitles) int {
	score := 0
	needles := []string{titles.english, titles.romaji, titles.native}
	needles = append(needles, titles.synonyms...)
	name := normalizeTitle(item.name)
	compactName := compactTitle(item.name)
	compactJP := compactTitle(item.jp)
	if compactName != "" {
		for _, raw := range needles {
			needle := normalizeTitle(raw)
			compactNeedle := compactTitle(raw)
			if needle == "" || compactNeedle == "" {
				continue
			}
			switch {
			case compactName == compactNeedle || compactJP == compactNeedle:
				score = max(score, 100)
			case strings.Contains(compactName, compactNeedle) || strings.Contains(compactNeedle, compactName):
				score = max(score, 70)
			default:
				// Token overlap handles "Dan Da Dan Season 2" vs
				// "Dandadan 2nd Season" and similar title rewordings.
				overlap := titleTokenOverlap(name, needle)
				if overlap >= 2 {
					score = max(score, 35+overlap*5)
				}
			}
		}
	}
	if titles.year > 0 {
		for _, meta := range item.meta {
			if strings.TrimSpace(meta) == strconv.Itoa(titles.year) {
				score += 30
				break
			}
		}
	}
	if titles.format != "" {
		for _, meta := range item.meta {
			if strings.EqualFold(strings.TrimSpace(meta), titles.format) {
				score += 10
				break
			}
		}
	}
	return score
}

// compactTitle removes every non-alphanumeric rune so spacing and punctuation
// differences ("DAN DA DAN" vs "Dandadan") do not hide an exact match.
func compactTitle(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func titleTokenOverlap(a, b string) int {
	seen := make(map[string]bool)
	for _, token := range strings.Fields(a) {
		if len(token) > 1 {
			seen[token] = true
		}
	}
	count := 0
	for _, token := range strings.Fields(b) {
		if len(token) > 1 && seen[token] {
			count++
			seen[token] = false
		}
	}
	return count
}

func (a *Anikoto) fetchAnimeID(ctx context.Context, watchURL string) (string, error) {
	raw, err := a.fetch(ctx, http.MethodGet, watchURL, nil, map[string]string{
		"Referer": anikotoReferer,
		"Accept":  "text/html,application/xhtml+xml",
	})
	if err != nil {
		return "", err
	}
	page := string(raw)
	if match := anikotoWatchID.FindStringSubmatch(page); len(match) > 1 {
		return match[1], nil
	}
	if match := anikotoAnyID.FindStringSubmatch(page); len(match) > 1 {
		return match[1], nil
	}
	return "", nil
}

func (a *Anikoto) fetchEpisodes(ctx context.Context, animeID, watchURL string) ([]anikotoEpisode, error) {
	raw, err := a.fetch(ctx, http.MethodGet, anikotoBase+"/ajax/episode/list/"+url.PathEscape(animeID), nil, map[string]string{
		"X-Requested-With": "XMLHttpRequest",
		"Referer":          watchURL,
		"Accept":           "application/json, text/javascript, */*; q=0.01",
	})
	if err != nil {
		return nil, fmt.Errorf("anikoto episode list: %w", err)
	}
	var payload struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("anikoto episode list decode: %w", err)
	}
	episodes := make([]anikotoEpisode, 0, 32)
	for _, anchor := range anikotoAnchorRe.FindAllStringSubmatch(payload.Result, -1) {
		attrs := make(map[string]string)
		for _, pair := range anikotoAttrRe.FindAllStringSubmatch(anchor[1], -1) {
			attrs[pair[1]] = html.UnescapeString(pair[2])
		}
		if attrs["ids"] == "" || attrs["num"] == "" {
			continue
		}
		num, err := strconv.Atoi(strings.TrimSpace(attrs["num"]))
		if err != nil {
			continue
		}
		mal, _ := strconv.Atoi(strings.TrimSpace(attrs["mal"]))
		episodes = append(episodes, anikotoEpisode{
			num:    num,
			mal:    mal,
			ids:    strings.TrimSpace(attrs["ids"]),
			sub:    attrs["sub"] == "1",
			dub:    attrs["dub"] == "1",
			number: strings.TrimSpace(attrs["num"]),
		})
	}
	sort.SliceStable(episodes, func(i, j int) bool { return episodes[i].num < episodes[j].num })
	return episodes, nil
}

type anikotoServer struct {
	mode   string
	svID   string
	linkID string
	label  string
}

func (a *Anikoto) resolveServers(ctx context.Context, show anikotoCachedShow, episode anikotoEpisode) ([]model.StreamSource, []model.SkipSegment, error) {
	raw, err := a.fetch(ctx, http.MethodGet, anikotoBase+"/ajax/server/list?servers="+url.QueryEscape(episode.ids), nil, map[string]string{
		"X-Requested-With": "XMLHttpRequest",
		"Referer":          show.watchURL,
		"Accept":           "application/json, text/javascript, */*; q=0.01",
	})
	if err != nil {
		return nil, nil, fmt.Errorf("anikoto server list: %w", err)
	}
	var payload struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, nil, fmt.Errorf("anikoto server list decode: %w", err)
	}

	servers := make([]anikotoServer, 0, 8)
	for _, block := range anikotoTypeRe.FindAllStringSubmatch(payload.Result, -1) {
		mode := strings.ToLower(strings.TrimSpace(block[1]))
		if mode != "sub" && mode != "dub" {
			continue
		}
		for _, li := range anikotoLiRe.FindAllStringSubmatch(block[2], -1) {
			label := strings.TrimSpace(html.UnescapeString(anikotoTagRe.ReplaceAllString(li[3], "")))
			if label == "" || strings.Contains(strings.ToLower(label), "vidplay") {
				continue
			}
			servers = append(servers, anikotoServer{
				mode:   mode,
				svID:   li[1],
				linkID: strings.TrimSpace(html.UnescapeString(li[2])),
				label:  label,
			})
		}
	}
	if len(servers) == 0 {
		return nil, nil, fmt.Errorf("%w: anikoto has no servers for episode", playback.ErrNoSources)
	}
	if len(servers) > 10 {
		servers = servers[:10]
	}

	type resolvedServer struct {
		server     anikotoServer
		megaURL    string
		megaOrigin string
		err        error
	}
	results := make([]resolvedServer, len(servers))
	var wg sync.WaitGroup
	for i, server := range servers {
		wg.Add(1)
		go func(index int, s anikotoServer) {
			defer wg.Done()
			endpoint := anikotoBase + "/ajax/server?get=" + url.QueryEscape(s.linkID)
			body, err := a.fetch(ctx, http.MethodGet, endpoint, nil, map[string]string{
				"X-Requested-With": "XMLHttpRequest",
				"Referer":          show.watchURL,
				"Accept":           "application/json, text/javascript, */*; q=0.01",
			})
			if err != nil {
				results[index] = resolvedServer{server: s, err: err}
				return
			}
			var response struct {
				Result struct {
					URL string `json:"url"`
				} `json:"result"`
			}
			if err := json.Unmarshal(body, &response); err != nil {
				results[index] = resolvedServer{server: s, err: err}
				return
			}
			u := strings.TrimSpace(response.Result.URL)
			if u == "" || !strings.Contains(strings.ToLower(u), "megaplay") {
				results[index] = resolvedServer{server: s}
				return
			}
			origin := megaPlayOrigin
			if parsed, parseErr := url.Parse(u); parseErr == nil && parsed.Scheme != "" && parsed.Host != "" {
				origin = parsed.Scheme + "://" + parsed.Host
			}
			results[index] = resolvedServer{server: s, megaURL: u, megaOrigin: origin}
		}(i, server)
	}
	wg.Wait()

	type mediaResult struct {
		index   int
		server  anikotoServer
		mediaID string
		stream  string
		subs    []model.SubtitleTrack
		skip    []model.SkipSegment
		origin  string
		err     error
	}
	mediaJobs := make([]mediaResult, 0, len(results))
	for i, res := range results {
		if res.err != nil || res.megaURL == "" {
			continue
		}
		mediaJobs = append(mediaJobs, mediaResult{index: i, server: res.server, origin: res.megaOrigin})
	}
	if len(mediaJobs) == 0 {
		return nil, nil, fmt.Errorf("%w: anikoto has no MegaPlay mirrors", playback.ErrNoSources)
	}

	// Resolve each MegaPlay mirror concurrently, but keep original server order.
	var mwg sync.WaitGroup
	for i := range mediaJobs {
		mwg.Add(1)
		go func(idx int) {
			defer mwg.Done()
			job := &mediaJobs[idx]
			res := results[job.index]
			mediaID, streamURL, subs, skip, err := a.resolveMega(ctx, res.megaURL, res.megaOrigin)
			job.mediaID = mediaID
			job.stream = streamURL
			job.subs = subs
			job.skip = skip
			job.err = err
		}(i)
	}
	mwg.Wait()

	streamHeaders := map[string]string{
		"Origin":  megaPlayOrigin,
		"Referer": megaPlayOrigin + "/",
	}
	sources := make([]model.StreamSource, 0, len(mediaJobs))
	seenURLs := make(map[string]bool)
	seenMedia := make(map[string]bool)
	segments := make([]model.SkipSegment, 0)
	for _, job := range mediaJobs {
		if job.err != nil || job.stream == "" {
			continue
		}
		if seenURLs[job.stream] || (job.mediaID != "" && seenMedia[job.mediaID]) {
			continue
		}
		seenURLs[job.stream] = true
		if job.mediaID != "" {
			seenMedia[job.mediaID] = true
		}
		modeLabel := "Sub"
		if job.server.mode == "dub" {
			modeLabel = "Dub"
		}
		label := fmt.Sprintf("Anikoto · %s · %s", modeLabel, job.server.label)
		subs := make([]model.SubtitleTrack, 0, len(job.subs))
		seenSubURLs := make(map[string]bool)
		for i, sub := range job.subs {
			if sub.URL == "" || seenSubURLs[sub.URL] {
				continue
			}
			seenSubURLs[sub.URL] = true
			sub.ID = fmt.Sprintf("anikoto-%s-%s-sub-%d", job.server.mode, sanitizeID(job.server.label), i)
			sub.Headers = copyHeaders(sub.Headers)
			subs = append(subs, sub)
		}
		sources = append(sources, model.StreamSource{
			ID:        fmt.Sprintf("anikoto-%s-%s-%d", job.server.mode, sanitizeID(job.server.label), len(sources)),
			Label:     label,
			Type:      "hls",
			URL:       job.stream,
			Quality:   "",
			Headers:   copyHeaders(streamHeaders),
			Subtitles: subs,
		})
		segments = append(segments, job.skip...)
	}
	if len(sources) == 0 {
		return nil, nil, fmt.Errorf("%w: anikoto returned no MegaPlay streams", playback.ErrNoSources)
	}
	if len(segments) == 0 {
		segments = nil
	}
	return sources, segments, nil
}

func (a *Anikoto) resolveMega(ctx context.Context, pageURL, origin string) (string, string, []model.SubtitleTrack, []model.SkipSegment, error) {
	rawPage, err := a.fetch(ctx, http.MethodGet, pageURL, nil, map[string]string{
		"Referer": anikotoReferer,
		"Accept":  "text/html,application/xhtml+xml",
	})
	if err != nil {
		return "", "", nil, nil, err
	}
	idMatch := anikotoDataIDRe.FindStringSubmatch(string(rawPage))
	if len(idMatch) < 2 {
		return "", "", nil, nil, fmt.Errorf("megaplay page missing media id")
	}
	mediaID := idMatch[1]
	apiURL := strings.TrimRight(origin, "/") + "/stream/getSources?id=" + url.QueryEscape(mediaID)
	raw, err := a.fetch(ctx, http.MethodGet, apiURL, nil, map[string]string{
		"X-Requested-With": "XMLHttpRequest",
		"Referer":          strings.TrimRight(origin, "/") + "/",
		"Origin":           strings.TrimRight(origin, "/"),
		"Accept":           "application/json, text/javascript, */*; q=0.01",
	})
	if err != nil {
		return mediaID, "", nil, nil, err
	}
	var payload struct {
		Enc    string `json:"enc"`
		File   string `json:"file"`
		Tracks []struct {
			File    string `json:"file"`
			URL     string `json:"url"`
			Label   string `json:"label"`
			Kind    string `json:"kind"`
			Default bool   `json:"default"`
			Lang    string `json:"lang"`
		} `json:"tracks"`
		Intro *struct {
			Start float64 `json:"start"`
			End   float64 `json:"end"`
		} `json:"intro"`
		Outro *struct {
			Start float64 `json:"start"`
			End   float64 `json:"end"`
		} `json:"outro"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return mediaID, "", nil, nil, fmt.Errorf("megaplay sources decode: %w", err)
	}
	streamURL := strings.TrimSpace(payload.File)
	if payload.Enc != "" {
		decrypted, derr := decryptMegaPlayEnc(payload.Enc)
		if derr != nil {
			return mediaID, "", nil, nil, derr
		}
		var dec struct {
			File string `json:"file"`
		}
		if err := json.Unmarshal(decrypted, &dec); err != nil {
			return mediaID, "", nil, nil, fmt.Errorf("megaplay enc decode: %w", err)
		}
		streamURL = strings.TrimSpace(dec.File)
	}
	if streamURL == "" {
		return mediaID, "", nil, nil, fmt.Errorf("megaplay returned no stream URL")
	}
	headers := map[string]string{
		"Origin":  megaPlayOrigin,
		"Referer": megaPlayOrigin + "/",
	}
	subs := make([]model.SubtitleTrack, 0, len(payload.Tracks))
	for i, track := range payload.Tracks {
		kind := strings.ToLower(strings.TrimSpace(track.Kind))
		if kind == "thumbnails" {
			continue
		}
		u := strings.TrimSpace(track.File)
		if u == "" {
			u = strings.TrimSpace(track.URL)
		}
		if u == "" {
			continue
		}
		label := strings.TrimSpace(track.Label)
		lang := strings.TrimSpace(track.Lang)
		if lang == "" {
			lang = inferLanguageCode(label)
		}
		subs = append(subs, model.SubtitleTrack{
			ID:       fmt.Sprintf("mega-%s-%d", sanitizeID(label), i),
			Label:    label,
			Language: lang,
			URL:      u,
			Format:   "vtt",
			Headers:  copyHeaders(headers),
		})
	}
	segments := make([]model.SkipSegment, 0, 2)
	if payload.Intro != nil && payload.Intro.End > payload.Intro.Start && payload.Intro.Start >= 0 {
		segments = append(segments, model.SkipSegment{
			Type:    "intro",
			StartMs: int64(payload.Intro.Start * 1000),
			EndMs:   int64(payload.Intro.End * 1000),
			Source:  "megaplay",
		})
	}
	if payload.Outro != nil && payload.Outro.End > payload.Outro.Start && payload.Outro.Start >= 0 {
		segments = append(segments, model.SkipSegment{
			Type:    "credits",
			StartMs: int64(payload.Outro.Start * 1000),
			EndMs:   int64(payload.Outro.End * 1000),
			Source:  "megaplay",
		})
	}
	return mediaID, streamURL, subs, segments, nil
}

// decryptMegaPlayEnc decrypts MegaPlay's base64url AES-CBC "enc" payload.
// The fixed key and IV are padded with NUL bytes to AES block sizes.
func decryptMegaPlayEnc(enc string) ([]byte, error) {
	key := make([]byte, 32)
	copy(key, []byte("i?LMTAx0Q6,:}50U"))
	iv := make([]byte, aes.BlockSize)
	copy(iv, []byte("W0;27ToaUpl_P%'c"))

	normalized := strings.TrimSpace(enc)
	normalized = strings.ReplaceAll(normalized, "-", "+")
	normalized = strings.ReplaceAll(normalized, "_", "/")
	if rem := len(normalized) % 4; rem != 0 {
		normalized += strings.Repeat("=", 4-rem)
	}
	raw, err := base64.StdEncoding.DecodeString(normalized)
	if err != nil {
		return nil, fmt.Errorf("megaplay enc base64: %w", err)
	}
	if len(raw) == 0 || len(raw)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("megaplay enc has invalid length %d", len(raw))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(raw))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, raw)
	pad := int(out[len(out)-1])
	if pad <= 0 || pad > aes.BlockSize || pad > len(out) {
		return nil, fmt.Errorf("megaplay enc has invalid padding")
	}
	for _, b := range out[len(out)-pad:] {
		if int(b) != pad {
			return nil, fmt.Errorf("megaplay enc has invalid padding")
		}
	}
	out = out[:len(out)-pad]
	trimmed := bytes.TrimRight(out, "\x00")
	if len(trimmed) > 0 && trimmed[0] == '{' {
		return trimmed, nil
	}
	return out, nil
}

func inferLanguageCode(label string) string {
	normalized := strings.ToLower(strings.TrimSpace(label))
	if normalized == "" {
		return ""
	}
	if idx := strings.Index(normalized, "("); idx > 0 {
		normalized = strings.TrimSpace(normalized[:idx])
	}
	switch normalized {
	case "english", "en", "eng":
		return "eng"
	case "japanese", "ja", "jpn", "jp":
		return "jpn"
	case "spanish", "es", "spa", "español", "espanol":
		return "spa"
	case "french", "fr", "fre", "fra", "français", "francais":
		return "fre"
	case "german", "de", "ger", "deu", "deutsch":
		return "ger"
	case "italian", "it", "ita", "italiano":
		return "ita"
	case "portuguese", "pt", "por", "português", "portugues":
		return "por"
	case "brazilian", "brazilian portuguese", "pt-br":
		return "por"
	case "russian", "ru", "rus":
		return "rus"
	case "arabic", "ar", "ara":
		return "ara"
	case "hindi", "hi", "hin":
		return "hin"
	case "tamil", "ta", "tam":
		return "tam"
	case "telugu", "te", "tel":
		return "tel"
	case "indonesian", "id", "ind":
		return "ind"
	case "malay", "ms", "may", "msa":
		return "may"
	case "thai", "th", "tha":
		return "tha"
	case "vietnamese", "vi", "vie":
		return "vie"
	case "korean", "ko", "kor":
		return "kor"
	case "chinese", "zh", "chi", "zho":
		return "chi"
	case "turkish", "tr", "tur":
		return "tur"
	case "polish", "pl", "pol":
		return "pol"
	case "dutch", "nl", "dut", "nld":
		return "dut"
	default:
		return ""
	}
}

// fetch issues a bounded HTTP request and returns the body for a 2xx response.
func (a *Anikoto) fetch(ctx context.Context, method, rawURL string, body []byte, headers map[string]string) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	for key, value := range headers {
		if strings.TrimSpace(key) != "" && strings.TrimSpace(value) != "" {
			req.Header.Set(key, value)
		}
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxAPIResponseBytes {
		return nil, fmt.Errorf("response too large")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("empty response")
	}
	return raw, nil
}

// normalizeTitle is shared with AniDap; titleTokenOverlap and inferLanguageCode
// are anime-provider specific helpers.
