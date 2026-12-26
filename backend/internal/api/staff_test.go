package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/telegram"
)

// told is what the pretend Telegram was asked to say.
type told struct {
	sync.Mutex
	texts []string
}

func (t *told) all() string {
	t.Lock()
	defer t.Unlock()
	all := strings.Join(t.texts, "\n---\n")
	t.texts = nil
	return all
}

// fakeStars is a Telegram that agrees to everything about the right person, 77.
func fakeStars(t *testing.T, heard *told) *telegram.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			User   int64  `json:"user_id"`
			Charge string `json:"telegram_payment_charge_id"`
			Chat   int64  `json:"chat_id"`
			Text   string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Chat == 77 && strings.HasSuffix(r.URL.Path, "/sendMessage") {
			heard.Lock()
			heard.texts = append(heard.texts, in.Text)
			heard.Unlock()
			_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
			return
		}
		if in.User != 77 || in.Charge == "" || !strings.HasPrefix(r.URL.Path, "/bottoken/") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"ok":false,"description":"Bad Request: CHARGE_NOT_FOUND"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	t.Cleanup(server.Close)
	return telegram.New("token", server.URL)
}

// boss is someone signed in who may do everything in the admin panel.
func (w *world) boss(email, role string) (session string) {
	w.t.Helper()
	session = w.signIn(email)
	if r := w.send("PUT", "/admin/workspaces/"+w.who(session).WorkspaceID+"/role", "admin", map[string]any{"role": role}); r.status != 204 {
		w.t.Fatalf("role: %d %s", r.status, r.body)
	}
	return session
}

func (w *world) done(r reply) {
	w.t.Helper()
	if r.status != 204 {
		w.t.Errorf("got %d: %s", r.status, r.body)
	}
}

func (w *world) dossier(boss, workspace string) (d Dossier) {
	w.t.Helper()
	w.get(w.as(boss, "GET", "/internal/staff/customers/"+workspace, nil), 200, &d)
	return d
}

func TestOnlyTheTeamGetsIn(t *testing.T) {
	w := newWorld(t)
	customer, boss, helper := w.signIn("c@example.com"), w.boss("boss@example.com", "admin"), w.boss("help@example.com", "support")
	place := w.who(customer).WorkspaceID
	if w.who(customer).Staff != "" || w.who(boss).Staff != "admin" || w.who(helper).Staff != "support" {
		t.Error("the website cannot tell who is on the team")
	}
	_, key := w.customer("creator")
	for _, path := range []string{"overview", "provider", "customers", "customers/" + place, "payments", "activity", "team", "access-codes"} {
		path = "/internal/staff/" + path
		w.want(w.as(customer, "GET", path, nil), 404, "not_found") // As if it were not there.
		w.want(w.as("", "GET", path, nil), 404, "not_found")
		w.want(w.send("GET", path, key, nil, "X-Session", boss), 401, "invalid_key")
		w.want(w.send("GET", path, "admin", nil, "X-Session", boss), 401, "invalid_key")
		for _, staff := range []string{boss, helper} {
			if r := w.as(staff, "GET", path, nil); r.status != 200 {
				t.Errorf("%s: %d %s", path, r.status, r.body)
			}
		}
	}

	// Support looks, and changes nothing.
	reason, id := map[string]any{"reason": "because", "on": true, "role": "admin", "plan": "studio", "days": 1, "credits": 5, "key": uuid.NewString(), "amount": 1}, "/internal/staff/customers/"+place
	for _, do := range [][2]string{
		{"PUT", id + "/suspended"}, {"POST", id + "/credits"}, {"POST", id + "/plan"}, {"POST", id + "/plan/end"}, {"PUT", id + "/tester"}, {"PUT", id + "/role"},
		{"POST", id + "/voices/voice_" + uuid.NewString() + "/remove"}, {"POST", "/internal/staff/payments/pay_" + uuid.NewString() + "/refund"}, {"POST", "/internal/staff/access-codes"},
	} {
		w.want(w.as(helper, do[0], do[1], reason), 403, "missing_scope")
		w.want(w.as(customer, do[0], do[1], reason), 404, "not_found")
	}

	// There is always an admin.
	own := "/internal/staff/customers/" + w.who(boss).WorkspaceID
	w.want(w.as(boss, "PUT", own+"/role", map[string]any{"role": "support"}), 409, "too_late")
	w.want(w.as(boss, "PUT", own+"/suspended", map[string]any{"on": true, "reason": "oops"}), 409, "too_late")
	w.done(w.as(boss, "PUT", "/internal/staff/customers/"+w.who(helper).WorkspaceID+"/role", map[string]any{"role": "admin"}))
	w.done(w.as(helper, "PUT", own+"/role", map[string]any{"role": "customer"}))
	w.want(w.as(boss, "GET", "/internal/staff/overview", nil), 404, "not_found") // At once, without signing out.
}

