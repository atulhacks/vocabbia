package bot

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/google/uuid"
)

// memory is what the bot keeps about someone between messages. The API stores it. Its JSON names
// must not change.
type memory struct {
	Language string    `json:"language,omitempty"` // of the bot's own words
	Voice    *voice    `json:"voice,omitempty"`
	Speed    float64   `json:"speed,omitempty"`
	Volume   float64   `json:"volume,omitempty"`
	Talk     string    `json:"talk,omitempty"`    // the language to speak. Empty means it is worked out.
	Model    string    `json:"model,omitempty"`   // empty means the newest
	AsFile   bool      `json:"as_file,omitempty"` // send MP3 files instead of voice messages
	Literal  bool      `json:"literal,omitempty"` // read links and emoji too
	Shared   string    `json:"shared,omitempty"`  // a voice someone wants to give them
	Feeling  string    `json:"feeling,omitempty"`
	Last     string    `json:"last,omitempty"` // the latest thing they made
	Search   string    `json:"search,omitempty"`
	Cleared  bool      `json:"cleared,omitempty"` // the old keyboard is gone
	Step     string    `json:"step,omitempty"`    // what we are waiting for
	Until    time.Time `json:"until,omitzero"`    // how long we wait
	Clone    *cloning  `json:"clone,omitempty"`
}

type cloning struct {
	File     string `json:"file"`
	Seconds  int    `json:"seconds"`
	Language string `json:"language,omitempty"`
	Speaker  string `json:"speaker,omitempty"` // someone else's name. Empty means their own voice.
	Other    bool   `json:"other,omitempty"`
}

const patience = 30 * time.Minute

// guest is one person and the one thing they just did.
type guest struct {
	*Bot
	ctx      context.Context
	id       int64
	name     string
	first    string
	w        *words
	message  *models.Message       // what they sent, or the message whose button they pressed
	pressed  *models.CallbackQuery // nil unless they pressed a button
	place    string                // their workspace
	plan     *plan
	credits  int64
	mem      memory
	saved    map[string]any // the same, as the API has it
	answered bool
}

// guest finds who an update is from. Nil means it is not for us: the bot only talks in private.
func (b *Bot) guest(u *models.Update) *guest {
	g := &guest{Bot: b}
	var from *models.User
	switch {
	case u.CallbackQuery != nil && u.CallbackQuery.Message.Message != nil:
		g.pressed, g.message, from = u.CallbackQuery, u.CallbackQuery.Message.Message, &u.CallbackQuery.From
	case u.CallbackQuery != nil && u.CallbackQuery.Message.InaccessibleMessage != nil: // A very old message.
		g.pressed, from = u.CallbackQuery, &u.CallbackQuery.From
		g.message = &models.Message{Chat: u.CallbackQuery.Message.InaccessibleMessage.Chat}
	case u.Message != nil && u.Message.From != nil:
		g.message, from = u.Message, u.Message.From
	default:
		return nil
	}
	if g.message.Chat.Type != models.ChatTypePrivate || from.IsBot {
		return nil
	}
	g.id, g.first = from.ID, from.FirstName
	g.name = strings.TrimSpace(from.FirstName + " " + from.LastName)
	g.w = speaking["en"]
	if strings.HasPrefix(from.LanguageCode, "hi") {
		g.w = speaking["hi"]
	}
	return g
}

func (g *guest) enter(v visit) {
	g.place, g.plan, g.credits, g.mem = v.Workspace, v.Plan, v.Credits, v.Memory
	g.saved = asMap(g.mem)
	if w := speaking[g.mem.Language]; w != nil {
		g.w = w
	}
	if g.mem.Speed == 0 {
		g.mem.Speed = 1
	}
	if g.mem.Volume == 0 {
		g.mem.Volume = 1
	}
}

// keep saves what changed in what we know about them. A voice can still be on its way while they
// already start something else, so the rest is left alone.
func (g *guest) keep() {
	now, changes := asMap(g.mem), map[string]any{}
	for key, value := range now {
		if !reflect.DeepEqual(value, g.saved[key]) {
			changes[key] = value
		}
	}
	for key := range g.saved {
		if _, still := now[key]; !still {
			changes[key] = nil
		}
	}
	if len(changes) == 0 {
		return
	}
	if err := g.api.call(g.ctx, "PATCH", "/internal/telegram/memory", "", map[string]any{"telegram_id": g.id, "memory": changes}, nil); err != nil {
		g.report("remember", err)
		return
	}
	g.saved = now
}

