package bot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// library keeps the public voices close by, because they are the same for everyone.
type library struct {
	mutex   sync.Mutex
	voices  []voice
	fresh   time.Time
	samples map[string]string // Telegram's own id of a sample that was sent before

	username string // of the bot
}

func (l *library) all(ctx context.Context, api *client) ([]voice, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if time.Since(l.fresh) < 30*time.Minute {
		return l.voices, nil
	}
	var found page[voice]
	if err := api.call(ctx, "GET", "/internal/library", "", nil, &found); err != nil {
		if len(l.voices) > 0 {
			return l.voices, nil // Yesterday's list is better than none.
		}
		return nil, err
	}
	l.voices = slices.DeleteFunc(found.Items, func(v voice) bool { return !knownLanguage(v.Language) })
	if len(l.voices) > 0 {
		l.fresh = time.Now()
	}
	return l.voices, nil
}

func (l *library) sample(id string) string {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.samples[id]
}

func (l *library) keepSample(id, file string) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.samples[id] = file
}

func only(voices []voice, language string) (some []voice) {
	for _, v := range voices {
		if v.Language == language {
			some = append(some, v)
		}
	}
	return some
}

func search(voices []voice, words string) (some []voice) {
	wanted := strings.Fields(strings.ToLower(words))
	for _, v := range voices {
		about := strings.ToLower(v.Name + " " + v.Tagline + " " + v.Description + " " + v.Gender + " " + languageName(v.Language))
		if !slices.ContainsFunc(wanted, func(w string) bool { return !strings.Contains(about, w) }) {
			some = append(some, v)
		}
	}
	return some
}

const perPage = 6

// view is one page of voices: a for all, m for their own, x for shared ones, f for favourites or s
// for a search, then a language, the page, and w or m for women's or men's voices. It travels inside
// buttons as a.hi.2.w
type view struct {
	kind, language string
	page           int
	gender         string
}

func readView(text string) view {
	parts := strings.SplitN(text+"...", ".", 5)
	n, _ := strconv.Atoi(parts[2])
	return view{parts[0], parts[1], max(0, n), parts[3]}
}

func (v view) String() string {
	return fmt.Sprintf("%s.%s.%d.%s", v.kind, v.language, v.page, v.gender)
}

var genders = map[string]string{"w": "feminine", "m": "masculine"}

