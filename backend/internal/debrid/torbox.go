package debrid

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const torboxBase = "https://api.torbox.app/v1/api"

type torboxFile struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	ShortName string `json:"short_name"`
	Size      int64  `json:"size"`
	MimeType  string `json:"mimetype"`
}

type torboxCachedItem struct {
	Hash     string       `json:"hash"`
	InfoHash string       `json:"info_hash"`
	Name     string       `json:"name"`
	Files    []torboxFile `json:"files"`
}

type torboxTorrent struct {
	ID               int          `json:"id"`
	Hash             string       `json:"hash"`
	Name             string       `json:"name"`
	DownloadPresent  bool         `json:"download_present"`
	DownloadFinished bool         `json:"download_finished"`
	Files            []torboxFile `json:"files"`
}

type torboxEnvelope struct {
	Success bool            `json:"success"`
	Error   json.RawMessage `json:"error"`
	Detail  string          `json:"detail"`
	Data    json.RawMessage `json:"data"`
}

func torboxErrorMessage(env torboxEnvelope) string {
	code := ""
	if len(env.Error) > 0 {
		var s string
		if err := json.Unmarshal(env.Error, &s); err == nil {
			code = s
		}
	}
	if code != "" && env.Detail != "" {
		return code + ": " + env.Detail
	}
	if code != "" {
		return code
	}
	if env.Detail != "" {
		return env.Detail
	}
	return "TorBox request failed"
}

func (c *Client) torboxDo(ctx context.Context, method, path string, query url.Values, body io.Reader, contentType string) (torboxEnvelope, error) {
	endpoint := c.torboxBase + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return torboxEnvelope{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.torboxKey)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return torboxEnvelope{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return torboxEnvelope{}, err
	}
	var env torboxEnvelope
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &env); err != nil {
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return env, fmt.Errorf("torbox HTTP %d", resp.StatusCode)
			}
			return env, fmt.Errorf("torbox decode: %w", err)
		}
	}
	if !env.Success {
		if env.Detail != "" || len(env.Error) > 0 {
			return env, fmt.Errorf("%s", torboxErrorMessage(env))
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return env, fmt.Errorf("torbox HTTP %d", resp.StatusCode)
		}
	}
	return env, nil
}

