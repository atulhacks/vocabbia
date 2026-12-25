package bot

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/atulhacks/vocabbia/backend/internal/language"
)

// ───────────────────────── The menu that stays ─────────────────────────

// menu is what the buttons under the message box stand for. Pressing one sends its name.
var menu = func() map[string]string {
	all := map[string]string{}
	for _, w := range speaking {
		for i, command := range menuCommands {
			all[w.Menu[i]] = command
		}
	}
	return all
}()

var menuCommands = [6]string{"voices", "style", "history", "home", "profile", "help"}

// greet says hello and puts the menu under the message box.
func (g *guest) greet() {
	m := g.w.Menu
	key := func(i int) models.KeyboardButton { return models.KeyboardButton{Text: m[i]} }
	err := patiently(g.ctx, func() error {
		_, err := g.telegram.SendMessage(g.ctx, &bot.SendMessageParams{
			ChatID: g.id, Text: fmt.Sprintf(g.w.Hello, safeHTML(g.first)), ParseMode: models.ParseModeHTML,
			ReplyMarkup: &models.ReplyKeyboardMarkup{
				Keyboard: [][]models.KeyboardButton{{key(0), key(1), key(2)}, {key(3), key(4), key(5)}}, IsPersistent: true, ResizeKeyboard: true,
				InputFieldPlaceholder: g.w.TypeHere,
			},
		})
		return err
	})
	if err != nil {
		g.report("greet", err)
	}
}

// ───────────────────────── Style ─────────────────────────

var (
	speedSteps  = []float64{0.6, 0.8, 0.9, 1, 1.1, 1.25, 1.4, 1.5}
	volumeSteps = []float64{0.5, 0.75, 1, 1.25, 1.5, 2}
	modelNames  = []string{"3.6", "3.5", "3"}
)

// allFeelings is every feeling the voices know, the most useful first.
var allFeelings = []string{
	"happy", "excited", "calm", "sad", "angry", "surprised", "curious", "scared", "sympathetic", "confident", "sarcastic", "determined",
	"enthusiastic", "elated", "euphoric", "triumphant", "amazed", "flirtatious", "content", "peaceful", "serene", "grateful",
	"affectionate", "trust", "anticipation", "mysterious", "mad", "outraged", "frustrated", "agitated", "threatened", "disgusted",
	"contempt", "envious", "ironic", "dejected", "melancholic", "disappointed", "hurt", "guilty", "bored", "tired", "rejected",
	"nostalgic", "wistful", "apologetic", "hesitant", "insecure", "confused", "resigned", "anxious", "panicked", "alarmed", "proud",
	"distant", "skeptical", "contemplative", "neutral",
}

func times(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "×" }

func (g *guest) feeling(name string) string {
	if name == "" {
		return g.w.Plain
	}
	return g.w.Feelings[name]
}

func (g *guest) talks() string {
	if g.mem.Talk == "" {
		return g.w.Auto
	}
	return place(g.mem.Talk)
}

func (g *guest) model() string {
	if g.mem.Model == "" {
		return "3.6"
	}
	return g.mem.Model
}

