// Package subtitles aggregates external subtitle sources for a title and
// serves browser-ready WebVTT through a signed local proxy.
//
// The keyless OpenSubtitles v3 Stremio addon is the default source. Provider
// embedded subtitles are merged separately by the playback service; this
// package only adds cross-title external tracks.
package subtitles

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/model"
)

const (
	userAgent          = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	maxExternalTracks  = 64
	maxSubtitleBytes   = 8 << 20
	subsenseMaxBytes   = 4 << 20
	subsenseUserID     = "playback"
	trackCacheTTL      = 30 * time.Minute
	emptyTrackCacheTTL = 2 * time.Minute
	trackCacheMax      = 256
	vttCacheTTL        = 6 * time.Hour
	vttCacheMaxEntries = 512
	vttCacheMaxBytes   = 32 << 20
)

var openSubtitlesV3Base = "https://opensubtitles-v3.strem.io/subtitles"

// SubSense is a keyless Stremio subtitle aggregator. It accepts at most five
// languages per configuration, so several groups are queried in parallel and
// filtered down to trusted subtitle databases below; OpenSubtitles results
// are skipped because OpenSubtitles v3 is already the primary source.
var (
	subsenseBase    = "https://subsense.nepiraw.com"
	subsenseConfigs = []string{
		`{"languages":["en","es","fr","de","it"],"maxSubtitles":150}`,
		`{"languages":["hi","pt","ru","ar","ja"],"maxSubtitles":150}`,
		`{"languages":["ko","zh","tr","pl","nl"],"maxSubtitles":150}`,
	}
)

type subsenseSource struct {
	key   string
	label string
	rank  int
}

var subsenseTrustedSources = map[string]subsenseSource{
	"yts-subs":    {key: "ytssubs", label: "YTS Subs", rank: 1},
	"subdl":       {key: "subdl", label: "SubDL", rank: 2},
	"gestdown":    {key: "gestdown", label: "Gestdown", rank: 3},
	"betaseries":  {key: "betaseries", label: "BetaSeries", rank: 4},
	"subtitlecat": {key: "subtitlecat", label: "SubtitleCat", rank: 5},
}

// externalCandidate is an upstream subtitle track before it is signed and
// wrapped in a local proxy URL.
type externalCandidate struct {
	idPrefix    string
	sourceLabel string
	lang        string
	url         string
	fileName    string
	releaseName string
	sourceRank  int
	matchScore  int
}

var preferredLanguages = []string{
	"eng", "spa", "fre", "ger", "ita", "por", "pob", "hin", "jpn", "kor", "chi", "zht", "ara", "rus",
	"tur", "pol", "dut", "swe", "nor", "dan", "fin", "cze", "gre", "heb", "tha", "vie",
	"ind", "may", "ukr", "rom", "hun", "bul", "hrv", "bos", "srp", "slo", "slv", "per", "ben",
	"tam", "tel", "urd", "fil", "cat", "baq", "glg", "est", "lav", "lit",
}