func TestLookingAfterACustomer(t *testing.T) {
	w := newWorld(t)
	boss, session := w.boss("boss@example.com", "admin"), w.signIn("meera@example.com")
	workspace := w.who(session).WorkspaceID
	at := "/internal/staff/customers/" + workspace
	give := func(credits int, key string) reply {
		return w.as(boss, "POST", at+"/credits", map[string]any{"credits": credits, "reason": "a slow day", "key": key})
	}
	key := uuid.NewString()
	w.want(give(500, key), 402, "no_active_plan")

	w.done(w.as(boss, "POST", at+"/plan", map[string]any{"plan": "creator", "days": 60, "reason": "a friend"}))
	w.has(session, "creator", 150_000)
	w.want(w.as(boss, "POST", at+"/plan", map[string]any{"plan": "studio", "days": 60, "reason": "again"}), 409, "already_subscribed")

	w.done(give(500, key))
	w.want(give(500, key), 409, "too_late") // Pressing twice gives once.
	w.want(give(-200_000, uuid.NewString()), 402, "not_enough_credits")
	w.done(give(-100, uuid.NewString()))
	w.has(session, "creator", 150_400)
	w.balanced(workspace)

	if r := w.as(session, "POST", "/v1/speech", map[string]any{"voice_id": w.voiceAs(session, "asha"), "text": "a secret"}); r.status != 200 {
		t.Fatalf("speech: %d %s", r.status, r.body)
	}
	r := w.as(boss, "GET", at, nil)
	if strings.Contains(string(r.body), "secret") {
		t.Error("the team can read what a customer said")
	}
	d := w.dossier(boss, workspace)
	if len(d.Work) != 1 || *d.Work[0].Credits != 8 || d.Totals.Characters != 8 || len(d.Moves) != 3 || len(d.Notes) != 3 || d.Notes[0].Actor != "boss" || d.Email != "meera@example.com" {
		t.Errorf("dossier: %+v", d)
	}

	w.done(w.as(boss, "PUT", at+"/suspended", map[string]any{"on": true, "reason": "misuse"}))
	w.want(w.as(session, "GET", "/v1/me", nil), 403, "workspace_suspended")
	w.done(w.as(boss, "PUT", at+"/suspended", map[string]any{"on": false, "reason": "a mistake"}))
	w.done(w.as(boss, "POST", at+"/plan/end", map[string]any{"reason": "asked to"}))
	w.has(session, "", 0)

	for query, found := range map[string]int{
		"": 2, "?search=MEERA": 1, "?search=" + workspace: 1, "?search=nobody": 0, "?state=none": 2, "?state=code": 0, "?limit=1": 1, "?plan=creator": 0, "?state=suspended": 0,
	} {
		var page list[Customer]
		w.get(w.as(boss, "GET", "/internal/staff/customers"+query, nil), 200, &page)
		if len(page.Items) != found || (page.NextCursor != "") != (query == "?limit=1") {
			t.Errorf("%s: %d found, next %q", query, len(page.Items), page.NextCursor)
		}
	}
	w.want(w.as(boss, "GET", "/internal/staff/customers/ws_"+uuid.NewString(), nil), 404, "not_found")
}

