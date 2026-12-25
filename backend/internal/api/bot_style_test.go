package api

import (
	"strings"
	"testing"
)

func TestStyleInTheBot(t *testing.T) {
	w := newWorld(t)
	b, telegram, logs := w.bot()
	ravi := telegram.Person(b, 7, "Ravi", "en")
	ravi.Say("/start " + w.code("creator", 30))

	ravi.Say("🎛 Style") // A button of the old keyboard opens Style and is not read aloud.
	ravi.Reads("Feeling: 🙂 Normal")
	cleared := 0
	for _, call := range telegram.Calls("sendMessage") {
		markup := call.Values["reply_markup"]
		if strings.Contains(markup, `"remove_keyboard":true`) {
			cleared++
		}
		if strings.Contains(markup, `"keyboard":`) {
			t.Errorf("a keyboard was put under the message box: %s", markup)
		}
	}
	if cleared != 1 || len(telegram.Calls("deleteMessage")) != 2 { // that message, and the code
		t.Errorf("the old keyboard was cleared %d times, want once, and its message deleted", cleared)
	}
	ravi.Press("Feeling")
	ravi.Press("▶")
	ravi.Press("Triumphant")
	ravi.Reads("Now: 🏆 Triumphant")
	ravi.Press("Back")
	ravi.Press("Speed")
	ravi.Press("1.25×")
	ravi.Say("/speed 1.15")
	ravi.Say("/volume 9")
	ravi.Reads("Now: 1×")
	ravi.Press("1.5×")
	ravi.Press("Back")
	ravi.Reads("Volume: 1.5×")
	ravi.Press("Model")
	ravi.Press("3.5")
	ravi.Press("Back")
	ravi.Press("Voice or file")
	ravi.Reads("Send as: MP3 file")

	ravi.Say("Hello 😀 @someone_else see https://example.com/abc now (pause 2) (laugh) (spell ABC)")
	m := ravi.Sees()
	if m.Kind != "audio" || !strings.Contains(m.Text, "triumphant") || !strings.Contains(m.Text, "1.15×") {
		t.Errorf("said: %+v", m)
	}
	asked := w.provider.Asked()
	how := asked["generation_config"].(map[string]any)
	if asked["transcript"] != `Hello see now <break time="2s"/> [laughter] <spell>ABC</spell>` || asked["model_id"] != "sonic-3.5" ||
		how["emotion"] != "triumphant" || how["speed"] != 1.15 || how["volume"] != 1.5 {
		t.Errorf("asked: %v", asked)
	}
	before := len(w.provider.Said())
	ravi.Say("😀😀")
	ravi.Reads("nothing to read")
	if len(w.provider.Said()) != before {
		t.Error("emoji were read out and charged")
	}

	// Languages: worked out, or always the same one.
	ravi.Say("aap kaise ho yaar")
	if got := w.provider.LastLanguage(); got != "hi" {
		t.Errorf("Hindi in English letters was spoken in %s", got)
	}
	ravi.Say("/lang")
	ravi.Press("தமிழ்")
	ravi.Reads("Now: தமிழ்")
	ravi.Say("Hello")
	if asked := w.provider.Asked(); asked["language"] != "ta" || asked["generation_config"].(map[string]any)["emotion"] != nil {
		t.Errorf("asked: %v", asked)
	}
	ravi.Say("/style")
	ravi.Press("Back to normal")
	ravi.Press("Yes, back to normal")
	ravi.Reads("Language: 🤖 Automatic")
	ravi.Press("Hear it")
	ravi.Hears()
	if said := w.provider.Said(); !strings.HasPrefix(said[len(said)-1], "Hi, I'm Dev.") {
		t.Errorf("sample: %v", said[len(said)-1])
	}
	ravi.Press("Again")
	ravi.Hears()

	// Words.
	ravi.Say("/words")
	ravi.Reads("haven't taught me any yet")
	ravi.Press("Teach a word")
	ravi.Say("Nguyen win")
	ravi.Reads("I didn't understand “Nguyen win”")
	ravi.Say("Nguyen = win\nVocabbia => vo-KAB-ia")
	ravi.Reads("I'll say Nguyen like “win”")
	ravi.Press("Hear it")
	ravi.Hears()
	if w.provider.Asked()["pronunciation_dict_id"] != "pdict-1" {
		t.Errorf("asked: %v", w.provider.Asked())
	}
	ravi.Press("My words")
	ravi.Press("Nguyen → win")
	ravi.Press("Remove")
	if m := ravi.Sees(); len(w.provider.Words["pdict-1"]) != 1 || strings.Contains(m.Buttons[0].Text, "Nguyen") {
		t.Errorf("words: %+v, %+v", w.provider.Words, m.Buttons)
	}

	ravi.Say("👤 Profile")
	ravi.Reads("Clips made: 6")
	ravi.Press("Usage")
	ravi.Reads("Telegram:")
	ravi.Press("30 days")
	ravi.Reads("The last 30 days")

	ravi.Talk(5)
	ravi.Press("Write it in English")
	ravi.Press("Subtitles")
	if m := ravi.Sees(); m.Kind != "document" || !strings.Contains(string(m.Sound), "--> 00:00:01,250") {
		t.Errorf("subtitles: %+v", m)
	}
	w.balanced(w.place(7))
	if logs.Len() > 0 {
		t.Errorf("the bot had problems: %s", logs)
	}
}

