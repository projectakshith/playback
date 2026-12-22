package streamproxy

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"
)

var uriAttrPattern = regexp.MustCompile(`URI="([^"]*)"`)

// RewritePlaylist rewrites every media reference in an HLS playlist — variant
// playlists, segments, init maps, encryption keys, and audio/subtitle
// renditions — through wrap. Relative references are resolved against base.
func RewritePlaylist(base *url.URL, body []byte, wrap func(abs string) string) []byte {
	normalized := strings.ReplaceAll(string(body), "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	var out bytes.Buffer
	out.Grow(len(body) + 512)

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			out.WriteString(line)
		case strings.HasPrefix(trimmed, "#"):
			out.WriteString(rewriteURIAttributes(base, line, wrap))
		default:
			if abs, ok := resolveRef(base, trimmed); ok {
				out.WriteString(wrap(abs))
			} else {
				out.WriteString(line)
			}
		}
		if i < len(lines)-1 {
			out.WriteByte('\n')
		}
	}
	return out.Bytes()
}

func rewriteURIAttributes(base *url.URL, line string, wrap func(abs string) string) string {
	if !strings.Contains(line, `URI="`) {
		return line
	}
	return uriAttrPattern.ReplaceAllStringFunc(line, func(match string) string {
		raw := uriAttrPattern.FindStringSubmatch(match)[1]
		abs, ok := resolveRef(base, raw)
		if !ok {
			return match
		}
		return `URI="` + wrap(abs) + `"`
	})
}

func resolveRef(base *url.URL, ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", false
	}
	parsed, err := url.Parse(ref)
	if err != nil {
		return "", false
	}
	abs := base.ResolveReference(parsed)
	if abs.Scheme != "http" && abs.Scheme != "https" {
		return "", false
	}
	return abs.String(), true
}
