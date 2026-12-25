package api

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/bot"
	"github.com/atulhacks/vocabbia/backend/internal/bot/bottest"
	"github.com/atulhacks/vocabbia/backend/internal/core"
)

// bot starts the Telegram bot on top of the real API. Whatever it reports as a problem fails the test.
func (w *world) bot() (*bot.Bot, *bottest.Server, *bytes.Buffer) {
	w.t.Helper()
	telegram := bottest.New(w.t)
	logs := &bytes.Buffer{}
	b, err := bot.New(slog.New(slog.NewTextHandler(logs, nil)), bot.Settings{Token: bottest.Token, API: w.url, Key: "internal", Server: telegram.URL, Support: "vocabbia_help"})
	if err != nil {
		w.t.Fatal(err)
	}
	return b, telegram, logs
}

func (w *world) place(telegram int64) (workspace string) {
	w.t.Helper()
	if err := w.pool.QueryRow(w.t.Context(), "SELECT 'ws_' || workspace_id FROM telegram_accounts WHERE telegram_user_id = $1", telegram).Scan(&workspace); err != nil {
		w.t.Fatal(err)
	}
	return workspace
}

func (w *world) left(workspace string) int64 {
	w.t.Helper()
	return w.number("SELECT available FROM credit_balances WHERE 'ws_' || workspace_id = $1", workspace)
}

