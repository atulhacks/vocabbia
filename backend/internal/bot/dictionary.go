package bot

import (
	"fmt"
	"hash/crc32"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// ───────────────────────── How to say words ─────────────────────────

func (g *guest) myWords() ([]word, bool) {
	var found page[word]
	if err := g.api.call(g.ctx, http.MethodGet, "/v1/words", g.place, nil, &found); err != nil {
		g.failed(err)
		return nil, false
	}
	return found.Items, true
}

// mark names a word inside a button, which has no room for the word itself.
func markOf(w word) string { return strconv.FormatUint(uint64(crc32.ChecksumIEEE([]byte(w.Text))), 16) }

func (g *guest) dictionary(at string) {
	if g.plan == nil {
		g.home()
		return
	}
	words, ok := g.myWords()
	if !ok {
		return
	}
	const size = 8
	n, _ := strconv.Atoi(at)
	pages := max(1, (len(words)+size-1)/size)
	n = min(max(0, n), pages-1)
	var rows [][]button
	for _, w := range words[n*size : min(len(words), (n+1)*size)] {
		rows = append(rows, row(press(cut(w.Text+" → "+w.Say, 50), "word:"+markOf(w))))
	}
	if pages > 1 {
		turn := func(to int) string { return fmt.Sprintf("dict:%d", (to+pages)%pages) }
		rows = append(rows, row(press("◀", turn(n-1)), press(fmt.Sprintf("%d/%d", n+1, pages), turn(n)), press("▶", turn(n+1))))
	}
	text := g.w.WordsAbout
	if len(words) == 0 {
		text += "\n\n" + g.w.NoWords
	}
	g.show(text, append(rows, row(main(press(g.w.TeachWord, "teachword"))), row(press(g.w.Back, "style"), g.w.home()))...)
}

func (g *guest) findWord(mark string) (word, bool) {
	words, ok := g.myWords()
	if !ok {
		return word{}, false
	}
	for _, w := range words {
		if markOf(w) == mark {
			return w, true
		}
	}
	g.dictionary("0")
	return word{}, false
}

func (g *guest) wordCard(mark string) {
	if w, ok := g.findWord(mark); ok {
		g.show(fmt.Sprintf(g.w.WordCard, safeHTML(w.Text), safeHTML(w.Say)),
			row(press(fmt.Sprintf(g.w.HearWord, number(int64(worth(w.Text)))), "hearword:"+mark), press(g.w.Remove, "unword:"+mark)),
			row(press(g.w.Back, "dict:0"), g.w.home()))
	}
}

func (g *guest) hearWord(mark string) {
	if w, ok := g.findWord(mark); ok {
		g.speak(w.Text, "tg-word-"+g.pressed.ID, 0)
	}
}

func (g *guest) removeWord(mark string) {
	w, ok := g.findWord(mark)
	if !ok {
		return
	}
	if err := g.api.call(g.ctx, http.MethodDelete, "/v1/words?"+url.Values{"text": {w.Text}}.Encode(), g.place, nil, nil); err != nil {
		g.failed(err)
		return
	}
	g.pop(g.w.WordGone)
	g.dictionary("0")
}

// saveWords reads lines such as "Nguyen = win".
func (g *guest) saveWords(text string) {
	var words []word
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		said := false
		for _, between := range []string{"=>", "→", "=", ":"} {
			if before, after, found := strings.Cut(line, between); found && strings.TrimSpace(before) != "" && strings.TrimSpace(after) != "" {
				words, said = append(words, word{strings.TrimSpace(before), strings.TrimSpace(after)}), true
				break
			}
		}
		if !said {
			g.wait("words")
			g.say(fmt.Sprintf(g.w.BadWord, safeHTML(cut(line, 60))), row(g.w.cancel()))
			return
		}
	}
	err := g.api.call(g.ctx, http.MethodPut, "/v1/words", g.place, map[string]any{"words": words}, nil)
	if says(err, "invalid_request") {
		g.wait("words")
		g.say(g.w.HardWord, row(g.w.cancel()))
		return
	}
	g.stopWaiting()
	if err != nil {
		g.failed(err)
		return
	}
	first := words[0]
	g.say(fmt.Sprintf(g.w.WordSaved, safeHTML(first.Text), safeHTML(first.Say)),
		row(press(fmt.Sprintf(g.w.HearWord, number(int64(worth(first.Text)))), "hearword:"+markOf(first)), press(g.w.Words, "dict:0")), row(g.w.home()))
}

// ───────────────────────── Sharing voices ─────────────────────────

type share struct {
	Code   string `json:"code"`
	People int    `json:"people"`
}

// username is the bot's own name, for links that open it.
func (g *guest) username() string {
	g.library.mutex.Lock()
	defer g.library.mutex.Unlock()
	if g.library.username == "" {
		if who, err := g.telegram.GetMe(g.ctx); err != nil {
			g.report("ask for our name", err)
		} else {
			g.library.username = who.Username
		}
	}
	return g.library.username
}

