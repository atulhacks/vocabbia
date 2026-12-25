package api

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/razorpay/razorpaytest"
)

// buyer is someone signed in who may buy with test money.
func (w *world) buyer(email string) (session, workspace string) {
	w.t.Helper()
	session = w.signIn(email)
	workspace = w.who(session).WorkspaceID
	if r := w.send("PUT", "/admin/workspaces/"+workspace+"/tester", "admin", map[string]any{"tester": true}); r.status != 204 {
		w.t.Fatalf("tester: %d %s", r.status, r.body)
	}
	return session, workspace
}

func (w *world) checkout(workspace, plan string) reply {
	w.t.Helper()
	return w.send("POST", "/internal/workspaces/"+workspace+"/checkout", "internal", map[string]any{"plan": plan})
}

func (w *world) choose(workspace, plan string) (subscription string) {
	w.t.Helper()
	var made struct {
		ID string `json:"subscription_id"`
	}
	w.get(w.checkout(workspace, plan), 201, &made)
	return made.ID
}

func (w *world) billing(workspace, do string) (b Billing) {
	w.t.Helper()
	if do == "" {
		w.get(w.send("GET", "/internal/workspaces/"+workspace+"/billing", "internal", nil), 200, &b)
	} else {
		w.get(w.send("POST", "/internal/workspaces/"+workspace+"/billing/"+do, "internal", nil), 200, &b)
	}
	return b
}

func (w *world) buy(workspace, plan string) (subscription, payment string) {
	w.t.Helper()
	subscription = w.choose(workspace, plan)
	payment = w.till.Pay(subscription, time.Now())
	w.billing(workspace, "refresh")
	return subscription, payment
}

func (w *world) notice(event, subscription, payment, id string) int {
	w.t.Helper()
	raw, signature := razorpaytest.Notice(event, subscription, payment)
	return w.post(raw, signature, id)
}

func (w *world) post(raw []byte, signature, id string) int {
	w.t.Helper()
	request, _ := http.NewRequestWithContext(w.t.Context(), "POST", w.url+"/webhooks/razorpay", bytes.NewReader(raw))
	request.Header.Set("X-Razorpay-Signature", signature)
	request.Header.Set("X-Razorpay-Event-Id", id)
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		w.t.Fatal(err)
	}
	_ = answer.Body.Close()
	return answer.StatusCode
}