func (c *Client) torboxCheckCached(ctx context.Context, hashes []string) (map[string]torboxCachedItem, error) {
	out := make(map[string]torboxCachedItem)
	if len(hashes) == 0 {
		return out, nil
	}
	for start := 0; start < len(hashes); start += 40 {
		end := start + 40
		if end > len(hashes) {
			end = len(hashes)
		}
		q := url.Values{
			"hash":       {strings.Join(hashes[start:end], ",")},
			"format":     {"list"},
			"list_files": {"true"},
		}
		env, err := c.torboxDo(ctx, http.MethodGet, "/torrents/checkcached", q, nil, "")
		if err != nil {
			return out, err
		}
		if len(env.Data) == 0 || string(env.Data) == "null" {
			continue
		}
		var items []torboxCachedItem
		if err := json.Unmarshal(env.Data, &items); err != nil {
			var keyed map[string]torboxCachedItem
			if err2 := json.Unmarshal(env.Data, &keyed); err2 != nil {
				continue
			}
			for hash, item := range keyed {
				if item.Hash == "" && item.InfoHash == "" {
					item.Hash = hash
				}
				out[strings.ToLower(firstNonEmpty(item.Hash, item.InfoHash, hash))] = item
			}
			continue
		}
		for _, item := range items {
			hash := strings.ToLower(firstNonEmpty(item.Hash, item.InfoHash))
			if hash != "" {
				out[hash] = item
			}
		}
	}
	return out, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (c *Client) torboxCreateTorrent(ctx context.Context, hash string) (int, string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("magnet", "magnet:?xt=urn:btih:"+hash)
	_ = writer.WriteField("allow_zip", "false")
	if err := writer.Close(); err != nil {
		return 0, "", err
	}
	env, err := c.torboxDo(ctx, http.MethodPost, "/torrents/createtorrent", nil, &body, writer.FormDataContentType())
	if err != nil {
		return 0, "", err
	}
	var data struct {
		TorrentID int    `json:"torrent_id"`
		Hash      string `json:"hash"`
	}
	_ = json.Unmarshal(env.Data, &data)
	if data.TorrentID == 0 {
		// Sometimes numeric fields arrive as strings in older wrappers.
		var generic map[string]any
		if err := json.Unmarshal(env.Data, &generic); err == nil {
			if value, ok := generic["torrent_id"]; ok {
				switch v := value.(type) {
				case float64:
					data.TorrentID = int(v)
				case string:
					data.TorrentID, _ = strconv.Atoi(v)
				}
			}
		}
	}
	if data.TorrentID == 0 {
		return 0, "", fmt.Errorf("torbox createtorrent returned no torrent_id")
	}
	return data.TorrentID, data.Hash, nil
}

func (c *Client) torboxListTorrent(ctx context.Context, torrentID int) (*torboxTorrent, error) {
	q := url.Values{
		"id":           {strconv.Itoa(torrentID)},
		"bypass_cache": {"true"},
	}
	env, err := c.torboxDo(ctx, http.MethodGet, "/torrents/mylist", q, nil, "")
	if err != nil {
		return nil, err
	}
	var item torboxTorrent
	if err := json.Unmarshal(env.Data, &item); err != nil {
		var list []torboxTorrent
		if err2 := json.Unmarshal(env.Data, &list); err2 != nil {
			return nil, fmt.Errorf("torbox mylist decode: %w", err)
		}
		for _, candidate := range list {
			if candidate.ID == torrentID {
				item = candidate
				break
			}
		}
	}
	if item.ID == 0 && len(item.Files) == 0 {
		return nil, fmt.Errorf("torbox torrent %d not found", torrentID)
	}
	return &item, nil
}

func (c *Client) torboxRequestDL(ctx context.Context, torrentID, fileID int) (string, error) {
	q := url.Values{
		"token":      {c.torboxKey},
		"torrent_id": {strconv.Itoa(torrentID)},
		"file_id":    {strconv.Itoa(fileID)},
	}
	env, err := c.torboxDo(ctx, http.MethodGet, "/torrents/requestdl", q, nil, "")
	if err != nil {
		return "", err
	}
	var link string
	if err := json.Unmarshal(env.Data, &link); err != nil || link == "" {
		var obj struct {
			URL  string `json:"url"`
			Link string `json:"link"`
		}
		if err2 := json.Unmarshal(env.Data, &obj); err2 == nil {
			link = firstNonEmpty(obj.URL, obj.Link)
		}
	}
	if link == "" {
		return "", fmt.Errorf("torbox requestdl returned no link")
	}
	return link, nil
}

func resolutionIndexFor(quality int) int {
	ladder := []int{144, 240, 360, 480, 720, 1080, 1440, 2160}
	index := 0
	for i, height := range ladder {
		if height <= quality {
			index = i
		}
	}
	return index
}

func (c *Client) torboxCreateStream(ctx context.Context, torrentID, fileID, targetQuality int) (string, error) {
	q := url.Values{
		"id":                      {strconv.Itoa(torrentID)},
		"file_id":                 {strconv.Itoa(fileID)},
		"type":                    {"torrent"},
		"chosen_resolution_index": {strconv.Itoa(resolutionIndexFor(targetQuality))},
	}
	env, err := c.torboxDo(ctx, http.MethodGet, "/stream/createstream", q, nil, "")
	if err != nil {
		return "", err
	}
	var payload struct {
		HLSURL    string `json:"hls_url"`
		URL       string `json:"url"`
		StreamURL string `json:"stream_url"`
	}
	if err := json.Unmarshal(env.Data, &payload); err == nil {
		if link := firstNonEmpty(payload.HLSURL, payload.URL, payload.StreamURL); link != "" {
			return link, nil
		}
	}
	var asString string
	if err := json.Unmarshal(env.Data, &asString); err == nil && asString != "" {
		return asString, nil
	}
	return "", fmt.Errorf("torbox createstream returned no hls_url")
}

// keep time referenced for future polling helpers
var _ = time.Second