// style shows everything about how a voice sounds, or one part of it with its choices.
func (g *guest) style(what string) {
	if g.plan == nil {
		g.home()
		return
	}
	what, page, _ := strings.Cut(what, ":")
	back := row(press(g.w.Back, "style"), g.w.home())
	mark := func(on bool, name string) string {
		if on {
			return "✅ " + name
		}
		return name
	}
	grid := func(across int, all []button) (rows [][]button) {
		for part := range slices.Chunk(all, across) {
			rows = append(rows, part)
		}
		return rows
	}
	switch what {
	case "feeling":
		const size = 12
		pages := (len(allFeelings) + size - 1) / size
		n, _ := strconv.Atoi(page)
		n = min(max(0, n), pages-1)
		var all []button
		for _, f := range allFeelings[n*size : min(len(allFeelings), (n+1)*size)] {
			all = append(all, press(mark(g.mem.Feeling == f, g.w.Feelings[f]), "set:feeling:"+f))
		}
		turn := func(to int) string { return fmt.Sprintf("style:feeling:%d", (to+pages)%pages) }
		rows := append(grid(2, all), row(press("◀", turn(n-1)), press(fmt.Sprintf("%d/%d", n+1, pages), turn(n)), press("▶", turn(n+1))),
			row(press(mark(g.mem.Feeling == "", g.w.Plain), "set:feeling:none")), back)
		g.show(fmt.Sprintf(g.w.PickFeeling, g.feeling(g.mem.Feeling)), rows...)
	case "speed", "volume":
		steps, now, text := speedSteps, g.mem.Speed, g.w.PickSpeed
		if what == "volume" {
			steps, now, text = volumeSteps, g.mem.Volume, g.w.PickVolume
		}
		var all []button
		for _, s := range steps {
			all = append(all, press(mark(s == now, times(s)), "set:"+what+":"+strconv.FormatFloat(s, 'f', -1, 64)))
		}
		g.show(fmt.Sprintf(text, times(now)), append(grid(4, all), back)...)
	case "talk":
		rows := [][]button{row(press(mark(g.mem.Talk == "", g.w.Auto), "set:talk:auto"))}
		if v := g.mem.Voice; v != nil && len(v.Accents) > 1 { // The voice's own accents first: those it speaks like a native.
			var all []button
			for _, a := range v.Accents {
				all = append(all, press(mark(g.mem.Talk == a.Locale, place(a.Locale)), "set:talk:"+a.Locale))
			}
			rows = append(rows, grid(3, all)...)
		}
		rows = append(rows, languagePage("set:talk", "style:talk", page)...)
		g.show(fmt.Sprintf(g.w.PickTalk, g.talks()), append(rows, back)...)
	case "model":
		var all []button
		for _, m := range modelNames {
			all = append(all, press(mark(g.model() == m, m), "set:model:"+m))
		}
		g.show(fmt.Sprintf(g.w.PickModel, g.model()), all, back)
	default:
		send, clean := g.w.AsVoice, g.w.CleanOn
		if g.mem.AsFile {
			send = g.w.AsFile
		}
		if g.mem.Literal {
			clean = g.w.CleanOff
		}
		name := g.w.NoVoice
		if g.mem.Voice != nil {
			name = g.mem.Voice.Name
		}
		g.show(fmt.Sprintf(g.w.Style, safeHTML(name), g.feeling(g.mem.Feeling), times(g.mem.Speed), times(g.mem.Volume), g.talks(), g.model(), send, clean),
			row(press(g.w.Feeling, "style:feeling"), press(g.w.Speed, "style:speed")),
			row(press(g.w.Volume, "style:volume"), press(g.w.Language, "style:talk")),
			row(press(g.w.Model, "style:model"), press(g.w.Words, "dict:0")),
			row(press(g.w.SendAs, "set:send:turn"), press(g.w.Clean, "set:clean:turn")),
			row(press(g.w.Sample, "sample")),
			row(press(g.w.Reset, "reset"), g.w.home()))
	}
}

// set changes one part of the style and shows it again with the new choice marked.
func (g *guest) set(what, value string) {
	where := what
	switch what {
	case "feeling":
		if g.mem.Feeling = value; value == "none" || g.w.Feelings[value] == "" {
			g.mem.Feeling = ""
		}
		if at := slices.Index(allFeelings, g.mem.Feeling); at >= 0 {
			where += fmt.Sprintf(":%d", at/12)
		}
	case "speed", "volume":
		g.setNumber(what, value)
	case "talk":
		code, _, _ := strings.Cut(value, "-")
		if g.mem.Talk = value; value == "auto" || !knownLanguage(code) {
			g.mem.Talk = ""
		}
	case "model":
		if g.mem.Model = ""; slices.Contains(modelNames, value) && value != modelNames[0] {
			g.mem.Model = value
		}
	case "send":
		g.mem.AsFile, where = !g.mem.AsFile, ""
	case "clean":
		g.mem.Literal, where = !g.mem.Literal, ""
	default:
		where = ""
	}
	g.keep()
	g.pop(g.w.Saved)
	g.style(where)
}