var languageNames = map[string]string{
	"eng": "English", "en": "English",
	"spa": "Spanish", "es": "Spanish",
	"fre": "French", "fra": "French", "fr": "French",
	"ger": "German", "deu": "German", "de": "German",
	"ita": "Italian", "it": "Italian",
	"por": "Portuguese", "pt": "Portuguese", "pob": "Portuguese (Brazil)", "pt-br": "Portuguese (Brazil)",
	"hin": "Hindi", "hi": "Hindi",
	"jpn": "Japanese", "ja": "Japanese",
	"kor": "Korean", "ko": "Korean",
	"chi": "Chinese", "zho": "Chinese", "zh": "Chinese", "zht": "Chinese (Traditional)",
	"ara": "Arabic", "ar": "Arabic",
	"rus": "Russian", "ru": "Russian",
	"tur": "Turkish", "tr": "Turkish",
	"pol": "Polish", "pl": "Polish",
	"dut": "Dutch", "nld": "Dutch", "nl": "Dutch",
	"swe": "Swedish", "sv": "Swedish",
	"nor": "Norwegian", "no": "Norwegian", "nob": "Norwegian",
	"dan": "Danish", "da": "Danish",
	"fin": "Finnish", "fi": "Finnish",
	"cze": "Czech", "ces": "Czech", "cs": "Czech",
	"gre": "Greek", "ell": "Greek", "el": "Greek",
	"heb": "Hebrew", "he": "Hebrew",
	"tha": "Thai", "th": "Thai",
	"vie": "Vietnamese", "vi": "Vietnamese",
	"ind": "Indonesian", "id": "Indonesian",
	"may": "Malay", "msa": "Malay", "ms": "Malay",
	"ukr": "Ukrainian", "uk": "Ukrainian",
	"rom": "Romanian", "ron": "Romanian", "ro": "Romanian",
	"hun": "Hungarian", "hu": "Hungarian",
	"bul": "Bulgarian", "bg": "Bulgarian",
	"hrv": "Croatian", "hr": "Croatian",
	"srp": "Serbian", "sr": "Serbian",
	"slo": "Slovak", "slk": "Slovak", "sk": "Slovak",
	"slv": "Slovenian", "sl": "Slovenian",
	"per": "Persian", "fas": "Persian", "fa": "Persian",
	"ben": "Bengali", "bn": "Bengali",
	"tam": "Tamil", "ta": "Tamil",
	"tel": "Telugu", "te": "Telugu",
	"urd": "Urdu", "ur": "Urdu",
	"fil": "Filipino", "tl": "Filipino",
	"cat": "Catalan", "ca": "Catalan",
	"baq": "Basque", "eus": "Basque", "eu": "Basque",
	"glg": "Galician", "gl": "Galician",
	"est": "Estonian", "et": "Estonian",
	"lav": "Latvian", "lv": "Latvian",
	"lit": "Lithuanian", "lt": "Lithuanian",
	"mkd": "Macedonian", "mk": "Macedonian",
	"bos": "Bosnian", "bs": "Bosnian",
	"isl": "Icelandic", "ice": "Icelandic", "is": "Icelandic",
	"alb": "Albanian", "sqi": "Albanian", "sq": "Albanian",
	"arm": "Armenian", "hye": "Armenian", "hy": "Armenian",
	"aze": "Azerbaijani", "az": "Azerbaijani",
	"kaz": "Kazakh", "kk": "Kazakh",
	"mal": "Malayalam", "ml": "Malayalam",
	"kan": "Kannada", "kn": "Kannada",
	"mar": "Marathi", "mr": "Marathi",
	"guj": "Gujarati", "gu": "Gujarati",
	"pan": "Punjabi", "pa": "Punjabi",
	"swa": "Swahili", "sw": "Swahili",
	"afr": "Afrikaans", "af": "Afrikaans",
	"nep": "Nepali", "ne": "Nepali",
	"sin": "Sinhala", "si": "Sinhala",
	"mya": "Burmese", "bur": "Burmese", "my": "Burmese",
	"khm": "Khmer", "km": "Khmer",
	"lao": "Lao", "lo": "Lao",
	"geo": "Georgian", "kat": "Georgian", "ka": "Georgian",
}

type trackCacheEntry struct {
	tracks    []model.SubtitleTrack
	expiresAt time.Time
}

type trackCall struct {
	done   chan struct{}
	tracks []model.SubtitleTrack
}

type vttCacheEntry struct {
	body      []byte
	expiresAt time.Time
}

type vttCall struct {
	done chan struct{}
	body []byte
}

// Service searches external subtitle sources and serves signed WebVTT URLs.
// External track lists and converted WebVTT bodies are cached in memory with
// bounded sizes, and concurrent identical lookups are coalesced.
type Service struct {
	client  *http.Client
	baseURL string
	secret  []byte

	cacheMu    sync.Mutex
	trackCache map[string]trackCacheEntry
	trackCalls map[string]*trackCall
	vttCache   map[string]vttCacheEntry
	vttBytes   int64
	vttCalls   map[string]*vttCall
}

