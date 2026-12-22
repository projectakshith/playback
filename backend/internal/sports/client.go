// Package sports aggregates live sports fixtures (CDNLiveTV schedule API) and
// public live sports channels (Famelack dataset).
package sports

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	famelackSportsURL = "https://raw.githubusercontent.com/famelack/famelack-data/main/tv/categories/sports.json"
	cdnLiveTVURL      = "https://api.cdnlivetv.tv/api/v1/events/sports/?user=cdnlivetv&plan=free"
	userAgent         = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

type Channel struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Country   string   `json:"country,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Streams   []string `json:"streams"`
	// Poster is an optional artwork/logo image URL for card UIs.
	Poster string `json:"poster,omitempty"`
	// Source identifies the feed (famelack, iptv-org, nuvio). Resolvable
	// channels have their streams fetched on demand via ResolveStreams.
	Source     string `json:"source,omitempty"`
	Resolvable bool   `json:"resolvable,omitempty"`
}

type Event struct {
	ID         string `json:"id"`
	Category   string `json:"category"`
	Event      string `json:"event"`
	HomeTeam   string `json:"homeTeam,omitempty"`
	AwayTeam   string `json:"awayTeam,omitempty"`
	HomeLogo   string `json:"homeLogo,omitempty"`
	AwayLogo   string `json:"awayLogo,omitempty"`
	Time       string `json:"time,omitempty"`
	Tournament string `json:"tournament,omitempty"`
	Country    string `json:"country,omitempty"`
	Status     string `json:"status,omitempty"`
	// Poster/Background are optional card/hero artwork for live events.
	Poster        string              `json:"poster,omitempty"`
	Background    string              `json:"background,omitempty"`
	HomeScore     string              `json:"homeScore,omitempty"`
	AwayScore     string              `json:"awayScore,omitempty"`
	LeagueLogo    string              `json:"leagueLogo,omitempty"`
	Streams       []string            `json:"streams,omitempty"`
	StreamLabels  []string            `json:"streamLabels,omitempty"`
	StreamHeaders []map[string]string `json:"-"`
	// Source/Resolvable mirror Channel: Nuvio live events resolve their HLS
	// mirrors on demand through ResolveStreams.
	Source     string `json:"source,omitempty"`
	Resolvable bool   `json:"resolvable,omitempty"`
}

type CategoryCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Snapshot struct {
	Events     []Event         `json:"events"`
	Categories []CategoryCount `json:"categories,omitempty"`
	Channels   []Channel       `json:"channels"`
	UpdatedAt  time.Time       `json:"updatedAt"`
	Warnings   []string        `json:"warnings,omitempty"`
}

type Client struct {
	http *http.Client
	ttl  time.Duration

	mu         sync.Mutex
	cached     Snapshot
	expiresAt  time.Time
	lastEvents []Event
	lastCats   []CategoryCount
	refreshing bool

	streamMu    sync.Mutex
	streamCache map[string]cachedStreams
}

// StreamChoice is one resolved mirror URL plus a human-readable label
// (provider and channel name) for the player source picker.
type StreamChoice struct {
	URL     string            `json:"url"`
	Label   string            `json:"label,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

type cachedStreams struct {
	choices   []StreamChoice
	expiresAt time.Time
	verified  bool
}

func NewClient() *Client {
	return &Client{
		http:        &http.Client{Timeout: 15 * time.Second},
		ttl:         3 * time.Minute,
		streamCache: make(map[string]cachedStreams),
	}
}

func (c *Client) Snapshot(ctx context.Context, bypassCache bool) (Snapshot, error) {
	c.mu.Lock()
	hasCache := len(c.cached.Channels) > 0 || len(c.cached.Events) > 0
	fresh := hasCache && time.Now().Before(c.expiresAt)
	cached := c.cached
	c.mu.Unlock()

	if !bypassCache && fresh {
		return cached, nil
	}
	// Serve the last good snapshot immediately and refresh in the background
	// once it expires. Refreshing Nuvio live-event streams can take several
	// seconds, which should never block the sports page.
	if !bypassCache && hasCache {
		c.refreshAsync()
		return cached, nil
	}

	// Cold request: build quickly without stream probes, then warm the cache in
	// the background with verified streams.
	if ctx == nil {
		ctx = context.Background()
	}
	quickCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	snap, err := c.fetchSnapshot(quickCtx, false)
	if err == nil {
		c.refreshAsync()
	}
	return snap, err
}

