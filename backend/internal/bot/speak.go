package bot

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/atulhacks/vocabbia/backend/internal/audio"
)

const (
	askFrom    = 500       // Longer texts say what they cost first.
	scriptSize = 400 << 10 // More than the biggest plan allows, in any alphabet.
)

func (g *guest) home() {
	if g.plan == nil {
		g.show(fmt.Sprintf(g.w.Welcome, safeHTML(g.first)),
			row(main(press(g.w.ChoosePlan, "plan"))),
			row(press(g.w.HaveCode, "code"), press(g.w.Examples, "examples")),
			row(press(g.w.HelpButton, "help"), press(g.w.OtherWords, "words")))
		return
	}
	if g.mem.Shared != "" { // They have a plan now, so here is the voice that was waiting for them.
		g.offered(g.mem.Shared)
		return
	}
	speaking := g.w.NoVoice
	if g.mem.Voice != nil {
		speaking = safeHTML(g.mem.Voice.Name)
	}
	g.show(fmt.Sprintf(g.w.Home, safeHTML(g.first), speaking, g.manner(), number(g.credits)),
		row(press(g.w.Voices, "list:a..0"), press(g.w.StyleButton, "style")),
		row(press(g.w.Clone, "clone"), press(g.w.Words, "dict:0")),
		row(press(g.w.History, "past"), press(g.w.ProfileButton, "profile")),
		row(press(g.w.PlanButton, "plan"), press(g.w.HelpButton, "help")),
		row(press(g.w.OtherWords, "words")))
}

// manner describes a speed and feeling that are not the usual ones.
func (g *guest) manner() string {
	text := ""
	if g.mem.Speed != 1 {
		name := "⏩ " + times(g.mem.Speed)
		for _, s := range speeds {
			if s.value == g.mem.Speed {
				name = strings.ToLower(g.w.Speeds[s.key])
			}
		}
		text += ", " + name
	}
	if g.mem.Volume != 1 {
		text += ", 🔊 " + times(g.mem.Volume)
	}
	if g.mem.Feeling != "" {
		text += ", " + strings.ToLower(g.w.Feelings[g.mem.Feeling])
	}
	if g.mem.Talk != "" {
		text += ", " + place(g.mem.Talk)
	}
	return text
}

// asked is any text that is not an answer to a question: we say it.
func (g *guest) asked(text string) {
	if g.plan == nil {
		g.home()
		return
	}
	text = g.readable(text)
	if text == "" {
		g.say(g.w.NothingToRead, row(press(g.w.StyleButton, "style"), g.w.home()))
		return
	}
	if n := worth(text); n > askFrom {
		g.reply(g.message.ID, fmt.Sprintf(g.w.LongText, number(int64(n)), number(g.credits)),
			row(main(press(g.w.GoAhead, "go")), press(g.w.NoThanks, "home")))
		return
	}
	g.speak(text, fmt.Sprintf("tg-%d-%d", g.id, g.message.ID), g.message.ID)
}

// confirmed says the text that the pressed message replied to.
func (g *guest) confirmed() {
	asked := g.message.ReplyToMessage
	if asked == nil || asked.Text == "" {
		g.show(g.w.SendAgain, row(g.w.home()))
		return
	}
	g.show(g.w.Working)
	if g.speak(g.readable(asked.Text), fmt.Sprintf("tg-%d-%d", g.id, asked.ID), asked.ID) {
		g.forget(g.message.ID)
	} else {
		g.show(g.w.DidNotWork, row(main(press(g.w.TryAgain, "go")), g.w.home()))
	}
}

func (g *guest) forget(message int) {
	_, _ = g.telegram.DeleteMessage(g.ctx, &bot.DeleteMessageParams{ChatID: g.id, MessageID: message})
}

