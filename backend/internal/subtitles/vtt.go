package subtitles

import (
	"bytes"
	"regexp"
	"strings"
)

var (
	srtTimestamp = regexp.MustCompile(`(?m)^(\d{1,2}:\d{2}:\d{2}),(\d{3})(\s*-->\s*)(\d{1,2}:\d{2}:\d{2}),(\d{3})(.*)$`)
	srtShortTime = regexp.MustCompile(`(?m)^(\d{1,2}:\d{2}),(\d{3})(\s*-->\s*)(\d{1,2}:\d{2}),(\d{3})(.*)$`)
)

// ToVTT converts a SubRip (.srt) or WebVTT payload into WebVTT. It normalizes
// line endings and BOM, leaves existing WebVTT untouched, and only rewrites
// timestamps that carry SubRip's comma decimal separator.
func ToVTT(raw []byte) []byte {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	trimmed := strings.TrimLeft(text, "\n\t ")
	if strings.HasPrefix(strings.ToUpper(trimmed), "WEBVTT") {
		return []byte(strings.TrimLeft(text, "\n"))
	}
	text = srtTimestamp.ReplaceAllString(text, "$1.$2$3$4.$5$6")
	text = srtShortTime.ReplaceAllString(text, "00:$1.$2$3$4.$5$6")
	text = strings.TrimLeft(text, "\n")
	var out strings.Builder
	out.WriteString("WEBVTT\n\n")
	out.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		out.WriteString("\n")
	}
	return []byte(out.String())
}
