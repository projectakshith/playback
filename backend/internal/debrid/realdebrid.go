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
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const realDebridBase = "https://api.real-debrid.com/rest/1.0"

type rdTorrentFile struct {
	ID       int    `json:"id"`
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`
	Selected bool   `json:"selected"`
}

type rdTorrentInfo struct {
	ID     string          `json:"id"`
	Status string          `json:"status"`
	Hash   string          `json:"hash"`
	Files  []rdTorrentFile `json:"files"`
	Links  []string        `json:"links"`
}

type rdUnrestricted struct {
	Download string `json:"download"`
	Filename string `json:"filename"`
	FileSize int64  `json:"filesize"`
}

func (c *Client) rdRequest(ctx context.Context, method, path string, query, form url.Values, out any) error {
	endpoint := realDebridBase + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	var body io.Reader
	contentType := ""
	if form != nil {
		body = strings.NewReader(form.Encode())
		contentType = "application/x-www-form-urlencoded"
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.realDebridToken)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("realdebrid %s HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) rdAddMagnet(ctx context.Context, hash string) (string, error) {
	form := url.Values{"magnet": {"magnet:?xt=urn:btih:" + hash}}
	var response struct {
		ID string `json:"id"`
	}
	if err := c.rdRequest(ctx, http.MethodPost, "/torrents/addMagnet", nil, form, &response); err != nil {
		return "", err
	}
	if response.ID == "" {
		return "", fmt.Errorf("realdebrid addMagnet returned no id")
	}
	return response.ID, nil
}

func (c *Client) rdSelectFiles(ctx context.Context, id string) error {
	form := url.Values{"files": {"all"}}
	return c.rdRequest(ctx, http.MethodPost, "/torrents/selectFiles/"+url.PathEscape(id), nil, form, nil)
}

func (c *Client) rdDeleteTorrent(ctx context.Context, id string) {
	_ = c.rdRequest(ctx, http.MethodDelete, "/torrents/delete/"+url.PathEscape(id), nil, nil, nil)
}

func (c *Client) rdTorrent(ctx context.Context, id string) (*rdTorrentInfo, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
		var info rdTorrentInfo
		if err := c.rdRequest(ctx, http.MethodGet, "/torrents/info/"+url.PathEscape(id), nil, nil, &info); err != nil {
			lastErr = err
			continue
		}
		if len(info.Links) > 0 {
			return &info, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("realdebrid torrent %s not ready", id)
}

func (c *Client) rdUnrestrict(ctx context.Context, link string) (*rdUnrestricted, error) {
	form := url.Values{"link": {link}}
	var response rdUnrestricted
	if err := c.rdRequest(ctx, http.MethodPost, "/unrestrict/link", nil, form, &response); err != nil {
		return nil, err
	}
	if response.Download == "" {
		return nil, fmt.Errorf("realdebrid returned no download link")
	}
	return &response, nil
}

func (c *Client) resolveRealDebrid(ctx context.Context, req playback.ResolveRequest, releases []Release) ([]model.StreamSource, error) {
	var lastErr error
	attempts := 0
	for _, release := range releases {
		if attempts >= 3 {
			break
		}
		filename := release.Filename
		if !strings.HasSuffix(strings.ToLower(filename), ".mp4") && !strings.HasSuffix(strings.ToLower(filename), ".m4v") {
			continue
		}
		if !canDirectPlay(filename, "", release) {
			continue
		}
		attempts++
		// Real-Debrid disabled instantAvailability in Nov 2024; the only way
		// to test cache is to add the magnet. Uncached torrents are removed
		// again below if no links appear.
		id, err := c.rdAddMagnet(ctx, release.InfoHash)
		if err != nil {
			lastErr = err
			continue
		}
		if err := c.rdSelectFiles(ctx, id); err != nil {
			c.rdDeleteTorrent(ctx, id)
			lastErr = err
			continue
		}
		info, err := c.rdTorrent(ctx, id)
		if err != nil {
			c.rdDeleteTorrent(ctx, id)
			lastErr = fmt.Errorf("realdebrid release not cached or not ready")
			continue
		}
		link := pickRDTorrentLink(info)
		if link == "" {
			lastErr = fmt.Errorf("realdebrid torrent had no video links")
			continue
		}
		unrestricted, err := c.rdUnrestrict(ctx, link)
		if err != nil {
			lastErr = err
			continue
		}
		if !canDirectPlay(unrestricted.Filename, "", release) {
			lastErr = fmt.Errorf("realdebrid file is not browser compatible (%s)", unrestricted.Filename)
			continue
		}
		label, quality := releaseLabels(release, "Real-Debrid", torboxFile{Name: unrestricted.Filename, Size: unrestricted.FileSize})
		return []model.StreamSource{{
			ID:      fmt.Sprintf("debrid-rd-%s", shortHash(release.InfoHash)),
			Label:   label + " · direct",
			Type:    "mp4",
			URL:     unrestricted.Download,
			Quality: quality,
		}}, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, nil
}

func pickRDTorrentLink(info *rdTorrentInfo) string {
	if len(info.Links) == 0 {
		return ""
	}
	selected := make([]rdTorrentFile, 0, len(info.Files))
	for _, file := range info.Files {
		if !file.Selected {
			continue
		}
		if isVideoFile(strings.ToLower(file.Path), "") {
			selected = append(selected, file)
		}
	}
	if len(selected) == len(info.Links) {
		bestIndex := 0
		for i := 1; i < len(selected); i++ {
			if selected[i].Bytes > selected[bestIndex].Bytes {
				bestIndex = i
			}
		}
		return info.Links[bestIndex]
	}
	return info.Links[0]
}

var _ = strconv.Itoa
