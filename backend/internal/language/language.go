// Package language works out which language a text is in.
package language

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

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

// Hindi words that people write in English letters. Words that are also English, such as "to" and
// "me", are left out.
var hinglish = func() map[string]bool {
	words := map[string]bool{}
	for _, w := range strings.Fields(`hai hain hoon hun tha thi hoga hogi kya kyu kyun kyon kaise kaisa kaisi kaha kahan kab kaun kitna kitne
		nahi nahin nhi haan acha accha achha theek thik bahut bhut bohot abhi mera meri mere tera teri tere tum tumhe tumhara aap aapka aapki aapko
		hum hame humein humko woh yeh kar kro karo karna karke raha rahi rahe rha rhi gaya gayi gya diya liya dekh dekho bol bolo bolna suno chal chalo
		pata matlab lekin aur bhi yaar bhai didi dost ji ka ki ke ko se mein mujhe mujhko tujhe kuch kuchh sab sabhi namaste shukriya dhanyavaad
		ghar kaam paisa aaj kal subah shaam raat din log baat jaldi phir fir wala wali wale hua hui hue`) {
		words[w] = true
	}
	return words
}()

func writtenHindi(text string) bool {
	all, hindi := 0, 0
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		all++
		if hinglish[word] {
			hindi++
		}
	}
	return hindi >= 2 && hindi*10 >= all*3 || all == 1 && hindi == 1 && len(text) > 3
}

// Tags are instructions inside a text, such as a pause.
var Tags = regexp.MustCompile(`</?(?:break|speed|volume|emotion|spell)\b[^<>]*>`)

// Guess is the language a text is probably in. It is the voice's own whenever the letters allow
// that, and it knows Hindi written in English letters. web/lib/languages.ts has a copy, to show the
// answer while someone types.
func Guess(text, own string) string {
	text = Tags.ReplaceAllString(text, " ")
	for _, script := range scripts {
		if script.letters == unicode.Arabic && strings.ContainsAny(text, "ٹڈڑںےہ") {
			return "ur"
		}
		if !strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(script.letters, r) }) {
			continue
		}
		if script.letters == unicode.Latin && (own == "hi" || own == "en") && writtenHindi(text) {
			return "hi"
		}
		if slices.Contains(script.languages, own) {
			return own
		}
		return script.languages[0]
	}
	return own
}