func asMap(m memory) (fields map[string]any) {
	raw, _ := json.Marshal(m)
	_ = json.Unmarshal(raw, &fields)
	return fields
}

func (g *guest) wait(step string) {
	g.mem.Step, g.mem.Until = step, time.Now().Add(patience)
	g.keep()
}

// stopWaiting forgets a half-finished task.
func (g *guest) stopWaiting() {
	if g.mem.Step != "" || g.mem.Clone != nil {
		g.mem.Step, g.mem.Until, g.mem.Clone = "", time.Time{}, nil
		g.keep()
	}
}

// answer does what they asked.
func (g *guest) answer() {
	if g.pressed != nil {
		verb, _, _ := strings.Cut(g.pressed.Data, ":")
		if !popping[verb] {
			g.quiet() // At once, because Telegram forgets a pressed button after a few seconds.
		}
		g.clearKeys()
		g.press(g.pressed.Data)
		g.quiet()
		return
	}
	g.clearKeys()
	text := strings.TrimSpace(g.message.Text)
	if strings.HasPrefix(text, "/") && len(g.message.Entities) > 0 && g.message.Entities[0].Type == models.MessageEntityTypeBotCommand && g.message.Entities[0].Offset == 0 {
		command, rest, _ := strings.Cut(text, " ")
		command, _, _ = strings.Cut(command[1:], "@")
		g.stopWaiting()
		g.command(strings.ToLower(command), strings.TrimSpace(rest))
		return
	}
	if command := oldKeys[text]; command != "" {
		g.stopWaiting()
		g.command(command, "")
		return
	}
	if step := g.mem.Step; step != "" {
		if time.Now().After(g.mem.Until) {
			g.stopWaiting()
			g.show(g.w.TooLate, row(g.w.home()))
			return
		}
		if g.continues(step, text) {
			return
		}
	}
	switch m := g.message; {
	case text != "":
		if g.plan == nil && looksLikeCode(text) {
			g.redeem(text)
			return
		}
		g.asked(text)
	case m.Voice != nil:
		g.heard(m.Voice.Duration)
	case m.Audio != nil:
		g.heard(m.Audio.Duration)
	case m.Document != nil && (m.Document.MimeType == "text/plain" || strings.HasSuffix(strings.ToLower(m.Document.FileName), ".txt")):
		g.askScript()
	default:
		g.show(g.w.OnlyWords, row(g.w.home()))
	}
}

func (g *guest) command(name, rest string) {
	switch name {
	case "start":
		if looksLikeCode(rest) { // A link such as t.me/<bot>?start=VOC-....
			g.redeem(rest)
			return
		}
		if code, shared := strings.CutPrefix(rest, "v_"); shared {
			g.offered(code)
			return
		}
		g.home()
	case "home", "menu":
		g.home()
	case "voices":
		if rest != "" {
			g.mem.Search = cut(rest, 60)
			g.keep()
			g.voices("s..0")
			return
		}
		g.voices("a..0")
	case "style", "settings":
		g.style("")
	case "speed", "volume":
		if rest != "" && !g.setNumber(name, rest) {
			g.say(fmt.Sprintf(g.w.BadNumber, rest))
		}
		g.style(name)
	case "feeling", "emotion":
		g.style("feeling")
	case "lang":
		g.style("talk")
	case "model":
		g.style("model")
	case "words", "pronunciation":
		g.dictionary("0")
	case "profile", "me":
		g.profile()
	case "usage":
		g.usage("7")
	case "clone":
		g.startClone()
	case "history":
		g.history("")
	case "plan":
		g.myPlan()
	case "language":
		g.chooseWords()
	case "paysupport", "support":
		g.payHelp()
	case "terms":
		rows := [][]button{row(g.w.home())}
		if site := g.settings.Website; site != "" {
			rows = [][]button{row(button{Text: g.w.AllTerms, URL: site + "/terms"}, button{Text: g.w.Report, URL: site + "/report"}), rows[0]}
		}
		g.show(g.w.Terms, rows...)
	case "help":
		g.help()
	default:
		g.home()
	}
}