func (g *guest) voices(where string) {
	if g.plan == nil {
		g.home()
		return
	}
	at := readView(where)
	if at.language == "" {
		at.language = g.w.Code
	}
	var found []voice
	var err error
	title := ""
	switch at.kind {
	case "m":
		title = g.w.YourVoices
		found, err = g.api.voices(g.ctx, g.place, url.Values{"owner": {"mine"}})
	case "x":
		title = g.w.SharedVoices
		found, err = g.api.voices(g.ctx, g.place, url.Values{"owner": {"shared"}})
	case "f":
		title = g.w.YourFavourites
		found, err = g.api.voices(g.ctx, g.place, url.Values{"favourites": {"true"}})
	case "s":
		title = fmt.Sprintf(g.w.Found, safeHTML(g.mem.Search))
		if found, err = g.library.all(g.ctx, g.api); err == nil {
			var mine []voice
			mine, err = g.api.voices(g.ctx, g.place, url.Values{"owner": {"mine"}})
			found = search(slices.Concat(mine, found), g.mem.Search)
		}
	default:
		at.kind = "a"
		title = fmt.Sprintf(g.w.AllVoices, languageName(at.language))
		if found, err = g.library.all(g.ctx, g.api); err == nil {
			found = only(found, at.language)
		}
	}
	if err != nil {
		g.failed(err)
		return
	}

	if wanted := genders[at.gender]; wanted != "" {
		found = slices.DeleteFunc(slices.Clone(found), func(v voice) bool { return v.Gender != wanted })
	}

	mark := func(kind, name string) button {
		if at.kind == kind {
			name = "• " + name + " •"
		}
		return press(name, view{kind, at.language, 0, at.gender}.list())
	}
	rows := [][]button{row(mark("a", g.w.TabAll), mark("m", g.w.TabMine), mark("x", g.w.TabShared), mark("f", g.w.TabFavourites))}
	pages := max(1, (len(found)+perPage-1)/perPage)
	at.page = min(at.page, pages-1)
	shown := found[at.page*perPage : min(len(found), (at.page+1)*perPage)]
	about := ""
	for _, v := range shown {
		name := v.Name
		if g.mem.Voice != nil && g.mem.Voice.ID == v.ID {
			name = "✅ " + name
		}
		about += "\n\n<b>" + safeHTML(name) + "</b>"
		if v.Tagline != "" {
			about += ", " + safeHTML(v.Tagline)
		}
		about += "\n" + g.facts(v)
		rows = append(rows, row(press(cut(name, 30), "voice:"+short(v.ID)+":"+at.String()), press("▶️ "+cut(v.Name, 18), "hear:"+short(v.ID))))
	}
	if pages > 1 { // The first page follows the last, so both arrows always work.
		before, after := at, at
		before.page, after.page = (at.page+pages-1)%pages, (at.page+1)%pages
		rows = append(rows, row(press("◀", before.list()), press(fmt.Sprintf("%d/%d", at.page+1, pages), at.list()), press("▶", after.list())))
	}
	switch {
	case len(found) > 0:
		title += "\n" + g.w.TapVoice + about
	case at.kind == "m":
		title += "\n" + g.w.NoOwnVoices
		rows = append(rows, row(main(press(g.w.Clone, "clone"))))
	case at.kind == "x":
		title += "\n" + g.w.NoShared
	case at.kind == "f":
		title += "\n" + g.w.NoFavourites
	default:
		title += "\n" + g.w.NoneFound
	}
	next := map[string]string{"": "w", "w": "m", "m": ""}[at.gender]
	who := map[string]string{"": g.w.Everyone, "w": g.w.Women, "m": g.w.Men}[at.gender]
	rows = append(rows, row(press(g.w.Search, "search"), press(g.w.Language, "langs:0"), press(who, view{at.kind, at.language, 0, next}.list())), row(g.w.home()))
	g.show(title, rows...)
}

func (v view) list() string { return "list:" + v.String() }

// facts is one line about a voice: who it sounds like, where it is from and what it speaks.
func (g *guest) facts(v voice) string {
	var all []string
	if who := map[string]string{"feminine": g.w.Women, "masculine": g.w.Men, "gender_neutral": g.w.Neutral}[v.Gender]; who != "" {
		all = append(all, who)
	}
	from := languageName(v.Language)
	if v.Country != "" {
		from = flag(v.Country) + " " + from
	}
	all = append(all, from)
	if more := len(v.Accents) - 1; more > 0 {
		all = append(all, fmt.Sprintf(g.w.MoreAccents, more))
	}
	return strings.Join(all, ", ")
}

// small is what the bot keeps about a chosen voice. The rest is asked for when it is needed.
func small(v voice) *voice {
	v.Description, v.Tagline = "", ""
	return &v
}

// languagePage is a page of languages, eight at a time.
func languagePage(pick, turn, at string) [][]button {
	const size = 8
	n, _ := strconv.Atoi(at)
	pages := (len(languages) + size - 1) / size
	n = min(max(0, n), pages-1)
	shown := languages[n*size : min(len(languages), (n+1)*size)]
	var rows [][]button
	for i := 0; i < len(shown); i += 2 {
		var line []button
		for _, l := range shown[i:min(len(shown), i+2)] {
			line = append(line, press(l.name, pick+":"+l.code))
		}
		rows = append(rows, line)
	}
	return append(rows, row(
		press("◀", fmt.Sprintf("%s:%d", turn, (n+pages-1)%pages)),
		press(fmt.Sprintf("%d/%d", n+1, pages), fmt.Sprintf("%s:%d", turn, n)),
		press("▶", fmt.Sprintf("%s:%d", turn, (n+1)%pages))))
}

