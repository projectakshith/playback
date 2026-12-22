package sports

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	nuvioBracketPattern = regexp.MustCompile(`\[[^\]]*\]`)
	nuvioLangPattern    = regexp.MustCompile(`\[[^\]•·]*[•·]\s*([^\]]+)\]`)
)

const (
	nuvioBaseURL            = "https://nuviosports.xyz"
	nuvioLiveCatalogURL     = nuvioBaseURL + "/catalog/tv/nuvio_sports_live.json"
	nuvioNetworksCatalogURL = nuvioBaseURL + "/catalog/tv/nuvio_sports_networks.json?genre=Sports"
	nuvioStreamsTTL         = 60 * time.Second
	nuvioStreamsMax         = 14
)

// ErrInvalidStreamID marks a request for a stream id outside the Nuvio
// catalog namespace.
var ErrInvalidStreamID = fmt.Errorf("invalid sports stream id")

var nuvioIDPattern = regexp.MustCompile(`^nuvio_sport_[a-zA-Z0-9_-]{1,120}$`)

type nuvioCatalog struct {
	Metas []nuvioMeta `json:"metas"`
}

type nuvioMeta struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Genres      []string   `json:"genres"`
	Description string     `json:"description"`
	ReleaseInfo string     `json:"releaseInfo"`
	Released    string     `json:"released"`
	Poster      string     `json:"poster"`
	Background  string     `json:"background"`
	Cast        []string   `json:"cast"`
	Team1       *nuvioTeam `json:"team1"`
	Team2       *nuvioTeam `json:"team2"`
}

type nuvioTeam struct {
	Name string `json:"name"`
	Logo string `json:"logo"`
}

type nuvioStreamResponse struct {
	Streams []struct {
		URL           string `json:"url"`
		Score         int    `json:"score"`
		Name          string `json:"name"`
		Title         string `json:"title"`
		BehaviorHints struct {
			ProxyHeaders struct {
				Request map[string]string `json:"request"`
			} `json:"proxyHeaders"`
		} `json:"behaviorHints"`
	} `json:"streams"`
}

func cleanNuvioName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, "📺")
	return strings.TrimSpace(name)
}

func cleanNuvioEventName(name string) string {
	name = strings.TrimSpace(name)
	for _, prefix := range []string{"🔴 LIVE:", "LIVE:", "Live:", "🔴 Live:"} {
		if strings.HasPrefix(name, prefix) {
			name = strings.TrimSpace(strings.TrimPrefix(name, prefix))
			break
		}
	}
	return name
}

func nuvioCategory(genres []string) string {
	if len(genres) == 0 {
		return "Other"
	}
	raw := strings.ToLower(strings.TrimSpace(genres[0]))
	switch raw {
	case "football", "soccer":
		return "Soccer"
	case "american football", "nfl":
		return "American Football"
	case "basketball", "nba":
		return "Basketball"
	case "hockey", "nhl":
		return "Hockey"
	case "baseball", "mlb":
		return "Baseball"
	case "motorsport", "motogp", "f1":
		return "Motorsport"
	case "mma", "ufc":
		return "MMA"
	case "tennis":
		return "Tennis"
	case "cricket":
		return "Cricket"
	case "golf":
		return "Golf"
	case "darts":
		return "Darts"
	case "rugby":
		return "Rugby"
	case "":
		return "Other"
	}
	return titleWords(raw)
}

func titleWords(value string) string {
	words := strings.Fields(strings.ToLower(value))
	for i, word := range words {
		if word == "" {
			continue
		}
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}

func nuvioTournament(description string) string {
	for _, line := range strings.Split(description, "\n") {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"🏆 League:", "League:"} {
			if strings.HasPrefix(line, prefix) {
				return strings.TrimSpace(strings.TrimPrefix(line, prefix))
			}
		}
	}
	return ""
}