// New builds a subtitle service rooted at baseURL (the backend public URL).
func New(baseURL string) *Service {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		panic("subtitles: unable to generate signing secret: " + err.Error())
	}
	return &Service{
		client:     &http.Client{Timeout: 12 * time.Second},
		baseURL:    strings.TrimRight(baseURL, "/"),
		secret:     secret,
		trackCache: make(map[string]trackCacheEntry),
		trackCalls: make(map[string]*trackCall),
		vttCache:   make(map[string]vttCacheEntry),
		vttCalls:   make(map[string]*vttCall),
	}
}

func cloneTracks(tracks []model.SubtitleTrack) []model.SubtitleTrack {
	if len(tracks) == 0 {
		return nil
	}
	out := make([]model.SubtitleTrack, len(tracks))
	for i, track := range tracks {
		out[i] = track
		if len(track.Headers) > 0 {
			headers := make(map[string]string, len(track.Headers))
			for key, value := range track.Headers {
				headers[key] = value
			}
			out[i].Headers = headers
		}
	}
	return out
}

type externalSubtitleResponse struct {
	Subtitles []struct {
		ID               string `json:"id"`
		URL              string `json:"url"`
		Lang             string `json:"lang"`
		Label            string `json:"label"`
		Source           string `json:"source"`
		FileName         string `json:"fileName"`
		SubtitleFileName string `json:"subtitleFileName"`
		MovieReleaseName string `json:"movieReleaseName"`
		ReleaseGroup     string `json:"releaseGroup"`
		ReleaseFormat    string `json:"releaseFormat"`
		Season           int    `json:"season"`
		Episode          int    `json:"episode"`
		SubEncoding      string `json:"SubEncoding"`
	} `json:"subtitles"`
}

// ExternalSubtitles returns external tracks for a movie or a single TV
// episode from OpenSubtitles v3 and SubSense (YTS Subs, SubDL, Gestdown,
// BetaSeries, SubtitleCat). Track lists are cached in memory so switching
// sources/episodes or replaying a title does not re-hit the subtitle sites;
// concurrent identical lookups share one upstream fan-out.
func (s *Service) ExternalSubtitles(ctx context.Context, kind, imdbID string, season, episode int) []model.SubtitleTrack {
	imdbID = strings.TrimSpace(imdbID)
	if s == nil || !strings.HasPrefix(imdbID, "tt") {
		return nil
	}
	if (kind == "movie" || kind == "tv") && s.trackCache != nil {
		key := fmt.Sprintf("%s|%s|%d|%d", kind, imdbID, season, episode)
		now := time.Now()
		s.cacheMu.Lock()
		if entry, ok := s.trackCache[key]; ok {
			if now.Before(entry.expiresAt) {
				tracks := cloneTracks(entry.tracks)
				s.cacheMu.Unlock()
				return tracks
			}
			delete(s.trackCache, key)
		}
		if call, ok := s.trackCalls[key]; ok {
			s.cacheMu.Unlock()
			select {
			case <-call.done:
				return cloneTracks(call.tracks)
			case <-ctx.Done():
				return nil
			}
		}
		call := &trackCall{done: make(chan struct{})}
		s.trackCalls[key] = call
		s.cacheMu.Unlock()

		tracks := s.fetchExternalSubtitles(ctx, kind, imdbID, season, episode)
		stored := cloneTracks(tracks)

		s.cacheMu.Lock()
		call.tracks = stored
		if ctx.Err() == nil {
			s.pruneTrackCacheLocked(now)
			ttl := trackCacheTTL
			if len(stored) == 0 {
				ttl = emptyTrackCacheTTL
			}
			s.trackCache[key] = trackCacheEntry{tracks: cloneTracks(stored), expiresAt: time.Now().Add(ttl)}
		}
		delete(s.trackCalls, key)
		close(call.done)
		s.cacheMu.Unlock()
		return tracks
	}
	return s.fetchExternalSubtitles(ctx, kind, imdbID, season, episode)
}

