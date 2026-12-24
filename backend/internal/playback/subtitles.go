package playback

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/playback/backend/internal/model"
)

// subtitleLanguage describes a subtitle language after normalization.
type subtitleLanguage struct {
	code   string // canonical BCP-47-ish code ("en", "pt-BR", "zh-Hant", ...)
	name   string // human display name
	region string // optional regional variant key
}

type languageAlias struct {
	alias string
	lang  subtitleLanguage
}

var subtitleLanguages = []languageAlias{
	{"english", subtitleLanguage{code: "en", name: "English"}},
	{"eng", subtitleLanguage{code: "en", name: "English"}},
	{"en", subtitleLanguage{code: "en", name: "English"}},
	{"spanish", subtitleLanguage{code: "es", name: "Spanish"}},
	{"español", subtitleLanguage{code: "es", name: "Spanish"}},
	{"espanol", subtitleLanguage{code: "es", name: "Spanish"}},
	{"española", subtitleLanguage{code: "es", name: "Spanish"}},
	{"espanola", subtitleLanguage{code: "es", name: "Spanish"}},
	{"spa", subtitleLanguage{code: "es", name: "Spanish"}},
	{"es", subtitleLanguage{code: "es", name: "Spanish"}},
	{"french", subtitleLanguage{code: "fr", name: "French"}},
	{"français", subtitleLanguage{code: "fr", name: "French"}},
	{"francais", subtitleLanguage{code: "fr", name: "French"}},
	{"fre", subtitleLanguage{code: "fr", name: "French"}},
	{"fra", subtitleLanguage{code: "fr", name: "French"}},
	{"fr", subtitleLanguage{code: "fr", name: "French"}},
	{"german", subtitleLanguage{code: "de", name: "German"}},
	{"deutsch", subtitleLanguage{code: "de", name: "German"}},
	{"ger", subtitleLanguage{code: "de", name: "German"}},
	{"deu", subtitleLanguage{code: "de", name: "German"}},
	{"de", subtitleLanguage{code: "de", name: "German"}},
	{"italian", subtitleLanguage{code: "it", name: "Italian"}},
	{"italiano", subtitleLanguage{code: "it", name: "Italian"}},
	{"ita", subtitleLanguage{code: "it", name: "Italian"}},
	{"it", subtitleLanguage{code: "it", name: "Italian"}},
	{"portuguese", subtitleLanguage{code: "pt", name: "Portuguese"}},
	{"português", subtitleLanguage{code: "pt", name: "Portuguese"}},
	{"portugues", subtitleLanguage{code: "pt", name: "Portuguese"}},
	{"por", subtitleLanguage{code: "pt", name: "Portuguese"}},
	{"pt", subtitleLanguage{code: "pt", name: "Portuguese"}},
	{"russian", subtitleLanguage{code: "ru", name: "Russian"}},
	{"русский", subtitleLanguage{code: "ru", name: "Russian"}},
	{"по-русски", subtitleLanguage{code: "ru", name: "Russian"}},
	{"rus", subtitleLanguage{code: "ru", name: "Russian"}},
	{"ru", subtitleLanguage{code: "ru", name: "Russian"}},
	{"arabic", subtitleLanguage{code: "ar", name: "Arabic"}},
	{"العربية", subtitleLanguage{code: "ar", name: "Arabic"}},
	{"ara", subtitleLanguage{code: "ar", name: "Arabic"}},
	{"ar", subtitleLanguage{code: "ar", name: "Arabic"}},
	{"hindi", subtitleLanguage{code: "hi", name: "Hindi"}},
	{"हिन्दी", subtitleLanguage{code: "hi", name: "Hindi"}},
	{"hin", subtitleLanguage{code: "hi", name: "Hindi"}},
	{"hi", subtitleLanguage{code: "hi", name: "Hindi"}},
	{"japanese", subtitleLanguage{code: "ja", name: "Japanese"}},
	{"日本語", subtitleLanguage{code: "ja", name: "Japanese"}},
	{"jpn", subtitleLanguage{code: "ja", name: "Japanese"}},
	{"jp", subtitleLanguage{code: "ja", name: "Japanese"}},
	{"ja", subtitleLanguage{code: "ja", name: "Japanese"}},
	{"korean", subtitleLanguage{code: "ko", name: "Korean"}},
	{"한국어", subtitleLanguage{code: "ko", name: "Korean"}},
	{"kor", subtitleLanguage{code: "ko", name: "Korean"}},
	{"ko", subtitleLanguage{code: "ko", name: "Korean"}},
	{"chinese", subtitleLanguage{code: "zh", name: "Chinese"}},
	{"中文", subtitleLanguage{code: "zh", name: "Chinese"}},
	{"chi", subtitleLanguage{code: "zh", name: "Chinese"}},
	{"zho", subtitleLanguage{code: "zh", name: "Chinese"}},
	{"zh", subtitleLanguage{code: "zh", name: "Chinese"}},
	{"繁体中文", subtitleLanguage{code: "zh-Hant", name: "Chinese (Traditional)"}},
	{"繁體中文", subtitleLanguage{code: "zh-Hant", name: "Chinese (Traditional)"}},
	{"简体中文", subtitleLanguage{code: "zh-Hans", name: "Chinese (Simplified)"}},
	{"indonesian", subtitleLanguage{code: "id", name: "Indonesian"}},
	{"bahasa indonesia", subtitleLanguage{code: "id", name: "Indonesian"}},
	{"indonesia", subtitleLanguage{code: "id", name: "Indonesian"}},
	{"ind", subtitleLanguage{code: "id", name: "Indonesian"}},
	{"id", subtitleLanguage{code: "id", name: "Indonesian"}},
	{"malay", subtitleLanguage{code: "ms", name: "Malay"}},
	{"melayu", subtitleLanguage{code: "ms", name: "Malay"}},
	{"may", subtitleLanguage{code: "ms", name: "Malay"}},
	{"msa", subtitleLanguage{code: "ms", name: "Malay"}},
	{"ms", subtitleLanguage{code: "ms", name: "Malay"}},
	{"filipino", subtitleLanguage{code: "fil", name: "Filipino"}},
	{"tagalog", subtitleLanguage{code: "fil", name: "Filipino"}},
	{"fil", subtitleLanguage{code: "fil", name: "Filipino"}},
	{"tl", subtitleLanguage{code: "fil", name: "Filipino"}},
	{"thai", subtitleLanguage{code: "th", name: "Thai"}},
	{"ภาษาไทย", subtitleLanguage{code: "th", name: "Thai"}},
	{"tha", subtitleLanguage{code: "th", name: "Thai"}},
	{"th", subtitleLanguage{code: "th", name: "Thai"}},
	{"vietnamese", subtitleLanguage{code: "vi", name: "Vietnamese"}},
	{"tiếng việt", subtitleLanguage{code: "vi", name: "Vietnamese"}},
	{"tieng viet", subtitleLanguage{code: "vi", name: "Vietnamese"}},
	{"vie", subtitleLanguage{code: "vi", name: "Vietnamese"}},
	{"vi", subtitleLanguage{code: "vi", name: "Vietnamese"}},
	{"turkish", subtitleLanguage{code: "tr", name: "Turkish"}},
	{"türk", subtitleLanguage{code: "tr", name: "Turkish"}},
	{"turk", subtitleLanguage{code: "tr", name: "Turkish"}},
	{"türkçe", subtitleLanguage{code: "tr", name: "Turkish"}},
	{"tur", subtitleLanguage{code: "tr", name: "Turkish"}},
	{"tr", subtitleLanguage{code: "tr", name: "Turkish"}},
	{"polish", subtitleLanguage{code: "pl", name: "Polish"}},
	{"pol", subtitleLanguage{code: "pl", name: "Polish"}},
	{"pl", subtitleLanguage{code: "pl", name: "Polish"}},
	{"dutch", subtitleLanguage{code: "nl", name: "Dutch"}},
	{"nederlands", subtitleLanguage{code: "nl", name: "Dutch"}},
	{"dut", subtitleLanguage{code: "nl", name: "Dutch"}},
	{"nld", subtitleLanguage{code: "nl", name: "Dutch"}},
	{"nl", subtitleLanguage{code: "nl", name: "Dutch"}},
	{"persian", subtitleLanguage{code: "fa", name: "Persian"}},
	{"farsi", subtitleLanguage{code: "fa", name: "Persian"}},
	{"فارسی", subtitleLanguage{code: "fa", name: "Persian"}},
	{"per", subtitleLanguage{code: "fa", name: "Persian"}},
	{"fas", subtitleLanguage{code: "fa", name: "Persian"}},
	{"fa", subtitleLanguage{code: "fa", name: "Persian"}},
	{"ukrainian", subtitleLanguage{code: "uk", name: "Ukrainian"}},
	{"українська", subtitleLanguage{code: "uk", name: "Ukrainian"}},
	{"ukr", subtitleLanguage{code: "uk", name: "Ukrainian"}},
	{"uk", subtitleLanguage{code: "uk", name: "Ukrainian"}},
	{"bulgarian", subtitleLanguage{code: "bg", name: "Bulgarian"}},
	{"bul", subtitleLanguage{code: "bg", name: "Bulgarian"}},
	{"bg", subtitleLanguage{code: "bg", name: "Bulgarian"}},
	{"czech", subtitleLanguage{code: "cs", name: "Czech"}},
	{"čeština", subtitleLanguage{code: "cs", name: "Czech"}},
	{"cze", subtitleLanguage{code: "cs", name: "Czech"}},
	{"ces", subtitleLanguage{code: "cs", name: "Czech"}},
	{"cs", subtitleLanguage{code: "cs", name: "Czech"}},
	{"danish", subtitleLanguage{code: "da", name: "Danish"}},
	{"dan", subtitleLanguage{code: "da", name: "Danish"}},
	{"da", subtitleLanguage{code: "da", name: "Danish"}},
	{"greek", subtitleLanguage{code: "el", name: "Greek"}},
	{"gre", subtitleLanguage{code: "el", name: "Greek"}},
	{"ell", subtitleLanguage{code: "el", name: "Greek"}},
	{"el", subtitleLanguage{code: "el", name: "Greek"}},
	{"estonian", subtitleLanguage{code: "et", name: "Estonian"}},
	{"est", subtitleLanguage{code: "et", name: "Estonian"}},
	{"et", subtitleLanguage{code: "et", name: "Estonian"}},
	{"finnish", subtitleLanguage{code: "fi", name: "Finnish"}},
	{"fin", subtitleLanguage{code: "fi", name: "Finnish"}},
	{"fi", subtitleLanguage{code: "fi", name: "Finnish"}},
	{"croatian", subtitleLanguage{code: "hr", name: "Croatian"}},
	{"hrv", subtitleLanguage{code: "hr", name: "Croatian"}},
	{"hr", subtitleLanguage{code: "hr", name: "Croatian"}},
	{"hungarian", subtitleLanguage{code: "hu", name: "Hungarian"}},
	{"magyar", subtitleLanguage{code: "hu", name: "Hungarian"}},
	{"hun", subtitleLanguage{code: "hu", name: "Hungarian"}},
	{"hu", subtitleLanguage{code: "hu", name: "Hungarian"}},
	{"icelandic", subtitleLanguage{code: "is", name: "Icelandic"}},
	{"spl", subtitleLanguage{code: "es-419", name: "Spanish (Latin America)", region: "latam"}},
	{"spn", subtitleLanguage{code: "es-ES", name: "Spanish (Spain)"}},
	{"castilian", subtitleLanguage{code: "es", name: "Spanish"}},
	{"zht", subtitleLanguage{code: "zh-Hant", name: "Chinese (Traditional)"}},
	{"zhe", subtitleLanguage{code: "zh-Hant", name: "Chinese (Bilingual)"}},
	{"zhc", subtitleLanguage{code: "yue", name: "Chinese (Cantonese)"}},
	{"cantonese", subtitleLanguage{code: "yue", name: "Chinese (Cantonese)"}},
	{"mandarin", subtitleLanguage{code: "zh", name: "Chinese"}},
	{"pob", subtitleLanguage{code: "pt-BR", name: "Portuguese (Brazil)", region: "br"}},
	{"pom", subtitleLanguage{code: "pt-MZ", name: "Portuguese (Mozambique)"}},
	{"bosnian", subtitleLanguage{code: "bs", name: "Bosnian"}},
	{"bos", subtitleLanguage{code: "bs", name: "Bosnian"}},
	{"bs", subtitleLanguage{code: "bs", name: "Bosnian"}},
	{"punjabi", subtitleLanguage{code: "pa", name: "Punjabi"}},
	{"ਪੰਜਾਬੀ", subtitleLanguage{code: "pa", name: "Punjabi"}},
	{"pan", subtitleLanguage{code: "pa", name: "Punjabi"}},
	{"pa", subtitleLanguage{code: "pa", name: "Punjabi"}},
	{"বাংলা", subtitleLanguage{code: "bn", name: "Bengali"}},
	{"اردو", subtitleLanguage{code: "ur", name: "Urdu"}},
	{"اُردُو", subtitleLanguage{code: "ur", name: "Urdu"}},
	{"albanian", subtitleLanguage{code: "sq", name: "Albanian"}},
	{"alb", subtitleLanguage{code: "sq", name: "Albanian"}},
	{"sqi", subtitleLanguage{code: "sq", name: "Albanian"}},
	{"sq", subtitleLanguage{code: "sq", name: "Albanian"}},
	{"armenian", subtitleLanguage{code: "hy", name: "Armenian"}},
	{"arm", subtitleLanguage{code: "hy", name: "Armenian"}},
	{"hye", subtitleLanguage{code: "hy", name: "Armenian"}},
	{"hy", subtitleLanguage{code: "hy", name: "Armenian"}},
	{"azerbaijani", subtitleLanguage{code: "az", name: "Azerbaijani"}},
	{"aze", subtitleLanguage{code: "az", name: "Azerbaijani"}},
	{"az", subtitleLanguage{code: "az", name: "Azerbaijani"}},
	{"kazakh", subtitleLanguage{code: "kk", name: "Kazakh"}},
	{"kaz", subtitleLanguage{code: "kk", name: "Kazakh"}},
	{"kk", subtitleLanguage{code: "kk", name: "Kazakh"}},
	{"swahili", subtitleLanguage{code: "sw", name: "Swahili"}},
	{"swa", subtitleLanguage{code: "sw", name: "Swahili"}},
	{"sw", subtitleLanguage{code: "sw", name: "Swahili"}},
	{"afrikaans", subtitleLanguage{code: "af", name: "Afrikaans"}},
	{"afr", subtitleLanguage{code: "af", name: "Afrikaans"}},
	{"af", subtitleLanguage{code: "af", name: "Afrikaans"}},
	{"nepali", subtitleLanguage{code: "ne", name: "Nepali"}},
	{"nep", subtitleLanguage{code: "ne", name: "Nepali"}},
	{"ne", subtitleLanguage{code: "ne", name: "Nepali"}},
	{"sinhala", subtitleLanguage{code: "si", name: "Sinhala"}},
	{"sin", subtitleLanguage{code: "si", name: "Sinhala"}},
	{"si", subtitleLanguage{code: "si", name: "Sinhala"}},
	{"lao", subtitleLanguage{code: "lo", name: "Lao"}},
	{"lo", subtitleLanguage{code: "lo", name: "Lao"}},
	{"mongolian", subtitleLanguage{code: "mn", name: "Mongolian"}},
	{"mon", subtitleLanguage{code: "mn", name: "Mongolian"}},
	{"mn", subtitleLanguage{code: "mn", name: "Mongolian"}},
	{"irish", subtitleLanguage{code: "ga", name: "Irish"}},
	{"gle", subtitleLanguage{code: "ga", name: "Irish"}},
	{"ga", subtitleLanguage{code: "ga", name: "Irish"}},
	{"welsh", subtitleLanguage{code: "cy", name: "Welsh"}},
	{"wel", subtitleLanguage{code: "cy", name: "Welsh"}},
	{"cy", subtitleLanguage{code: "cy", name: "Welsh"}},
	{"somali", subtitleLanguage{code: "so", name: "Somali"}},
	{"som", subtitleLanguage{code: "so", name: "Somali"}},
	{"so", subtitleLanguage{code: "so", name: "Somali"}},
	{"hausa", subtitleLanguage{code: "ha", name: "Hausa"}},
	{"hau", subtitleLanguage{code: "ha", name: "Hausa"}},
	{"ha", subtitleLanguage{code: "ha", name: "Hausa"}},
	{"yoruba", subtitleLanguage{code: "yo", name: "Yoruba"}},
	{"yor", subtitleLanguage{code: "yo", name: "Yoruba"}},
	{"yo", subtitleLanguage{code: "yo", name: "Yoruba"}},
	{"zulu", subtitleLanguage{code: "zu", name: "Zulu"}},
	{"zul", subtitleLanguage{code: "zu", name: "Zulu"}},
	{"zu", subtitleLanguage{code: "zu", name: "Zulu"}},
	{"xhosa", subtitleLanguage{code: "xh", name: "Xhosa"}},
	{"xho", subtitleLanguage{code: "xh", name: "Xhosa"}},
	{"xh", subtitleLanguage{code: "xh", name: "Xhosa"}},
	{"amharic", subtitleLanguage{code: "am", name: "Amharic"}},
	{"amh", subtitleLanguage{code: "am", name: "Amharic"}},
	{"am", subtitleLanguage{code: "am", name: "Amharic"}},
	{"isl", subtitleLanguage{code: "is", name: "Icelandic"}},
	{"ice", subtitleLanguage{code: "is", name: "Icelandic"}},
	{"is", subtitleLanguage{code: "is", name: "Icelandic"}},
	{"lithuanian", subtitleLanguage{code: "lt", name: "Lithuanian"}},
	{"lit", subtitleLanguage{code: "lt", name: "Lithuanian"}},
	{"lt", subtitleLanguage{code: "lt", name: "Lithuanian"}},
	{"latvian", subtitleLanguage{code: "lv", name: "Latvian"}},
	{"lav", subtitleLanguage{code: "lv", name: "Latvian"}},
	{"lv", subtitleLanguage{code: "lv", name: "Latvian"}},
	{"macedonian", subtitleLanguage{code: "mk", name: "Macedonian"}},
	{"mkd", subtitleLanguage{code: "mk", name: "Macedonian"}},
	{"mk", subtitleLanguage{code: "mk", name: "Macedonian"}},
	{"norwegian", subtitleLanguage{code: "no", name: "Norwegian"}},
	{"nor", subtitleLanguage{code: "no", name: "Norwegian"}},
	{"nob", subtitleLanguage{code: "no", name: "Norwegian"}},
	{"nb", subtitleLanguage{code: "no", name: "Norwegian"}},
	{"no", subtitleLanguage{code: "no", name: "Norwegian"}},
	{"romanian", subtitleLanguage{code: "ro", name: "Romanian"}},
	{"rom", subtitleLanguage{code: "ro", name: "Romanian"}},
	{"ron", subtitleLanguage{code: "ro", name: "Romanian"}},
	{"ro", subtitleLanguage{code: "ro", name: "Romanian"}},
	{"serbian", subtitleLanguage{code: "sr", name: "Serbian"}},
	{"srp", subtitleLanguage{code: "sr", name: "Serbian"}},
	{"sr", subtitleLanguage{code: "sr", name: "Serbian"}},
	{"slovak", subtitleLanguage{code: "sk", name: "Slovak"}},
	{"slo", subtitleLanguage{code: "sk", name: "Slovak"}},
	{"slk", subtitleLanguage{code: "sk", name: "Slovak"}},
	{"sk", subtitleLanguage{code: "sk", name: "Slovak"}},
	{"slovenian", subtitleLanguage{code: "sl", name: "Slovenian"}},
	{"slv", subtitleLanguage{code: "sl", name: "Slovenian"}},
	{"sl", subtitleLanguage{code: "sl", name: "Slovenian"}},
	{"swedish", subtitleLanguage{code: "sv", name: "Swedish"}},
	{"swe", subtitleLanguage{code: "sv", name: "Swedish"}},
	{"sv", subtitleLanguage{code: "sv", name: "Swedish"}},
	{"hebrew", subtitleLanguage{code: "he", name: "Hebrew"}},
	{"heb", subtitleLanguage{code: "he", name: "Hebrew"}},
	{"he", subtitleLanguage{code: "he", name: "Hebrew"}},
	{"tamil", subtitleLanguage{code: "ta", name: "Tamil"}},
	{"tam", subtitleLanguage{code: "ta", name: "Tamil"}},
	{"ta", subtitleLanguage{code: "ta", name: "Tamil"}},
	{"telugu", subtitleLanguage{code: "te", name: "Telugu"}},
	{"tel", subtitleLanguage{code: "te", name: "Telugu"}},
	{"te", subtitleLanguage{code: "te", name: "Telugu"}},
	{"malayalam", subtitleLanguage{code: "ml", name: "Malayalam"}},
	{"mal", subtitleLanguage{code: "ml", name: "Malayalam"}},
	{"ml", subtitleLanguage{code: "ml", name: "Malayalam"}},
	{"kannada", subtitleLanguage{code: "kn", name: "Kannada"}},
	{"kan", subtitleLanguage{code: "kn", name: "Kannada"}},
	{"kn", subtitleLanguage{code: "kn", name: "Kannada"}},
	{"bengali", subtitleLanguage{code: "bn", name: "Bengali"}},
	{"ben", subtitleLanguage{code: "bn", name: "Bengali"}},
	{"bn", subtitleLanguage{code: "bn", name: "Bengali"}},
	{"marathi", subtitleLanguage{code: "mr", name: "Marathi"}},
	{"mar", subtitleLanguage{code: "mr", name: "Marathi"}},
	{"mr", subtitleLanguage{code: "mr", name: "Marathi"}},
	{"urdu", subtitleLanguage{code: "ur", name: "Urdu"}},
	{"urd", subtitleLanguage{code: "ur", name: "Urdu"}},
	{"ur", subtitleLanguage{code: "ur", name: "Urdu"}},
	{"khmer", subtitleLanguage{code: "km", name: "Khmer"}},
	{"ខ្មែរ", subtitleLanguage{code: "km", name: "Khmer"}},
	{"khm", subtitleLanguage{code: "km", name: "Khmer"}},
	{"km", subtitleLanguage{code: "km", name: "Khmer"}},
	{"burmese", subtitleLanguage{code: "my", name: "Burmese"}},
	{"မြန်မာ", subtitleLanguage{code: "my", name: "Burmese"}},
	{"mya", subtitleLanguage{code: "my", name: "Burmese"}},
	{"my", subtitleLanguage{code: "my", name: "Burmese"}},
	{"catalan", subtitleLanguage{code: "ca", name: "Catalan"}},
	{"cat", subtitleLanguage{code: "ca", name: "Catalan"}},
	{"ca", subtitleLanguage{code: "ca", name: "Catalan"}},
	{"basque", subtitleLanguage{code: "eu", name: "Basque"}},
	{"baq", subtitleLanguage{code: "eu", name: "Basque"}},
	{"eus", subtitleLanguage{code: "eu", name: "Basque"}},
	{"eu", subtitleLanguage{code: "eu", name: "Basque"}},
	{"galician", subtitleLanguage{code: "gl", name: "Galician"}},
	{"glg", subtitleLanguage{code: "gl", name: "Galician"}},
	{"gl", subtitleLanguage{code: "gl", name: "Galician"}},
	{"georgian", subtitleLanguage{code: "ka", name: "Georgian"}},
	{"geo", subtitleLanguage{code: "ka", name: "Georgian"}},
	{"kat", subtitleLanguage{code: "ka", name: "Georgian"}},
	{"ka", subtitleLanguage{code: "ka", name: "Georgian"}},
	{"icelandic", subtitleLanguage{code: "is", name: "Icelandic"}},
}