// Warm starts a background snapshot build (used on server startup so the
// first sports page request usually hits a warm cache).
func (c *Client) Warm() {
	c.refreshAsync()
}

func (c *Client) refreshAsync() {
	c.mu.Lock()
	if c.refreshing {
		c.mu.Unlock()
		return
	}
	c.refreshing = true
	c.mu.Unlock()
	go func() {
		defer func() {
			c.mu.Lock()
			c.refreshing = false
			c.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		_, _ = c.fetchSnapshot(ctx, true)
	}()
}

func (c *Client) fetchSnapshot(ctx context.Context, verifyStreams bool) (Snapshot, error) {

	var (
		famelackCh, iptvCh, nuvioCh, fastCh []Channel
		cdnEvents, nuvioEvents, espnEv      []Event
		famelackErr, iptvErr, nuvioChErr    error
		fastErr                             error
		cdnErr, nuvioErr, espnErr           error
		wg                                  sync.WaitGroup
	)
	wg.Add(7)
	go func() {
		defer wg.Done()
		famelackCh, famelackErr = c.fetchChannels(ctx)
	}()
	go func() {
		defer wg.Done()
		iptvCh, iptvErr = c.fetchIPTVChannels(ctx)
	}()
	go func() {
		defer wg.Done()
		nuvioCh, nuvioChErr = c.fetchNuvioNetworks(ctx)
	}()
	go func() {
		defer wg.Done()
		cdnEvents, _, cdnErr = c.fetchEvents(ctx)
	}()
	go func() {
		defer wg.Done()
		nuvioEvents, nuvioErr = c.fetchNuvioEvents(ctx, verifyStreams)
	}()
	go func() {
		defer wg.Done()
		espnEv, espnErr = c.fetchESPNEvents(ctx)
	}()
	go func() {
		defer wg.Done()
		fastCh, fastErr = c.fetchFASTChannels(ctx)
	}()
	wg.Wait()

	channels := mergeChannels(famelackCh, nuvioCh, iptvCh, fastCh)
	// Prefer playable Nuvio events over duplicate schedule/score entries from
	// CDNLiveTV or ESPN, then keep the richest remaining schedule.
	events := mergeEvents(nuvioEvents, espnEv, cdnEvents)

	warnings := make([]string, 0, 7)
	if famelackErr != nil {
		warnings = append(warnings, "famelack: "+famelackErr.Error())
	}
	if iptvErr != nil {
		warnings = append(warnings, "iptv-org: "+iptvErr.Error())
	}
	if nuvioChErr != nil {
		warnings = append(warnings, "nuvio networks: "+nuvioChErr.Error())
	}
	if nuvioErr != nil {
		warnings = append(warnings, "nuvio live: "+nuvioErr.Error())
	}
	if cdnErr != nil {
		warnings = append(warnings, "cdnlivetv: "+cdnErr.Error())
	}
	if espnErr != nil {
		warnings = append(warnings, "espn: "+espnErr.Error())
	}
	if fastErr != nil {
		warnings = append(warnings, "fast: "+fastErr.Error())
	}
	if len(events) == 0 {
		// Keep serving the last successful schedule when every feed resets
		// the connection transiently.
		c.mu.Lock()
		staleEvents := append([]Event(nil), c.lastEvents...)
		c.mu.Unlock()
		if len(staleEvents) > 0 {
			events = staleEvents
			warnings = append(warnings, "events: using cached schedule")
		}
	}
	if len(channels) == 0 && len(events) == 0 {
		return Snapshot{}, fmt.Errorf("sports feeds unavailable: %v; %v; %v", famelackErr, iptvErr, nuvioErr)
	}

	// Live events first, then scheduled ones; stable within each status so
	// each source keeps its own ordering.
	sort.SliceStable(events, func(i, j int) bool {
		li := strings.EqualFold(events[i].Status, "live")
		lj := strings.EqualFold(events[j].Status, "live")
		return li && !lj
	})
	cats := countCategories(events)
	if len(events) > 0 {
		c.mu.Lock()
		c.lastEvents, c.lastCats = append([]Event(nil), events...), cats
		c.mu.Unlock()
	}

	snap := Snapshot{
		Events:     events,
		Categories: cats,
		Channels:   channels,
		UpdatedAt:  time.Now().UTC(),
		Warnings:   warnings,
	}
	if snap.Events == nil {
		snap.Events = []Event{}
	}
	if snap.Channels == nil {
		snap.Channels = []Channel{}
	}
	if snap.Categories == nil {
		snap.Categories = []CategoryCount{}
	}

	c.mu.Lock()
	c.cached = snap
	c.expiresAt = time.Now().Add(c.ttl)
	c.mu.Unlock()
	return snap, nil
}

// mergeChannels combines channel feeds in priority order, de-duplicating by
// case-insensitive channel name so the same network is not listed twice.
func mergeChannels(groups ...[]Channel) []Channel {
	out := make([]Channel, 0)
	index := make(map[string]int)
	for _, group := range groups {
		for _, channel := range group {
			name := strings.TrimSpace(channel.Name)
			if name == "" {
				continue
			}
			channel.Name = name
			key := strings.ToLower(name)
			if existingIndex, exists := index[key]; exists {
				existing := &out[existingIndex]
				// Merge additional mirrors/logos from duplicate entries so a
				// channel listed by Famelack/IPTV also gets FAST streams.
				for _, stream := range channel.Streams {
					stream = strings.TrimSpace(stream)
					if stream == "" {
						continue
					}
					seenStream := false
					for _, current := range existing.Streams {
						if current == stream {
							seenStream = true
							break
						}
					}
					if !seenStream {
						existing.Streams = append(existing.Streams, stream)
					}
				}
				if existing.Poster == "" && channel.Poster != "" {
					existing.Poster = channel.Poster
				}
				if existing.Country == "" && channel.Country != "" {
					existing.Country = channel.Country
				}
				if len(existing.Languages) == 0 && len(channel.Languages) > 0 {
					existing.Languages = channel.Languages
				}
				if existing.Source == "" && channel.Source != "" {
					existing.Source = channel.Source
				}
				continue
			}
			index[key] = len(out)
			out = append(out, channel)
		}
	}
	return out
}

// mergeEvents combines event feeds in priority order and drops duplicate
// matchups (same teams/title) so a playable Nuvio stream hides the matching
// scoreboard/fixture copy.
func mergeEvents(groups ...[]Event) []Event {
	out := make([]Event, 0)
	seen := make(map[string]bool)
	for _, group := range groups {
		for _, event := range group {
			key := canonicalEventName(event.Event)
			if key == "" {
				key = strings.ToLower(event.ID)
			}
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, event)
		}
	}
	return out
}