func TestReturningMoneyFromThePanel(t *testing.T) {
	w := newWorld(t)
	boss := w.boss("boss@example.com", "admin")
	session, workspace := w.buyer("a@example.com")
	subscription, reference := w.buy(workspace, "creator")
	var page list[Money]
	w.get(w.as(boss, "GET", "/internal/staff/payments?search="+reference, nil), 200, &page)
	if len(page.Items) != 1 || !page.Items[0].Test || !page.Items[0].Current || page.Items[0].Plan != "creator" {
		t.Fatalf("payments: %+v", page.Items)
	}
	back := func(amount int, key string) reply {
		return w.as(boss, "POST", "/internal/staff/payments/"+page.Items[0].ID+"/refund", map[string]any{"amount": amount, "reason": "asked to", "key": key})
	}
	key := uuid.NewString()
	w.want(back(149_901, key), 409, "too_late")
	w.till.Break(true)
	w.want(back(50_000, key), 503, "provider_unavailable")
	w.till.Break(false)
	if d := w.dossier(boss, workspace); d.Payments[0].Refunded != 0 || len(d.Notes) != 1 { // Only the tester note.
		t.Errorf("a refund that failed was written down: %+v", d.Notes)
	}
	w.done(back(50_000, key))
	w.done(back(50_000, key)) // Pressed twice: money goes back once.
	w.has(session, "creator", 150_000)
	if d := w.dossier(boss, workspace); d.Payments[0].Refunded != 50_000 {
		t.Errorf("refunded %d", d.Payments[0].Refunded)
	}
	w.done(back(99_900, uuid.NewString()))
	w.has(session, "", 0)
	if s := w.till.Status(subscription); s != "cancelled" {
		t.Errorf("a refunded plan would charge again: %s", s)
	}
	w.want(back(1, uuid.NewString()), 409, "too_late")

	w.buy(workspace, "starter")
	w.done(w.as(boss, "POST", "/internal/staff/customers/"+workspace+"/plan/end", map[string]any{"reason": "asked to"}))
	if d := w.dossier(boss, workspace); !d.Cancelled || d.Plan != "starter" {
		t.Errorf("a paid month must go on: %+v", d.Customer)
	}
}

func TestReturningStarsFromThePanel(t *testing.T) {
	w := newWorld(t)
	boss := w.boss("boss@example.com", "admin")
	var visit Visit
	w.get(w.send("POST", "/internal/telegram/visit", "internal", map[string]any{"telegram_id": 77, "name": "Star"}), 200, &visit)
	workspace := visit.WorkspaceID
	w.done(w.send("PUT", "/admin/workspaces/"+workspace+"/tester", "admin", map[string]any{"tester": true}))
	pay := func(charge string) {
		t.Helper()
		var made struct{ Bill string }
		w.get(w.send("POST", "/internal/workspaces/"+workspace+"/stars", "internal", map[string]any{"plan": "starter"}), 201, &made)
		if r := w.send("POST", "/internal/stars/paid", "internal", map[string]any{"telegram_id": 77, "bill": made.Bill, "charge": charge, "amount": 430, "first": true}); r.status != 200 {
			t.Fatalf("paid: %d %s", r.status, r.body)
		}
	}
	pay("charge-1")
	d := w.dossier(boss, workspace)
	if d.Provider != "telegram_stars" || len(d.Payments) != 1 || d.Payments[0].Currency != "XTR" || d.Telegram != "77" {
		t.Fatalf("dossier: %+v", d)
	}
	refund := "/internal/staff/payments/" + d.Payments[0].ID + "/refund"
	w.want(w.as(boss, "POST", refund, map[string]any{"amount": 100, "reason": "part", "key": uuid.NewString()}), 400, "invalid_request")
	w.done(w.as(boss, "POST", refund, map[string]any{"amount": 430, "reason": "all of it", "key": uuid.NewString()}))
	if d = w.dossier(boss, workspace); d.Plan != "" || d.Payments[0].Refunded != 430 {
		t.Errorf("after the refund: %+v", d)
	}
	pay("charge-2")
	w.done(w.as(boss, "POST", "/internal/staff/customers/"+workspace+"/plan/end", map[string]any{"reason": "asked to"}))
	if d = w.dossier(boss, workspace); d.Plan != "starter" || !d.Cancelled {
		t.Errorf("a paid month must go on: %+v", d.Customer)
	}
	w.want(w.as(boss, "PUT", "/internal/staff/customers/"+workspace+"/role", map[string]any{"role": "admin"}), 404, "not_found") // Never signed in on the website.
}