// chosen is the voice they speak with. Until they pick one, it is their own, or a public one that
// speaks their language.
func (g *guest) chosen() (*voice, error) {
	if g.mem.Voice != nil {
		return g.mem.Voice, nil
	}
	mine, err := g.api.voices(g.ctx, g.place, url.Values{"owner": {"mine"}})
	if err != nil {
		return nil, err
	}
	if len(mine) == 0 {
		if mine, err = g.library.all(g.ctx, g.api); err != nil {
			return nil, err
		}
		mine = only(mine, g.w.Code)
	}
	if len(mine) == 0 {
		return nil, &problem{Status: 404, Code: "not_found"}
	}
	g.mem.Voice = small(mine[0])
	return g.mem.Voice, nil
}

// speak says a text and sends it. It reports whether that worked.
func (g *guest) speak(text, key string, to int) bool {
	defer g.busy(models.ChatActionRecordVoice)()
	v, err := g.chosen()
	if err != nil {
		g.failed(err)
		return false
	}
	ask := g.request(v, text)
	var made *sound
	for tries := 0; ; tries++ {
		made, err = g.api.sound(g.ctx, "POST", "/v1/speech", g.place, ask, "Idempotency-Key", key)
		// Several messages in a row wait for each other, so nobody has to send one again.
		var p *problem
		if !errors.As(err, &p) || p.Wait <= 0 || p.Wait > 15*time.Second || tries == 8 {
			break
		}
		select {
		case <-g.ctx.Done():
		case <-time.After(p.Wait):
		}
	}
	if says(err, "not_found") {
		g.mem.Voice = nil
		g.keep()
		g.say(g.w.VoiceGone, row(main(press(g.w.Voices, "list:a..0")), g.w.home()))
		return false
	}
	if err != nil {
		g.failed(err)
		return false
	}
	cost := int64(worth(strings.TrimSpace(text)))
	caption := fmt.Sprintf(g.w.Said, safeHTML(v.Name)+g.said(ask), number(cost))
	id := short(made.job)
	if g.mem.AsFile {
		if !g.sendFile(made, cut(text, 60), caption, g.under(id)) {
			return false
		}
	} else if !g.sendVoice(made, caption, to, g.under(id)) {
		return false
	}
	g.mem.Last = made.job
	g.keep()
	return true
}

func (g *guest) said(s speech) string {
	kept := g.mem.Feeling
	g.mem.Feeling = s.Emotion
	text := g.manner()
	g.mem.Feeling = kept
	return text
}

// under is what can be done with something that was just said.
func (g *guest) under(job string) [][]button {
	return [][]button{
		row(press(g.w.Again, "say:"+job), press(g.w.OtherVoice, "list:a..0")),
		row(press(g.w.Speed, "speed:"+job), press(g.w.Feeling, "feel:"+job)),
		row(press(g.w.StyleButton, "style"), press(g.w.File, "file:"+job)),
		row(g.w.home()),
	}
}

// sendVoice sends audio that plays inside the chat.
func (g *guest) sendVoice(s *sound, caption string, to int, rows [][]button) bool {
	seconds := 0
	if info, err := audio.Inspect(s.data); err == nil {
		seconds = int(info.Duration.Round(time.Second).Seconds())
	}
	message := &bot.SendVoiceParams{ChatID: g.id, Caption: caption, ParseMode: models.ParseModeHTML, Duration: seconds, ReplyMarkup: keyboard(rows)}
	if to != 0 {
		message.ReplyParameters = &models.ReplyParameters{MessageID: to, AllowSendingWithoutReply: true}
	}
	err := patiently(g.ctx, func() error {
		message.Voice = &models.InputFileUpload{Filename: "voice.mp3", Data: bytes.NewReader(s.data)}
		_, err := g.telegram.SendVoice(g.ctx, message)
		return err
	})
	if err != nil && strings.Contains(err.Error(), "VOICE_MESSAGES_FORBIDDEN") { // Some people switch them off.
		return g.sendFile(s, "Vocabbia", caption, rows)
	}
	return g.sent(err)
}