// upkeep does what the worker does every minute, as if the last check was long ago.
func (w *world) upkeep() {
	w.t.Helper()
	w.sql("UPDATE subscriptions SET checked_at = checked_at - interval '2 days' WHERE checked_at IS NOT NULL")
	if err := w.rules.Upkeep(w.t.Context()); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) sql(query string, args ...any) {
	w.t.Helper()
	if _, err := w.pool.Exec(w.t.Context(), query, args...); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) number(query string, args ...any) (n int64) {
	w.t.Helper()
	if err := w.pool.QueryRow(w.t.Context(), query, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// has checks the plan and credits someone sees. An empty plan means everything is closed.
func (w *world) has(session, plan string, credits int64) {
	w.t.Helper()
	var me Me
	w.get(w.as(session, "GET", "/v1/me", nil), 200, &me)
	got := ""
	if me.Plan != nil {
		got = me.Plan.ID
	}
	if got != plan || me.Credits.Available != credits {
		w.t.Errorf("has %q with %d credits, want %q with %d", got, me.Credits.Available, plan, credits)
	}
	if w.who(session).Active != (plan != "") {
		w.t.Errorf("the studio is open: %v, with plan %q", plan == "", plan)
	}
}

func TestBuyingAPlan(t *testing.T) {
	w := newWorld(t)
	stranger := w.signIn("stranger@example.com")
	w.want(w.checkout(w.who(stranger).WorkspaceID, "studio"), 503, "not_available_yet") // Test cards are public.
	if w.billing(w.who(stranger).WorkspaceID, "").Open {
		t.Error("plans are open to a stranger while payments are a test")
	}

	session, workspace := w.buyer("meera@example.com")
	b := w.billing(workspace, "")
	if !b.Open || !b.Test || b.KeyID != "rzp_test_us" || len(b.Plans) != 3 || b.Plans[1].Price != 149900 || !b.Plans[1].Room || b.Current != nil {
		t.Fatalf("billing: %+v", b)
	}
	w.want(w.checkout(workspace, "gold"), 404, "not_found")

	var ids [6]string // Pressing Buy again and again, or in two tabs, is one purchase.
	var group sync.WaitGroup
	for i := range ids {
		group.Go(func() { ids[i] = w.choose(workspace, "creator") })
	}
	group.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("different purchases: %v", ids)
		}
	}
	w.billing(workspace, "refresh")
	w.has(session, "", 0) // Not paid yet.
	if w.who(session).Returning {
		t.Error("looking at the checkout made someone a returning customer")
	}

	w.till.Pay(ids[0], time.Now())
	w.work()
	for i := range 6 { // The notice, its repeats, and the waiting page, all at once.
		group.Go(func() {
			if status := w.notice("subscription.charged", ids[0], "", "evt_"+string(rune('a'+i%3))); status != 204 {
				t.Errorf("notice: %d", status)
			}
		})
		group.Go(func() { w.billing(workspace, "refresh") })
	}
	group.Wait()
	w.has(session, "creator", 150_000)
	w.balanced(workspace)
	b = w.billing(workspace, "")
	if len(b.Payments) != 1 || b.Payments[0].Amount != 149900 || !b.Payments[0].Test || b.Payments[0].Receipt == "" {
		t.Errorf("payments: %+v", b.Payments)
	}
	if b.Current == nil || !b.Current.Paid || b.Current.Failing || b.Current.Cancelled || time.Until(b.Current.Until) > 32*24*time.Hour {
		t.Errorf("current: %+v", b.Current)
	}
	w.want(w.checkout(workspace, "creator"), 409, "already_subscribed")
	if w.till.Plans != 1 {
		t.Errorf("made %d plans at Razorpay", w.till.Plans)
	}

	deadline := time.Now().Add(15 * time.Second)
	for w.number("SELECT count(*) FROM payment_events WHERE processed_at IS NULL") > 0 {
		if time.Now().After(deadline) {
			t.Fatal("the worker did not finish the notices")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if n := w.number("SELECT count(*) FROM payment_events"); n != 3 {
		t.Errorf("%d notices kept, want 3", n)
	}
}

func TestFakeNoticesAreRefused(t *testing.T) {
	w := newWorld(t)
	session, workspace := w.buyer("a@example.com")
	id := w.choose(workspace, "studio")
	raw, signature := razorpaytest.Notice("subscription.charged", id, "")
	if s := w.post(raw, strings.Repeat("0", 64), "x"); s != 401 {
		t.Errorf("a wrong signature got %d", s)
	}
	if s := w.post(raw, "", "x"); s != 401 {
		t.Errorf("no signature got %d", s)
	}
	if s := w.post(append(raw, ' '), signature, "x"); s != 401 {
		t.Errorf("a changed notice got %d", s)
	}
	if s := w.post(raw, signature, "x"); s != 204 { // Even a real one opens nothing by itself.
		t.Errorf("a real notice got %d", s)
	}
	w.upkeep()
	w.has(session, "", 0)
	raw, signature = razorpaytest.Notice("payment.captured", "", "pay_x")
	w.post(raw, signature, "y")
	if n := w.number("SELECT count(*) FROM payment_events WHERE payload::text LIKE '%private%'"); n != 0 {
		t.Error("a customer's details were kept")
	}
}

func TestEachMonthBringsNewCredits(t *testing.T) {
	w := newWorld(t)
	session, workspace := w.buyer("a@example.com")
	id := w.choose(workspace, "starter")
	first := time.Now().Add(-31 * 24 * time.Hour)
	w.till.Pay(id, first)
	w.billing(workspace, "refresh") // Everything about the first month is over by now.
	w.has(session, "", 0)

	w.till.Pay(id, time.Now().Add(-time.Hour))
	w.upkeep() // No notice came. The regular check finds the payment.
	w.has(session, "starter", 40_000)
	w.upkeep()
	w.has(session, "starter", 40_000)
	w.balanced(workspace)
	if n := len(w.billing(workspace, "").Payments); n != 2 {
		t.Errorf("%d payments, want 2", n)
	}

	w.sql("UPDATE credit_balances SET available = 1000")
	w.sql("INSERT INTO credit_ledger (workspace_id, delta, reason, reference_type, reference_id) SELECT workspace_id, -39000, 'adjustment', 'test', '1' FROM credit_balances")
	w.till.Pay(id, time.Now().Add(-time.Minute))
	w.upkeep()
	w.has(session, "starter", 40_000) // Fresh credits, and what was left has expired.
	w.balanced(workspace)
}

func TestAPaymentThatFails(t *testing.T) {
	w := newWorld(t)
	session, workspace := w.buyer("a@example.com")
	id, _ := w.buy(workspace, "starter")
	month := func() { // The paid month ends, and Razorpay's retries begin.
		w.sql("UPDATE subscriptions SET paid_until = now() - interval '1 minute', current_period_end = now() + interval '4 days'")
	}
	month()
	w.till.Set(id, "pending")
	w.upkeep()
	w.has(session, "starter", 40_000) // Still open while it is being tried again.
	if b := w.billing(workspace, ""); !b.Current.Failing || b.Current.Subscription != id {
		t.Errorf("a failing payment looks fine: %+v", b.Current)
	}
	w.till.Pay(id, time.Now())
	w.upkeep()
	if b := w.billing(workspace, ""); b.Current.Failing {
		t.Error("a payment that went through still looks failed")
	}

	month()
	w.till.Set(id, "halted")
	w.upkeep()
	w.has(session, "", 0)
	if s := w.till.Status(id); s != "cancelled" {
		t.Errorf("Razorpay goes on with a plan that ended here: %s", s)
	}
	w.buy(workspace, "starter")
	w.has(session, "starter", 40_000)
	w.balanced(workspace)

	// Razorpay went quiet about a failing payment. The extra days run out by themselves.
	w.sql("UPDATE subscriptions SET paid_until = now() - interval '4 days', current_period_end = now() WHERE status = 'active'")
	w.has(session, "", 0)
}

func TestCancelling(t *testing.T) {
	w := newWorld(t)
	session, workspace := w.buyer("a@example.com")
	w.want(w.send("POST", "/internal/workspaces/"+workspace+"/billing/cancel", "internal", nil), 409, "too_late")
	id, _ := w.buy(workspace, "creator")
	if b := w.billing(workspace, "cancel"); !b.Current.Cancelled {
		t.Fatalf("not cancelled: %+v", b.Current)
	}
	w.billing(workspace, "cancel") // Twice is fine.
	w.upkeep()
	w.has(session, "creator", 150_000) // This month was paid for.

	w.sql("UPDATE subscriptions SET paid_until = now()")
	w.till.Set(id, "cancelled")
	w.upkeep()
	w.has(session, "", 0) // No extra days: there is no payment to wait for.
	if !w.who(session).Returning {
		t.Error("an old customer looks like a new one")
	}

	// Someone who stops it from their UPI app also keeps the month they paid for.
	id, _ = w.buy(workspace, "creator")
	w.till.Set(id, "cancelled")
	w.upkeep()
	w.has(session, "creator", 150_000)
	if !w.billing(workspace, "cancel").Current.Cancelled {
		t.Error("cancelled at Razorpay, but not here")
	}
}

func TestChangingPlans(t *testing.T) {
	w := newWorld(t)
	session, workspace := w.buyer("a@example.com")
	if r := w.redeem(workspace, w.code("creator", 60)); r.status != 204 {
		t.Fatal(r.status)
	}
	starter := w.choose(workspace, "starter")
	studio := w.choose(workspace, "studio") // Changed their mind before paying.
	w.has(session, "creator", 150_000)      // Nothing changes until money arrives.
	w.till.Pay(studio, time.Now())
	w.billing(workspace, "refresh")
	w.has(session, "studio", 650_000) // What was left comes along.
	w.upkeep()
	if s := w.till.Status(starter); s != "cancelled" {
		t.Errorf("the forgotten checkout can still be paid: %s", s)
	}

	creator, _ := w.buy(workspace, "creator")
	w.has(session, "creator", 800_000)
	w.upkeep()
	if w.till.Status(studio) != "cancelled" || w.till.Status(creator) != "active" {
		t.Errorf("after changing: old %s, new %s", w.till.Status(studio), w.till.Status(creator))
	}
	w.till.Pay(studio, time.Now()) // The old one charged at the very same moment.
	w.sql("UPDATE subscriptions SET provider_status = 'active' WHERE provider = 'razorpay'")
	w.upkeep()
	w.has(session, "creator", 800_000)
	if w.till.Status(studio) != "cancelled" {
		t.Error("the old plan came back")
	}
	w.balanced(workspace)
}

func TestMoneyGoingBack(t *testing.T) {
	w := newWorld(t)
	w.work()
	soon := func(session, plan string) {
		t.Helper()
		for deadline := time.Now().Add(15 * time.Second); w.who(session).Active != (plan != ""); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("still waiting for plan %q", plan)
			}
		}
	}
	session, workspace := w.buyer("a@example.com")
	id, payment := w.buy(workspace, "creator")
	w.till.Refund(payment, 50_000)
	if err := w.rules.CheckPayment(t.Context(), checkRefund(payment)); err != nil {
		t.Fatal(err)
	}
	w.has(session, "creator", 150_000) // A part of it back is a kindness, not an end.
	w.till.Refund(payment, 99_900)
	w.notice("refund.processed", "", payment, "r1")
	soon(session, "")
	if b := w.billing(workspace, ""); b.Payments[0].Refunded != 149_900 {
		t.Errorf("refunded: %+v", b.Payments[0])
	}
	for range 200 { // Razorpay hears it a moment later.
		if w.till.Status(id) == "cancelled" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if s := w.till.Status(id); s != "cancelled" {
		t.Errorf("a refunded plan would charge again: %s", s)
	}

	_, payment = w.buy(workspace, "starter")
	w.has(session, "starter", 40_000)
	w.notice("payment.dispute.lost", "", payment, "d1")
	soon(session, "")
}

func TestRazorpayDoesNotAnswer(t *testing.T) {
	w := newWorld(t)
	session, workspace := w.buyer("a@example.com")
	w.till.Break(true)
	w.want(w.checkout(workspace, "starter"), 503, "provider_unavailable")
	w.till.Break(false)
	id := w.choose(workspace, "starter")
	w.till.Pay(id, time.Now())
	w.till.Break(true)
	if s := w.notice("subscription.charged", id, "", "e"); s != 204 {
		t.Errorf("a notice was lost: %d", s)
	}
	w.want(w.send("POST", "/internal/workspaces/"+workspace+"/billing/refresh", "internal", nil), 503, "provider_unavailable")
	w.till.Break(false)
	w.upkeep()
	w.has(session, "starter", 40_000)
	w.till.Break(true)
	w.want(w.send("POST", "/internal/workspaces/"+workspace+"/billing/cancel", "internal", nil), 503, "provider_unavailable")
	if w.billing(workspace, "").Current.Cancelled {
		t.Error("said cancelled, but Razorpay never heard it")
	}
}

func TestSellingStopsWhenFull(t *testing.T) {
	w := newWorld(t) // 1,100,000 credits a month for sale.
	for range 3 {    // Codes for a day are not monthly customers.
		if r := w.redeem(w.workspace(), w.code("studio", 1)); r.status != 204 {
			t.Fatal(r.status)
		}
	}
	for _, email := range []string{"a@example.com", "b@example.com"} {
		_, workspace := w.buyer(email)
		w.buy(workspace, "studio")
	}
	_, workspace := w.buyer("c@example.com")
	w.want(w.checkout(workspace, "studio"), 409, "sold_out")
	w.want(w.checkout(workspace, "creator"), 409, "sold_out")
	if b := w.billing(workspace, ""); !b.Plans[0].Room || b.Plans[1].Room || b.Plans[2].Room {
		t.Errorf("room: %+v", b.Plans)
	}
	w.buy(workspace, "starter")
}

func checkRefund(payment string) core.CheckPayment { return core.CheckPayment{Payment: payment} }