// The promise of phase 4: from /start to a cloned voice with nothing but buttons.
func TestFromStartToAClonedVoice(t *testing.T) {
	w := newWorld(t)
	b, telegram, logs := w.bot()
	ravi := telegram.Person(b, 7, "Ravi <3", "en")

	ravi.Say("/start")
	ravi.Reads("Hi Ravi <3! I'm Bia")
	ravi.Say("Hello there") // Nothing is free.
	ravi.Reads("Pick a plan or type your code")
	ravi.Talk(20)
	ravi.Reads("Pick a plan or type your code")
	ravi.Press("Hear examples")
	ravi.Reads("Which one did you like?")
	ravi.Press("I have a code")
	ravi.Say("VOC-AAAA-AAAA-AAAA")
	ravi.Reads("doesn't work")
	ravi.Say(strings.ToLower(w.code("starter", 30)))
	ravi.Reads("<b>Starter</b> plan is open! You have 40,000 credits")
	if len(telegram.Calls("deleteMessage")) != 3 { // both codes, and the message that cleared the old keyboard
		t.Error("a code stayed in the chat")
	}

	// The first words, with a voice they did not have to choose.
	ravi.Say("Hello there")
	said := ravi.Hears()
	if string(said.Sound) != "[Hello there]" || !strings.Contains(said.Text, "Dev") || !strings.Contains(said.Text, "11 credits") || said.ReplyTo.Text != "Hello there" {
		t.Errorf("said: %+v", said)
	}
	workspace := w.place(7)
	if left := w.left(workspace); left != 39_989 {
		t.Errorf("%d credits left", left)
	}
	ravi.Press("Speed")
	ravi.Press("Fast")
	if m := ravi.Hears(); !strings.Contains(m.Text, "Dev</b>") && !strings.Contains(m.Text, "fast") || string(m.Sound) != "[Hello there]" {
		t.Errorf("faster: %+v", m)
	}
	ravi.Press("Feeling")
	ravi.Press("Happy")
	ravi.Reads("happy")
	ravi.Press("File")
	if m := ravi.Sees(); m.Kind != "audio" || string(m.Sound) != "[Hello there]" {
		t.Errorf("file: %+v", m)
	}

	// Another voice.
	ravi.Say("/voices")
	ravi.Reads("Voices in English")
	ravi.Press("Language")
	ravi.Press("हिन्दी")
	ravi.Reads("Voices in हिन्दी")
	ravi.Press("Asha")
	ravi.Reads("Warm guide")
	ravi.Press("Favourite")
	if m := ravi.Sees(); !strings.Contains(m.Buttons[2].Text, "★") {
		t.Errorf("not a favourite: %+v", m.Buttons)
	}
	ravi.Press("Listen")
	if m := ravi.Hears(); string(m.Sound) != "[lib-asha]" {
		t.Errorf("sample: %+v", m)
	}
	ravi.Press("Use this voice")
	ravi.Reads("Asha") // The sample itself has no text, so this is a new message.
	ravi.Press("Say my last words")
	ravi.Hears()
	ravi.Say("नमस्ते")
	ravi.Hears()
	if got := w.provider.LastLanguage(); got != "hi" {
		t.Errorf("Hindi words were spoken in %s", got)
	}
	ravi.Press("Feeling")
	ravi.Reads("only work with English")

	// A voice of their own.
	ravi.Press("Home")
	ravi.Press("Copy a voice")
	ravi.Reads("Step 1 of 4")
	ravi.Say("Is it working?")
	ravi.Reads("I need a voice message")
	ravi.Talk(4)
	ravi.Reads("That was 4 seconds. I need between 10 and 60")
	ravi.Talk(20)
	ravi.Reads("Step 2 of 4")
	ravi.Press("English")
	ravi.Reads("Step 3 of 4")
	ravi.Press("Someone who said yes")
	ravi.Say("Meera")
	ravi.Reads("This is Meera's voice")
	ravi.Reads(core.ConsentStatement) // Exactly the words we record.
	ravi.Press("I agree")
	ravi.Reads("Step 4 of 4")
	ravi.Press("Meera's voice")
	ravi.Reads("Meera's voice</b> is ready")
	if n := w.number("SELECT count(*) FROM voice_consents WHERE speaker = 'other_with_permission' AND speaker_name = 'Meera' AND accepted_via = 'telegram'"); n != 1 {
		t.Errorf("%d consents were recorded", n)
	}
	ravi.Say("This is my friend")
	ravi.Reads("Meera's voice")
	ravi.Press("Home")
	ravi.Reads("Voice: Meera's voice")

	ravi.Say("/voices")
	ravi.Press("Yours")
	ravi.Press("Meera's voice")
	ravi.Press("Rename")
	ravi.Say("Best friend")
	ravi.Reads("<b>Best friend</b>")
	ravi.Press("Delete")
	ravi.Press("Yes, delete")
	ravi.Reads("deleted")
	ravi.Say("Who speaks now?")
	ravi.Hears()

	w.balanced(workspace)
	if logs.Len() > 0 {
		t.Errorf("the bot had problems: %s", logs)
	}
}

