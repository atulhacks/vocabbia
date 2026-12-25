// Package bottest is a pretend Telegram, and people who use the bot through it.
package bottest

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/audio/audiotest"
	"github.com/atulhacks/vocabbia/backend/internal/bot"
)

// Token is the pretend bot's.
const Token = "1:very-private"

// Server keeps every chat, the way people would see it.
type Server struct {
	t       testing.TB
	URL     string
	mutex   sync.Mutex
	chats   map[int64][]*Message
	calls   []Call
	next    int
	refuse  map[string]string // a method and the problem it answers with
	Files   map[string][]byte // what people have sent
	updates int
}

// Call is one thing the bot asked Telegram to do.
type Call struct {
	Method string
	Values map[string]string
}

// Message is one bubble in a chat.
type Message struct {
	ID      int
	Text    string // or the caption
	Kind    string // text, voice, audio or document
	Sound   []byte
	Buttons []Button
	ReplyTo *Message
	sent    map[string]any // the message as Telegram describes it
}

// Button is under a message.
type Button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
	URL  string `json:"url"`
}

// New starts a pretend Telegram.
func New(t testing.TB) *Server {
	s := &Server{t: t, chats: map[int64][]*Message{}, next: 100, refuse: map[string]string{}, Files: map[string][]byte{}, updates: 1000}
	server := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(server.Close)
	s.URL = server.URL
	return s
}

// Refuse makes a method fail until it is called with an empty problem.
func (s *Server) Refuse(method, problem string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.refuse[method] = problem; problem == "" {
		delete(s.refuse, method)
	}
}