// setNumber takes a speed or volume that someone tapped or typed, such as 1.15.
func (g *guest) setNumber(what, value string) bool {
	n, err := strconv.ParseFloat(strings.TrimRight(strings.ReplaceAll(value, ",", "."), "x×X "), 64)
	low, high := 0.6, 1.5
	if what == "volume" {
		low, high = 0.5, 2
	}
	if err != nil || math.IsNaN(n) || n < low || n > high {
		return false
	}
	n = math.Round(n*100) / 100
	if what == "volume" {
		g.mem.Volume = n
	} else {
		g.mem.Speed = n
	}
	g.keep()
	return true
}

func (g *guest) reset(sure bool) {
	if !sure {
		g.show(g.w.AskReset, row(press(g.w.YesReset, "reset:yes"), press(g.w.KeepIt, "style")))
		return
	}
	g.mem.Speed, g.mem.Volume, g.mem.Feeling, g.mem.Talk, g.mem.Model, g.mem.AsFile, g.mem.Literal = 1, 1, "", "", "", false, false
	g.keep()
	g.style("")
}

// sayHello lets someone hear their style without thinking of words.
func (g *guest) sayHello() {
	v, err := g.chosen()
	if err != nil {
		g.failed(err)
		return
	}
	hello := speaking["en"].SampleText
	if v.Language == "hi" {
		hello = speaking["hi"].SampleText
	}
	g.speak(fmt.Sprintf(hello, v.Name), "tg-sample-"+g.pressed.ID, 0)
}

// ───────────────────────── What gets read ─────────────────────────

var (
	links     = regexp.MustCompile(`(?i)\b(?:https?://|www\.|t\.me/)\S+`)
	usernames = regexp.MustCompile(`(^|[^\pL\pN_.])@[A-Za-z][A-Za-z0-9_]{3,31}\b`)
	pauses    = regexp.MustCompile(`(?i)\((?:pause|wait|रुकिए|रुको|विराम)\s*(\d{1,2})?\)`)
	laughs    = regexp.MustCompile(`(?i)\((?:laughs?|laughter|haha|हँसी|हंसी|हँसिए)\)`)
	spelled   = regexp.MustCompile(`(?i)\((?:spell|अक्षर)\s+([^()<>]{1,40})\)`)
)

// readable is the part of a message worth saying. Links, usernames and emoji would be spelled out and
// charged for. (pause), (laugh) and (spell ABC) become what the voices understand.
func (g *guest) readable(text string) string {
	if !g.mem.Literal {
		text = links.ReplaceAllString(text, " ")
		text = usernames.ReplaceAllString(text, "$1")
		text = strings.Map(func(r rune) rune {
			if r == 0x20E3 || r >= 0xFE00 && r <= 0xFE0F || r >= 0x1F000 && r <= 0x1FAFF || r >= 0x2600 && r <= 0x27BF || r >= 0xE0000 && r <= 0xE007F || unicode.Is(unicode.So, r) {
				return -1
			}
			return r
		}, text)
	}
	text = pauses.ReplaceAllStringFunc(text, func(found string) string {
		seconds := pauses.FindStringSubmatch(found)[1]
		if seconds == "" {
			seconds = "1"
		}
		return `<break time="` + seconds + `s"/>`
	})
	text = laughs.ReplaceAllString(text, "[laughter]")
	text = spelled.ReplaceAllString(text, "<spell>$1</spell>")
	var lines []string
	for line := range strings.Lines(text) {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// worth is what saying something costs. An instruction such as a pause counts as one letter.
func worth(text string) int { return len([]rune(language.Tags.ReplaceAllString(text, "·"))) }

// request is a text with everything they chose about how to say it.
func (g *guest) request(v *voice, text string) speech {
	ask := speech{VoiceID: v.ID, Text: text, Language: g.mem.Talk, Speed: g.mem.Speed, Volume: g.mem.Volume, Model: g.mem.Model}
	if g.speaks(text, v) == "en" { // Feelings only work in English.
		ask.Emotion = g.mem.Feeling
	}
	return ask
}

// speaks is the language a text will be said in.
func (g *guest) speaks(text string, v *voice) string {
	if g.mem.Talk != "" {
		code, _, _ := strings.Cut(g.mem.Talk, "-")
		return code
	}
	own := "en"
	if v != nil {
		own = v.Language
	}
	return language.Guess(text, own)
}