func TestVoicesInTheBot(t *testing.T) {
	w := newWorld(t)
	b, telegram, logs := w.bot()
	ravi, meera := telegram.Person(b, 7, "Ravi", "en"), telegram.Person(b, 8, "Meera", "en")
	ravi.Say("/start " + w.code("creator", 30))

	ravi.Say("/voices")
	ravi.Reads("Dev")
	ravi.Reads("👨 Men, 🇬🇧 English")
	ravi.Press("Everyone")
	ravi.Reads("Nothing here") // No women's voice in English.
	ravi.Press("Women")
	ravi.Reads("Dev")
	ravi.Say("/voices guide")
	ravi.Reads("Asha, Warm guide")
	ravi.Press("Asha")
	ravi.Reads("Own accent: हिन्दी 🇮🇳")
	ravi.Reads("Also like a native: English 🇮🇳")

	ravi.Say("/clone")
	ravi.Talk(20)
	ravi.Press("English")
	ravi.Press("Mine")
	ravi.Press("I agree")
	ravi.Press("Ravi's voice")
	ravi.Reads("is ready")
	ravi.Press("Your voices")
	ravi.Press("Ravi's voice")
	ravi.Press("Accents")
	ravi.Press("Parisian French")
	ravi.Reads("Also like a native")

	ravi.Press("Share")
	ravi.Reads("Did the speaker say yes")
	ravi.Press("Yes, make a link")
	link := ravi.Reads("https://t.me/pretend_bot?start=v_").Text
	code := strings.Fields(link[strings.Index(link, "v_"):])[0]

	meera.Say("/start " + code)
	meera.Reads("Pick a plan or type your code") // It waits for her.
	meera.Say(w.code("starter", 30))
	meera.Press("Home")
	meera.Reads("Ravi shared a voice with you: Ravi's voice, English")
	meera.Press("Add it to my voices")
	meera.Reads("Ravi's voice will speak for you")
	meera.Say("Hello from me")
	meera.Hears()
	meera.Say("/voices")
	meera.Press("🔗")
	meera.Press("Ravi's voice")
	meera.Reads("Someone shared this voice with you")
	for _, button := range meera.Sees().Buttons {
		if strings.Contains(button.Text, "Delete") || strings.Contains(button.Text, "Rename") || strings.Contains(button.Text, "Share") {
			t.Errorf("a guest can %s", button.Text)
		}
	}
	ravi.Press("Take it back")
	meera.Say("Hello again")
	meera.Reads("isn't here any more")
	meera.Say("/start " + code)
	meera.Reads("doesn't work any more")

	w.balanced(w.place(7))
	w.balanced(w.place(8))
	if logs.Len() > 0 {
		t.Errorf("the bot had problems: %s", logs)
	}
}