// Calls lists what the bot asked for with one method.
func (s *Server) Calls(method string) (found []Call) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	for _, c := range s.calls {
		if c.Method == method {
			found = append(found, c)
		}
	}
	return found
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if name, found := strings.CutPrefix(r.URL.Path, "/file/bot"+Token+"/"); found {
		s.mutex.Lock()
		data, known := s.Files[name]
		s.mutex.Unlock()
		if !known {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
		return
	}
	method, found := strings.CutPrefix(r.URL.Path, "/bot"+Token+"/")
	if !found {
		refuse(w, 401, "Unauthorized")
		return
	}
	call := Call{method, map[string]string{}}
	var sound []byte
	if r.ContentLength > 0 {
		if err := r.ParseMultipartForm(60 << 20); err != nil {
			refuse(w, 400, "Bad Request: "+err.Error())
			return
		}
		for key, values := range r.MultipartForm.Value {
			call.Values[key] = values[0]
		}
		for _, files := range r.MultipartForm.File {
			file, _ := files[0].Open()
			sound = make([]byte, files[0].Size)
			_, _ = file.Read(sound)
			_ = file.Close()
		}
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.calls = append(s.calls, call)
	if problem := s.refuse[method]; problem != "" {
		refuse(w, 400, "Bad Request: "+problem)
		return
	}
	result, problem := s.do(call, sound)
	if problem != "" {
		refuse(w, 400, "Bad Request: "+problem)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
}

func refuse(w http.ResponseWriter, code int, problem string) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": code, "description": problem})
}

func (s *Server) do(c Call, sound []byte) (result any, problem string) {
	chat, _ := strconv.ParseInt(c.Values["chat_id"], 10, 64)
	buttons := readButtons(c.Values["reply_markup"])
	for _, b := range buttons {
		if len(b.Data) > 64 {
			return nil, "BUTTON_DATA_INVALID"
		}
		if b.Data == "" && b.URL == "" {
			return nil, "a button does nothing"
		}
	}
	at := slices.IndexFunc(s.chats[chat], func(m *Message) bool { return strconv.Itoa(m.ID) == c.Values["message_id"] })
	switch c.Method {
	case "sendMessage", "sendVoice", "sendAudio", "sendDocument":
		kind := strings.ToLower(strings.TrimPrefix(c.Method, "send"))
		m := &Message{Kind: kind, Text: c.Values["text"] + c.Values["caption"], Sound: sound, Buttons: buttons}
		if kind == "message" {
			m.Kind = "text"
			if m.Text == "" || len([]rune(m.Text)) > 4096 {
				return nil, "message text is empty or too long"
			}
		}
		if problem := checkHTML(m.Text); problem != "" {
			return nil, problem
		}
		var reply struct {
			ID int `json:"message_id"`
		}
		_ = json.Unmarshal([]byte(c.Values["reply_parameters"]), &reply)
		return s.add(chat, m, reply.ID, 0), ""
	case "editMessageText", "editMessageReplyMarkup", "deleteMessage":
		if at < 0 {
			return nil, "message to edit not found"
		}
		m := s.chats[chat][at]
		if c.Method == "deleteMessage" {
			s.chats[chat] = slices.Delete(s.chats[chat], at, at+1)
			return true, ""
		}
		if c.Method == "editMessageText" {
			if m.Kind != "text" {
				return nil, "there is no text in the message to edit"
			}
			if problem := checkHTML(c.Values["text"]); problem != "" {
				return nil, problem
			}
			m.Text, m.sent["text"] = c.Values["text"], c.Values["text"]
		}
		m.Buttons = buttons
		return m.sent, ""
	case "getFile":
		return map[string]any{"file_id": c.Values["file_id"], "file_path": c.Values["file_id"]}, ""
	case "getMe":
		return map[string]any{"id": 1, "is_bot": true, "first_name": "Bia", "username": "pretend_bot"}, ""
	case "createInvoiceLink":
		return "https://t.me/$" + c.Values["payload"], ""
	}
	return true, ""
}

// checkHTML refuses what Telegram would: tags that are left open or unknown.
func checkHTML(text string) string {
	for _, tag := range []string{"b", "i", "code"} {
		if strings.Count(text, "<"+tag+">") != strings.Count(text, "</"+tag+">") {
			return "can't parse entities: " + text
		}
	}
	rest := strings.NewReplacer("<b>", "", "</b>", "", "<i>", "", "</i>", "", "<code>", "", "</code>", "").Replace(text)
	if strings.ContainsAny(rest, "<>") {
		return "can't parse entities: " + text
	}
	return ""
}

func readButtons(raw string) (all []Button) {
	var markup struct {
		Rows [][]Button `json:"inline_keyboard"`
	}
	_ = json.Unmarshal([]byte(raw), &markup)
	for _, row := range markup.Rows {
		all = append(all, row...)
	}
	return all
}

// add puts a message in a chat. from is zero for the bot.
func (s *Server) add(chat int64, m *Message, replyTo int, from int64) map[string]any {
	s.next++
	m.ID = s.next
	m.sent = map[string]any{
		"message_id": m.ID, "date": time.Now().Unix(), "chat": map[string]any{"id": chat, "type": "private"},
		"from": map[string]any{"id": max(1, from), "is_bot": from == 0, "first_name": "Bia"},
	}
	switch m.Kind {
	case "text":
		m.sent["text"] = m.Text
	case "voice":
		m.sent["voice"] = map[string]any{"file_id": fmt.Sprintf("sent-%d", m.ID), "file_unique_id": "u", "duration": 1}
	}
	for _, other := range s.chats[chat] {
		if other.ID == replyTo {
			m.ReplyTo = other
			m.sent["reply_to_message"] = other.sent
		}
	}
	s.chats[chat] = append(s.chats[chat], m)
	return m.sent
}

// Person is someone with Telegram on their phone.
type Person struct {
	ID       int64
	Name     string
	Language string
	s        *Server
	bot      *bot.Bot
	Secret   string // Only a stranger who is not Telegram has the wrong one.
	Hurry    bool   // They do not wait for an answer.
}

// Person opens a chat with the bot.
func (s *Server) Person(b *bot.Bot, id int64, name, language string) *Person {
	return &Person{ID: id, Name: name, Language: language, s: s, bot: b, Secret: bot.Secret(Token)}
}

func (p *Person) from() map[string]any {
	return map[string]any{"id": p.ID, "is_bot": false, "first_name": p.Name, "language_code": p.Language}
}

// Update sends a raw update, and returns once the bot has finished with it.
func (p *Person) Update(fields map[string]any) (status int) {
	p.s.t.Helper()
	if fields["update_id"] == nil {
		p.s.mutex.Lock()
		p.s.updates++
		fields["update_id"] = p.s.updates
		p.s.mutex.Unlock()
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		p.s.t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/telegram", strings.NewReader(string(raw)))
	request.Header.Set("X-Telegram-Bot-Api-Secret-Token", p.Secret)
	answer := httptest.NewRecorder()
	p.bot.ServeHTTP(answer, request)
	if !p.Hurry {
		p.bot.Wait(time.Minute)
	}
	return answer.Code
}

func (p *Person) send(m *Message, more map[string]any) {
	p.s.t.Helper()
	p.s.mutex.Lock()
	sent := p.s.add(p.ID, m, 0, p.ID)
	sent["from"] = p.from()
	for key, value := range more {
		sent[key] = value
	}
	raw, _ := json.Marshal(sent)
	p.s.mutex.Unlock()
	if status := p.Update(map[string]any{"message": json.RawMessage(raw)}); status != http.StatusOK {
		p.s.t.Fatalf("the bot answered %d", status)
	}
}

// Say sends a text.
func (p *Person) Say(text string) {
	p.s.t.Helper()
	more := map[string]any{}
	if strings.HasPrefix(text, "/") {
		command, _, _ := strings.Cut(text, " ")
		more["entities"] = []any{map[string]any{"type": "bot_command", "offset": 0, "length": len(command)}}
	}
	p.send(&Message{Kind: "text", Text: text}, more)
}

// Talk sends a voice message.
func (p *Person) Talk(seconds int) {
	p.s.t.Helper()
	name := fmt.Sprintf("voice-%d-%d", p.ID, seconds)
	p.s.mutex.Lock()
	p.s.Files[name] = audiotest.WAV(time.Duration(seconds) * time.Second)
	p.s.mutex.Unlock()
	p.send(&Message{Kind: "note"}, map[string]any{"voice": map[string]any{"file_id": name, "file_unique_id": name, "duration": seconds}})
}

// Send sends a file.
func (p *Person) Send(name, kind string, data []byte) {
	p.s.t.Helper()
	p.s.mutex.Lock()
	p.s.Files[name] = data
	p.s.mutex.Unlock()
	p.send(&Message{Kind: "file"}, map[string]any{"document": map[string]any{"file_id": name, "file_unique_id": name, "file_name": name, "mime_type": kind, "file_size": len(data)}})
}

// Sees is the newest message in the chat.
func (p *Person) Sees() *Message {
	p.s.t.Helper()
	p.s.mutex.Lock()
	defer p.s.mutex.Unlock()
	chat := p.s.chats[p.ID]
	if len(chat) == 0 {
		p.s.t.Fatal("the chat is empty")
	}
	return chat[len(chat)-1]
}

// Reads checks that the newest message says something.
func (p *Person) Reads(words string) *Message {
	p.s.t.Helper()
	m := p.Sees()
	seen := html.UnescapeString(m.Text)
	if !strings.Contains(seen, words) && !strings.Contains(strings.NewReplacer("<b>", "", "</b>", "").Replace(seen), words) {
		p.s.t.Fatalf("%s sees %q, want %q", p.Name, m.Text, words)
	}
	return m
}

// Hears is the newest message, which must be a voice message.
func (p *Person) Hears() *Message {
	p.s.t.Helper()
	m := p.Sees()
	if m.Kind != "voice" {
		p.s.t.Fatalf("%s sees %q, not a voice message", p.Name, m.Text)
	}
	return m
}

// Press taps a button under the newest message that has it.
func (p *Person) Press(label string) {
	p.s.t.Helper()
	p.s.mutex.Lock()
	chat := p.s.chats[p.ID]
	var under *Message
	data := ""
	for i := len(chat) - 1; i >= 0 && under == nil; i-- {
		for _, b := range chat[i].Buttons {
			if strings.Contains(b.Text, label) {
				under, data = chat[i], b.Data
				break
			}
		}
	}
	p.s.mutex.Unlock()
	if under == nil {
		p.s.t.Fatalf("there is no button %q. The newest message is %q with %v", label, p.Sees().Text, p.Sees().Buttons)
	}
	p.PressOld(under, data)
}

// PressOld taps a button under any message.
func (p *Person) PressOld(m *Message, data string) {
	p.s.t.Helper()
	p.s.mutex.Lock()
	raw, _ := json.Marshal(m.sent)
	p.s.mutex.Unlock()
	if status := p.Update(map[string]any{"callback_query": map[string]any{
		"id": strconv.FormatInt(time.Now().UnixNano(), 10), "from": p.from(), "data": data, "message": json.RawMessage(raw),
	}}); status != http.StatusOK {
		p.s.t.Fatalf("the bot answered %d", status)
	}
}

// Pay does what Telegram does when someone pays: it asks the bot, and then takes the Stars. It
// returns why the bot said no, if it did.
func (p *Person) Pay(bill string, stars int, charge string) (no string) {
	p.s.t.Helper()
	p.Update(map[string]any{"pre_checkout_query": map[string]any{"id": charge, "from": p.from(), "currency": "XTR", "total_amount": stars, "invoice_payload": bill}})
	asked := p.s.Calls("answerPreCheckoutQuery")
	if len(asked) == 0 {
		p.s.t.Fatal("the bot did not answer about the payment")
	}
	if last := asked[len(asked)-1].Values; last["ok"] != "true" {
		return last["error_message"]
	}
	if status := p.Paid(bill, stars, charge, true); status != http.StatusOK {
		p.s.t.Fatalf("the bot answered %d to a payment", status)
	}
	return ""
}

// Paid tells the bot about Stars that arrived.
func (p *Person) Paid(bill string, stars int, charge string, first bool) (status int) {
	p.s.t.Helper()
	return p.Update(map[string]any{"message": map[string]any{
		"message_id": 1, "date": time.Now().Unix(), "from": p.from(), "chat": map[string]any{"id": p.ID, "type": "private"},
		"successful_payment": map[string]any{
			"currency": "XTR", "total_amount": stars, "invoice_payload": bill, "telegram_payment_charge_id": charge, "provider_payment_charge_id": "",
			"is_recurring": true, "is_first_recurring": first, "subscription_expiration_date": time.Now().Add(30 * 24 * time.Hour).Unix(),
		},
	}})
}