var subtitleLanguageByAlias map[string]subtitleLanguage
var subtitleLanguageAliases []string
var subtitleLanguageAliasMap map[string]subtitleLanguage

func init() {
	subtitleLanguageByAlias = make(map[string]subtitleLanguage, len(subtitleLanguages))
	for _, entry := range subtitleLanguages {
		alias := strings.ToLower(strings.TrimSpace(entry.alias))
		if alias == "" {
			continue
		}
		if _, exists := subtitleLanguageByAlias[alias]; !exists {
			subtitleLanguageByAlias[alias] = entry.lang
		}
	}
	subtitleLanguageAliases = make([]string, 0, len(subtitleLanguageByAlias))
	subtitleLanguageAliasMap = make(map[string]subtitleLanguage, len(subtitleLanguageByAlias))
	for alias, lang := range subtitleLanguageByAlias {
		subtitleLanguageAliases = append(subtitleLanguageAliases, alias)
		subtitleLanguageAliasMap[alias] = lang
	}
	// Longest aliases first so "portuguese" wins before "pt" and
	// "bahasa indonesia" wins before "indonesia".
	sort.Slice(subtitleLanguageAliases, func(i, j int) bool {
		if len(subtitleLanguageAliases[i]) != len(subtitleLanguageAliases[j]) {
			return len(subtitleLanguageAliases[i]) > len(subtitleLanguageAliases[j])
		}
		return subtitleLanguageAliases[i] < subtitleLanguageAliases[j]
	})
}