func (g *guest) share(id string) {
	var now share
	if err := g.api.call(g.ctx, http.MethodGet, "/v1/voices/"+long("voice", id)+"/share", g.place, nil, &now); err != nil {
		g.failed(err)
		return
	}
	g.showShare(id, now)
}

func (g *guest) showShare(id string, now share) {
	back := row(press(g.w.Back, "voice:"+id+":m"), g.w.home())
	if now.Code == "" {
		g.show(g.w.AskShare, row(main(press(g.w.YesShare, "shareit:"+id))), back)
		return
	}
	link := "https://t.me/" + g.username() + "?start=v_" + now.Code
	send := "https://t.me/share/url?" + url.Values{"url": {link}, "text": {g.w.ShareText}}.Encode()
	g.show(fmt.Sprintf(g.w.Sharing, safeHTML(link), now.People),
		row(button{Text: g.w.SendFriend, URL: send, Style: "primary"}), row(press(g.w.StopShare, "unshare:"+id)), back)
}

func (g *guest) setShare(id string, on bool) {
	path := "/v1/voices/" + long("voice", id) + "/share"
	var now share
	var err error
	if on {
		err = g.api.call(g.ctx, http.MethodPut, path, g.place, map[string]any{"agreed": true}, &now)
	} else {
		err = g.api.call(g.ctx, http.MethodDelete, path, g.place, nil, nil)
	}
	if err != nil {
		g.failed(err)
		return
	}
	if !on {
		g.voiceCard(id, "m")
		return
	}
	g.showShare(id, now)
}

// offered is someone opening a link to a voice.
func (g *guest) offered(code string) {
	if g.plan == nil { // It waits until they have a plan.
		g.mem.Shared = cut(code, 40)
		g.keep()
		g.say(g.w.SharedLater)
		g.home()
		return
	}
	var offer struct {
		Name     string `json:"name"`
		Language string `json:"language"`
		By       string `json:"by"`
	}
	if g.mem.Shared != "" {
		g.mem.Shared = ""
		g.keep()
	}
	if err := g.api.call(g.ctx, http.MethodGet, "/v1/shared-voices/"+url.PathEscape(cut(code, 40)), g.place, nil, &offer); err != nil {
		g.say(g.w.SharedGone, row(g.w.home()))
		return
	}
	g.say(fmt.Sprintf(g.w.Offered, safeHTML(offer.By), safeHTML(offer.Name), languageName(offer.Language)),
		row(main(press(g.w.TakeVoice, "take:"+cut(code, 40)))), row(press(g.w.NoThanks, "home")))
}

func (g *guest) take(code string) {
	var v voice
	if err := g.api.call(g.ctx, http.MethodPost, "/v1/shared-voices/"+url.PathEscape(code), g.place, nil, &v); err != nil {
		g.show(g.w.SharedGone, row(g.w.home()))
		return
	}
	g.mem.Voice = small(v)
	g.keep()
	g.voiceReady(fmt.Sprintf(g.w.Using, safeHTML(v.Name)))
}

func (g *guest) leave(id string) {
	voice := long("voice", id)
	if err := g.api.call(g.ctx, http.MethodDelete, "/v1/voices/"+voice+"/share", g.place, nil, nil); err != nil {
		g.failed(err)
		return
	}
	g.forgetVoice(voice)
	g.voices("x")
}

// ───────────────────────── Accents ─────────────────────────

type accentOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Language string `json:"language"`
	Locale   string `json:"locale"`
}

// accents lists what one of their own voices can still learn.
func (g *guest) accents(id, at string) {
	v, ok := g.voice(id)
	if !ok {
		return
	}
	var found page[accentOption]
	if err := g.api.call(g.ctx, http.MethodGet, "/v1/accents", g.place, nil, &found); err != nil {
		g.failed(err)
		return
	}
	var can []accentOption
	for _, first := range []bool{true, false} { // Its own language and India's first.
		for _, a := range found.Items {
			near := a.Language == v.Language || strings.HasSuffix(a.Locale, "-IN")
			if near == first && !knows(v, a.ID) {
				can = append(can, a)
			}
		}
	}
	const size = 8
	n, _ := strconv.Atoi(at)
	pages := max(1, (len(can)+size-1)/size)
	n = min(max(0, n), pages-1)
	var rows [][]button
	for _, a := range can[n*size : min(len(can), (n+1)*size)] {
		_, country, _ := strings.Cut(a.Locale, "-")
		rows = append(rows, row(press(flag(country)+" "+a.Name, "teach:"+id+":"+a.ID)))
	}
	turn := func(to int) string { return fmt.Sprintf("accents:%s:%d", id, (to+pages)%pages) }
	rows = append(rows, row(press("◀", turn(n-1)), press(fmt.Sprintf("%d/%d", n+1, pages), turn(n)), press("▶", turn(n+1))))
	g.show(fmt.Sprintf(g.w.PickAccent, safeHTML(v.Name)), append(rows, row(press(g.w.Back, "voice:"+id+":m"), g.w.home()))...)
}