// fetchNuvioNetworks returns the 24/7 live sports network catalog. Streams are
// resolved on demand through ResolveStreams so a sports snapshot stays fast.
func (c *Client) fetchNuvioNetworks(ctx context.Context) ([]Channel, error) {
	body, err := c.get(ctx, nuvioNetworksCatalogURL, nil)
	if err != nil {
		return nil, err
	}
	var catalog nuvioCatalog
	if err := json.Unmarshal(body, &catalog); err != nil {
		return nil, fmt.Errorf("decode nuvio networks: %w", err)
	}
	out := make([]Channel, 0, len(catalog.Metas))
	for _, meta := range catalog.Metas {
		id := strings.TrimSpace(meta.ID)
		if !nuvioIDPattern.MatchString(id) {
			continue
		}
		name := cleanNuvioName(meta.Name)
		if name == "" {
			continue
		}
		out = append(out, Channel{
			ID:         id,
			Name:       name,
			Poster:     strings.TrimSpace(meta.Poster),
			Source:     "nuvio",
			Resolvable: true,
		})
	}
	return out, nil
}

// fetchNuvioEvents returns live sports events from Nuvio Live Sports. Each
// event's streams are resolved on demand via ResolveStreams.
func (c *Client) fetchNuvioEvents(ctx context.Context, verifyStreams bool) ([]Event, error) {
	body, err := c.get(ctx, nuvioLiveCatalogURL, nil)
	if err != nil {
		return nil, err
	}
	var catalog nuvioCatalog
	if err := json.Unmarshal(body, &catalog); err != nil {
		return nil, fmt.Errorf("decode nuvio live events: %w", err)
	}
	out := make([]Event, 0, len(catalog.Metas))
	for _, meta := range catalog.Metas {
		id := strings.TrimSpace(meta.ID)
		if !nuvioIDPattern.MatchString(id) {
			continue
		}
		name := cleanNuvioEventName(meta.Name)
		if name == "" {
			continue
		}
		event := Event{
			ID:         id,
			Category:   nuvioCategory(meta.Genres),
			Event:      name,
			Tournament: nuvioTournament(meta.Description),
			Poster:     strings.TrimSpace(meta.Poster),
			Background: strings.TrimSpace(meta.Background),
			Source:     "nuvio",
			Resolvable: true,
		}
		if len(meta.Cast) > 0 {
			event.HomeTeam = strings.TrimSpace(meta.Cast[0])
		}
		if len(meta.Cast) > 1 {
			event.AwayTeam = strings.TrimSpace(meta.Cast[1])
		}
		if meta.Team1 != nil && strings.TrimSpace(meta.Team1.Name) != "" {
			event.HomeTeam = strings.TrimSpace(meta.Team1.Name)
			event.HomeLogo = strings.TrimSpace(meta.Team1.Logo)
		}
		if meta.Team2 != nil && strings.TrimSpace(meta.Team2.Name) != "" {
			event.AwayTeam = strings.TrimSpace(meta.Team2.Name)
			event.AwayLogo = strings.TrimSpace(meta.Team2.Logo)
		}
		upperName := strings.ToUpper(meta.Name + " " + meta.ReleaseInfo)
		if strings.Contains(upperName, "LIVE") {
			event.Status = "live"
			event.Time = "LIVE"
		} else if released, err := time.Parse(time.RFC3339, strings.TrimSpace(meta.Released)); err == nil {
			event.Time = released.UTC().Format("15:04 UTC")
			event.Status = "NS"
		}
		out = append(out, event)
	}
	if len(out) == 0 {
		return out, nil
	}
	// Live catalog entries are scheduled/claimed events; resolve their HLS
	// mirrors now (bounded concurrency) so the player only exposes events that
	// actually have at least one playable stream. This runs in parallel across
	// events and is cached for a minute per id.
	sem := make(chan struct{}, 12)
	var wg sync.WaitGroup
	for i := range out {
		wg.Add(1)
		sem <- struct{}{}
		go func(index int) {
			defer wg.Done()
			defer func() { <-sem }()
			choices, err := c.resolveStreamsForEvent(ctx, out[index].ID, out[index].Category)
			if err != nil || len(choices) == 0 {
				return
			}
			if verifyStreams {
				choices = c.probeChoices(ctx, choices, 4)
			}
			if len(choices) == 0 {
				return
			}
			urls := make([]string, 0, len(choices))
			labels := make([]string, 0, len(choices))
			headers := make([]map[string]string, 0, len(choices))
			for _, choice := range choices {
				urls = append(urls, choice.URL)
				labels = append(labels, choice.Label)
				headers = append(headers, copyStreamHeaders(choice.Headers))
			}
			out[index].Streams = urls
			out[index].StreamLabels = labels
			out[index].StreamHeaders = headers
		}(i)
	}
	wg.Wait()
	playable := out[:0]
	for _, event := range out {
		if len(event.Streams) > 0 {
			playable = append(playable, event)
		}
	}
	return playable, nil
}

