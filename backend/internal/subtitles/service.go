// Package subtitles aggregates external subtitle sources for a title and
// serves browser-ready WebVTT through a signed local proxy.
//
// The keyless OpenSubtitles v3 Stremio addon is the default source. Provider
// embedded subtitles are merged separately by the playback service; this
// package only adds cross-title external tracks.
package subtitles

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/playback/backend/internal/model"
)

const (
	userAgent        = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	maxSubtitles     = 30
	maxSubtitleBytes = 8 << 20
)

var openSubtitlesV3Base = "https://opensubtitles-v3.strem.io/subtitles"

var preferredLanguages = []string{
	"eng", "spa", "fre", "ger", "ita", "por", "hin", "jpn", "kor", "chi", "ara", "rus",
	"tur", "pol", "dut", "swe", "nor", "dan", "fin", "cze", "gre", "heb", "tha", "vie",
	"ind", "may", "ukr", "rom", "hun", "bul", "hrv", "srp", "slo", "slv", "per", "ben",
	"tam", "tel", "urd", "fil", "cat", "baq", "glg", "est", "lav", "lit",
}

var languageNames = map[string]string{
	"eng": "English", "en": "English",
	"spa": "Spanish", "es": "Spanish",
	"fre": "French", "fra": "French", "fr": "French",
	"ger": "German", "deu": "German", "de": "German",
	"ita": "Italian", "it": "Italian",
	"por": "Portuguese", "pt": "Portuguese", "pob": "Portuguese (Brazil)",
	"hin": "Hindi", "hi": "Hindi",
	"jpn": "Japanese", "ja": "Japanese",
	"kor": "Korean", "ko": "Korean",
	"chi": "Chinese", "zho": "Chinese", "zh": "Chinese",
	"ara": "Arabic", "ar": "Arabic",
	"rus": "Russian", "ru": "Russian",
	"tur": "Turkish", "tr": "Turkish",
	"pol": "Polish", "pl": "Polish",
	"dut": "Dutch", "nld": "Dutch", "nl": "Dutch",
	"swe": "Swedish", "sv": "Swedish",
	"nor": "Norwegian", "no": "Norwegian", "nob": "Norwegian",
	"dan": "Danish", "da": "Danish",
	"fin": "Finnish", "fi": "Finnish",
	"cze": "Czech", "ces": "Czech", "cs": "Czech",
	"gre": "Greek", "ell": "Greek", "el": "Greek",
	"heb": "Hebrew", "he": "Hebrew",
	"tha": "Thai", "th": "Thai",
	"vie": "Vietnamese", "vi": "Vietnamese",
	"ind": "Indonesian", "id": "Indonesian",
	"may": "Malay", "msa": "Malay", "ms": "Malay",
	"ukr": "Ukrainian", "uk": "Ukrainian",
	"rom": "Romanian", "ron": "Romanian", "ro": "Romanian",
	"hun": "Hungarian", "hu": "Hungarian",
	"bul": "Bulgarian", "bg": "Bulgarian",
	"hrv": "Croatian", "hr": "Croatian",
	"srp": "Serbian", "sr": "Serbian",
	"slo": "Slovak", "slk": "Slovak", "sk": "Slovak",
	"slv": "Slovenian", "sl": "Slovenian",
	"per": "Persian", "fas": "Persian", "fa": "Persian",
	"ben": "Bengali", "bn": "Bengali",
	"tam": "Tamil", "ta": "Tamil",
	"tel": "Telugu", "te": "Telugu",
	"urd": "Urdu", "ur": "Urdu",
	"fil": "Filipino", "tl": "Filipino",
	"cat": "Catalan", "ca": "Catalan",
	"baq": "Basque", "eus": "Basque", "eu": "Basque",
	"glg": "Galician", "gl": "Galician",
	"est": "Estonian", "et": "Estonian",
	"lav": "Latvian", "lv": "Latvian",
	"lit": "Lithuanian", "lt": "Lithuanian",
	"mkd": "Macedonian", "mk": "Macedonian",
	"bos": "Bosnian", "bs": "Bosnian",
	"isl": "Icelandic", "ice": "Icelandic", "is": "Icelandic",
	"alb": "Albanian", "sqi": "Albanian", "sq": "Albanian",
	"arm": "Armenian", "hye": "Armenian", "hy": "Armenian",
	"aze": "Azerbaijani", "az": "Azerbaijani",
	"kaz": "Kazakh", "kk": "Kazakh",
	"mal": "Malayalam", "ml": "Malayalam",
	"kan": "Kannada", "kn": "Kannada",
	"mar": "Marathi", "mr": "Marathi",
	"guj": "Gujarati", "gu": "Gujarati",
	"pan": "Punjabi", "pa": "Punjabi",
	"swa": "Swahili", "sw": "Swahili",
	"afr": "Afrikaans", "af": "Afrikaans",
	"nep": "Nepali", "ne": "Nepali",
	"sin": "Sinhala", "si": "Sinhala",
	"mya": "Burmese", "bur": "Burmese", "my": "Burmese",
	"khm": "Khmer", "km": "Khmer",
	"lao": "Lao", "lo": "Lao",
	"geo": "Georgian", "kat": "Georgian", "ka": "Georgian",
}

// Service searches external subtitle sources and serves signed WebVTT URLs.
type Service struct {
	client  *http.Client
	baseURL string
	secret  []byte
}