func isASCIIWordAlias(alias string) bool {
	for _, r := range alias {
		if r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}

func containsSubtitleAlias(text, alias string) bool {
	if alias == "" {
		return false
	}
	if !isASCIIWordAlias(alias) {
		return strings.Contains(text, alias)
	}
	// Short codes only match whole tokens (avoids "en" inside "french").
	if len(alias) <= 3 {
		for _, token := range strings.FieldsFunc(text, func(r rune) bool {
			return !(unicode.IsLetter(r) || unicode.IsDigit(r))
		}) {
			if token == alias {
				return true
			}
		}
		return false
	}
	idx := strings.Index(text, alias)
	for idx >= 0 {
		startOK := idx == 0 || !isASCIILetter(rune(text[idx-1]))
		end := idx + len(alias)
		endOK := end >= len(text) || !isASCIILetter(rune(text[end]))
		if startOK && endOK {
			return true
		}
		next := strings.Index(text[idx+1:], alias)
		if next < 0 {
			break
		}
		idx = idx + 1 + next
	}
	return false
}

func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// detectSubtitleLanguage resolves provider language fields and labels.
// rawLanguage is preferred when it names a known language; otherwise the
// label is scanned (for example "Kaizoku · Polaris · English").
func detectSubtitleLanguage(rawLanguage, rawLabel string) (subtitleLanguage, bool) {
	langField := strings.TrimSpace(rawLanguage)
	if langField != "" {
		lower := strings.ToLower(langField)
		if lang, ok := subtitleLanguageByAlias[lower]; ok {
			return withSubtitleRegion(lang, rawLabel), true
		}
		// Values like "Portuguese - Portuguese(Brazil)" or
		// "English (Full Subtitles / English / ASS / FLE)" appear in the
		// language field of several providers.
		if lang, ok := scanSubtitleLanguage(langField); ok {
			return withSubtitleRegion(lang, rawLabel+" "+langField), true
		}
	}
	if lang, ok := scanSubtitleLanguage(rawLabel); ok {
		return withSubtitleRegion(lang, rawLabel), true
	}
	return subtitleLanguage{}, false
}

func scanSubtitleLanguage(text string) (subtitleLanguage, bool) {
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return subtitleLanguage{}, false
	}
	if lang, ok := subtitleLanguageByAlias[lower]; ok {
		return lang, true
	}
	for _, alias := range subtitleLanguageAliases {
		if containsSubtitleAlias(lower, alias) {
			return subtitleLanguageAliasMap[alias], true
		}
	}
	return subtitleLanguage{}, false
}