// sendFile sends audio that can be kept and shared.
func (g *guest) sendFile(s *sound, title, caption string, rows [][]button) bool {
	return g.sent(patiently(g.ctx, func() error {
		_, err := g.telegram.SendAudio(g.ctx, &bot.SendAudioParams{
			ChatID: g.id, Caption: caption, ParseMode: models.ParseModeHTML, Title: title, Performer: "Vocabbia",
			Audio: &models.InputFileUpload{Filename: "vocabbia.mp3", Data: bytes.NewReader(s.data)}, ReplyMarkup: keyboard(rows),
		})
		return err
	}))
}

func (g *guest) sent(err error) bool {
	if err == nil {
		return true
	}
	if !errors.Is(err, bot.ErrorForbidden) {
		g.report("send audio", err)
		g.say(g.w.NotSent, row(press(g.w.History, "past"), g.w.home()))
	}
	return false
}

// ───────────────────────── Again, but different ─────────────────────────

var speeds = []struct {
	key   string
	value float64
}{{"slow", 0.8}, {"normal", 1}, {"fast", 1.25}}

func (g *guest) chooseSpeed(id, choice string) {
	if choice == "" {
		var buttons []button
		for _, s := range speeds {
			buttons = append(buttons, press(g.w.Speeds[s.key], "speed:"+id+":"+s.key))
		}
		g.markup([][]button{buttons, row(press(g.w.Back, "back:"+id))})
		return
	}
	g.sayAgain(id, func() {
		for _, s := range speeds {
			if s.key == choice {
				g.mem.Speed = s.value
			}
		}
	})
}

var feelings = []string{"happy", "excited", "calm", "sad", "angry", "surprised", "curious", "scared"}

func (g *guest) chooseFeeling(id, choice string) {
	if choice == "" {
		j, err := g.api.job(g.ctx, g.place, long("job", id))
		if err != nil {
			g.failed(err)
			return
		}
		if g.speaks(j.Text, g.mem.Voice) != "en" {
			g.say(g.w.OnlyEnglish, row(press(g.w.EnglishVoice, "list:a.en.0"), g.w.home()))
			return
		}
		rows := [][]button{}
		for i := 0; i < len(feelings); i += 2 {
			rows = append(rows, row(press(g.w.Feelings[feelings[i]], "feel:"+id+":"+feelings[i]), press(g.w.Feelings[feelings[i+1]], "feel:"+id+":"+feelings[i+1])))
		}
		g.markup(append(rows, row(press(g.w.Plain, "feel:"+id+":none"), press(g.w.MoreFeelings, "style:feeling")), row(press(g.w.Back, "back:"+id))))
		return
	}
	g.sayAgain(id, func() {
		if g.mem.Feeling = choice; choice == "none" {
			g.mem.Feeling = ""
		}
	})
}

// sayAgain says an earlier text with the voice, speed and feeling they have now.
func (g *guest) sayAgain(id string, change func()) {
	j, err := g.api.job(g.ctx, g.place, long("job", id))
	if err != nil {
		g.failed(err)
		return
	}
	if change != nil {
		change()
		g.markup(g.under(id))
	}
	if n := worth(j.Text); n > liveLimit {
		g.say(fmt.Sprintf(g.w.TooLong, number(int64(n)), number(liveLimit)), row(g.w.home()))
		return
	}
	g.speak(j.Text, "tg-again-"+g.pressed.ID, 0)
}

const liveLimit = 5000 // The most the API says in one go.

func (g *guest) file(id string) {
	defer g.busy(models.ChatActionUploadVoice)()
	j, made, ok := g.audioOf(id)
	if ok {
		g.sendFile(made, cut(j.Title, 60), "", nil)
	}
}

