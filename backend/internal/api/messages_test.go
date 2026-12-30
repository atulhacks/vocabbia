package api

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/audio/audiotest"
)

func (w *world) write(topic, link, address, session string) reply {
	w.t.Helper()
	return w.send("POST", "/internal/messages", "internal", map[string]any{
		"topic": topic, "name": "Ravi", "email": "ravi@example.com", "details": "Someone copied my <b>voice</b> without asking.", "link": link,
	}, "CF-Connecting-IP", address, "X-Session", session)
}

// teller is an admin with a chat that the pretend Telegram knows.
func (w *world) teller() (session string) {
	w.t.Helper()
	session = w.boss("boss@example.com", "admin")
	w.sql("INSERT INTO telegram_accounts (telegram_user_id, workspace_id, user_id, chat_id) SELECT 77, m.workspace_id, u.id, 77 FROM users u JOIN workspace_members m ON m.user_id = u.id WHERE u.role = 'admin'")
	return session
}

func (w *world) watch(working bool) string {
	w.t.Helper()
	if err := w.rules.Watch(w.t.Context(), func(context.Context) (bool, error) { return working, nil }); err != nil {
		w.t.Fatal(err)
	}
	return w.told.all()
}

func TestPeopleCanWriteToUs(t *testing.T) {
	w := newWorld(t)
	boss := w.teller()
	workspace, key := w.customer("creator")
	voice := w.clone(key, "Copied")
	var share struct{ Code string }
	w.get(w.send("PUT", "/v1/voices/"+voice+"/share", key, map[string]any{"agreed": true}), 200, &share)

	if r := w.write("misuse", "https://vocabbia.example/v/"+share.Code, "1.1.1.1", ""); r.status != 201 {
		t.Fatalf("%d %s", r.status, r.body)
	}
	if r := w.write("help", "", "2.2.2.2", w.signIn("asks@example.com")); r.status != 201 {
		t.Fatalf("%d %s", r.status, r.body)
	}
	w.want(w.write("spam", "", "2.2.2.2", ""), 400, "invalid_request")
	for range 4 {
		w.write("help", "", "1.1.1.1", "")
	}
	w.want(w.write("help", "", "1.1.1.1", ""), 429, "rate_limited")
	if said := w.watch(true); !strings.HasPrefix(said, "<b>🚨 Someone reports") || strings.Count(said, "---") != 5 || !strings.Contains(said, "&lt;b&gt;voice") {
		t.Errorf("the team was told: %s", said)
	}
	if said := w.watch(true); said != "" {
		t.Errorf("told twice: %s", said)
	}

	var page list[Letter]
	w.get(w.as(boss, "GET", "/internal/staff/messages?status=open", nil), 200, &page)
	first := page.Items[len(page.Items)-1]
	if len(page.Items) != 6 || first.OwnerID != workspace || first.Voice != "Copied" || first.CustomerID != "" || page.Items[len(page.Items)-2].CustomerID == "" {
		t.Fatalf("inbox: %+v", page.Items)
	}
	w.done(w.as(boss, "PUT", "/internal/staff/messages/"+first.ID, map[string]any{"status": "actioned", "note": "Voice removed"}))
	w.want(w.as(boss, "PUT", "/internal/staff/messages/msg_"+uuid.NewString(), map[string]any{"status": "actioned", "note": ""}), 404, "not_found")
	var o Overview
	w.get(w.as(boss, "GET", "/internal/staff/overview", nil), 200, &o)
	if o.Unread != 5 {
		t.Errorf("%d unread", o.Unread)
	}
	var prices list[Price]
	w.get(w.send("GET", "/internal/prices", "internal", nil), 200, &prices)
	if len(prices.Items) != 3 || prices.Items[0].Amount != 49900 || prices.Items[0].Stars != 430 {
		t.Errorf("prices: %+v", prices.Items)
	}
}

func TestTheTeamHearsAboutTrouble(t *testing.T) {
	w := newWorld(t)
	w.teller()
	if said := w.watch(false); said != "" {
		t.Errorf("a short pause is not worth a message: %s", said)
	}
	w.sql("UPDATE alerts SET since = since - interval '3 minutes'")
	if said := w.watch(false); !strings.Contains(said, "worker has stopped") {
		t.Errorf("said: %q", said)
	}
	if said := w.watch(false); said != "" {
		t.Errorf("said again: %q", said)
	}
	w.sql("UPDATE alerts SET told_at = told_at - interval '13 hours'")
	if said := w.watch(false); said == "" {
		t.Error("nobody was reminded")
	}
	if said := w.watch(true); !strings.HasPrefix(said, "✅ Over") {
		t.Errorf("said: %q", said)
	}
	if n := w.number("SELECT count(*) FROM alerts"); n != 0 {
		t.Errorf("%d alerts left", n)
	}

	_, key := w.customer("studio")
	w.provider.FailNext(500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500)
	voice := w.voice(key, "asha")
	for range 6 {
		w.send("POST", "/v1/speech", key, map[string]any{"voice_id": voice, "text": "hello"})
	}
	w.watch(true)
	w.sql("UPDATE alerts SET since = since - interval '3 minutes'")
	if said := w.watch(true); !strings.Contains(said, "requests failed") {
		t.Errorf("said: %q", said)
	}
}