func withSubtitleRegion(lang subtitleLanguage, text string) subtitleLanguage {
	lower := strings.ToLower(text)
	switch lang.code {
	case "pt":
		if strings.Contains(lower, "brazil") || strings.Contains(lower, "brasil") || strings.Contains(lower, "pt-br") || strings.Contains(lower, "brazilian") {
			return subtitleLanguage{code: "pt-BR", name: "Portuguese (Brazil)", region: "br"}
		}
	case "es":
		if strings.Contains(lower, "latin") {
			return subtitleLanguage{code: "es-419", name: "Spanish (Latin America)", region: "latam"}
		}
	case "zh":
		switch {
		case strings.Contains(lower, "traditional") || strings.Contains(lower, "繁體") || strings.Contains(lower, "繁体"):
			return subtitleLanguage{code: "zh-Hant", name: "Chinese (Traditional)"}
		case strings.Contains(lower, "simplified") || strings.Contains(lower, "简体") || strings.Contains(lower, "簡體"):
			return subtitleLanguage{code: "zh-Hans", name: "Chinese (Simplified)"}
		case strings.Contains(lower, "cantonese") || strings.Contains(lower, "粵") || strings.Contains(lower, "粤"):
			return subtitleLanguage{code: "yue", name: "Chinese (Cantonese)"}
		}
	}
	return lang
}

