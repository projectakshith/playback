package sports

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

const iptvSportsURL = "https://iptv-org.github.io/iptv/categories/sports.m3u"

var (
	iptvAttrPattern      = regexp.MustCompile(`([A-Za-z0-9_-]+)="([^"]*)"`)
	iptvResolutionSuffix = regexp.MustCompile(`(?i)\s*\((?:\d{3,4}[pi]|4k|8k|fhd|uhd|hd|sd)\)\s*$`)
	iptvCountryPattern   = regexp.MustCompile(`(?i)\.([a-z]{2})(?:@|$)`)
	iptvSlugPattern      = regexp.MustCompile(`[^a-z0-9]+`)
)

// fetchIPTVChannels parses the public IPTV-org sports category playlist. It
// exposes free public sports channels with their direct stream URLs.
func (c *Client) fetchIPTVChannels(ctx context.Context) ([]Channel, error) {
	body, err := c.get(ctx, iptvSportsURL, nil)
	if err != nil {
		return nil, err
	}
	text := strings.ReplaceAll(string(body), "\r\n", "\n")
	lines := strings.Split(text, "\n")

	out := make([]Channel, 0, 256)
	seen := make(map[string]bool)
	var current *Channel

	flush := func() {
		if current == nil {
			return
		}
		key := strings.ToLower(strings.TrimSpace(current.Name))
		if key != "" && len(current.Streams) > 0 && !seen[key] {
			seen[key] = true
			out = append(out, *current)
		}
		current = nil
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXTINF") {
			flush()
			// The display name follows the last comma; earlier commas can be
			// inside quoted attributes such as http-user-agent="... (KHTML,
			// like Gecko) ...".
			comma := strings.LastIndex(line, ",")
			if comma < 0 || comma == len(line)-1 {
				continue
			}
			meta := line[:comma]
			name := strings.TrimSpace(iptvResolutionSuffix.ReplaceAllString(strings.TrimSpace(line[comma+1:]), ""))
			if name == "" {
				continue
			}
			attrs := make(map[string]string)
			for _, attr := range iptvAttrPattern.FindAllStringSubmatch(meta, -1) {
				if len(attr) == 3 {
					attrs[strings.ToLower(attr[1])] = attr[2]
				}
			}
			country := ""
			if m := iptvCountryPattern.FindStringSubmatch(attrs["tvg-id"]); len(m) > 1 {
				country = strings.ToLower(m[1])
			}
			slug := strings.Trim(iptvSlugPattern.ReplaceAllString(strings.ToLower(name), "-"), "-")
			if len(slug) > 40 {
				slug = slug[:40]
			}
			if slug == "" {
				slug = fmt.Sprintf("ch-%d", len(out)+1)
			}
			poster := strings.TrimSpace(attrs["tvg-logo"])
			if !strings.HasPrefix(poster, "http://") && !strings.HasPrefix(poster, "https://") {
				poster = ""
			}
			current = &Channel{
				ID:      fmt.Sprintf("iptv-%s-%d", slug, len(out)),
				Name:    name,
				Country: country,
				Poster:  poster,
				Source:  "iptv-org",
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if current != nil && (strings.HasPrefix(line, "http://") || strings.HasPrefix(line, "https://")) {
			current.Streams = append(current.Streams, line)
		}
	}
	flush()
	return out, nil
}