func (s *Service) pruneTrackCacheLocked(now time.Time) {
	for key, entry := range s.trackCache {
		if !now.Before(entry.expiresAt) {
			delete(s.trackCache, key)
		}
	}
	for len(s.trackCache) >= trackCacheMax {
		oldestKey := ""
		var oldest time.Time
		for key, entry := range s.trackCache {
			if oldestKey == "" || entry.expiresAt.Before(oldest) {
				oldestKey, oldest = key, entry.expiresAt
			}
		}
		if oldestKey == "" {
			return
		}
		delete(s.trackCache, oldestKey)
	}
}

func (s *Service) fetchExternalSubtitles(ctx context.Context, kind, imdbID string, season, episode int) []model.SubtitleTrack {
	var path string
	switch kind {
	case "movie":
		path = "movie/" + imdbID
	case "tv":
		if season <= 0 || episode <= 0 {
			return nil
		}
		path = fmt.Sprintf("series/%s:%d:%d", imdbID, season, episode)
	default:
		return nil
	}

	var (
		wg             sync.WaitGroup
		osTracks       []externalCandidate
		subsenseTracks []externalCandidate
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		fetchCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		osTracks = s.fetchOpenSubtitles(fetchCtx, path, season, episode)
	}()
	go func() {
		defer wg.Done()
		fetchCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		subsenseTracks = s.fetchSubSense(fetchCtx, path, season, episode)
	}()
	wg.Wait()

	candidates := make([]externalCandidate, 0, len(osTracks)+len(subsenseTracks))
	candidates = append(candidates, osTracks...)
	candidates = append(candidates, subsenseTracks...)
	if len(candidates) == 0 {
		return nil
	}
	candidates = selectExternalCandidates(candidates, maxExternalTracks)

	tracks := make([]model.SubtitleTrack, 0, len(candidates))
	idCounts := make(map[string]int)
	seenURLs := make(map[string]bool)
	for _, cand := range candidates {
		if cand.url == "" || seenURLs[cand.url] {
			continue
		}
		seenURLs[cand.url] = true
		langKey := sanitizeLangKey(cand.lang)
		index := idCounts[langKey]
		idCounts[langKey]++
		label := cand.sourceLabel + " · " + languageLabel(cand.lang)
		if isHearingImpaired(cand.fileName) {
			label += " · HI"
		}
		tracks = append(tracks, model.SubtitleTrack{
			ID:       fmt.Sprintf("%s-%s-%d", cand.idPrefix, langKey, index),
			Label:    label,
			Language: cand.lang,
			URL:      s.proxyURL(cand.url),
			Format:   "vtt",
		})
	}
	return tracks
}