func (g *guest) play(id string) {
	defer g.busy(models.ChatActionUploadVoice)()
	j, made, ok := g.audioOf(id)
	if ok {
		g.sendVoice(made, safeHTML(cut(j.Title, 200)), 0, g.under(id))
	}
}

func (g *guest) audioOf(id string) (j job, made *sound, ok bool) {
	j, err := g.api.job(g.ctx, g.place, long("job", id))
	if err == nil {
		g.big <- struct{}{}
		defer func() { <-g.big }()
		made, err = g.api.sound(g.ctx, "GET", "/v1/jobs/"+j.ID+"/audio", g.place, nil)
	}
	if err != nil {
		g.failed(err)
	}
	return j, made, err == nil
}

// ───────────────────────── Long scripts ─────────────────────────

func (g *guest) readScript(m *models.Message) (string, bool) {
	if m == nil || m.Document == nil {
		g.say(g.w.SendAgain, row(g.w.home()))
		return "", false
	}
	if m.Document.FileSize > scriptSize {
		g.say(g.w.ScriptTooBig, row(g.w.home()))
		return "", false
	}
	raw, err := g.download(m.Document.FileID)
	if err != nil {
		g.failed(err)
		return "", false
	}
	text := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
	if text == "" || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		g.say(g.w.NotText, row(g.w.home()))
		return "", false
	}
	if text = g.readable(text); text == "" {
		g.say(g.w.NothingToRead, row(g.w.home()))
		return "", false
	}
	return text, true
}

func (g *guest) askScript() {
	if g.plan == nil {
		g.home()
		return
	}
	if text, ok := g.readScript(g.message); ok {
		g.reply(g.message.ID, fmt.Sprintf(g.w.LongText, number(int64(worth(text))), number(g.credits)),
			row(main(press(g.w.GoAhead, "doc")), press(g.w.NoThanks, "home")))
	}
}

func (g *guest) script() {
	asked := g.message.ReplyToMessage
	text, ok := g.readScript(asked)
	if !ok {
		return
	}
	v, err := g.chosen()
	if err != nil {
		g.failed(err)
		return
	}
	ask := g.request(v, text)
	var j job
	if err := g.api.call(g.ctx, "POST", "/v1/speech/jobs", g.place, ask, &j, "Idempotency-Key", fmt.Sprintf("tg-%d-%d", g.id, asked.ID)); err != nil {
		g.failed(err)
		return
	}
	g.keep()
	g.follow(short(j.ID))
}

