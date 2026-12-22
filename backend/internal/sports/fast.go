package sports

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

type fastPlaylist struct {
	source string
	url    string
}

var fastPlaylists = []fastPlaylist{
	{source: "xumo", url: "https://raw.githubusercontent.com/abusaeeidx/IPTV-Scraper-Zilla/refs/heads/main/xumo_playlist.m3u"},
	{source: "pluto", url: "https://raw.githubusercontent.com/abusaeeidx/IPTV-Scraper-Zilla/refs/heads/main/PlutoTV-All.m3u"},
	{source: "samsung", url: "https://raw.githubusercontent.com/abusaeeidx/IPTV-Scraper-Zilla/refs/heads/main/SamsungTVPlus-All.m3u"},
}

var (
	fastAttrPattern = regexp.MustCompile(`([A-Za-z0-9_-]+)="([^"]*)"`)
	fastSlugPattern = regexp.MustCompile(`[^a-z0-9]+`)
)

// fetchFASTChannels loads free ad-supported sports channels from public FAST
// playlists (Xumo, Pluto TV, Samsung TV Plus). Only sports-tagged entries with
// logos are kept. Tubi was tested but its streams returned 403 from this
// network so it is intentionally not included.
func (c *Client) fetchFASTChannels(ctx context.Context) ([]Channel, error) {
	type result struct {
		source   string
		channels []Channel
		err      error
	}
	results := make([]result, len(fastPlaylists))
	var wg sync.WaitGroup
	for i, playlist := range fastPlaylists {
		wg.Add(1)
		go func(index int, playlist fastPlaylist) {
			defer wg.Done()
			body, err := c.get(ctx, playlist.url, nil)
			if err != nil {
				results[index] = result{source: playlist.source, err: err}
				return
			}
			results[index] = result{source: playlist.source, channels: parseFASTPlaylist(playlist.source, string(body))}
		}(i, playlist)
	}
	wg.Wait()

	out := make([]Channel, 0, 320)
	seen := make(map[string]bool)
	var firstErr error
	for _, res := range results {
		if res.err != nil {
			if firstErr == nil {
				firstErr = res.err
			}
			continue
		}
		for _, channel := range res.channels {
			key := strings.ToLower(strings.TrimSpace(channel.Name))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, channel)
		}
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

func parseFASTPlaylist(source, text string) []Channel {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	out := make([]Channel, 0, 128)
	seen := make(map[string]bool)
	var currentName, currentLogo string
	isSports := false

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXTINF") {
			currentName, currentLogo, isSports = "", "", false
			comma := strings.LastIndex(line, ",")
			if comma < 0 || comma == len(line)-1 {
				continue
			}
			meta := line[:comma]
			name := strings.TrimSpace(iptvResolutionSuffix.ReplaceAllString(strings.TrimSpace(line[comma+1:]), ""))
			attrs := make(map[string]string)
			for _, match := range fastAttrPattern.FindAllStringSubmatch(meta, -1) {
				if len(match) == 3 {
					attrs[strings.ToLower(match[1])] = match[2]
				}
			}
			group := strings.ToLower(strings.TrimSpace(attrs["group-title"]))
			if !strings.Contains(group, "sport") {
				continue
			}
			logo := strings.TrimSpace(attrs["tvg-logo"])
			if !strings.HasPrefix(logo, "http://") && !strings.HasPrefix(logo, "https://") {
				logo = ""
			}
			currentName, currentLogo, isSports = name, logo, true
			continue
		}
		if strings.HasPrefix(line, "#") || !isSports || currentName == "" {
			continue
		}
		if !strings.HasPrefix(line, "http://") && !strings.HasPrefix(line, "https://") {
			continue
		}
		lower := strings.ToLower(line)
		if strings.Contains(lower, ".mpd") || strings.Contains(lower, "/dash/") {
			isSports = false
			continue
		}
		key := strings.ToLower(currentName)
		if !seen[key] {
			seen[key] = true
			slug := strings.Trim(fastSlugPattern.ReplaceAllString(key, "-"), "-")
			if len(slug) > 36 {
				slug = slug[:36]
			}
			if slug == "" {
				slug = fmt.Sprintf("ch-%d", len(out)+1)
			}
			out = append(out, Channel{
				ID:      fmt.Sprintf("%s-%s-%d", source, slug, len(out)),
				Name:    currentName,
				Poster:  currentLogo,
				Streams: []string{line},
				Source:  source,
			})
		}
		currentName, currentLogo, isSports = "", "", false
	}
	return out
}
