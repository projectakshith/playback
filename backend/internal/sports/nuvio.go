package sports

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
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
		URL   string `json:"url"`
		Score int    `json:"score"`
		Name  string `json:"name"`
		Title string `json:"title"`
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
func (c *Client) fetchNuvioEvents(ctx context.Context) ([]Event, error) {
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
			streams, err := c.resolveStreamsForEvent(ctx, out[index].ID, out[index].Category)
			if err == nil && len(streams) > 0 {
				out[index].Streams = streams
			}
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
func (c *Client) ResolveStreams(ctx context.Context, id string) ([]string, error) {
	return c.resolveStreams(ctx, id, "")
}

func (c *Client) resolveStreamsForEvent(ctx context.Context, id, category string) ([]string, error) {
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

func (c *Client) resolveStreams(ctx context.Context, id string, category string) ([]string, error) {
	id = strings.TrimSpace(id)
	if !nuvioIDPattern.MatchString(id) {
		return nil, ErrInvalidStreamID
	}
	c.streamMu.Lock()
	if hit, ok := c.streamCache[id]; ok && time.Now().Before(hit.expiresAt) {
		out := append([]string(nil), hit.streams...)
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
		url   string
		score int
		order int
		title string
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
			url:   raw,
			score: score,
			order: i,
			title: strings.ToLower(stream.Name + " " + stream.Title),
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
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].order < candidates[j].order
	})
	if len(candidates) > nuvioStreamsMax {
		candidates = candidates[:nuvioStreamsMax]
	}
	streams := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		streams = append(streams, candidate.url)
	}
	c.streamMu.Lock()
	c.streamCache[id] = cachedStreams{streams: append([]string(nil), streams...), expiresAt: time.Now().Add(nuvioStreamsTTL)}
	c.streamMu.Unlock()
	return streams, nil
}