// selectExternalCandidates orders languages English first and keeps every
// language represented before filling extra slots with the best matching
// alternatives (English alternatives come first). Within a language,
// candidates with the closest high-resolution release match rank above
// camera/HDTS or forced-only tracks, then source reliability breaks ties.
func selectExternalCandidates(candidates []externalCandidate, limit int) []externalCandidate {
	if limit <= 0 || len(candidates) <= 1 {
		return candidates
	}
	preferredRank := make(map[string]int, len(preferredLanguages))
	for i, lang := range preferredLanguages {
		preferredRank[lang] = i
	}
	groups := make(map[string][]externalCandidate)
	langOrder := make([]string, 0, 16)
	seenURLs := make(map[string]bool)
	for _, cand := range candidates {
		if cand.url == "" || seenURLs[cand.url] {
			continue
		}
		seenURLs[cand.url] = true
		if _, exists := groups[cand.lang]; !exists {
			langOrder = append(langOrder, cand.lang)
		}
		groups[cand.lang] = append(groups[cand.lang], cand)
	}
	if len(groups) == 0 {
		return nil
	}
	orderIndex := make(map[string]int, len(langOrder))
	for i, lang := range langOrder {
		orderIndex[lang] = i
	}
	langRank := func(lang string) int {
		if rank, ok := preferredRank[lang]; ok {
			return rank
		}
		return len(preferredLanguages) + orderIndex[lang]
	}
	sort.SliceStable(langOrder, func(i, j int) bool {
		return langRank(langOrder[i]) < langRank(langOrder[j])
	})
	for lang, items := range groups {
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].matchScore != items[j].matchScore {
				return items[i].matchScore > items[j].matchScore
			}
			if items[i].sourceRank != items[j].sourceRank {
				return items[i].sourceRank < items[j].sourceRank
			}
			return false
		})
		groups[lang] = items
	}

	chosenCount := make(map[string]int, len(langOrder))
	selected := make([]externalCandidate, 0, min(limit, len(candidates)))
	// First pass: one best match for every language, English first.
	for _, lang := range langOrder {
		if len(selected) >= limit {
			break
		}
		if len(groups[lang]) > 0 {
			selected = append(selected, groups[lang][0])
			chosenCount[lang] = 1
		}
	}
	// Next passes: extra matching alternatives, English first each round.
	for len(selected) < limit {
		progressed := false
		for _, lang := range langOrder {
			if len(selected) >= limit {
				break
			}
			idx := chosenCount[lang]
			if idx < len(groups[lang]) {
				selected = append(selected, groups[lang][idx])
				chosenCount[lang]++
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	sort.SliceStable(selected, func(i, j int) bool {
		ri, rj := langRank(selected[i].lang), langRank(selected[j].lang)
		if ri != rj {
			return ri < rj
		}
		if selected[i].matchScore != selected[j].matchScore {
			return selected[i].matchScore > selected[j].matchScore
		}
		return selected[i].sourceRank < selected[j].sourceRank
	})
	return selected
}

// fetchOpenSubtitles keeps the best release-matched track per language from
// the keyless OpenSubtitles v3 Stremio addon.
func (s *Service) fetchOpenSubtitles(ctx context.Context, path string, season, episode int) []externalCandidate {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, openSubtitlesV3Base+"/"+path+".json", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	var payload externalSubtitleResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return nil
	}
	best := make(map[string]externalCandidate)
	langOrder := make([]string, 0, 16)
	for _, row := range payload.Subtitles {
		src := strings.TrimSpace(row.URL)
		if !strings.HasPrefix(src, "https://") && !strings.HasPrefix(src, "http://") {
			continue
		}
		if season > 0 && episode > 0 && row.Season > 0 && row.Episode > 0 && (row.Season != season || row.Episode != episode) {
			continue
		}
		lang := strings.ToLower(strings.TrimSpace(row.Lang))
		if lang == "" {
			lang = "und"
		}
		fileName := row.FileName
		if fileName == "" {
			fileName = row.SubtitleFileName
		}
		if !subtitleMatchesEpisode(fileName, row.MovieReleaseName, season, episode) {
			continue
		}
		candidate := externalCandidate{
			idPrefix:    "opensub",
			sourceLabel: "OpenSubtitles",
			lang:        lang,
			url:         src,
			fileName:    fileName,
			releaseName: row.MovieReleaseName,
			matchScore:  subtitleReleaseScore(fileName, row.MovieReleaseName, row.Label+" "+row.ReleaseFormat),
		}
		existing, seen := best[lang]
		if !seen {
			langOrder = append(langOrder, lang)
			best[lang] = candidate
			continue
		}
		if candidate.matchScore > existing.matchScore {
			best[lang] = candidate
		}
	}
	out := make([]externalCandidate, 0, len(langOrder))
	for _, lang := range langOrder {
		out = append(out, best[lang])
	}
	return out
}

// fetchSubSense queries the SubSense aggregator language groups in parallel,
// keeps the best release-matched track per trusted source and language, and
// drops untrusted/AI/translated rows.
func (s *Service) fetchSubSense(ctx context.Context, path string, season, episode int) []externalCandidate {
	type groupResult struct {
		candidates []externalCandidate
	}
	results := make([]groupResult, len(subsenseConfigs))
	var wg sync.WaitGroup
	for i, cfg := range subsenseConfigs {
		wg.Add(1)
		go func(index int, config string) {
			defer wg.Done()
			results[index] = groupResult{candidates: s.fetchSubSenseGroup(ctx, config, path, season, episode)}
		}(i, cfg)
	}
	wg.Wait()

	best := make(map[string]externalCandidate)
	order := make([]string, 0, 24)
	for _, res := range results {
		for _, cand := range res.candidates {
			key := cand.idPrefix + "|" + cand.lang
			existing, seen := best[key]
			if !seen {
				order = append(order, key)
				best[key] = cand
				continue
			}
			if cand.matchScore > existing.matchScore {
				best[key] = cand
			}
		}
	}
	out := make([]externalCandidate, 0, len(order))
	for _, key := range order {
		out = append(out, best[key])
	}
	return out
}

func (s *Service) fetchSubSenseGroup(ctx context.Context, config, path string, season, episode int) []externalCandidate {
	endpoint := subsenseBase + "/" + subsenseUserID + "-" + url.PathEscape(config) + "/subtitles/" + path + ".json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	var payload externalSubtitleResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, subsenseMaxBytes)).Decode(&payload); err != nil {
		return nil
	}
	best := make(map[string]externalCandidate)
	order := make([]string, 0, 16)
	for _, row := range payload.Subtitles {
		src := strings.TrimSpace(row.URL)
		if !strings.HasPrefix(src, "https://") && !strings.HasPrefix(src, "http://") {
			continue
		}
		sourceKey := strings.ToLower(strings.TrimSpace(row.Source))
		info, ok := subsenseTrustedSources[sourceKey]
		if !ok {
			continue
		}
		lang := strings.ToLower(strings.TrimSpace(row.Lang))
		if lang == "" {
			continue
		}
		fileName := row.FileName
		if fileName == "" {
			fileName = row.Label
		}
		if !subtitleMatchesEpisode(fileName, row.MovieReleaseName, season, episode) {
			continue
		}
		candidate := externalCandidate{
			idPrefix:    "subsense-" + info.key,
			sourceLabel: info.label,
			lang:        lang,
			url:         src,
			fileName:    fileName,
			releaseName: row.MovieReleaseName,
			sourceRank:  info.rank,
			matchScore:  subtitleReleaseScore(fileName, row.MovieReleaseName, row.Label+" "+row.ReleaseFormat),
		}
		key := sourceKey + "|" + lang
		existing, seen := best[key]
		if !seen {
			order = append(order, key)
			best[key] = candidate
			continue
		}
		if candidate.matchScore > existing.matchScore {
			best[key] = candidate
		}
	}
	out := make([]externalCandidate, 0, len(order))
	for _, key := range order {
		out = append(out, best[key])
	}
	return out
}