// ResolveStreams fetches the direct HLS mirrors for one Nuvio live event or
// network channel. Results are cached briefly per id.
func (c *Client) ResolveStreams(ctx context.Context, id string) ([]StreamChoice, error) {
	return c.resolveStreams(ctx, id, "")
}

func (c *Client) resolveStreamsForEvent(ctx context.Context, id, category string) ([]StreamChoice, error) {
	return c.resolveStreams(ctx, id, category)
}

// sportStreamKeywords returns title keywords that strongly identify a feed
// for a sport category. When at least one mirror mentions one of these terms,
// the player offers only those feeds so a cricket match never opens a generic
// channel that currently happens to be showing skiing or racing.
func sportStreamKeywords(category string) []string {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "cricket":
		return []string{"cricket", "willow", "star sports", "sports18", "ten sports", "sony ten"}
	case "soccer", "football":
		return []string{"football", "soccer", "futbol", "fútbol", "fussball", "calcio", "laliga", "la liga", "premier league", "champions league", "serie a", "bundesliga", "ligue 1", "copa", "eredivisie"}
	case "basketball":
		return []string{"basketball", "baloncesto", "nba", "euroleague", "euro league", "acb", "ncaa"}
	case "hockey":
		return []string{"hockey", "nhl", "khl", "shl", "liiga"}
	case "tennis":
		return []string{"tennis", "atp", "wta"}
	case "motorsport", "f1":
		return []string{"f1", "formula", "motogp", "moto gp", "motorsport", "racing", "nascar", "indycar", "rally", "speedway", "grand prix"}
	case "american football", "nfl":
		return []string{"nfl", "american football", "college football"}
	case "mma":
		return []string{"ufc", "mma", "fight"}
	case "baseball":
		return []string{"baseball", "mlb"}
	case "rugby":
		return []string{"rugby"}
	case "golf":
		return []string{"golf"}
	case "darts":
		return []string{"darts"}
	case "volleyball":
		return []string{"volleyball"}
	case "handball":
		return []string{"handball"}
	case "wwe":
		return []string{"wwe"}
	}
	return nil
}