// press handles a button. Each one carries a verb and up to three values, within 64 bytes.
func (g *guest) press(data string) {
	verb, rest, _ := strings.Cut(data, ":")
	a, b, _ := strings.Cut(rest, ":")
	if g.plan == nil && !free[verb] {
		g.home() // An old button, from before their plan ended.
		return
	}
	switch verb {
	case "home":
		g.stopWaiting()
		g.home()
	case "help":
		g.help()
	case "tip":
		g.tip(a)
	case "words":
		if a == "" {
			g.chooseWords()
		} else {
			g.setWords(a)
		}
	case "code":
		g.wait("code")
		g.show(g.w.TypeCode, row(g.w.cancel()))
	case "examples":
		g.examples()

	case "go":
		g.confirmed()
	case "doc":
		g.script()
	case "say":
		g.sayAgain(a, nil)
	case "style":
		g.style(rest)
	case "set":
		g.set(a, b)
	case "reset":
		g.reset(a == "yes")
	case "sample":
		g.sayHello()
	case "profile":
		g.profile()
	case "usage":
		g.usage(a)
	case "subs":
		g.subtitles(a)

	case "dict":
		g.dictionary(a)
	case "teachword":
		g.wait("words")
		g.show(g.w.TypeWords, row(g.w.cancel()))
	case "word":
		g.wordCard(a)
	case "hearword":
		g.hearWord(a)
	case "unword":
		g.removeWord(a)

	case "share":
		g.share(a)
	case "shareit", "unshare":
		g.setShare(a, verb == "shareit")
	case "take":
		g.take(a)
	case "leave":
		g.leave(a)
	case "accents":
		g.accents(a, b)
	case "teach":
		g.teach(a, b)
	case "speed":
		g.chooseSpeed(a, b)
	case "feel":
		g.chooseFeeling(a, b)
	case "back":
		g.markup(g.under(a))
	case "file":
		g.file(a)
	case "play":
		g.play(a)

	case "list":
		g.voices(a)
	case "langs":
		g.chooseVoiceLanguage(a)
	case "search":
		g.wait("search")
		g.show(g.w.TypeSearch, row(g.w.cancel()))
	case "voice":
		g.voiceCard(a, b)
	case "hear":
		g.hear(a)
	case "use":
		g.use(a)
	case "star", "unstar":
		g.favourite(a, b, verb == "star")
	case "rename":
		g.wait("rename " + a)
		g.show(g.w.TypeName, row(g.w.cancel()))
	case "delete":
		g.askDelete(a, b)
	case "deleted":
		g.deleteVoice(a)

	case "clone":
		g.startClone()
	case "cloneit":
		g.cloneThis()
	case "clang":
		g.cloneLanguage(a)
	case "clangs":
		g.show(g.stepTitle(2)+g.w.CloneLanguage, append(languagePage("clang", "clangs", a), row(g.w.cancel()))...)
	case "whose":
		g.whose(a)
	case "agree":
		g.agreed()
	case "named":
		g.makeClone(g.ownVoiceName())

	case "write":
		g.write(a)
	case "writes":
		g.markup(append(languagePage("write", "writes", a), row(g.w.home())))

	case "past":
		g.history(a)
	case "job":
		g.jobCard(a)
	case "remove":
		g.remove(a)
	case "undo":
		g.restore(a)
	case "check":
		g.follow(a)

	case "plan":
		g.myPlan()
	case "buy":
		g.buy(a)
	case "stop":
		g.askStop()
	case "stopped", "goon":
		g.renewal(verb == "goon")
	case "refund":
		g.refundTest()
	default:
		g.home()
	}
}

// popping are the buttons that answer with a short note over the chat.
var popping = map[string]bool{"star": true, "unstar": true, "words": true, "remove": true, "undo": true, "set": true, "take": true, "unword": true}

// free are the buttons that work without a plan. The API refuses the rest anyway.
var free = map[string]bool{"home": true, "help": true, "tip": true, "words": true, "code": true, "examples": true, "plan": true, "buy": true}

// continues gives a message to the task that is waiting for it. False means it was something else.
func (g *guest) continues(step, text string) bool {
	verb, rest, _ := strings.Cut(step, " ")
	switch verb {
	case "clip":
		seconds, file := g.recording()
		if file == "" {
			g.show(g.w.NeedVoice, row(g.w.cancel()))
			return true
		}
		g.gotClip(file, seconds)
		return true
	case "choosing": // A clone question that is answered with a button.
		g.show(g.w.UseButtons, row(g.w.cancel()))
		return true
	}
	if text == "" { // They sent a voice message or a picture instead, which starts something new.
		g.stopWaiting()
		return false
	}
	switch verb {
	case "code":
		g.redeem(text)
	case "search":
		g.mem.Search = cut(text, 60)
		g.stopWaiting()
		g.keep()
		g.voices("s..0")
	case "rename":
		g.renameVoice(rest, text)
	case "words":
		g.saveWords(text)
	case "speaker":
		g.speakerIs(text)
	case "name":
		g.makeClone(text)
	default:
		g.stopWaiting()
		return false
	}
	return true
}

