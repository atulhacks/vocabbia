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
		about := strings.ToLower(v.Name + " " + v.Tagline + " " + languageName(v.Language))
		if !slices.ContainsFunc(wanted, func(w string) bool { return !strings.Contains(about, w) }) {
			some = append(some, v)
		}
	}
	return some
}

const perPage = 6

// view is one page of voices: a for all, m for their own, f for favourites or s for a search, then
// a language, then the page. It travels inside buttons as a.hi.2
type view struct {
	kind, language string
	page           int
}

func readView(text string) view {
	parts := strings.SplitN(text+"..", ".", 4)
	n, _ := strconv.Atoi(parts[2])
	return view{parts[0], parts[1], max(0, n)}
}

func (v view) String() string { return fmt.Sprintf("%s.%s.%d", v.kind, v.language, v.page) }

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
	case "f":
		title = g.w.YourFavourites
		found, err = g.api.voices(g.ctx, g.place, url.Values{"favourites": {"true"}})
	case "s":
		title = fmt.Sprintf(g.w.Found, safeHTML(g.mem.Search))
		if found, err = g.library.all(g.ctx, g.api); err == nil {
			var mine []voice
			mine, err = g.api.voices(g.ctx, g.place, url.Values{"owner": {"mine"}})
			found = search(append(mine, found...), g.mem.Search)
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

	mark := func(kind, name string) button {
		if at.kind == kind {
			name = "• " + name + " •"
		}
		return press(name, "list:"+kind+"."+at.language+".0")
	}
	rows := [][]button{row(mark("a", g.w.TabAll), mark("m", g.w.TabMine), mark("f", g.w.TabFavourites))}
	pages := max(1, (len(found)+perPage-1)/perPage)
	at.page = min(at.page, pages-1)
	shown := found[at.page*perPage : min(len(found), (at.page+1)*perPage)]
	for i := 0; i < len(shown); i += 2 {
		var line []button
		for _, v := range shown[i:min(len(shown), i+2)] {
			name := v.Name
			if g.mem.Voice != nil && g.mem.Voice.ID == v.ID {
				name = "✅ " + name
			}
			line = append(line, press(cut(name, 30), "voice:"+short(v.ID)+":"+at.String()))
		}
		rows = append(rows, line)
	}
	if pages > 1 { // The first page follows the last, so both arrows always work.
		before, after := at, at
		before.page, after.page = (at.page+pages-1)%pages, (at.page+1)%pages
		rows = append(rows, row(press("◀", "list:"+before.String()), press(fmt.Sprintf("%d/%d", at.page+1, pages), "list:"+at.String()), press("▶", "list:"+after.String())))
	}
	switch {
	case len(found) > 0:
		title += "\n" + g.w.TapVoice
	case at.kind == "m":
		title += "\n" + g.w.NoOwnVoices
		rows = append(rows, row(main(press(g.w.Clone, "clone"))))
	case at.kind == "f":
		title += "\n" + g.w.NoFavourites
	default:
		title += "\n" + g.w.NoneFound
	}
	rows = append(rows, row(press(g.w.Search, "search"), press(g.w.Language, "langs:0")), row(g.w.home()))
	g.show(title, rows...)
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
	text := "<b>" + safeHTML(v.Name) + "</b>\n"
	if v.Tagline != "" {
		text += safeHTML(v.Tagline) + "\n"
	}
	text += languageName(v.Language)
	star := press(g.w.Favourite, "star:"+id+":"+from)
	if v.Favourite {
		star = press(g.w.Unfavourite, "unstar:"+id+":"+from)
	}
	rows := [][]button{row(main(press(g.w.UseVoice, "use:"+id))), row(press(g.w.Listen, "hear:"+id), star)}
	if v.Owner == "mine" {
		rows = append(rows, row(press(g.w.Rename, "rename:"+id), press(g.w.Delete, "delete:"+id+":"+from)))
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
	if v.Owner == "mine" {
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
	if v.Owner != "mine" && sent.Voice != nil {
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
	g.mem.Voice = &v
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
		g.mem.Voice = &v
	}
	g.stopWaiting()
	g.voiceCard(id, "m..0")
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
	if g.mem.Voice != nil && g.mem.Voice.ID == voice {
		g.mem.Voice = nil
		g.keep()
	}
	g.show(g.w.Deleted, row(press(g.w.MyVoices, "list:m..0"), g.w.home()))
}