func (c *Client) resolveStreams(ctx context.Context, id string, category string) ([]StreamChoice, error) {
	id = strings.TrimSpace(id)
	if !nuvioIDPattern.MatchString(id) {
		return nil, ErrInvalidStreamID
	}
	c.streamMu.Lock()
	if hit, ok := c.streamCache[id]; ok && time.Now().Before(hit.expiresAt) {
		out := make([]StreamChoice, len(hit.choices))
		for i, choice := range hit.choices {
			choice.Headers = copyStreamHeaders(choice.Headers)
			out[i] = choice
		}
		c.streamMu.Unlock()
		return out, nil
	}
	c.streamMu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	endpoint := nuvioBaseURL + "/stream/tv/" + url.PathEscape(id) + ".json"
	body, err := c.get(ctx, endpoint, nil)
	if err != nil {
		return nil, err
	}
	var payload nuvioStreamResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode nuvio streams: %w", err)
	}
	type scored struct {
		url      string
		score    int
		order    int
		title    string
		label    string
		language string
		headers  map[string]string
	}
	candidates := make([]scored, 0, len(payload.Streams))
	seen := make(map[string]bool)
	for i, stream := range payload.Streams {
		raw := strings.TrimSpace(stream.URL)
		lower := strings.ToLower(raw)
		if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
			continue
		}
		if !strings.Contains(lower, ".m3u8") && !strings.Contains(lower, "/api/manifest/") {
			continue
		}
		if seen[raw] {
			continue
		}
		seen[raw] = true
		score := stream.Score
		if score == 0 {
			score = 1
		}
		candidates = append(candidates, scored{
			url:      raw,
			score:    score,
			order:    i,
			title:    strings.ToLower(stream.Name + " " + stream.Title),
			label:    nuvioStreamLabel(stream.Name, stream.Title),
			language: nuvioStreamLanguage(stream.Title),
			headers:  sanitizeStreamHeaders(stream.BehaviorHints.ProxyHeaders.Request),
		})
	}
	if keywords := sportStreamKeywords(category); len(keywords) > 0 {
		specific := make([]scored, 0, len(candidates))
		for _, candidate := range candidates {
			for _, keyword := range keywords {
				if strings.Contains(candidate.title, keyword) {
					specific = append(specific, candidate)
					break
				}
			}
		}
		if len(specific) > 0 {
			candidates = specific
		}
	}
	// Prefer English-language feeds when any are offered (e.g. Sky Sports F1
	// has UK/English plus German and Italian simulcasts). Non-English feeds
	// remain only when the source has no English option.
	english := make([]scored, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.language == "english" || candidate.language == "eng" || candidate.language == "en" {
			english = append(english, candidate)
		}
	}
	if len(english) > 0 {
		candidates = english
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].order < candidates[j].order
	})
	if len(candidates) > nuvioStreamsMax {
		candidates = candidates[:nuvioStreamsMax]
	}
	choices := make([]StreamChoice, 0, len(candidates))
	seenLabels := make(map[string]bool)
	for _, candidate := range candidates {
		label := strings.TrimSpace(candidate.label)
		if label == "" {
			label = "Live stream"
		}
		if seenLabels[label] {
			continue
		}
		seenLabels[label] = true
		choices = append(choices, StreamChoice{URL: candidate.url, Label: label, Headers: candidate.headers})
	}
	cached := make([]StreamChoice, len(choices))
	for i, choice := range choices {
		choice.Headers = copyStreamHeaders(choice.Headers)
		cached[i] = choice
	}
	c.streamMu.Lock()
	c.streamCache[id] = cachedStreams{choices: cached, expiresAt: time.Now().Add(nuvioStreamsTTL)}
	c.streamMu.Unlock()
	return choices, nil
}

// sanitizeStreamHeaders keeps upstream-required request headers supplied by
// the Nuvio stream metadata (typically User-Agent/Referer/Origin for DaddyLive
// or Kaizu feeds) while dropping transport-level headers the proxy manages.
func sanitizeStreamHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	blocked := map[string]bool{
		"host": true, "content-length": true, "connection": true, "transfer-encoding": true,
		"upgrade": true, "accept-encoding": true, "range": true, "if-range": true,
		"proxy-connection": true, "te": true, "trailer": true,
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" || strings.ContainsAny(key, "\r\n:") || strings.ContainsAny(value, "\r\n") {
			continue
		}
		if blocked[strings.ToLower(key)] {
			continue
		}
		out[http.CanonicalHeaderKey(key)] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func copyStreamHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