func (g *guest) chooseVoiceLanguage(at string) {
	rows := languagePage("list", "langs", at)
	for _, line := range rows[:len(rows)-1] {
		for i := range line {
			line[i].CallbackData = "list:a." + strings.TrimPrefix(line[i].CallbackData, "list:") + ".0"
		}
	}
	g.show(g.w.VoiceLanguage, append(rows, row(press(g.w.Back, "list:a..0"), g.w.home()))...)
}

func (g *guest) voice(id string) (v voice, ok bool) {
	if err := g.api.call(g.ctx, "GET", "/v1/voices/"+long("voice", id), g.place, nil, &v); err != nil {
		g.failed(err)
		return v, false
	}
	return v, true
}

func (g *guest) voiceCard(id, from string) {
	v, ok := g.voice(id)
	if !ok {
		return
	}
	from = readView(from).String()
	text := "🎭 <b>" + safeHTML(v.Name) + "</b>"
	if v.Tagline != "" {
		text += "\n" + safeHTML(v.Tagline)
	}
	if v.Description != "" {
		text += "\n\n" + safeHTML(cut(v.Description, 400))
	}
	text += "\n\n" + g.facts(v)
	if len(v.Accents) > 0 {
		var native, others []string
		for _, a := range v.Accents {
			if a.Native {
				native = append(native, place(a.Locale))
			} else {
				others = append(others, place(a.Locale))
			}
		}
		text += "\n" + g.w.OwnAccent + ": " + strings.Join(native, ", ")
		if len(others) > 0 {
			text += "\n" + g.w.AlsoSpeaks + ": " + strings.Join(others, ", ")
		}
	}
	switch v.Owner {
	case "mine":
		text += "\n" + fmt.Sprintf(g.w.MadeOn, g.w.day(v.Created))
	case "shared":
		text += "\n" + g.w.SharedWithYou
	}
	star := press(g.w.Favourite, "star:"+id+":"+from)
	if v.Favourite {
		star = press(g.w.Unfavourite, "unstar:"+id+":"+from)
	}
	rows := [][]button{row(main(press(g.w.UseVoice, "use:"+id))), row(press(g.w.Listen, "hear:"+id), star)}
	switch v.Owner {
	case "mine":
		rows = append(rows, row(press(g.w.Share, "share:"+id), press(g.w.Accents, "accents:"+id+":0")),
			row(press(g.w.Rename, "rename:"+id), press(g.w.Delete, "delete:"+id+":"+from)))
	case "shared":
		rows = append(rows, row(press(g.w.Leave, "leave:"+id)))
	}
	g.show(text, append(rows, row(press(g.w.Back, "list:"+from), g.w.home()))...)
}

func (g *guest) hear(id string) {
	v, ok := g.voice(id)
	if !ok {
		return
	}
	defer g.busy(models.ChatActionUploadVoice)()
	if !g.sample(&v, [][]button{row(main(press(g.w.UseVoice, "use:"+id)))}) {
		g.say(g.w.NoSample, row(press(g.w.UseVoice, "use:"+id), g.w.home()))
	}
}