func TestRecordingsScriptsAndHistoryInTheBot(t *testing.T) {
	w := newWorld(t)
	w.work()
	b, telegram, logs := w.bot()
	asha := telegram.Person(b, 8, "Asha", "hi")
	asha.Say("/start " + w.code("creator", 30)) // A link with the code inside.
	asha.Reads("प्लान चालू हो गया! आपके पास 1,50,000 क्रेडिट")

	asha.Talk(12)
	asha.Reads("12 क्रेडिट")
	asha.Press("English में लिखिए")
	asha.Reads("Heard in en.")
	asha.Press("बोलकर सुनाइए")
	if m := asha.Hears(); string(m.Sound) != "[Heard in en.]" {
		t.Errorf("read aloud: %+v", m)
	}
	asha.Talk(5) // Too short to copy.
	for _, button := range asha.Sees().Buttons {
		if strings.Contains(button.Text, "सीखिए") {
			t.Error("a short recording was offered as a voice")
		}
	}
	asha.Talk(15)
	asha.Press("यह आवाज़ सीखिए")
	asha.Reads("कदम 2 / 4")
	asha.Press("रद्द कीजिए")

	long := strings.Repeat("A long story. ", 60)
	asha.Say(long)
	asha.Reads("<b>839</b>") // Telegram does not trim, and we count without the last space.
	asha.Press("हाँ, बोलिए")
	if m := asha.Hears(); string(m.Sound) != "["+strings.TrimSpace(long)+"]" {
		t.Errorf("long text: %q", m.Text)
	}

	asha.Send("story.txt", "text/plain", []byte("\ufeff"+strings.Repeat("Once upon a time. ", 300)))
	asha.Reads("5,399")
	asha.Press("हाँ, बोलिए")
	if m := asha.Sees(); m.Kind != "audio" || !strings.Contains(m.Text, "5,399") {
		t.Errorf("story: %+v", m)
	}
	asha.Send("photo.txt", "text/plain", []byte{0xff, 0xd8, 0})
	asha.Reads("यह फ़ाइल नहीं पढ़ पा रही")

	asha.Say("/history")
	asha.Press("Heard in en.")
	asha.Press("हटाइए")
	asha.Reads("हटा दिया")
	asha.Press("वापस लाइए")
	asha.Reads("Heard in en.")
	asha.Press("वापस")
	asha.Press("A long story.")
	asha.Press("चलाइए")
	asha.Hears()

	for i := range 8 {
		asha.Say(strings.Repeat("x", i+1))
	}
	asha.Say("/history")
	asha.Press("और पुराने")
	asha.Press("सबसे नए")

	asha.Say("/language")
	asha.Press("English")
	asha.Reads("Hi Asha! <b>Send me any words")
	asha.Say("/help")
	asha.Press("Change the voice")
	asha.Press("Try it now")
	asha.Reads("Voices in English")
	asha.Press("Search")
	asha.Say("DEEP")
	asha.Reads("Dev") // Found in what is written about the voice.
	asha.Press("Search")
	asha.Say("zebra")
	asha.Reads("Nothing here")
	asha.Press("Search")
	asha.Say("warm हिन्दी")
	asha.Reads("Voices for “warm हिन्दी”")
	asha.Press("Asha")

	w.balanced(w.place(8))
	if logs.Len() > 0 {
		t.Errorf("the bot had problems: %s", logs)
	}
}