func knows(v voice, accent string) bool {
	for _, a := range v.Accents {
		if a.ID == accent {
			return true
		}
	}
	return false
}

func (g *guest) teach(id, accent string) {
	g.show(g.w.Teaching)
	defer g.busy(models.ChatActionTyping)()
	var v voice
	if err := g.api.call(g.ctx, http.MethodPut, "/v1/voices/"+long("voice", id)+"/accents/"+url.PathEscape(accent), g.place, nil, &v); err != nil {
		g.failed(err)
		return
	}
	if g.mem.Voice != nil && g.mem.Voice.ID == v.ID {
		g.mem.Voice = small(v)
		g.keep()
	}
	g.voiceCard(id, "m")
}

// ───────────────────────── Profile and usage ─────────────────────────

func (g *guest) profile() {
	var who me
	if err := g.api.call(g.ctx, http.MethodGet, "/v1/me", g.place, nil, &who); err != nil {
		g.failed(err)
		return
	}
	since := fmt.Sprintf("%s %d", g.w.day(who.Since), who.Since.In(india).Year())
	if g.plan == nil {
		g.show(fmt.Sprintf(g.w.ProfileNoPlan, safeHTML(g.name), since), row(main(press(g.w.ChoosePlan, "plan"))), row(press(g.w.HaveCode, "code"), g.w.home()))
		return
	}
	voice := g.w.NoVoice
	if g.mem.Voice != nil {
		voice = g.mem.Voice.Name
	}
	g.show(fmt.Sprintf(g.w.Profile, safeHTML(g.name), since, g.plan.Name, bar(g.credits, g.plan.Credits), number(g.credits), g.w.day(g.plan.Until),
		number(who.Totals.Clips), number(who.Totals.Characters), number((who.Totals.Seconds+59)/60), who.Totals.Voices, g.plan.MaxVoices,
		safeHTML(voice)+g.manner()),
		row(press(g.w.Usage, "usage:7"), press(g.w.PlanButton, "plan")),
		row(press(g.w.MyVoices, "list:m"), press(g.w.StyleButton, "style")),
		row(g.w.home()))
}

type usageDay struct {
	Day     string `json:"day"`
	Jobs    int64  `json:"jobs"`
	Credits int64  `json:"credits"`
}

func (g *guest) usage(days string) {
	if g.plan == nil {
		g.home()
		return
	}
	if days != "30" {
		days = "7"
	}
	ask := func(source string) (found []usageDay, ok bool) {
		var got page[usageDay]
		err := g.api.call(g.ctx, http.MethodGet, "/v1/usage?"+url.Values{"days": {days}, "source": {source}}.Encode(), g.place, nil, &got)
		if err != nil {
			g.failed(err)
		}
		return got.Items, err == nil
	}
	sum := func(all []usageDay) (credits, jobs, most int64) {
		for _, d := range all {
			credits, jobs, most = credits+d.Credits, jobs+d.Jobs, max(most, d.Credits)
		}
		return credits, jobs, most
	}
	all, ok := ask("")
	if !ok {
		return
	}
	credits, jobs, most := sum(all)
	text := fmt.Sprintf(g.w.UsageAbout, days, number(credits), number(jobs)) + "\n"
	for i := len(all) - 1; i >= max(0, len(all)-10); i-- { // The latest days with any work.
		d := all[i]
		text += fmt.Sprintf("\n<code>%s</code> %s %s", d.Day[8:]+"/"+d.Day[5:7], strings.Repeat("▮", max(1, int(d.Credits*10/max(1, most)))), number(d.Credits))
	}
	text += "\n"
	for _, source := range []struct{ id, name string }{{"telegram", "Telegram"}, {"web", g.w.Website}, {"api", "API"}} {
		part, ok := ask(source.id)
		if !ok {
			return
		}
		if used, _, _ := sum(part); used > 0 {
			text += fmt.Sprintf("\n%s: <b>%s</b>", source.name, number(used))
		}
	}
	other := press(g.w.Month, "usage:30")
	if days == "30" {
		other = press(g.w.Week, "usage:7")
	}
	g.show(text, row(other), row(press(g.w.Back, "profile"), g.w.home()))
}

// subtitles sends a transcript with its times, for a video.
func (g *guest) subtitles(id string) {
	made, err := g.api.sound(g.ctx, http.MethodGet, "/v1/jobs/"+long("job", id)+"/captions", g.place, nil)
	if err != nil {
		g.failed(err)
		return
	}
	g.sent(patiently(g.ctx, func() error {
		_, err := g.telegram.SendDocument(g.ctx, &bot.SendDocumentParams{
			ChatID: g.id, Caption: g.w.SubtitlesAbout, Document: &models.InputFileUpload{Filename: "subtitles.srt", Data: strings.NewReader(string(made.data))},
		})
		return err
	}))
}