type subtitleVariant struct {
	key   string
	label string
	rank  int
}

func detectSubtitleVariant(rawLabel, rawLanguage string) subtitleVariant {
	label := strings.ToLower(rawLabel)
	text := strings.ToLower(strings.Join([]string{rawLabel, rawLanguage}, " "))
	// "HI" is a hearing-impaired suffix in labels, but "hi" is also the
	// Hindi language code. Only inspect label tokens so a Hindi track with
	// language "hi" is not relabelled as SDH.
	labelHasHI := false
	for _, token := range strings.FieldsFunc(label, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r))
	}) {
		if token == "hi" {
			labelHasHI = true
			break
		}
	}
	switch {
	case strings.Contains(text, "signs") || strings.Contains(text, "songs"):
		return subtitleVariant{key: "signs", label: "Signs & Songs", rank: 2}
	case strings.Contains(text, "honorific"):
		return subtitleVariant{key: "honorifics", label: "Honorifics", rank: 1}
	case strings.Contains(text, "forced"):
		return subtitleVariant{key: "forced", label: "Forced", rank: 3}
	case strings.Contains(text, "sdh") || strings.Contains(text, "hearing") || labelHasHI:
		return subtitleVariant{key: "sdh", label: "SDH", rank: 4}
	case strings.Contains(text, "commentary"):
		return subtitleVariant{key: "commentary", label: "Commentary", rank: 5}
	default:
		// "Full Subtitles" and plain tracks are the same default variant;
		// regional codes are already reflected in the language display name.
		return subtitleVariant{key: "default", rank: 0}
	}
}

