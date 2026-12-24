package subtitles

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	subtitleQuality2160 = regexp.MustCompile(`(?i)(?:^|[^0-9])2160p(?:[^0-9]|$)`)
	subtitleQuality1440 = regexp.MustCompile(`(?i)(?:^|[^0-9])1440p(?:[^0-9]|$)`)
	subtitleQuality1080 = regexp.MustCompile(`(?i)(?:^|[^0-9])1080p(?:[^0-9]|$)`)
	subtitleQuality720  = regexp.MustCompile(`(?i)(?:^|[^0-9])720p(?:[^0-9]|$)`)
	subtitleQuality480  = regexp.MustCompile(`(?i)(?:^|[^0-9])(?:576|480|360)p(?:[^0-9]|$)`)
	subtitle4K          = regexp.MustCompile(`(?i)\b(4k|uhd)\b`)
	subtitleRemux       = regexp.MustCompile(`(?i)\bremux\b`)
	subtitleBluray      = regexp.MustCompile(`(?i)\b(bluray|blu-ray|bdrip|brrip|bdremux)\b`)
	subtitleWebDL       = regexp.MustCompile(`(?i)\b(web[ ._-]?dl|webrip)\b`)
	subtitleHDTV        = regexp.MustCompile(`(?i)\bhdtv\b`)
	subtitleBadRelease  = regexp.MustCompile(`(?i)\b(hdts|cam|hdcam|telesync|telecine|dvdscr|screener|scr)\b`)
	subtitleForced      = regexp.MustCompile(`(?i)\bforced\b`)
	subtitleSpam        = regexp.MustCompile(`(?i)(123movies|watch .* online|free download)`)
	subtitleEpisode     = regexp.MustCompile(`(?i)\bs(\d{1,2})[ ._-]?e(\d{1,3})\b`)
	subtitleAltEpisode  = regexp.MustCompile(`(?i)(?:^|[^0-9])(\d{1,2})x(\d{1,2})(?:[^0-9]|$)`)
)

// subtitleReleaseScore ranks external candidates by how closely their release
// name matches a modern high-resolution video. Resolution and source type are
// strongest; camera/telecine and forced-only tracks are demoted. It is a
// ranking signal (not a hard filter) so an imperfect subtitle is still
// available when it is the only match for a language.
func subtitleReleaseScore(fileName, releaseName, label string) int {
	text := strings.ToLower(strings.Join([]string{fileName, releaseName, label}, " "))
	score := 0
	switch {
	case subtitleQuality2160.MatchString(text) || subtitle4K.MatchString(text):
		score += 60
	case subtitleQuality1440.MatchString(text):
		score += 50
	case subtitleQuality1080.MatchString(text):
		score += 40
	case subtitleQuality720.MatchString(text):
		score += 25
	case subtitleQuality480.MatchString(text):
		score += 10
	}
	switch {
	case subtitleRemux.MatchString(text):
		score += 18
	case subtitleBluray.MatchString(text):
		score += 12
	case subtitleWebDL.MatchString(text):
		score += 10
	case subtitleHDTV.MatchString(text):
		score += 4
	}
	if subtitleForced.MatchString(text) {
		score -= 30
	}
	if subtitleSpam.MatchString(text) {
		score -= 40
	}
	if subtitleBadRelease.MatchString(text) {
		score -= 70
	}
	return score
}

// subtitleMatchesEpisode rejects a release that explicitly names a different
// SxxEyy / NxNN episode. Names without an episode marker are left to the
// provider's row metadata or accepted as-is.
func subtitleMatchesEpisode(fileName, releaseName string, season, episode int) bool {
	if season <= 0 || episode <= 0 {
		return true
	}
	text := strings.Join([]string{fileName, releaseName}, " ")
	matches := subtitleEpisode.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		matches = subtitleAltEpisode.FindAllStringSubmatch(text, -1)
	}
	if len(matches) == 0 {
		return true
	}
	for _, match := range matches {
		if len(match) < 3 {
			continue
		}
		s, errS := strconv.Atoi(match[1])
		e, errE := strconv.Atoi(match[2])
		if errS == nil && errE == nil && s == season && e == episode {
			return true
		}
	}
	return false
}