func canonicalEventName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func countCategories(events []Event) []CategoryCount {
	counts := make(map[string]int)
	for _, event := range events {
		name := strings.TrimSpace(event.Category)
		if name == "" {
			continue
		}
		counts[name]++
	}
	out := make([]CategoryCount, 0, len(counts))
	for name, count := range counts {
		out = append(out, CategoryCount{Name: name, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (c *Client) fetchChannels(ctx context.Context) ([]Channel, error) {
	body, err := c.get(ctx, famelackSportsURL, nil)
	if err != nil {
		return nil, err
	}
	var raw []struct {
		NanoID    string   `json:"nanoid"`
		Name      string   `json:"name"`
		Country   string   `json:"country"`
		Languages []string `json:"languages"`
		Sources   struct {
			Streams []string `json:"streams"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode famelack: %w", err)
	}
	out := make([]Channel, 0, len(raw))
	for _, item := range raw {
		streams := make([]string, 0, len(item.Sources.Streams))
		for _, stream := range item.Sources.Streams {
			if s := strings.TrimSpace(stream); s != "" {
				streams = append(streams, s)
			}
		}
		if item.Name == "" || len(streams) == 0 {
			continue
		}
		id := item.NanoID
		if id == "" {
			id = strings.ToLower(strings.ReplaceAll(item.Name, " ", "-"))
		}
		out = append(out, Channel{
			ID:        id,
			Name:      item.Name,
			Country:   item.Country,
			Languages: item.Languages,
			Streams:   streams,
			Source:    "famelack",
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (c *Client) fetchEvents(ctx context.Context) ([]Event, []CategoryCount, error) {
	headers := map[string]string{
		"Origin":  "https://cdnlivetv.tv",
		"Referer": "https://cdnlivetv.tv/",
	}
	body, err := c.getWithRetry(ctx, cdnLiveTVURL, headers, 3)
	if err != nil {
		return nil, nil, err
	}

	type cdnEvent struct {
		GameID      string `json:"gameID"`
		Event       string `json:"event"`
		HomeTeam    string `json:"homeTeam"`
		AwayTeam    string `json:"awayTeam"`
		HomeTeamIMG string `json:"homeTeamIMG"`
		AwayTeamIMG string `json:"awayTeamIMG"`
		Time        string `json:"time"`
		Tournament  string `json:"tournament"`
		Country     string `json:"country"`
		Status      string `json:"status"`
	}

	// The payload nests category arrays alongside numeric metadata fields such
	// as total_events_soccer; decode dynamically and keep only array values.
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return nil, nil, fmt.Errorf("decode cdnlivetv: %w", err)
	}

	type categoryRows struct {
		name string
		rows []cdnEvent
	}
	categories := make([]categoryRows, 0)

	for _, rawTop := range top {
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(rawTop, &inner); err != nil {
			continue
		}
		for name, rawValue := range inner {
			var rows []cdnEvent
			if err := json.Unmarshal(rawValue, &rows); err != nil || len(rows) == 0 {
				continue
			}
			categories = append(categories, categoryRows{name: name, rows: rows})
		}
	}
	sort.Slice(categories, func(i, j int) bool { return categories[i].name < categories[j].name })

	events := make([]Event, 0)
	cats := make([]CategoryCount, 0)
	for _, category := range categories {
		count := 0
		for i, row := range category.rows {
			if strings.EqualFold(strings.TrimSpace(row.Status), "CANC") {
				continue
			}
			title := strings.TrimSpace(row.Event)
			if title == "" && (row.HomeTeam != "" || row.AwayTeam != "") {
				title = strings.TrimSpace(row.HomeTeam + " vs " + row.AwayTeam)
			}
			if title == "" {
				title = row.Tournament
			}
			if title == "" {
				continue
			}
			id := row.GameID
			if id == "" {
				id = fmt.Sprintf("%s-%d", strings.ToLower(category.name), i)
			}
			events = append(events, Event{
				ID:         id,
				Category:   category.name,
				Event:      title,
				HomeTeam:   row.HomeTeam,
				AwayTeam:   row.AwayTeam,
				HomeLogo:   row.HomeTeamIMG,
				AwayLogo:   row.AwayTeamIMG,
				Time:       row.Time,
				Tournament: row.Tournament,
				Country:    row.Country,
				Status:     row.Status,
			})
			count++
		}
		if count > 0 {
			cats = append(cats, CategoryCount{Name: category.name, Count: count})
		}
	}

	// Live fixtures first, then upcoming; stable within each status.
	sort.SliceStable(events, func(i, j int) bool {
		li := strings.EqualFold(events[i].Status, "live")
		lj := strings.EqualFold(events[j].Status, "live")
		if li != lj {
			return li
		}
		return false
	})
	sort.SliceStable(cats, func(i, j int) bool { return cats[i].Name < cats[j].Name })
	return events, cats, nil
}

func (c *Client) getWithRetry(ctx context.Context, rawURL string, headers map[string]string, attempts int) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(350 * time.Millisecond):
			}
		}
		body, err := c.get(ctx, rawURL, headers)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (c *Client) get(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	return body, nil
}