type subtitleEntry struct {
	track        model.SubtitleTrack
	external     bool
	language     subtitleLanguage
	known        bool
	variant      subtitleVariant
	displayLabel string
	sourcePrefix string
	order        int
	groupKey     string
}

// Preferred order for the languages most requested by users. Unlisted
// languages follow alphabetically after these.
var subtitleLanguageOrder = []string{
	"en", "es", "es-419", "fr", "de", "it", "pt", "pt-BR", "ru", "ar", "hi",
	"ja", "ko", "zh", "zh-Hant", "zh-Hans", "yue", "id", "ms", "fil", "th", "vi",
	"tr", "pl", "nl", "uk", "fa", "ta", "te", "ml", "kn", "bn", "mr", "ur", "pa",
	"bg", "cs", "da", "el", "et", "fi", "hr", "hu", "is", "lt", "lv", "mk",
	"no", "ro", "sr", "bs", "sk", "sl", "sv", "he", "ca", "eu", "gl", "ka", "km", "my",
	"sq", "hy", "az", "kk", "sw", "af", "ne", "si", "lo", "mn", "ga", "cy", "so", "ha", "yo", "zu", "xh", "am",
}

var subtitleLanguageRank map[string]int

func init() {
	subtitleLanguageRank = make(map[string]int, len(subtitleLanguageOrder))
	for i, code := range subtitleLanguageOrder {
		subtitleLanguageRank[code] = i
	}
}