func TestTheOverviewAddsUp(t *testing.T) {
	w := newWorld(t)
	boss := w.boss("boss@example.com", "admin")
	for _, email := range []string{"a@example.com", "b@example.com"} {
		_, workspace := w.buyer(email)
		w.buy(workspace, "creator")
	}
	session := w.person("c@example.com", "starter")
	if r := w.as(session, "POST", "/v1/speech", map[string]any{"voice_id": w.voiceAs(session, "asha"), "text": "hello"}); r.status != 200 {
		t.Fatal(r.status)
	}
	var o Overview
	w.get(w.as(boss, "GET", "/internal/staff/overview", nil), 200, &o)
	if !o.Test || len(o.Monthly) != 1 || o.Monthly[0] != (Income{"razorpay", "creator", 2, 299_800}) || len(o.In) != 1 || o.In[0].Amount != 299_800 ||
		o.Everyone != 4 || o.New != 4 || o.OnCodes != 1 || o.Sold != 340_000 || o.ForSale != 1_100_000 || o.Jobs != 1 || o.Failed != 0 || len(o.Usage) != 1 || o.Usage[0].Credits != 5 {
		t.Errorf("overview: %+v", o)
	}
	var p ProviderUse
	w.get(w.as(boss, "GET", "/internal/staff/provider?days=7", nil), 200, &p)
	if !p.On || p.Left != 900_000 || len(p.Days) != 1 || p.Days[0].Credits != 120 {
		t.Errorf("provider: %+v", p)
	}
	w.provider.FailNext(401)
	w.want(w.as(boss, "GET", "/internal/staff/provider", nil), 503, "provider_unavailable")
}

func TestCodesFromThePanel(t *testing.T) {
	w := newWorld(t)
	boss := w.boss("boss@example.com", "admin")
	var made struct{ ID, Code string }
	w.get(w.as(boss, "POST", "/internal/staff/access-codes", map[string]any{"plan": "studio", "days": 7, "note": "Ravi"}), 201, &made)
	workspace := w.workspace()
	w.done(w.redeem(workspace, made.Code))
	w.want(w.as(boss, "DELETE", "/internal/staff/access-codes/"+made.ID, nil), 409, "too_late")
	var codes list[AccessCode]
	w.get(w.as(boss, "GET", "/internal/staff/access-codes", nil), 200, &codes)
	if len(codes.Items) != 1 || codes.Items[0].Redeemer != "Test" || codes.Items[0].RedeemedBy != workspace {
		t.Errorf("codes: %+v", codes.Items)
	}
	var notes list[Note]
	w.get(w.as(boss, "GET", "/internal/staff/activity?limit=1", nil), 200, &notes)
	if len(notes.Items) != 1 || notes.Items[0].Action != "code.made" || strings.Contains(string(notes.Items[0].Details), made.Code) || notes.NextCursor == "" {
		t.Errorf("activity: %+v", notes)
	}
	w.get(w.as(boss, "GET", "/internal/staff/activity?cursor="+notes.NextCursor, nil), 200, &notes)
	if len(notes.Items) != 1 || notes.Items[0].Actor != core.Boss.Name {
		t.Errorf("activity: %+v", notes.Items)
	}
}

func (w *world) voiceAs(session, name string) string {
	w.t.Helper()
	var page list[Voice]
	w.get(w.as(session, "GET", "/v1/voices?search="+name, nil), 200, &page)
	return page.Items[0].ID
}

func TestTakingDownAVoice(t *testing.T) {
	w := newWorld(t)
	boss := w.boss("boss@example.com", "admin")
	workspace, key := w.customer("creator")
	voice := w.clone(key, "Mine")
	d := w.dossier(boss, workspace)
	if len(d.Voices) != 1 || d.Voices[0].AgreedAt == nil || d.Keys != 1 {
		t.Fatalf("dossier: %+v", d)
	}
	w.done(w.as(boss, "POST", "/internal/staff/customers/"+workspace+"/voices/"+voice+"/remove", map[string]any{"reason": "not their voice"}))
	w.want(w.send("GET", "/v1/voices/"+voice, key, nil), 404, "not_found")
}