func TestTheBotWhenThingsGoWrong(t *testing.T) {
	w := newWorld(t)
	b, telegram, _ := w.bot()
	ravi := telegram.Person(b, 9, "Ravi", "en")
	ravi.Say("/start " + w.code("starter", 30))
	workspace := w.place(9)

	// Telegram sends an update again when it is not sure that we saw it.
	again := map[string]any{"update_id": 5, "message": map[string]any{"message_id": 50, "date": 1, "text": "Once", "chat": map[string]any{"id": 9, "type": "private"}, "from": map[string]any{"id": 9, "first_name": "Ravi"}}}
	ravi.Update(again)
	ravi.Update(again)
	if said := w.provider.Said(); len(said) != 1 {
		t.Errorf("said %v", said)
	}

	w.provider.FailNext(500, 500)
	ravi.Say("Nobody hears this")
	ravi.Reads("I lost my voice")
	if left := w.left(workspace); left != 39_996 {
		t.Errorf("a failure cost credits: %d left", left)
	}
	telegram.Refuse("sendVoice", "VOICE_MESSAGES_FORBIDDEN")
	ravi.Say("As a file")
	if m := ravi.Sees(); m.Kind != "audio" {
		t.Errorf("someone who switched voice messages off got %+v", m)
	}
	telegram.Refuse("sendVoice", "")

	w.sql("UPDATE credit_balances SET available = 3 WHERE 'ws_' || workspace_id = $1", workspace)
	ravi.Say("Too many letters")
	ravi.Reads("This needs 16 credits and you have 3. New ones come on")
	w.sql("UPDATE credit_balances SET available = 40000 WHERE 'ws_' || workspace_id = $1", workspace)

	// Starting something while a voice is still being made.
	w.provider.Slow(time.Second)
	ravi.Hurry = true
	ravi.Say("Slow words")
	time.Sleep(200 * time.Millisecond)
	ravi.Hurry = false
	ravi.Say("/clone")
	ravi.Hears()
	ravi.Talk(20)
	ravi.Reads("Step 2 of 4")
	ravi.Press("Cancel")
	w.provider.Slow(0)

	// Waiting too long, and buttons from a task that is over.
	ravi.Say("/clone")
	ravi.Talk(20)
	ravi.Press("English")
	old := ravi.Sees()
	ravi.Press("Cancel")
	ravi.PressOld(old, "whose:me")
	ravi.Reads("Let's start again")
	ravi.PressOld(old, "agree")
	ravi.PressOld(old, "named")
	if w.provider.Cloned != 0 {
		t.Error("a voice was copied without its questions being answered")
	}
	ravi.Press("Copy a voice")
	w.sql(`UPDATE telegram_accounts SET settings = jsonb_set(settings, '{until}', '"2020-01-01T00:00:00Z"')`)
	before := len(w.provider.Said())
	ravi.Say("My name")
	ravi.Reads("a while ago")
	if len(w.provider.Said()) != before {
		t.Error("an answer that came too late was read out and charged")
	}

	// A voice that has gone.
	ravi.Say("/voices")
	ravi.Press("Dev")
	ravi.Press("Use this voice")
	w.sql("UPDATE voices SET deleted_at = now(), status = 'deleted' WHERE name = 'Dev'")
	ravi.Say("Hello")
	ravi.Reads("isn't here any more")

	// A plan that has ended closes every button.
	ravi.Say("/voices")
	list := ravi.Sees()
	w.sql("UPDATE subscriptions SET current_period_end = now(), access_until = now()")
	ravi.PressOld(list, "list:m..0")
	ravi.Reads("Pick a plan or type your code")
	for _, data := range []string{"clone", "past", "say:AAAAAAAAAAAAAAAAAAAAAA", "write:hi", "stop", "nonsense", ""} {
		ravi.PressOld(list, data)
		ravi.Reads("Pick a plan or type your code")
	}

	w.sql("UPDATE workspaces SET status = 'suspended' WHERE 'ws_' || id = $1", workspace)
	ravi.Say("Hello?")
	ravi.Reads("paused")
}

// Whoever signs in on the website with Telegram has the same voices and credits in the bot.
func TestTheBotAndTheWebsiteShareOneAccount(t *testing.T) {
	w := newWorld(t)
	b, telegram, _ := w.bot()
	meera := telegram.Person(b, 21, "Meera", "en")
	meera.Say("/start " + w.code("starter", 30))
	if n := w.number("SELECT count(*) FROM workspaces"); n != 1 {
		t.Errorf("%d workspaces for one person", n)
	}
	var visit Visit
	w.get(w.send("POST", "/internal/telegram/visit", "internal", map[string]any{"telegram_id": 21, "name": ""}), 200, &visit)
	if visit.WorkspaceID != w.place(21) || visit.Credits != 40_000 || visit.Plan.ID != "starter" {
		t.Errorf("visit: %+v", visit)
	}
	w.want(w.send("POST", "/internal/telegram/visit", "wrong", map[string]any{"telegram_id": 21, "name": ""}), 401, "invalid_key")
}

// star is someone in the bot who may pay with Stars, and the bill for a plan.
func (w *world) star(p *bottest.Person, telegram *bottest.Server) (bill func(plan string) string) {
	w.t.Helper()
	p.Say("/start")
	if r := w.send("PUT", "/admin/workspaces/"+w.place(p.ID)+"/tester", "admin", map[string]any{"tester": true}); r.status != 204 {
		w.t.Fatalf("tester: %d", r.status)
	}
	return func(plan string) string {
		w.t.Helper()
		p.Say("/plan")
		p.Press(plan + " ⭐")
		p.Reads("every 30 days")
		made := telegram.Calls("createInvoiceLink")
		last := made[len(made)-1].Values
		if last["currency"] != "XTR" || last["subscription_period"] != "2592000" {
			w.t.Errorf("bill: %v", last)
		}
		return last["payload"]
	}
}