// normalizeSubtitleLibrary combines provider-embedded tracks and external
// subtitle lookup tracks into one clean, deduplicated, ordered list shared by
// every source in a plan.
func normalizeSubtitleLibrary(providerTracks, externalTracks []model.SubtitleTrack) []model.SubtitleTrack {
	entries := make([]subtitleEntry, 0, len(providerTracks)+len(externalTracks))
	order := 0
	add := func(track model.SubtitleTrack, external bool) {
		url := strings.TrimSpace(track.URL)
		if url == "" {
			return
		}
		track.URL = url
		track.Label = strings.TrimSpace(track.Label)
		track.Language = strings.TrimSpace(track.Language)
		entry := subtitleEntry{track: track, external: external, order: order}
		order++
		lang, known := detectSubtitleLanguage(track.Language, track.Label)
		entry.known = known
		entry.language = lang
		entry.variant = detectSubtitleVariant(track.Label, track.Language)
		if known {
			entry.displayLabel = lang.name
			if entry.variant.label != "" {
				entry.displayLabel += " (" + entry.variant.label + ")"
			}
			if external {
				entry.sourcePrefix = externalSubtitleSourcePrefix(track.Label, lang)
				if entry.sourcePrefix != "" {
					entry.displayLabel = entry.sourcePrefix + " · " + entry.displayLabel
				}
			}
			entry.groupKey = fmt.Sprintf("%s|%s|%s|%s", originKey(external), entry.sourcePrefix, lang.code, entry.variant.key)
			if lang.region != "" && entry.variant.key == "default" {
				entry.groupKey = fmt.Sprintf("%s|%s|%s|region", originKey(external), entry.sourcePrefix, lang.code)
			}
		} else {
			entry.displayLabel = fallbackSubtitleLabel(track.Label, track.Language)
			entry.groupKey = fmt.Sprintf("%s|unknown|%s", originKey(external), normalizeSubtitleKey(entry.displayLabel))
		}
		entries = append(entries, entry)
	}
	for _, track := range providerTracks {
		add(track, false)
	}
	for _, track := range externalTracks {
		add(track, true)
	}
	if len(entries) == 0 {
		return nil
	}

	// Dedupe equivalent tracks while preserving the first (highest-priority
	// provider or highest-ranked external source) occurrence.
	seenGroups := make(map[string]int, len(entries))
	seenURLs := make(map[string]bool, len(entries))
	unique := make([]subtitleEntry, 0, len(entries))
	for _, entry := range entries {
		if seenURLs[entry.track.URL] {
			continue
		}
		if prev, ok := seenGroups[entry.groupKey]; ok {
			// Prefer the existing entry; if the existing one came from a
			// provider but has no headers and this duplicate has them, keep
			// the headers as a fallback isn't necessary because URLs differ.
			_ = prev
			continue
		}
		seenURLs[entry.track.URL] = true
		seenGroups[entry.groupKey] = len(unique)
		unique = append(unique, entry)
	}

	sort.SliceStable(unique, func(i, j int) bool {
		ri, rj := subtitleEntryLanguageRank(unique[i]), subtitleEntryLanguageRank(unique[j])
		if ri != rj {
			return ri < rj
		}
		// Always prefer a complete/default subtitle over Signs/Honorifics
		// variants, including an external default over a provider variant.
		if unique[i].variant.rank != unique[j].variant.rank {
			return unique[i].variant.rank < unique[j].variant.rank
		}
		// Provider-embedded tracks come before external alternatives of the
		// same language and variant.
		if unique[i].external != unique[j].external {
			return !unique[i].external
		}
		if unique[i].language.name != unique[j].language.name {
			return unique[i].language.name < unique[j].language.name
		}
		return unique[i].order < unique[j].order
	})

	out := make([]model.SubtitleTrack, 0, len(unique))
	seenIDs := make(map[string]bool, len(unique))
	for _, entry := range unique {
		track := entry.track
		track.Label = entry.displayLabel
		if entry.known {
			track.Language = entry.language.code
		}
		baseID := strings.TrimSpace(track.ID)
		if baseID == "" {
			baseID = "subtitle"
		}
		id := baseID
		for suffix := 2; seenIDs[id]; suffix++ {
			id = fmt.Sprintf("%s-%d", baseID, suffix)
		}
		seenIDs[id] = true
		track.ID = id
		out = append(out, track)
	}
	return out
}