func TestTheFileStorageStops(t *testing.T) {
	w := newWorld(t)
	w.teller()
	_, key := w.customer("creator")
	voice := w.voice(key, "asha")
	w.ok(w.send("POST", "/v1/speech", key, map[string]any{"voice_id": voice, "text": "keep me"}))
	var jobs list[Job]
	w.get(w.send("GET", "/v1/jobs", key, nil), 200, &jobs)
	audio := "/v1/jobs/" + jobs.Items[0].ID + "/audio"

	// A file in place of the folder, so nothing can be read or written.
	aside := w.files + "-aside"
	if err := errors.Join(os.Rename(w.files, aside), os.WriteFile(w.files, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	r := w.send("GET", audio, key, nil)
	w.want(r, 503, "provider_unavailable")
	if !strings.Contains(string(r.body), "Nothing is lost") {
		t.Errorf("said: %s", r.body)
	}
	w.want(w.send("POST", "/v1/voices/clone", key, newForm(t, map[string]string{
		"name": "Mine", "language": "en", "speaker": "self", "speaker_name": "Me", "consent": "true",
	}, map[string][]byte{"audio": audiotest.WAV(12 * time.Second)})), 503, "provider_unavailable")
	w.watch(true)
	w.sql("UPDATE alerts SET since = since - interval '3 minutes'")
	if said := w.watch(true); !strings.Contains(said, "storage key was refused") {
		t.Errorf("said: %q", said)
	}

	if err := errors.Join(os.Remove(w.files), os.Rename(aside, w.files)); err != nil {
		t.Fatal(err)
	}
	if said := w.watch(true); !strings.HasPrefix(said, "✅ Over") {
		t.Errorf("said: %q", said)
	}
	if r := w.send("GET", audio, key, nil); r.status != 200 {
		t.Errorf("%d %s", r.status, r.body)
	}
	if err := os.RemoveAll(w.files + "/speech"); err != nil {
		t.Fatal(err)
	}
	w.want(w.send("GET", audio, key, nil), 404, "not_found")
}

func TestErasingAnAccount(t *testing.T) {
	w := newWorld(t)
	boss := w.boss("boss@example.com", "admin")
	session, workspace := w.buyer("gone@example.com")
	subscription, _ := w.buy(workspace, "creator")
	key := w.key(workspace, nil)
	w.clone(key, "Mine")
	w.ok(w.send("PUT", "/v1/words", key, map[string]any{"words": []map[string]string{{"text": "Vocabbia", "say": "vo-KAB-ia"}}}))
	if r := w.as(session, "POST", "/v1/speech", map[string]any{"voice_id": w.voiceAs(session, "asha"), "text": "my secret"}); r.status != 200 {
		t.Fatal(r.status)
	}
	w.want(w.as(boss, "POST", "/internal/staff/customers/"+w.who(boss).WorkspaceID+"/erase", map[string]any{"reason": "oops"}), 409, "too_late")
	w.done(w.as(boss, "POST", "/internal/staff/customers/"+workspace+"/erase", map[string]any{"reason": "they asked"}))

	w.want(w.as(session, "GET", "/v1/me", nil), 401, "signed_out")
	w.want(w.send("GET", "/v1/me", key, nil), 401, "invalid_key")
	w.want(w.as(boss, "GET", "/internal/staff/customers/"+workspace, nil), 404, "not_found")
	if n := w.number(`SELECT (SELECT count(*) FROM users WHERE email = 'gone@example.com' OR name = 'gone') + (SELECT count(*) FROM jobs WHERE input::text LIKE '%secret%' OR title LIKE '%secret%')
		+ (SELECT count(*) FROM voices WHERE workspace_id IS NOT NULL AND deleted_at IS NULL) + (SELECT count(*) FROM assets WHERE delete_after > now() OR delete_after IS NULL)
		+ (SELECT count(*) FROM pronunciation_dicts) + (SELECT count(*) FROM voice_consents WHERE speaker_name <> 'Deleted')`); n != 0 {
		t.Errorf("%d things were left behind", n)
	}
	if n := w.number("SELECT count(*) FROM payments"); n != 1 {
		t.Error("the accounts must keep the payment")
	}
	w.upkeep()
	if s := w.till.Status(subscription); s != "cancelled" {
		t.Errorf("someone who is gone would be charged again: %s", s)
	}
	if other := w.signIn("gone@example.com"); w.who(other).WorkspaceID == workspace {
		t.Error("the old account came back")
	}
	w.done(w.send("DELETE", "/admin/workspaces/"+w.workspace(), "admin", nil))
}

func (w *world) ok(r reply) {
	w.t.Helper()
	if r.status != 200 {
		w.t.Fatalf("got %d: %s", r.status, r.body)
	}
}
