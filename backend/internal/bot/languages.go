package bot

import (
	"slices"
	"unicode"
)

// language is one that a voice can speak, by the name its speakers use. Indian ones come first.
type language struct{ code, name string }

var languages = []language{
	{"hi", "हिन्दी"}, {"en", "English"}, {"bn", "বাংলা"}, {"ta", "தமிழ்"}, {"te", "తెలుగు"}, {"mr", "मराठी"},
	{"gu", "ગુજરાતી"}, {"kn", "ಕನ್ನಡ"}, {"ml", "മലയാളം"}, {"pa", "ਪੰਜਾਬੀ"}, {"or", "ଓଡ଼ିଆ"}, {"ur", "اردو"},
	{"ar", "العربية"}, {"es", "Español"}, {"fr", "Français"}, {"de", "Deutsch"}, {"pt", "Português"}, {"it", "Italiano"},
	{"ru", "Русский"}, {"ja", "日本語"}, {"ko", "한국어"}, {"zh", "中文"}, {"tr", "Türkçe"}, {"id", "Bahasa Indonesia"},
	{"vi", "Tiếng Việt"}, {"th", "ไทย"}, {"tl", "Filipino"}, {"ms", "Bahasa Melayu"}, {"nl", "Nederlands"}, {"pl", "Polski"},
	{"uk", "Українська"}, {"ro", "Română"}, {"el", "Ελληνικά"}, {"cs", "Čeština"}, {"hu", "Magyar"}, {"sv", "Svenska"},
	{"da", "Dansk"}, {"fi", "Suomi"}, {"no", "Norsk"}, {"he", "עברית"}, {"bg", "Български"}, {"hr", "Hrvatski"},
	{"sk", "Slovenčina"}, {"ka", "ქართული"},
}

func languageName(code string) string {
	for _, l := range languages {
		if l.code == code {
			return l.name
		}
	}
	return code
}

func knownLanguage(code string) bool {
	return slices.ContainsFunc(languages, func(l language) bool { return l.code == code })
}

var scripts = []struct {
	letters   *unicode.RangeTable
	languages []string
}{
	{unicode.Devanagari, []string{"hi", "mr"}}, {unicode.Bengali, []string{"bn"}}, {unicode.Tamil, []string{"ta"}},
	{unicode.Telugu, []string{"te"}}, {unicode.Gujarati, []string{"gu"}}, {unicode.Kannada, []string{"kn"}},
	{unicode.Malayalam, []string{"ml"}}, {unicode.Gurmukhi, []string{"pa"}}, {unicode.Oriya, []string{"or"}},
	{unicode.Arabic, []string{"ar", "ur"}}, {unicode.Hebrew, []string{"he"}}, {unicode.Greek, []string{"el"}},
	{unicode.Georgian, []string{"ka"}}, {unicode.Thai, []string{"th"}}, {unicode.Hangul, []string{"ko"}},
	{unicode.Hiragana, []string{"ja"}}, {unicode.Katakana, []string{"ja"}}, {unicode.Han, []string{"zh", "ja"}},
	{unicode.Cyrillic, []string{"ru", "uk", "bg"}},
	{unicode.Latin, []string{"en", "da", "de", "es", "fi", "fr", "cs", "hr", "hu", "id", "it", "ms", "nl", "no", "pl", "pt", "ro", "sk", "sv", "tl", "tr", "vi"}},
}

// guess is the language some text is probably in. It is the voice's own whenever the letters allow
// that. It matches guess in web/lib/languages.ts, so both sound the same.
func guess(text, own string) string {
	for _, script := range scripts {
		for _, letter := range text {
			if script.letters == unicode.Arabic && slices.Contains([]rune("ٹڈڑںےہ"), letter) {
				return "ur"
			}
		}
		for _, letter := range text {
			if unicode.Is(script.letters, letter) {
				if slices.Contains(script.languages, own) {
					return own
				}
				return script.languages[0]
			}
		}
	}
	return own
}