func originKey(external bool) string {
	if external {
		return "e"
	}
	return "p"
}

func externalSubtitleSourcePrefix(label string, lang subtitleLanguage) string {
	parts := strings.Split(label, " · ")
	if len(parts) < 2 {
		return ""
	}
	// Drop trailing language-ish segments; keep provider/source names such as
	// "OpenSubtitles", "YTS Subs", or "SubDL".
	kept := make([]string, 0, len(parts)-1)
	for _, part := range parts[:len(parts)-1] {
		if _, ok := scanSubtitleLanguage(part); ok {
			continue
		}
		part = strings.TrimSpace(part)
		if part != "" {
			kept = append(kept, part)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	if len(kept) > 2 {
		kept = kept[len(kept)-2:]
	}
	return strings.Join(kept, " · ")
}

func fallbackSubtitleLabel(label, language string) string {
	label = strings.TrimSpace(label)
	if label != "" {
		return label
	}
	language = strings.TrimSpace(language)
	if language != "" {
		return language
	}
	return "Subtitle"
}

func subtitleEntryLanguageRank(entry subtitleEntry) int {
	if rank, ok := subtitleLanguageRank[entry.language.code]; ok {
		return rank
	}
	if entry.known {
		return len(subtitleLanguageOrder)
	}
	return len(subtitleLanguageOrder) + 1
}

func normalizeSubtitleKey(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