// sample sends a free taste of a voice.
func (g *guest) sample(v *voice, rows [][]button) bool {
	message := &bot.SendVoiceParams{ChatID: g.id, Caption: safeHTML(v.Name), ParseMode: models.ParseModeHTML, ReplyMarkup: keyboard(rows)}
	if known := g.library.sample(v.ID); known != "" {
		message.Voice = &models.InputFileString{Data: known}
		if _, err := g.telegram.SendVoice(g.ctx, message); err == nil {
			return true
		}
	}
	path, workspace := "/internal/library/"+v.ID+"/sample", ""
	if v.Owner == "mine" || v.Owner == "shared" {
		path, workspace = "/v1/voices/"+v.ID+"/sample", g.place
	}
	s, err := g.api.sound(g.ctx, http.MethodGet, path, workspace, nil)
	if err != nil {
		if !says(err, "not_found") {
			g.report("sample", err)
		}
		return false
	}
	name := "voice.mp3"
	if bytes.HasPrefix(s.data, []byte("RIFF")) {
		if s.data, err = toOpus(g.ctx, s.data); err != nil {
			g.report("convert a sample", err)
			return false
		}
		name = "voice.ogg"
	}
	message.Voice = &models.InputFileUpload{Filename: name, Data: bytes.NewReader(s.data)}
	sent, err := g.telegram.SendVoice(g.ctx, message)
	if err != nil {
		if !errors.Is(err, bot.ErrorForbidden) {
			g.report("send a sample", err)
		}
		return false
	}
	if v.Owner == "library" && sent.Voice != nil {
		g.library.keepSample(v.ID, sent.Voice.FileID)
	}
	return true
}

// toOpus turns a WAV file into the kind of audio that Telegram plays as a voice message.
func toOpus(ctx context.Context, wav []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "opusenc", "--quiet", "--bitrate", "32", "-", "-")
	command.Stdin = bytes.NewReader(wav)
	return command.Output()
}

func (g *guest) use(id string) {
	v, ok := g.voice(id)
	if !ok {
		return
	}
	g.mem.Voice = small(v)
	g.keep()
	g.voiceReady(fmt.Sprintf(g.w.Using, safeHTML(v.Name)))
}

// voiceReady invites them to try the voice they have just chosen or made.
func (g *guest) voiceReady(text string) {
	var rows [][]button
	if g.mem.Last != "" {
		if j, err := g.api.job(g.ctx, g.place, g.mem.Last); err == nil && j.Text != "" && len([]rune(j.Text)) <= askFrom {
			rows = append(rows, row(press(fmt.Sprintf(g.w.LastText, number(int64(len([]rune(j.Text))))), "say:"+short(j.ID))))
		}
	}
	g.show(text+"\n"+g.w.SendWords, append(rows, row(press(g.w.OtherVoice, "list:a..0"), g.w.home()))...)
}

func (g *guest) favourite(id, from string, on bool) {
	method, note := http.MethodPut, g.w.Starred
	if !on {
		method, note = http.MethodDelete, g.w.Unstarred
	}
	if err := g.api.call(g.ctx, method, "/v1/voices/"+long("voice", id)+"/favourite", g.place, nil, nil); err != nil {
		g.failed(err)
		return
	}
	g.pop(note)
	g.voiceCard(id, from)
}

func (g *guest) renameVoice(id, name string) {
	var v voice
	if err := g.api.call(g.ctx, http.MethodPatch, "/v1/voices/"+long("voice", id), g.place, map[string]any{"name": cut(name, 60)}, &v); err != nil {
		g.stopWaiting()
		g.failed(err)
		return
	}
	if g.mem.Voice != nil && g.mem.Voice.ID == v.ID {
		g.mem.Voice = small(v)
	}
	g.stopWaiting()
	g.keep()
	g.voiceCard(id, "m")
}

func (g *guest) forgetVoice(id string) {
	if g.mem.Voice != nil && g.mem.Voice.ID == id {
		g.mem.Voice = nil
		g.keep()
	}
}

func (g *guest) askDelete(id, from string) {
	v, ok := g.voice(id)
	if ok {
		g.show(fmt.Sprintf(g.w.AskDelete, safeHTML(v.Name)),
			row(button{Text: g.w.YesDelete, CallbackData: "deleted:" + id, Style: "danger"}, press(g.w.KeepIt, "voice:"+id+":"+readView(from).String())))
	}
}

func (g *guest) deleteVoice(id string) {
	voice := long("voice", id)
	if err := g.api.call(g.ctx, http.MethodDelete, "/v1/voices/"+voice, g.place, nil, nil); err != nil {
		g.failed(err)
		return
	}
	g.forgetVoice(voice)
	g.show(g.w.Deleted, row(press(g.w.MyVoices, "list:m..0"), g.w.home()))
}