// follow shows how far a long script has come, and sends it when it is ready. If we restart in the
// meantime, the button under the message carries on from there.
func (g *guest) follow(id string) {
	again := row(press(g.w.Check, "check:"+id), g.w.home())
	shown := ""
	for {
		j, err := g.api.job(g.ctx, g.place, long("job", id))
		var p *problem
		if errors.As(err, &p) && p.Status < 500 {
			g.failed(err)
			return
		}
		if err == nil {
			switch j.Status {
			case "succeeded":
				defer g.busy(models.ChatActionUploadVoice)()
				if _, made, ok := g.audioOf(id); ok && g.sendFile(made, cut(j.Title, 60), fmt.Sprintf(g.w.ScriptDone, number(j.Credits)), [][]button{row(g.w.home())}) {
					g.forget(g.message.ID)
				}
				return
			case "failed", "cancelled":
				g.show(g.w.Broken, row(g.w.home()))
				return
			}
			text := g.w.ScriptWaiting
			if j.Progress != nil {
				text = fmt.Sprintf(g.w.ScriptMaking, bar(int64(j.Progress.Done), int64(j.Progress.Total)))
			}
			if text != shown {
				shown = text
				if sent := g.show(text, again); sent != nil {
					g.message = sent
				}
			}
		}
		select {
		case <-g.ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

// ───────────────────────── Writing down ─────────────────────────

// heard asks what to do with a recording.
func (g *guest) heard(seconds int) {
	if g.plan == nil {
		g.home()
		return
	}
	first, second := g.w.Code, "hi"
	if first == "hi" {
		second = "en"
	}
	rows := [][]button{
		row(press(fmt.Sprintf(g.w.WriteIn, languageName(first)), "write:"+first), press(fmt.Sprintf(g.w.WriteIn, languageName(second)), "write:"+second)),
		row(press(g.w.WriteOther, "writes:0")),
	}
	if seconds >= shortestClip && seconds <= longestClip {
		rows = append(rows, row(press(g.w.CloneThis, "cloneit")))
	}
	g.reply(g.message.ID, fmt.Sprintf(g.w.WhatWithIt, number(int64(max(1, seconds)))), append(rows, row(g.w.home()))...)
}

func (g *guest) write(language string) {
	asked := g.message.ReplyToMessage
	_, file := recorded(asked)
	if file == "" {
		g.show(g.w.SendAgain, row(g.w.home()))
		return
	}
	g.show(g.w.Listening)
	defer g.busy(models.ChatActionTyping)()
	raw, err := g.download(file)
	var j job
	if err == nil {
		var sending *form
		if sending, err = upload("audio", "recording", raw, map[string]string{"language": language}); err == nil {
			err = g.api.call(g.ctx, "POST", "/v1/transcriptions", g.place, sending, &j)
		}
	}
	if err != nil {
		g.forget(g.message.ID)
		g.failed(err)
		return
	}
	rows := [][]button{row(press(g.w.ReadAloud, "say:"+short(j.ID)))}
	if j.Captions {
		rows[0] = append(rows[0], press(g.w.Subtitles, "subs:"+short(j.ID)))
	}
	rows = append(rows, row(g.w.home()))
	switch n := utf8.RuneCountInString(j.Text); {
	case n == 0:
		g.show(g.w.HeardNothing, row(g.w.home()))
	case n < 3500:
		g.show(safeHTML(j.Text), rows...)
	default:
		g.sent(patiently(g.ctx, func() error {
			_, err := g.telegram.SendDocument(g.ctx, &bot.SendDocumentParams{ChatID: g.id, Document: &models.InputFileUpload{Filename: "words.txt", Data: strings.NewReader(j.Text)}})
			return err
		}))
		g.show(safeHTML(cut(j.Text, 500)), rows...)
	}
}

// ───────────────────────── Made before ─────────────────────────

var icons = map[string]string{"speech": "🔊", "transcription": "📝"}

func (g *guest) history(after string) {
	query := url.Values{"limit": {"6"}}
	if after != "" {
		query.Set("cursor", long("job", after))
	}
	var found page[job]
	if err := g.api.call(g.ctx, "GET", "/v1/jobs?"+query.Encode(), g.place, nil, &found); err != nil {
		g.failed(err)
		return
	}
	if len(found.Items) == 0 && after == "" {
		g.show(g.w.NothingYet, row(g.w.home()))
		return
	}
	var rows [][]button
	for _, j := range found.Items {
		icon, title := icons[j.Kind], j.Title
		if j.Status == "queued" || j.Status == "running" {
			icon = "⏳"
		} else if j.Status != "succeeded" {
			icon = "⚠️"
		}
		if title == "" {
			title = g.w.NoTitle
		}
		rows = append(rows, row(press(icon+" "+cut(title, 40), "job:"+short(j.ID))))
	}
	var turn []button
	if after != "" {
		turn = append(turn, press(g.w.Newest, "past"))
	}
	if found.Next != "" {
		turn = append(turn, press(g.w.Older, "past:"+short(found.Next)))
	}
	if len(turn) > 0 {
		rows = append(rows, turn)
	}
	g.show(g.w.MadeBefore, append(rows, row(g.w.home()))...)
}

func (g *guest) jobCard(id string) {
	j, err := g.api.job(g.ctx, g.place, long("job", id))
	if err != nil {
		g.failed(err)
		return
	}
	back := row(press(g.w.Back, "past"), g.w.home())
	switch j.Status {
	case "queued", "running":
		g.show(g.w.StillMaking, row(press(g.w.Check, "check:"+id)), back)
		return
	case "failed", "cancelled":
		g.show(g.w.DidNotWork, row(press(g.w.Remove, "remove:"+id)), back)
		return
	}
	var rows [][]button
	if j.HasAudio {
		rows = append(rows, row(press(g.w.Play, "play:"+id), press(g.w.File, "file:"+id)))
	}
	if j.Kind == "transcription" {
		rows = append(rows, row(press(g.w.ReadAloud, "say:"+id), press(g.w.Remove, "remove:"+id)))
		if j.Captions {
			rows = append(rows, row(press(g.w.Subtitles, "subs:"+id)))
		}
	} else {
		rows = append(rows, row(press(g.w.SayAgain, "say:"+id), press(g.w.Remove, "remove:"+id)))
	}
	g.show(fmt.Sprintf("<b>%s</b>\n\n%s", g.w.day(j.Created), safeHTML(cut(j.Text, 3000))), append(rows, back)...)
}

func (g *guest) remove(id string) {
	if err := g.api.call(g.ctx, "DELETE", "/v1/jobs/"+long("job", id), g.place, nil, nil); err != nil {
		g.failed(err)
		return
	}
	g.show(g.w.Removed, row(press(g.w.Undo, "undo:"+id)), row(press(g.w.Back, "past"), g.w.home()))
}

func (g *guest) restore(id string) {
	if err := g.api.call(g.ctx, "POST", "/v1/jobs/"+long("job", id)+"/restore", g.place, nil, nil); err != nil {
		g.failed(err)
		return
	}
	g.jobCard(id)
}

// ───────────────────────── Help and words ─────────────────────────

func (g *guest) help() {
	var rows [][]button
	for i := 0; i < len(g.w.Tips); i += 2 {
		line := row(press(g.w.Tips[i].Name, fmt.Sprintf("tip:%d", i)))
		if i+1 < len(g.w.Tips) {
			line = append(line, press(g.w.Tips[i+1].Name, fmt.Sprintf("tip:%d", i+1)))
		}
		rows = append(rows, line)
	}
	g.show(g.w.Help, append(rows, row(g.w.home()))...)
}

func (g *guest) tip(which string) {
	for i, t := range g.w.Tips {
		if which != fmt.Sprint(i) {
			continue
		}
		var rows [][]button
		if t.Try != "" {
			rows = append(rows, row(main(press(g.w.TryNow, t.Try))))
		}
		g.show("<b>"+t.Name+"</b>\n\n"+t.Text, append(rows, row(press(g.w.Back, "help"), g.w.home()))...)
		return
	}
	g.help()
}

func (g *guest) chooseWords() {
	g.show(g.w.WhichWords, row(press("English", "words:en"), press("हिन्दी", "words:hi")), row(g.w.home()))
}

func (g *guest) setWords(code string) {
	if w := speaking[code]; w != nil {
		g.w, g.mem.Language = w, code
		g.keep()
		g.quiet()
		g.greet()       // The menu under the message box changes too.
		g.pressed = nil // So Home comes below it.
	}
	g.home()
}

// examples are the only sounds someone hears before they have a plan: a few public samples.
func (g *guest) examples() {
	voices, err := g.library.all(g.ctx, g.api)
	if err != nil {
		g.failed(err)
		return
	}
	done := g.busy(models.ChatActionUploadVoice)
	sent := 0
	for _, v := range only(voices, g.w.Code) {
		if g.sample(&v, nil) {
			sent++
		}
		if sent == 3 {
			break
		}
	}
	done()
	g.say(g.w.HeardExamples, row(main(press(g.w.ChoosePlan, "plan"))), row(press(g.w.HaveCode, "code"), g.w.home()))
}
