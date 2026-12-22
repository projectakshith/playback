package debrid

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/playback/backend/internal/playback"
)

const (
	apibayBaseURL   = "https://apibay.org/q.php"
	eztvBaseURL     = "https://eztvx.to/api/get-torrents"
	apibayMovieCats = "200"
)

type apibayRow struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	InfoHash string `json:"info_hash"`
	Seeders  string `json:"seeders"`
	Size     string `json:"size"`
	Category string `json:"category"`
}

type eztvRow struct {
	Hash      string  `json:"hash"`
	Filename  string  `json:"filename"`
	Seeds     flexInt `json:"seeds"`
	SizeBytes flexInt `json:"size_bytes"`
	Season    flexInt `json:"season"`
	Episode   flexInt `json:"episode"`
}

// flexInt accepts JSON numbers as well as numeric strings. EZTV returns
// season, episode and size_bytes as strings while seeds is a number.
type flexInt int64

func (f *flexInt) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		return nil
	}
	raw = strings.Trim(raw, `"`)
	if raw == "" {
		return nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return err
	}
	*f = flexInt(n)
	return nil
}

// searchThePirateBay queries The Pirate Bay's public apibay JSON API. TPB's
// search understands IMDb ids, so movies can be matched exactly without
// needing a title hint. Results carry seed counts and sizes.
func searchThePirateBay(ctx context.Context, httpClient *http.Client, imdb string, req playback.ResolveRequest, targetQuality int, preferRemux bool) ([]Release, error) {
	if req.Kind != "movie" {
		return nil, nil
	}
	query := url.Values{"q": {imdb}, "cat": {apibayMovieCats}}
	endpoint := apibayBaseURL + "?" + query.Encode()
	body, err := fetchJSONBody(ctx, httpClient, endpoint)
	if err != nil {
		return nil, err
	}
	var rows []apibayRow
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("ThePirateBay decode: %w", err)
	}
	releases := make([]Release, 0, len(rows))
	seen := make(map[string]bool)
	for _, row := range rows {
		if row.Name == "" || !hashPattern.MatchString(strings.TrimSpace(row.InfoHash)) {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(row.InfoHash))
		if hash == strings.Repeat("0", 40) || seen[hash] {
			continue
		}
		// Restrict to movie categories (200-299); a search can return music
		// or software entries when the title is common.
		if !strings.HasPrefix(row.Category, "2") {
			continue
		}
		seeders, _ := strconv.Atoi(strings.TrimSpace(row.Seeders))
		size, _ := strconv.ParseInt(strings.TrimSpace(row.Size), 10, 64)
		stream := indexerStream{
			Name:     "ThePirateBay",
			Title:    fmt.Sprintf("%s\n👤 %d", row.Name, seeders),
			InfoHash: hash,
		}
		stream.BehaviorHints.Filename = row.Name
		stream.BehaviorHints.VideoSize = size
		release, ok := parseRelease(stream, "TPB", req)
		if !ok {
			continue
		}
		seen[hash] = true
		scoreRelease(&release, targetQuality, preferRemux)
		releases = append(releases, release)
	}
	return releases, nil
}

// searchEZTV queries EZTV's public API for a series' episode releases.
func searchEZTV(ctx context.Context, httpClient *http.Client, imdb string, req playback.ResolveRequest, targetQuality int, preferRemux bool) ([]Release, error) {
	if req.Kind != "tv" || req.Season <= 0 || req.Episode <= 0 {
		return nil, nil
	}
	imdbID := strings.TrimPrefix(strings.TrimSpace(imdb), "tt")
	if imdbID == "" {
		return nil, nil
	}
	query := url.Values{
		"imdb_id": {imdbID},
		"limit":   {"100"},
		"page":    {"1"},
	}
	endpoint := eztvBaseURL + "?" + query.Encode()
	body, err := fetchJSONBody(ctx, httpClient, endpoint)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Torrents []eztvRow `json:"torrents"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("EZTV decode: %w", err)
	}
	releases := make([]Release, 0, 8)
	seen := make(map[string]bool)
	for _, row := range payload.Torrents {
		if int(row.Season) != req.Season || int(row.Episode) != req.Episode {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(row.Hash))
		if !hashPattern.MatchString(hash) || seen[hash] {
			continue
		}
		stream := indexerStream{
			Name:     "EZTV",
			Title:    fmt.Sprintf("%s\n👤 %d", row.Filename, int64(row.Seeds)),
			InfoHash: hash,
		}
		stream.BehaviorHints.Filename = row.Filename
		stream.BehaviorHints.VideoSize = int64(row.SizeBytes)
		release, ok := parseRelease(stream, "EZTV", req)
		if !ok {
			continue
		}
		seen[hash] = true
		scoreRelease(&release, targetQuality, preferRemux)
		releases = append(releases, release)
	}
	return releases, nil
}

func fetchJSONBody(ctx context.Context, httpClient *http.Client, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, req.URL.Host)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return body, nil
}
