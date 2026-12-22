package sports

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

const espnScoreboardBase = "https://site.api.espn.com/apis/site/v2/sports/"

type espnLeague struct {
	path     string
	name     string
	category string
}

// Public ESPN scoreboard endpoints: no key, rich team/league artwork and live
// status/score data. These build the visual fixtures/scores feed; playable
// mirrors still come from the live stream resolvers.
var espnLeagues = []espnLeague{
	{"soccer/eng.1", "Premier League", "Soccer"},
	{"soccer/esp.1", "LaLiga", "Soccer"},
	{"soccer/ita.1", "Serie A", "Soccer"},
	{"soccer/ger.1", "Bundesliga", "Soccer"},
	{"soccer/fra.1", "Ligue 1", "Soccer"},
	{"soccer/uefa.champions", "UEFA Champions League", "Soccer"},
	{"soccer/uefa.europa", "UEFA Europa League", "Soccer"},
	{"soccer/ind.1", "Indian Super League", "Soccer"},
	{"basketball/nba", "NBA", "Basketball"},
	{"basketball/mens-college-basketball", "NCAA Basketball", "Basketball"},
	{"football/nfl", "NFL", "American Football"},
	{"football/college-football", "NCAA Football", "American Football"},
	{"hockey/nhl", "NHL", "Hockey"},
	{"baseball/mlb", "MLB", "Baseball"},
	{"racing/f1", "Formula 1", "Motorsport"},
	{"mma/ufc", "UFC", "MMA"},
	{"cricket/8044", "Big Bash League", "Cricket"},
}

type espnScoreboard struct {
	Events []struct {
		ID           string `json:"id"`
		Date         string `json:"date"`
		Name         string `json:"name"`
		ShortName    string `json:"shortName"`
		Competitions []struct {
			ID     string `json:"id"`
			Date   string `json:"date"`
			Status struct {
				DisplayClock string `json:"displayClock"`
				Period       int    `json:"period"`
				Type         struct {
					State       string `json:"state"`
					Detail      string `json:"detail"`
					ShortDetail string `json:"shortDetail"`
					Description string `json:"description"`
				} `json:"type"`
			} `json:"status"`
			Competitors []struct {
				HomeAway string `json:"homeAway"`
				Score    string `json:"score"`
				Team     struct {
					DisplayName string `json:"displayName"`
					ShortName   string `json:"shortDisplayName"`
					Abbrev      string `json:"abbreviation"`
					Logo        string `json:"logo"`
				} `json:"team"`
			} `json:"competitors"`
		} `json:"competitions"`
	} `json:"events"`
	Leagues []struct {
		Name string `json:"name"`
		Logo string `json:"logo"`
	} `json:"leagues"`
}

type espnGame struct {
	event Event
	start time.Time
	live  bool
}

// fetchESPNEvents loads keyless ESPN scoreboards for popular leagues and maps
// them into the same Event model used by the schedule UI (team badges, live
// scores, status and league names). It only returns games within a window of
// recent results/upcoming fixtures so seasonal endpoints don't flood the feed.
func (c *Client) fetchESPNEvents(ctx context.Context) ([]Event, error) {
	type leagueResult struct {
		league espnLeague
		body   []byte
		err    error
	}
	results := make([]leagueResult, len(espnLeagues))
	var wg sync.WaitGroup
	for i, league := range espnLeagues {
		wg.Add(1)
		go func(index int, league espnLeague) {
			defer wg.Done()
			body, err := c.get(ctx, espnScoreboardBase+league.path+"/scoreboard", nil)
			results[index] = leagueResult{league: league, body: body, err: err}
		}(i, league)
	}
	wg.Wait()

	now := time.Now()
	minTime := now.Add(-36 * time.Hour)
	maxTime := now.Add(48 * time.Hour)
	games := make([]espnGame, 0, 80)
	var firstErr error
	for _, result := range results {
		if result.err != nil {
			if firstErr == nil {
				firstErr = result.err
			}
			continue
		}
		var payload espnScoreboard
		if err := json.Unmarshal(result.body, &payload); err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("decode ESPN %s: %w", result.league.name, err)
			}
			continue
		}
		leagueName := result.league.name
		leagueLogo := ""
		if len(payload.Leagues) > 0 && strings.TrimSpace(payload.Leagues[0].Name) != "" {
			leagueName = strings.TrimSpace(payload.Leagues[0].Name)
			leagueLogo = strings.TrimSpace(payload.Leagues[0].Logo)
		}
		for _, item := range payload.Events {
			if len(item.Competitions) == 0 {
				continue
			}
			comp := item.Competitions[0]
			start, err := parseESPNTime(firstNonEmptyString(item.Date, comp.Date))
			if err != nil {
				continue
			}
			if start.Before(minTime) || start.After(maxTime) {
				continue
			}
			homeName, awayName, homeLogo, awayLogo := "", "", "", ""
			homeScore, awayScore := "", ""
			for _, competitor := range comp.Competitors {
				name := strings.TrimSpace(competitor.Team.DisplayName)
				if name == "" {
					name = strings.TrimSpace(competitor.Team.ShortName)
				}
				if strings.EqualFold(competitor.HomeAway, "home") {
					homeName, homeLogo, homeScore = name, strings.TrimSpace(competitor.Team.Logo), strings.TrimSpace(competitor.Score)
				} else if strings.EqualFold(competitor.HomeAway, "away") {
					awayName, awayLogo, awayScore = name, strings.TrimSpace(competitor.Team.Logo), strings.TrimSpace(competitor.Score)
				}
			}
			name := ""
			if homeName != "" && awayName != "" {
				name = homeName + " vs " + awayName
			} else {
				name = strings.TrimSpace(firstNonEmptyString(item.Name, item.ShortName))
			}
			if name == "" {
				continue
			}
			state := strings.ToLower(strings.TrimSpace(comp.Status.Type.State))
			if state == "pre" || state == "" {
				homeScore, awayScore = "", ""
			}
			status := "NS"
			displayTime := ""
			live := false
			switch state {
			case "in":
				status = "live"
				live = true
				detail := strings.TrimSpace(comp.Status.Type.ShortDetail)
				if detail == "" {
					detail = strings.TrimSpace(comp.Status.DisplayClock)
				}
				displayTime = detail
			case "post":
				status = "FT"
				displayTime = "FT"
			default:
				status = "NS"
				displayTime = start.Local().Format("3:04 PM")
			}
			id := "espn-" + strings.ReplaceAll(result.league.path, "/", "-") + "-" + item.ID
			event := Event{
				ID:         id,
				Category:   result.league.category,
				Event:      name,
				HomeTeam:   homeName,
				AwayTeam:   awayName,
				HomeLogo:   homeLogo,
				AwayLogo:   awayLogo,
				HomeScore:  homeScore,
				AwayScore:  awayScore,
				LeagueLogo: leagueLogo,
				Time:       displayTime,
				Tournament: leagueName,
				Status:     status,
				Source:     "espn",
			}
			games = append(games, espnGame{event: event, start: start, live: live})
		}
	}
	if len(games) == 0 && firstErr != nil {
		return nil, firstErr
	}
	// Live games first, then upcoming/finished ordered by start time.
	sort.SliceStable(games, func(i, j int) bool {
		if games[i].live != games[j].live {
			return games[i].live
		}
		return games[i].start.Before(games[j].start)
	})
	out := make([]Event, 0, len(games))
	for _, game := range games {
		out = append(out, game.event)
	}
	return out, nil
}

func parseESPNTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02T15:04Z07:00", "2006-01-02T15:04:05Z0700"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid ESPN time %q", value)
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