// ResolveWorkingStreams resolves a Nuvio channel and keeps only mirrors that
// answer with a playable HLS manifest and media segment. Used by the on-demand
// channel endpoint so opening a network lands on a working feed first.
func (c *Client) ResolveWorkingStreams(ctx context.Context, id string) ([]StreamChoice, error) {
	id = strings.TrimSpace(id)
	c.streamMu.Lock()
	if hit, ok := c.streamCache[id]; ok && hit.verified && time.Now().Before(hit.expiresAt) {
		out := make([]StreamChoice, len(hit.choices))
		for i, choice := range hit.choices {
			choice.Headers = copyStreamHeaders(choice.Headers)
			out[i] = choice
		}
		c.streamMu.Unlock()
		return out, nil
	}
	c.streamMu.Unlock()

	choices, err := c.ResolveStreams(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(choices) == 0 {
		return nil, nil
	}
	working := c.probeChoices(ctx, choices, 8)
	if len(working) > 0 {
		c.streamMu.Lock()
		cached := make([]StreamChoice, len(working))
		for i, choice := range working {
			choice.Headers = copyStreamHeaders(choice.Headers)
			cached[i] = choice
		}
		c.streamCache[id] = cachedStreams{choices: cached, expiresAt: time.Now().Add(nuvioStreamsTTL), verified: true}
		c.streamMu.Unlock()
		return working, nil
	}
	// Keep the first few raw candidates as a fallback in case the probe was
	// just too slow; the browser player can still fail over across them.
	if len(choices) > 4 {
		choices = choices[:4]
	}
	return choices, nil
}

// probeChoices verifies candidates concurrently and returns the ones whose
// manifest + first media segment actually load, preserving candidate order.
func (c *Client) probeChoices(ctx context.Context, choices []StreamChoice, maxProbe int) []StreamChoice {
	if len(choices) == 0 || maxProbe <= 0 {
		return nil
	}
	if maxProbe < len(choices) {
		choices = choices[:maxProbe]
	}
	probeCtx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	ok := make([]bool, len(choices))
	var wg sync.WaitGroup
	for i, choice := range choices {
		wg.Add(1)
		go func(index int, choice StreamChoice) {
			defer wg.Done()
			ok[index] = probeStreamChoice(probeCtx, choice)
		}(i, choice)
	}
	wg.Wait()
	working := make([]StreamChoice, 0, len(choices))
	for i, passed := range ok {
		if passed {
			working = append(working, choices[i])
		}
	}
	return working
}

var probeHTTPClient = &http.Client{
	Timeout: 8 * time.Second,
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       45 * time.Second,
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 7 * time.Second,
	},
}

func probeStreamChoice(ctx context.Context, choice StreamChoice) bool {
	baseHeaders := make(map[string]string, len(choice.Headers)+2)
	for key, value := range choice.Headers {
		baseHeaders[key] = value
	}
	if baseHeaders["User-Agent"] == "" {
		baseHeaders["User-Agent"] = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	}
	baseHeaders["Accept"] = "*/*"

	fetch := func(rawURL string, limit int64, rangeHeader string) ([]byte, *url.URL, bool) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, nil, false
		}
		for key, value := range baseHeaders {
			req.Header.Set(key, value)
		}
		if rangeHeader != "" {
			req.Header.Set("Range", rangeHeader)
		}
		resp, err := probeHTTPClient.Do(req)
		if err != nil {
			return nil, nil, false
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, nil, false
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		if err != nil || len(body) == 0 {
			return nil, nil, false
		}
		return body, resp.Request.URL, true
	}

	body, currentURL, ok := fetch(choice.URL, 512<<10, "")
	if !ok || currentURL == nil {
		return false
	}
	text := string(body)
	if !strings.Contains(text, "#EXTM3U") {
		return false
	}
	// Master playlist: probe the first variant playlist.
	if strings.Contains(text, "#EXT-X-STREAM-INF") {
		variant := firstPlaylistURL(text, currentURL)
		if variant == "" {
			return false
		}
		body, currentURL, ok = fetch(variant, 1<<20, "")
		if !ok || currentURL == nil {
			return false
		}
		text = string(body)
		if !strings.Contains(text, "#EXTM3U") {
			return false
		}
	}
	segment := lastPlaylistURL(text, currentURL)
	if segment == "" {
		return false
	}
	// Pull the first bytes of one live segment to catch manifest-only mirrors
	// whose CDN segments 403/502.
	segBody, _, ok := fetch(segment, 128<<10, "bytes=0-131071")
	if !ok || len(segBody) < 256 {
		return false
	}
	trimmed := strings.TrimSpace(string(segBody[:minInt(len(segBody), 256)]))
	if strings.HasPrefix(strings.ToLower(trimmed), "<!doctype") || strings.HasPrefix(strings.ToLower(trimmed), "<html") {
		return false
	}
	return true
}