// ───────────────────────── Talking ─────────────────────────

type button = models.InlineKeyboardButton

func press(text, data string) button { return button{Text: text, CallbackData: data} }
func main(b button) button           { b.Style = "primary"; return b }
func row(buttons ...button) []button { return buttons }

func keyboard(rows [][]button) models.ReplyMarkup {
	if len(rows) == 0 {
		return nil
	}
	return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

// quiet stops the small spinner on a pressed button.
func (g *guest) quiet() { g.pop("") }

// pop shows a short note over the chat.
func (g *guest) pop(text string) {
	if g.pressed == nil || g.answered {
		return
	}
	g.answered = true
	g.running.Go(func() { // Telegram takes almost half a second, and the next screen need not wait for it.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(g.ctx), 10*time.Second)
		defer cancel()
		if _, err := g.telegram.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: g.pressed.ID, Text: text}); err != nil && !errors.Is(err, bot.ErrorBadRequest) {
			g.report("answer a button", err)
		}
	})
}

// show puts a screen where the button was, or in a new message.
func (g *guest) show(text string, rows ...[]button) *models.Message {
	if g.pressed != nil && g.message.Text != "" {
		return g.change(g.message.ID, text, rows...)
	}
	return g.say(text, rows...)
}

func (g *guest) change(message int, text string, rows ...[]button) *models.Message {
	sent, err := g.telegram.EditMessageText(g.ctx, &bot.EditMessageTextParams{
		ChatID: g.id, MessageID: message, Text: text, ParseMode: models.ParseModeHTML, ReplyMarkup: keyboard(rows),
	})
	if err != nil {
		if strings.Contains(err.Error(), "not modified") {
			return g.message
		}
		return g.say(text, rows...) // Perhaps they deleted it.
	}
	return sent
}

// say sends a new message.
func (g *guest) say(text string, rows ...[]button) *models.Message { return g.reply(0, text, rows...) }

func (g *guest) reply(to int, text string, rows ...[]button) *models.Message {
	message := &bot.SendMessageParams{ChatID: g.id, Text: text, ParseMode: models.ParseModeHTML, ReplyMarkup: keyboard(rows)}
	if to != 0 {
		message.ReplyParameters = &models.ReplyParameters{MessageID: to, AllowSendingWithoutReply: true}
	}
	var sent *models.Message
	err := patiently(g.ctx, func() (err error) { sent, err = g.telegram.SendMessage(g.ctx, message); return err })
	if err != nil {
		if !errors.Is(err, bot.ErrorForbidden) { // They blocked the bot, which is their choice.
			g.report("send a message", err)
		}
		return nil
	}
	return sent
}

// markup changes only the buttons under a message.
func (g *guest) markup(rows [][]button) {
	_, err := g.telegram.EditMessageReplyMarkup(g.ctx, &bot.EditMessageReplyMarkupParams{ChatID: g.id, MessageID: g.message.ID, ReplyMarkup: keyboard(rows)})
	if err != nil && !strings.Contains(err.Error(), "not modified") {
		g.report("change buttons", err)
	}
}

// patiently waits as long as Telegram asks when we send too fast.
func patiently(ctx context.Context, send func() error) error {
	for tries := 0; ; tries++ {
		err := send()
		var slow *bot.TooManyRequestsError
		if !errors.As(err, &slow) || tries == 3 {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Duration(slow.RetryAfter) * time.Second):
		}
	}
}

// busy shows "recording a voice message…" at the top of the chat until the work is done.
func (g *guest) busy(action models.ChatAction) (done func()) {
	ctx, cancel := context.WithCancel(g.ctx)
	go func() {
		for {
			_, _ = g.telegram.SendChatAction(ctx, &bot.SendChatActionParams{ChatID: g.id, Action: action})
			select {
			case <-ctx.Done():
				return
			case <-time.After(4 * time.Second): // Telegram shows it for five.
			}
		}
	}()
	return cancel
}

