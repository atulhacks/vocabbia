package bot

import (
	"fmt"
	"net/url"

	"github.com/go-telegram/bot/models"
)

const (
	shortestClip = 10
	longestClip  = 60
)

func (g *guest) stepTitle(n int) string { return fmt.Sprintf(g.w.Step, n, 4) + "\n" }

func (g *guest) startClone() {
	if g.plan == nil {
		g.home()
		return
	}
	if !g.room() {
		return
	}
	g.mem.Clone = nil
	g.wait("clip")
	g.show(g.stepTitle(1)+fmt.Sprintf(g.w.CloneClip, g.w.Passage), row(g.w.cancel()))
}

// room checks that their plan has space for one more voice, before they do any work.
func (g *guest) room() bool {
	mine, err := g.api.voices(g.ctx, g.place, url.Values{"owner": {"mine"}})
	if err != nil {
		g.failed(err)
		return false
	}
	if len(mine) >= g.plan.MaxVoices {
		g.show(fmt.Sprintf(g.w.VoicesFull, g.plan.MaxVoices), row(press(g.w.MyVoices, "list:m..0"), g.w.home()))
		return false
	}
	return true
}

// cloneThis starts from a voice message they had already sent.
func (g *guest) cloneThis() {
	seconds, file := recorded(g.message.ReplyToMessage)
	if file == "" {
		g.show(g.w.SendAgain, row(g.w.home()))
		return
	}
	if g.room() {
		g.gotClip(file, seconds)
	}
}

func (g *guest) gotClip(file string, seconds int) {
	if seconds < shortestClip || seconds > longestClip {
		g.wait("clip")
		g.say(fmt.Sprintf(g.w.ClipLength, seconds, shortestClip, longestClip), row(g.w.cancel()))
		return
	}
	g.mem.Clone = &cloning{File: file, Seconds: seconds}
	g.wait("choosing")
	g.show(g.stepTitle(2)+g.w.CloneLanguage,
		row(press(languageName("hi"), "clang:hi"), press(languageName("en"), "clang:en")),
		row(press(g.w.MoreLanguages, "clangs:0")), row(g.w.cancel()))
}

// cloneStep reports whether there is still a clone to go on with. Buttons can be a day old.
func (g *guest) cloneStep() bool {
	if g.mem.Clone != nil {
		return true
	}
	g.show(g.w.TooLate, row(press(g.w.Clone, "clone"), g.w.home()))
	return false
}

func (g *guest) cloneLanguage(code string) {
	if !g.cloneStep() || !knownLanguage(code) {
		return
	}
	g.mem.Clone.Language = code
	g.wait("choosing")
	g.show(g.stepTitle(3)+g.w.WhoseVoice, row(press(g.w.Mine, "whose:me"), press(g.w.Theirs, "whose:other")), row(g.w.cancel()))
}

func (g *guest) whose(who string) {
	if !g.cloneStep() {
		return
	}
	g.mem.Clone.Other, g.mem.Clone.Speaker = who == "other", ""
	if who == "other" {
		g.wait("speaker")
		g.show(g.stepTitle(3)+g.w.SpeakerName, row(g.w.cancel()))
		return
	}
	g.wait("choosing")
	g.askConsent()
}

func (g *guest) speakerIs(name string) {
	if !g.cloneStep() {
		return
	}
	g.mem.Clone.Speaker = cut(name, 120)
	g.wait("choosing")
	g.askConsent()
}

func (g *guest) askConsent() {
	text := g.w.ConsentMine
	if g.mem.Clone.Other {
		text = fmt.Sprintf(g.w.ConsentOther, safeHTML(g.mem.Clone.Speaker))
	}
	g.show(g.stepTitle(3)+text, row(main(press(g.w.Agree, "agree"))), row(g.w.cancel()))
}

func (g *guest) agreed() {
	if !g.cloneStep() || g.mem.Clone.Language == "" || g.mem.Clone.Other && g.mem.Clone.Speaker == "" {
		return
	}
	g.wait("name")
	g.show(g.stepTitle(4)+g.w.NameIt, row(press(cut(g.ownVoiceName(), 40), "named")), row(g.w.cancel()))
}

// ownVoiceName is a name to start with, so nobody has to type.
func (g *guest) ownVoiceName() string {
	who := g.first
	if g.mem.Clone != nil && g.mem.Clone.Other {
		who = g.mem.Clone.Speaker
	}
	return cut(fmt.Sprintf(g.w.VoiceOf, cut(who, 40)), 60)
}

func (g *guest) makeClone(name string) {
	if !g.cloneStep() || g.mem.Step != "name" { // Only the last question leads here, after they agreed.
		return
	}
	wanted := *g.mem.Clone
	g.stopWaiting() // First, so pressing twice makes one voice.
	if sent := g.show(g.w.Cloning); sent != nil {
		g.message = sent
	}
	stop := g.busy(models.ChatActionTyping)
	defer stop()
	speaker, person := "self", g.name
	if wanted.Other {
		speaker, person = "other_with_permission", wanted.Speaker
	}
	raw, err := g.download(wanted.File)
	var v voice
	if err == nil {
		var sending *form
		sending, err = upload("audio", "clip", raw, map[string]string{
			"name": cut(name, 60), "language": wanted.Language, "speaker": speaker, "speaker_name": cut(person, 120), "consent": "true",
		})
		if err == nil {
			err = g.api.call(g.ctx, "POST", "/v1/voices/clone", g.place, sending, &v)
		}
	}
	if err != nil {
		g.forget(g.message.ID)
		g.failed(err)
		return
	}
	g.mem.Voice = small(v)
	g.keep()
	g.change(g.message.ID, fmt.Sprintf(g.w.CloneReady, safeHTML(v.Name))+"\n"+g.w.SendWords, row(press(g.w.Sample, "sample"), press(g.w.Share, "share:"+short(v.ID))), row(press(g.w.MyVoices, "list:m"), g.w.home()))
}