func sanitizeLangKey(lang string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(lang) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "und"
	}
	return b.String()
}

func languageLabel(code string) string {
	if name, ok := languageNames[strings.ToLower(strings.TrimSpace(code))]; ok {
		return name
	}
	return strings.ToUpper(code)
}

func isHearingImpaired(filename string) bool {
	lower := strings.ToLower(filename)
	return strings.Contains(lower, ".hi.") || strings.Contains(lower, ".sdh.") ||
		strings.HasSuffix(lower, ".hi.srt") || strings.HasSuffix(lower, ".sdh.srt")
}

// proxyURL signs an upstream subtitle URL and points the browser at the local
// WebVTT proxy. Tokens are deterministic for a given service instance.
func (s *Service) proxyURL(upstream string) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(upstream))
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(payload))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	token := payload + "." + signature
	return s.baseURL + "/api/subtitles/proxy?t=" + url.QueryEscape(token)
}

func (s *Service) verifyToken(token string) (string, bool) {
	payload, signature, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok || payload == "" || signature == "" {
		return "", false
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(payload))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", false
	}
	upstream := string(raw)
	parsed, err := url.Parse(upstream)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", false
	}
	return upstream, true
}

// ServeProxy fetches a signed subtitle URL, converts it to WebVTT if needed,
// and serves it with permissive cache headers for the browser <track>.
// Converted bodies are also cached in bounded local memory so switching back
// to a track is instant and concurrent requests share one upstream fetch.
func (s *Service) ServeProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	upstream, ok := s.verifyToken(r.URL.Query().Get("t"))
	if !ok {
		http.Error(w, "invalid subtitle token", http.StatusForbidden)
		return
	}

	now := time.Now()
	s.cacheMu.Lock()
	if s.vttCache == nil {
		s.vttCache = make(map[string]vttCacheEntry)
	}
	if s.vttCalls == nil {
		s.vttCalls = make(map[string]*vttCall)
	}
	if entry, ok := s.vttCache[upstream]; ok {
		if now.Before(entry.expiresAt) {
			body := append([]byte(nil), entry.body...)
			s.cacheMu.Unlock()
			serveVTT(w, r, body, "HIT")
			return
		}
		s.vttBytes -= int64(len(entry.body))
		delete(s.vttCache, upstream)
	}
	if call, ok := s.vttCalls[upstream]; ok {
		s.cacheMu.Unlock()
		select {
		case <-call.done:
			if len(call.body) > 0 {
				serveVTT(w, r, append([]byte(nil), call.body...), "HIT")
				return
			}
		case <-r.Context().Done():
			return
		}
		// The leader failed; fetch directly without joining the cache flight.
		body, err := s.fetchVTT(r.Context(), upstream)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		serveVTT(w, r, body, "MISS")
		return
	}
	call := &vttCall{done: make(chan struct{})}
	s.vttCalls[upstream] = call
	s.cacheMu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	body, err := s.fetchVTT(ctx, upstream)
	if err == nil && len(body) > 0 && ctx.Err() == nil {
		s.cacheMu.Lock()
		s.storeVTTCacheLocked(upstream, body, time.Now())
		s.cacheMu.Unlock()
		call.body = append([]byte(nil), body...)
	}
	s.cacheMu.Lock()
	delete(s.vttCalls, upstream)
	close(call.done)
	s.cacheMu.Unlock()

	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	serveVTT(w, r, body, "MISS")
}