func TestPayingWithStars(t *testing.T) {
	w := newWorld(t)
	b, telegram, _ := w.bot()
	ravi := telegram.Person(b, 7, "Ravi", "en")
	stranger := telegram.Person(b, 8, "Stranger", "en")
	stranger.Say("/plan")
	stranger.Reads("aren't on sale here yet")
	for _, button := range stranger.Sees().Buttons {
		if strings.Contains(button.Text, "⭐ 4") {
			t.Error("a plan is offered before sales begin")
		}
	}
	bill := w.star(ravi, telegram)
	workspace := w.place(7)

	starter := bill("Starter")
	if again := bill("Starter"); again != starter {
		t.Error("opening the same bill twice made two")
	}
	if no := stranger.Pay(starter, 430, "c0"); !strings.Contains(no, "too old") {
		t.Errorf("a stranger could pay someone else's bill: %q", no)
	}
	if no := ravi.Pay(starter, 1, "c0"); no == "" {
		t.Error("a bill was paid with the wrong amount")
	}
	if no := ravi.Pay("made up", 430, "c0"); no == "" {
		t.Error("a bill that never existed was paid")
	}
	if no := ravi.Pay(starter, 430, "c1"); no != "" {
		t.Fatalf("could not pay: %s", no)
	}
	ravi.Reads("<b>Starter</b> plan is open! You have 40,000 credits")
	if left := w.left(workspace); left != 40_000 {
		t.Errorf("%d credits", left)
	}
	ravi.Paid(starter, 430, "c1", true) // Telegram tells us again.
	if left := w.left(workspace); left != 40_000 {
		t.Errorf("one payment counted twice: %d", left)
	}
	if n := len(telegram.Calls("refundStarPayment")); n != 0 {
		t.Errorf("%d refunds for a good payment", n)
	}
	if no := ravi.Pay(starter, 430, "c2"); no == "" {
		t.Error("the same bill was paid twice")
	}
	ravi.Paid(starter, 430, "c2", true) // Both at the same moment, so the check could not see it.
	ravi.Reads("sent your Stars back")
	if refunds := telegram.Calls("refundStarPayment"); len(refunds) != 1 || refunds[0].Values["telegram_payment_charge_id"] != "c2" {
		t.Errorf("refunds: %+v", refunds)
	}
	if left := w.left(workspace); left != 40_000 {
		t.Errorf("a returned payment changed the credits: %d", left)
	}

	// A new month: what was left goes, and new credits come.
	ravi.Say("Some words")
	ravi.Hears()
	ravi.Paid(starter, 430, "c3", false)
	ravi.Reads("new month. You have 40,000 credits")

	// Stopping, from the bot and from Telegram's own settings.
	ravi.Say("/plan")
	ravi.Reads("New credits come on")
	ravi.Press("Stop renewing")
	ravi.Press("Yes, stop it")
	ravi.Reads("Ends on")
	edits := telegram.Calls("editUserStarSubscription")
	if last := edits[len(edits)-1].Values; last["telegram_payment_charge_id"] != "c1" || last["is_canceled"] != "true" {
		t.Errorf("stop: %+v", last)
	}
	ravi.Press("Keep my plan going")
	ravi.Reads("New credits come on")
	change := func(state string) int {
		return ravi.Update(map[string]any{"subscription": map[string]any{"user": map[string]any{"id": 7, "first_name": "Ravi"}, "invoice_payload": starter, "state": state}})
	}
	change("canceled")
	if !w.starShop(workspace).Current.Cancelled {
		t.Error("stopping in Telegram's settings was not noticed")
	}
	change("active")
	change("failed")
	ravi.Reads("weren't enough Stars")
	if w.starShop(workspace).Current.Cancelled {
		t.Error("restarting was not noticed")
	}

	// A bigger plan: credits move along, and the old one stops renewing at Telegram.
	ravi.Say("Four")
	creator := bill("Creator")
	telegram.Refuse("editUserStarSubscription", "")
	if no := ravi.Pay(creator, 1290, "d1"); no != "" {
		t.Fatalf("could not change plan: %s", no)
	}
	ravi.Reads("<b>Creator</b> plan is open! You have 1,89,996 credits")
	edits = telegram.Calls("editUserStarSubscription")
	if last := edits[len(edits)-1].Values; last["telegram_payment_charge_id"] != "c1" || last["is_canceled"] != "true" {
		t.Errorf("the old plan goes on: %+v", last)
	}
	ravi.Paid(starter, 430, "c4", false) // It renewed just before that.
	ravi.Reads("sent your Stars back")
	if left := w.left(workspace); left != 189_996 {
		t.Errorf("%d credits", left)
	}

	// The website shows it, but cannot sell over it.
	now := w.billing(workspace, "")
	if now.Current == nil || !now.Current.Stars || now.Current.Paid || len(now.Payments) != 0 {
		t.Errorf("on the website: %+v %+v", now.Current, now.Payments)
	}
	w.want(w.checkout(workspace, "studio"), 409, "already_subscribed")

	// A tester takes their real Stars back.
	ravi.Say("/plan")
	ravi.Press("Take back this test payment")
	ravi.Reads("on their way back")
	if w.starShop(workspace).Current != nil {
		t.Error("a refunded plan stayed open")
	}
	ravi.Say("Hello")
	ravi.Reads("Pick a plan or type your code")
	w.balanced(workspace)
}