// failed explains a problem and says what to do about it.
func (g *guest) failed(err error) {
	text, rows := g.w.Broken, [][]button{row(g.w.home())}
	var p *problem
	switch {
	case errors.Is(err, errTooBig):
		text = g.w.TooBig
	case errors.As(err, &p):
		switch p.Code {
		case "no_active_plan":
			text, rows = g.w.NoPlan, [][]button{row(press(g.w.PlanButton, "plan"), g.w.home())}
		case "not_enough_credits":
			text = fmt.Sprintf(g.w.NoCredits, number(p.detail("needed")), number(p.detail("available")))
			if g.plan != nil {
				text += " " + fmt.Sprintf(g.w.Refill, g.w.day(g.plan.Until))
			}
			rows = [][]button{row(press(g.w.PlanButton, "plan"), g.w.home())}
		case "too_many_at_once", "queue_full", "rate_limited":
			text = g.w.Busy
		case "provider_unavailable":
			text = g.w.Asleep
		case "voice_limit_reached":
			text = fmt.Sprintf(g.w.VoicesFull, p.detail("limit"))
			rows = [][]button{row(press(g.w.MyVoices, "list:m..0"), g.w.home())}
		case "unsupported_audio":
			text = g.w.BadAudio
		case "text_too_long":
			text = fmt.Sprintf(g.w.TooLong, number(p.detail("length")), number(p.detail("limit")))
		case "not_found":
			text = g.w.Gone
		case "invalid_request":
			text = g.w.CannotSay
		case "sold_out":
			text = g.w.SoldOut
		case "not_available_yet":
			text = g.w.NotOnSale
		case "too_late":
			text = g.w.AlreadyDone
		case "already_subscribed":
			text = g.w.HavePlan
		}
	}
	if p == nil || p.Status >= http.StatusInternalServerError {
		g.report("a request failed", err)
	}
	g.say(text, rows...)
}

// download fetches a file they sent.
func (g *guest) download(id string) ([]byte, error) {
	file, err := g.telegram.GetFile(g.ctx, &bot.GetFileParams{FileID: id})
	if errors.Is(err, bot.ErrorBadRequest) {
		return nil, errTooBig
	}
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(g.ctx, http.MethodGet, g.telegram.FileDownloadLink(file), nil)
	if err != nil {
		return nil, err
	}
	answer, err := g.api.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("telegram answered %d for a file", answer.StatusCode)
	}
	var data bytes.Buffer
	if _, err := data.ReadFrom(http.MaxBytesReader(nil, answer.Body, 20<<20)); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

// recording is the voice message or music file in a message, if there is one.
func (g *guest) recording() (seconds int, file string) { return recorded(g.message) }

func recorded(m *models.Message) (seconds int, file string) {
	switch {
	case m == nil:
		return 0, ""
	case m.Voice != nil:
		return m.Voice.Duration, m.Voice.FileID
	case m.Audio != nil:
		return m.Audio.Duration, m.Audio.FileID
	}
	return 0, ""
}

// ───────────────────────── Small things ─────────────────────────

// short squeezes an id such as voice_0198… into 22 letters, so two fit in a button.
func short(id string) string {
	_, raw, _ := strings.Cut(id, "_")
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(parsed[:])
}

// long undoes short. Nonsense becomes an id that does not exist.
func long(kind, id string) string {
	raw, _ := base64.RawURLEncoding.DecodeString(id)
	parsed, err := uuid.FromBytes(raw)
	if err != nil {
		parsed = uuid.Nil
	}
	return kind + "_" + parsed.String()
}

func safeHTML(text string) string { return html.EscapeString(text) }

// number groups digits the Indian way: 1,50,000.
func number(n int64) string {
	if n < 0 {
		return "-" + number(-n)
	}
	digits := fmt.Sprint(n)
	if len(digits) <= 3 {
		return digits
	}
	head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
	for len(head) > 2 {
		tail, head = head[len(head)-2:]+","+tail, head[:len(head)-2]
	}
	return head + "," + tail
}

func bar(part, whole int64) string {
	const boxes = 10
	full := 0
	if whole > 0 {
		full = int(min(boxes, max(0, math.Round(float64(part)/float64(whole)*boxes))))
	}
	if part > 0 && full == 0 {
		full = 1
	}
	return strings.Repeat("🟧", full) + strings.Repeat("⬜", boxes-full)
}

func looksLikeCode(text string) bool {
	letters := strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToUpper(text))
	return len(letters) == 15 && strings.HasPrefix(letters, "VOC") && len(text) < 30
}