func (s *Service) fetchVTT(ctx context.Context, upstream string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstream, nil)
	if err != nil {
		return nil, fmt.Errorf("unable to fetch subtitle")
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/vtt,text/plain,*/*")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("unable to fetch subtitle")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("subtitle source returned an error")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSubtitleBytes+1))
	if err != nil || len(raw) > maxSubtitleBytes {
		return nil, fmt.Errorf("subtitle file is unavailable")
	}
	return ToVTT(raw), nil
}

func (s *Service) storeVTTCacheLocked(upstream string, body []byte, now time.Time) {
	if len(body) == 0 || int64(len(body)) > vttCacheMaxBytes/4 {
		return
	}
	for key, entry := range s.vttCache {
		if !now.Before(entry.expiresAt) {
			s.vttBytes -= int64(len(entry.body))
			delete(s.vttCache, key)
		}
	}
	for len(s.vttCache) >= vttCacheMaxEntries || s.vttBytes+int64(len(body)) > vttCacheMaxBytes {
		oldestKey := ""
		var oldest time.Time
		for key, entry := range s.vttCache {
			if oldestKey == "" || entry.expiresAt.Before(oldest) {
				oldestKey, oldest = key, entry.expiresAt
			}
		}
		if oldestKey == "" {
			break
		}
		s.vttBytes -= int64(len(s.vttCache[oldestKey].body))
		delete(s.vttCache, oldestKey)
	}
	stored := append([]byte(nil), body...)
	s.vttCache[upstream] = vttCacheEntry{body: stored, expiresAt: now.Add(vttCacheTTL)}
	s.vttBytes += int64(len(stored))
}

func serveVTT(w http.ResponseWriter, r *http.Request, body []byte, cacheState string) {
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("X-Subtitle-Cache", cacheState)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}