// New builds a subtitle service rooted at baseURL (the backend public URL).
func New(baseURL string) *Service {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		panic("subtitles: unable to generate signing secret: " + err.Error())
	}
	return &Service{
		client:  &http.Client{Timeout: 12 * time.Second},
		baseURL: strings.TrimRight(baseURL, "/"),
		secret:  secret,
	}
}

type openSubtitlesResponse struct {
	Subtitles []struct {
		ID               string `json:"id"`
		URL              string `json:"url"`
		Lang             string `json:"lang"`
		SubtitleFileName string `json:"subtitleFileName"`
		SubEncoding      string `json:"SubEncoding"`
		M                string `json:"m"`
		G                string `json:"g"`
	} `json:"subtitles"`
}

// ExternalSubtitles returns OpenSubtitles v3 tracks for a movie or a single
// TV episode. Failures return nil so playback never depends on this optional
// enrichment.
func (s *Service) ExternalSubtitles(ctx context.Context, kind, imdbID string, season, episode int) []model.SubtitleTrack {
	imdbID = strings.TrimSpace(imdbID)
	if s == nil || !strings.HasPrefix(imdbID, "tt") {
		return nil
	}
	var path string
	switch kind {
	case "movie":
		path = "movie/" + imdbID
	case "tv":
		if season <= 0 || episode <= 0 {
			return nil
		}
		path = fmt.Sprintf("series/%s:%d:%d", imdbID, season, episode)
	default:
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, openSubtitlesV3Base+"/"+path+".json", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	var payload openSubtitlesResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return nil
	}

	// Keep the first (most relevant) track per language, then order the
	// languages predictably with English first.
	type candidate struct {
		lang string
		id   string
		url  string
		file string
		rank int
	}
	byLang := make(map[string]candidate)
	order := make([]string, 0)
	for _, row := range payload.Subtitles {
		src := strings.TrimSpace(row.URL)
		if !strings.HasPrefix(src, "https://") && !strings.HasPrefix(src, "http://") {
			continue
		}
		lang := strings.ToLower(strings.TrimSpace(row.Lang))
		if lang == "" {
			lang = "und"
		}
		if _, exists := byLang[lang]; exists {
			continue
		}
		byLang[lang] = candidate{lang: lang, id: row.ID, url: src, file: row.SubtitleFileName}
		order = append(order, lang)
	}
	if len(byLang) == 0 {
		return nil
	}
	preferredRank := make(map[string]int, len(preferredLanguages))
	for i, lang := range preferredLanguages {
		preferredRank[lang] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		ri, okI := preferredRank[order[i]]
		rj, okJ := preferredRank[order[j]]
		switch {
		case okI && okJ:
			return ri < rj
		case okI:
			return true
		case okJ:
			return false
		default:
			return order[i] < order[j]
		}
	})
	if len(order) > maxSubtitles {
		order = order[:maxSubtitles]
	}

	tracks := make([]model.SubtitleTrack, 0, len(order))
	for i, lang := range order {
		cand := byLang[lang]
		label := "OpenSubtitles · " + languageLabel(lang)
		if isHearingImpaired(cand.file) {
			label += " · HI"
		}
		tracks = append(tracks, model.SubtitleTrack{
			ID:       fmt.Sprintf("opensub-%s-%d", lang, i),
			Label:    label,
			Language: lang,
			URL:      s.proxyURL(cand.url),
			Format:   "vtt",
		})
	}
	return tracks
}

func languageLabel(code string) string {
	if name, ok := languageNames[strings.ToLower(strings.TrimSpace(code))]; ok {
		return name
	}
	return strings.ToUpper(code)
}

func isHearingImpaired(filename string) bool {
	lower := strings.ToLower(filename)
	return strings.Contains(lower, ".hi.") || strings.Contains(lower, ".sdh.") ||
		strings.HasSuffix(lower, ".hi.srt") || strings.HasSuffix(lower, ".sdh.srt")
}

// proxyURL signs an upstream subtitle URL and points the browser at the local
// WebVTT proxy. Tokens are deterministic for a given service instance.
func (s *Service) proxyURL(upstream string) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(upstream))
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(payload))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	token := payload + "." + signature
	return s.baseURL + "/api/subtitles/proxy?t=" + url.QueryEscape(token)
}

func (s *Service) verifyToken(token string) (string, bool) {
	payload, signature, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok || payload == "" || signature == "" {
		return "", false
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(payload))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", false
	}
	upstream := string(raw)
	parsed, err := url.Parse(upstream)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", false
	}
	return upstream, true
}

// ServeProxy fetches a signed subtitle URL, converts it to WebVTT if needed,
// and serves it with permissive cache headers for the browser <track>.
func (s *Service) ServeProxy(w http.ResponseWriter, r *http.Request) {
	upstream, ok := s.verifyToken(r.URL.Query().Get("t"))
	if !ok {
		http.Error(w, "invalid subtitle token", http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstream, nil)
	if err != nil {
		http.Error(w, "unable to fetch subtitle", http.StatusBadGateway)
		return
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/vtt,text/plain,*/*")
	resp, err := s.client.Do(req)
	if err != nil {
		http.Error(w, "unable to fetch subtitle", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		http.Error(w, "subtitle source returned an error", http.StatusBadGateway)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSubtitleBytes+1))
	if err != nil || len(raw) > maxSubtitleBytes {
		http.Error(w, "subtitle file is unavailable", http.StatusBadGateway)
		return
	}
	vtt := ToVTT(raw)
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, _ = w.Write(vtt)
}
