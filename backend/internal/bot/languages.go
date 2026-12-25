package bot

import (
	"slices"
	"strings"
)

// tongue is a language that a voice can speak, by the name its speakers use. Indian ones come first.
type tongue struct{ code, name string }

var languages = []tongue{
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
	return slices.ContainsFunc(languages, func(l tongue) bool { return l.code == code })
}

// place shows a language with the flag of where it is spoken like that: English 🇬🇧.
func place(locale string) string {
	code, country, _ := strings.Cut(locale, "-")
	if country == "" {
		return languageName(code)
	}
	return languageName(code) + " " + flag(country)
}

func flag(country string) string {
	if len(country) != 2 {
		return country
	}
	out := ""
	for _, letter := range strings.ToUpper(country) {
		if letter < 'A' || letter > 'Z' {
			return country
		}
		out += string(0x1F1E6 + letter - 'A')
	}
	return out
}