func (w *world) starShop(workspace string) (s StarShop) {
	w.t.Helper()
	w.get(w.send("GET", "/internal/workspaces/"+workspace+"/stars", "internal", nil), 200, &s)
	return s
}

func TestStarsAndOtherWaysToPay(t *testing.T) {
	w := newWorld(t)
	b, telegram, _ := w.bot()
	ravi := telegram.Person(b, 7, "Ravi", "en")
	bill := w.star(ravi, telegram)
	workspace := w.place(7)

	// From an access code to a paid plan: nothing is lost.
	ravi.Say(w.code("starter", 30))
	if no := ravi.Pay(bill("Starter"), 430, "a1"); no != "" {
		t.Fatal(no)
	}
	if left := w.left(workspace); left != 80_000 {
		t.Errorf("%d credits after a code and a payment", left)
	}
	ravi.Say("/start " + w.code("studio", 30))
	ravi.Reads("You already have a plan. Keep your code")

	// When Stars stop coming, the plan closes a day after the month.
	w.sql("UPDATE subscriptions SET paid_until = now() - interval '2 days', current_period_end = now() - interval '1 day' WHERE status = 'active'")
	w.upkeep()
	ravi.Say("Hello")
	ravi.Reads("Pick a plan or type your code")

	// Someone who pays on the website is not offered Stars as well.
	w.buy(workspace, "creator")
	ravi.Say("/plan")
	ravi.Reads("on the Vocabbia website")
	if r := w.send("POST", "/internal/workspaces/"+workspace+"/stars", "internal", map[string]any{"plan": "studio"}); r.code() != "already_subscribed" {
		t.Errorf("Stars were offered over a website plan: %s", r.body)
	}
	w.billing(workspace, "cancel")
	if no := ravi.Pay(bill("Studio"), 3850, "b1"); no != "" {
		t.Errorf("could not move to Stars after cancelling: %s", no)
	}
	if now := w.starShop(workspace).Current; now == nil || now.Plan != "studio" || time.Until(now.Until) < 29*24*time.Hour {
		t.Errorf("now: %+v", now)
	}
	w.balanced(workspace)
}