func playlistLines(text string) []string {
	lines := make([]string, 0)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func firstPlaylistURL(text string, base *url.URL) string {
	lines := playlistLines(text)
	if len(lines) == 0 {
		return ""
	}
	ref, err := url.Parse(lines[0])
	if err != nil {
		return ""
	}
	return base.ResolveReference(ref).String()
}

func lastPlaylistURL(text string, base *url.URL) string {
	lines := playlistLines(text)
	if len(lines) == 0 {
		return ""
	}
	ref, err := url.Parse(lines[len(lines)-1])
	if err != nil {
		return ""
	}
	return base.ResolveReference(ref).String()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func nuvioStreamLanguage(title string) string {
	lines := strings.Split(strings.ReplaceAll(title, "\r", ""), "\n")
	if len(lines) == 0 {
		return ""
	}
	if m := nuvioLangPattern.FindStringSubmatch(lines[0]); len(m) > 1 {
		return strings.ToLower(strings.TrimSpace(m[1]))
	}
	return ""
}

// nuvioStreamLabel turns Nuvio's title text into a compact source-picker
// label such as "DaddyLive · Willow Cricket · English · HD".
func nuvioStreamLabel(name, title string) string {
	lines := strings.Split(strings.ReplaceAll(title, "\r", ""), "\n")
	head := strings.TrimSpace(lines[0])
	if head == "" {
		head = strings.TrimSpace(name)
	}
	providerRaw, channelRaw := "", head
	if left, right, ok := strings.Cut(head, "|"); ok {
		providerRaw, channelRaw = left, right
	}
	provider := cleanNuvioLabel(providerRaw)
	if idx := strings.Index(provider, "["); idx > 0 {
		provider = strings.TrimSpace(provider[:idx])
	}
	language := ""
	if m := nuvioLangPattern.FindStringSubmatch(channelRaw); len(m) > 1 {
		language = strings.TrimSpace(m[1])
	}
	channel := cleanNuvioLabel(nuvioBracketPattern.ReplaceAllString(channelRaw, " "))
	channel = strings.TrimSpace(strings.Trim(channel, "-–|·"))
	quality := ""
	if len(lines) > 1 {
		qline := cleanNuvioLabel(lines[1])
		if after, ok := strings.CutPrefix(qline, "Quality:"); ok {
			fields := strings.Fields(strings.TrimSpace(after))
			if len(fields) > 0 {
				q := strings.Trim(fields[0], ".,")
				switch strings.ToLower(q) {
				case "", "unknown", "raw":
				default:
					quality = q
				}
			}
		}
	}
	parts := make([]string, 0, 4)
	for _, part := range []string{provider, channel, language, quality} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return "Live stream"
	}
	return strings.Join(parts, " · ")
}

// cleanNuvioLabel removes emoji/flag glyphs and collapses whitespace. It keeps
// ASCII punctuation, middle dots, and non-emoji symbols such as arrows out.
func cleanNuvioLabel(value string) string {
	var out strings.Builder
	for _, r := range value {
		switch {
		case r >= 0x1F000 && r <= 0x1FAFF:
			continue
		case r >= 0x2190 && r <= 0x2BFF:
			continue
		case r == 0xFE0F || r == 0xFE0E || r == 0x200D:
			continue
		default:
			out.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(out.String()), " ")
}
