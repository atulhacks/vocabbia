package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/atulhacks/vocabbia/backend/internal/audio/audiotest"
	"github.com/atulhacks/vocabbia/backend/internal/cartesia/cartesiatest"
	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/dbtest"
	"github.com/atulhacks/vocabbia/backend/internal/razorpay/razorpaytest"
	"github.com/atulhacks/vocabbia/backend/internal/storage"
	"github.com/atulhacks/vocabbia/backend/internal/webhook"
	"github.com/atulhacks/vocabbia/backend/internal/worker"
)

// world is a whole Vocabbia: a real database, a real server, and a pretend speech provider.
type world struct {
	t        *testing.T
	url      string
	pool     *pgxpool.Pool
	rules    *core.Core
	provider *cartesiatest.Server
	till     *razorpaytest.Server
	told     *told
	files    string // where audio is kept
}

func newWorld(t *testing.T) *world {
	t.Helper()
	pool := dbtest.Migrated(t)
	provider, client := cartesiatest.New(t)
	files := t.TempDir()
	store, err := storage.New(storage.Settings{Folder: files})
	if err != nil {
		t.Fatal(err)
	}
	till, money := razorpaytest.New(t)
	log := slog.New(slog.DiscardHandler)
	sender, err := webhook.New(webhook.Settings{Key: "secrets", Anywhere: true})
	if err != nil {
		t.Fatal(err)
	}
	heard := &told{}
	stars := fakeStars(t, heard)
	rules, err := core.New(log, pool, client, store, core.Options{Slots: 5, Patience: 3 * time.Second, Till: money, ForSale: 1_100_000, Webhooks: sender, Office: client, Telegram: stars})
	if err != nil {
		t.Fatal(err)
	}
	if err := rules.RefreshLibrary(t.Context()); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(log, healthy(), rules, Secrets{Internal: "internal", Admin: "admin", Anyone: true}))
	t.Cleanup(server.Close)
	return &world{t, server.URL, pool, rules, provider, till, heard, files}
}

func (w *world) work() {
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx, slog.New(slog.DiscardHandler), w.pool, w.rules) }()
	w.t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			w.t.Error(err)
		}
	})
}

type reply struct {
	status int
	header http.Header
	body   []byte
	cut    error
}

func (r reply) code() string {
	var e Error
	_ = json.Unmarshal(r.body, &e)
	return string(e.Body.Code)
}

func (w *world) send(method, path, token string, body any, headers ...string) reply {
	w.t.Helper()
	var reader io.Reader
	kind := "application/json"
	switch b := body.(type) {
	case nil:
	case *form:
		reader, kind = bytes.NewReader(b.data.Bytes()), b.kind
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			w.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(w.t.Context(), method, w.url+path, reader)
	if err != nil {
		w.t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", kind)
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = answer.Body.Close() }()
	data, cut := io.ReadAll(answer.Body)
	return reply{answer.StatusCode, answer.Header, data, cut}
}

func (w *world) want(r reply, status int, code string) {
	w.t.Helper()
	if r.status != status || r.code() != code {
		w.t.Errorf("got %d %s, want %d %s: %s", r.status, r.code(), status, code, r.body)
	}
}

func (w *world) get(r reply, status int, into any) {
	w.t.Helper()
	if r.status != status {
		w.t.Fatalf("got %d: %s", r.status, r.body)
	}
	if err := json.Unmarshal(r.body, into); err != nil {
		w.t.Fatalf("%v: %s", err, r.body)
	}
}

func (w *world) code(plan string, days int) string {
	w.t.Helper()
	var made struct{ Code string }
	w.get(w.send("POST", "/admin/access-codes", "admin", map[string]any{"plan": plan, "days": days}), 201, &made)
	return made.Code
}

func (w *world) workspace() string {
	w.t.Helper()
	var made struct{ ID string }
	w.get(w.send("POST", "/internal/workspaces", "internal", map[string]any{"name": "Test"}), 201, &made)
	return made.ID
}

func (w *world) redeem(workspace, code string) reply {
	w.t.Helper()
	return w.send("POST", "/internal/workspaces/"+workspace+"/redeem", "internal", map[string]any{"code": code})
}

func (w *world) key(workspace string, more map[string]any) string {
	w.t.Helper()
	body := map[string]any{"name": "Test", "scopes": core.AllScopes}
	for k, v := range more {
		body[k] = v
	}
	var made struct{ Secret string }
	w.get(w.send("POST", "/internal/workspaces/"+workspace+"/keys", "internal", body), 201, &made)
	return made.Secret
}

// customer is a new workspace on a plan, with a key when the plan allows one.
func (w *world) customer(plan string) (workspace, key string) {
	w.t.Helper()
	workspace = w.workspace()
	if r := w.redeem(workspace, w.code(plan, 30)); r.status != 204 {
		w.t.Fatalf("redeem: %d %s", r.status, r.body)
	}
	if plan != "starter" {
		key = w.key(workspace, nil)
	}
	return workspace, key
}

func (w *world) credits(key string) (available, held int64) {
	w.t.Helper()
	var me Me
	w.get(w.send("GET", "/v1/me", key, nil), 200, &me)
	return me.Credits.Available, me.Credits.Held
}

func (w *world) voice(key, name string) string {
	w.t.Helper()
	var page list[Voice]
	w.get(w.send("GET", "/v1/voices?search="+name, key, nil), 200, &page)
	if len(page.Items) != 1 {
		w.t.Fatalf("%d voices called %s", len(page.Items), name)
	}
	return page.Items[0].ID
}

func (w *world) balanced(workspace string) {
	w.t.Helper()
	id, err := parseID("ws", workspace)
	if err != nil {
		w.t.Fatal(err)
	}
	var history, kept, spent, usage int64
	err = w.pool.QueryRow(w.t.Context(), `SELECT
		(SELECT coalesce(sum(delta), 0) FROM credit_ledger WHERE workspace_id = $1)::bigint,
		(SELECT available + reserved FROM credit_balances WHERE workspace_id = $1)::bigint,
		(SELECT coalesce(-sum(delta), 0) FROM credit_ledger WHERE workspace_id = $1 AND reason = 'usage')::bigint,
		(SELECT coalesce(sum(credits), 0) FROM usage_daily WHERE workspace_id = $1)::bigint`, id).Scan(&history, &kept, &spent, &usage)
	if err != nil || history != kept || spent != usage {
		w.t.Errorf("history %d, balance %d, spent %d, usage %d, %v", history, kept, spent, usage, err)
	}
}

// The promise of phase 1: a code unlocks a workspace, a key makes speech, and the credits match to
// the character.
func TestTheWholeJourney(t *testing.T) {
	w := newWorld(t)
	workspace := w.workspace()

	r := w.send("POST", "/internal/workspaces/"+workspace+"/keys", "internal", map[string]any{"name": "Too soon"})
	w.want(r, 402, "no_active_plan")

	code := w.code("creator", 30)
	typed := strings.ToLower(strings.ReplaceAll(code, "-", " ")) // The way people type.
	if r := w.redeem(workspace, typed); r.status != 204 {
		t.Fatalf("redeem: %d %s", r.status, r.body)
	}
	w.want(w.redeem(w.workspace(), code), 404, "not_found") // Used up.
	w.want(w.redeem(workspace, w.code("studio", 30)), 409, "already_subscribed")

	key := w.key(workspace, nil)
	if available, _ := w.credits(key); available != 150_000 {
		t.Fatalf("%d credits, want 150,000", available)
	}

	text := "नमस्ते! Hello, दुनिया 👋" // Letters of three alphabets, each one credit.
	cost := int64(len([]rune(text)))
	r = w.send("POST", "/v1/speech", key, map[string]any{"voice_id": w.voice(key, "asha"), "text": "  " + text + "\n"})
	if r.status != 200 || r.cut != nil || string(r.body) != string(cartesiatest.Audio(text)) {
		t.Fatalf("speech: %d %v %q", r.status, r.cut, r.body)
	}
	if got := r.header.Get("X-Credits-Used"); got != fmt.Sprint(cost) {
		t.Errorf("used %s credits, want %d", got, cost)
	}
	if got := r.header.Get("X-Credits-Remaining"); got != fmt.Sprint(150_000-cost) {
		t.Errorf("%s credits remaining, want %d", got, 150_000-cost)
	}
	if r.header.Get("Content-Type") != "audio/mpeg" || w.provider.LastLanguage() != "hi" {
		t.Errorf("type %q, language %q", r.header.Get("Content-Type"), w.provider.LastLanguage())
	}
	if available, held := w.credits(key); available != 150_000-cost || held != 0 {
		t.Errorf("%d available and %d held", available, held)
	}

	var jobs list[Job]
	w.get(w.send("GET", "/v1/jobs", key, nil), 200, &jobs)
	if len(jobs.Items) != 1 || jobs.Items[0].Status != "succeeded" || *jobs.Items[0].CreditsUsed != cost {
		t.Fatalf("history: %+v", jobs.Items)
	}
	r = w.send("GET", "/v1/jobs/"+jobs.Items[0].ID+"/audio", key, nil, "Range", "bytes=1-3")
	if r.status != 206 || string(r.body) != string(cartesiatest.Audio(text)[1:4]) {
		t.Errorf("replay: %d %q", r.status, r.body)
	}
	var usage list[UsageDay]
	w.get(w.send("GET", "/v1/usage", key, nil), 200, &usage)
	if len(usage.Items) != 1 || usage.Items[0].Credits != cost {
		t.Errorf("usage: %+v", usage.Items)
	}
	w.balanced(workspace)
}

func TestDoorsStayShut(t *testing.T) {
	w := newWorld(t)
	starter, _ := w.customer("starter")
	_, key := w.customer("creator")
	w.want(w.send("GET", "/v1/me", "", nil), 401, "invalid_key")
	w.want(w.send("GET", "/v1/me", "voc_live_guess", nil), 401, "invalid_key")
	w.want(w.send("GET", "/v1/me", "admin", nil), 401, "invalid_key")
	w.want(w.send("GET", "/admin/access-codes", key, nil), 401, "invalid_key")
	w.want(w.send("GET", "/admin/access-codes", "internal", nil), 401, "invalid_key")
	w.want(w.send("GET", "/internal/workspaces/"+starter+"/keys", key, nil), 401, "invalid_key")
	w.want(w.send("POST", "/internal/workspaces/"+starter+"/keys", "internal", map[string]any{"name": "No"}), 403, "plan_upgrade_required")

	// The website may act for a workspace, but a key can only ever act for its own.
	var me Me
	w.get(w.send("GET", "/v1/me", "internal", nil, "X-Workspace-Id", starter, "X-Source", "web"), 200, &me)
	if me.WorkspaceID != starter || me.Plan.ID != "starter" {
		t.Errorf("acting for %+v", me)
	}
	w.get(w.send("GET", "/v1/me", key, nil, "X-Workspace-Id", starter, "X-Source", "web"), 200, &me)
	if me.WorkspaceID == starter {
		t.Error("a key acted for someone else's workspace")
	}

	shut := httptest.NewServer(New(slog.New(slog.DiscardHandler), healthy(), w.rules, Secrets{}))
	defer shut.Close()
	w.url = shut.URL
	w.want(w.send("GET", "/admin/access-codes", "", nil), 401, "invalid_key") // An unset secret is not an open door.
}

func TestKeysCanBeLimitedAndRevoked(t *testing.T) {
	w := newWorld(t)
	workspace, key := w.customer("creator")
	reader := w.key(workspace, map[string]any{"scopes": []string{core.VoicesRead}})
	voice := w.voice(reader, "dev")
	say := func(key, text string) reply {
		return w.send("POST", "/v1/speech", key, map[string]any{"voice_id": voice, "text": text})
	}
	w.want(say(reader, "Hello"), 403, "missing_scope")

	capped := w.key(workspace, map[string]any{"credit_limit": 12})
	if r := say(capped, "1234567890"); r.status != 200 {
		t.Fatalf("%d %s", r.status, r.body)
	}
	w.want(say(capped, "123"), 402, "not_enough_credits")
	if r := say(capped, "12"); r.status != 200 { // Exactly the limit is fine.
		t.Errorf("%d %s", r.status, r.body)
	}
	if available, held := w.credits(key); available != 150_000-12 || held != 0 {
		t.Errorf("%d available, %d held", available, held)
	}

	expired := w.key(workspace, map[string]any{"expires_at": time.Now().Add(-time.Minute)})
	w.want(w.send("GET", "/v1/me", expired, nil), 401, "key_expired")

	var keys list[Key]
	w.get(w.send("GET", "/internal/workspaces/"+workspace+"/keys", "internal", nil), 200, &keys)
	for _, k := range keys.Items {
		if strings.HasSuffix(key, k.Hint[len(k.Hint)-4:]) {
			if r := w.send("DELETE", "/internal/workspaces/"+workspace+"/keys/"+k.ID, "internal", nil); r.status != 204 {
				t.Fatalf("%d %s", r.status, r.body)
			}
		}
	}
	w.want(w.send("GET", "/v1/me", key, nil), 401, "invalid_key")
}

func TestProblemsCostNothing(t *testing.T) {
	w := newWorld(t)
	workspace, key := w.customer("creator")
	voice := w.voice(key, "dev")
	say := func(more map[string]any) reply {
		body := map[string]any{"voice_id": voice, "text": "Hello"}
		for k, v := range more {
			body[k] = v
		}
		return w.send("POST", "/v1/speech", key, body)
	}
	w.want(say(map[string]any{"text": "   "}), 400, "invalid_request")
	w.want(say(map[string]any{"text": strings.Repeat("a", 5_001)}), 400, "text_too_long")
	w.want(say(map[string]any{"speed": 9}), 400, "invalid_request")
	w.want(say(map[string]any{"language": "xx"}), 400, "invalid_request")
	w.want(say(map[string]any{"language": "hi", "emotion": "happy"}), 400, "invalid_request")
	w.want(say(map[string]any{"voice_id": "voice_00000000-0000-0000-0000-000000000000"}), 404, "not_found")
	w.want(say(map[string]any{"voice_id": "job_1"}), 404, "not_found")
	if said := w.provider.Said(); len(said) != 0 {
		t.Errorf("the provider was asked for %v", said)
	}

	w.provider.FailNext(500, 500)
	r := say(nil)
	w.want(r, 503, "provider_unavailable")
	if r.header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	w.provider.FailNext(429)
	w.want(say(nil), 503, "queue_full")

	w.provider.CutOff(true)
	if r := say(nil); r.cut == nil {
		t.Errorf("half a speech looked complete: %d %q", r.status, r.body)
	}
	w.provider.CutOff(false)

	if available, held := w.credits(key); available != 150_000 || held != 0 {
		t.Errorf("problems cost %d credits, and %d are still held", 150_000-available, held)
	}
	w.balanced(workspace)
}

func TestTheSameRequestIsNeverChargedTwice(t *testing.T) {
	w := newWorld(t)
	workspace, key := w.customer("creator")
	voice := w.voice(key, "dev")
	say := func(text string) reply {
		return w.send("POST", "/v1/speech", key, map[string]any{"voice_id": voice, "text": text}, "Idempotency-Key", "order-1")
	}
	w.provider.FailNext(500, 500)
	w.want(say("Hello"), 503, "provider_unavailable")
	first := say("Hello") // A failure gives the key back.
	again := say("Hello")
	if first.status != 200 || again.status != 200 || !bytes.Equal(first.body, again.body) || again.header.Get("X-Credits-Used") != "0" {
		t.Errorf("first %d %q, again %d %q", first.status, first.body, again.status, again.body)
	}
	w.want(say("Goodbye"), 409, "idempotency_conflict")
	if available, _ := w.credits(key); available != 150_000-5 {
		t.Errorf("%d credits left", available)
	}

	// Ten at the same moment: one is answered now, the others are told to wait or get the same audio.
	w.provider.Slow(100 * time.Millisecond)
	var group sync.WaitGroup
	for range 10 {
		group.Go(func() {
			r := w.send("POST", "/v1/speech", key, map[string]any{"voice_id": voice, "text": "Ten"}, "Idempotency-Key", "order-2")
			if r.status != 200 && r.code() != "idempotency_conflict" {
				t.Errorf("%d %s", r.status, r.body)
			}
		})
	}
	group.Wait()
	if available, _ := w.credits(key); available != 150_000-8 {
		t.Errorf("%d credits left", available)
	}
	w.balanced(workspace)
}

func TestSlotsAreSharedFairly(t *testing.T) {
	w := newWorld(t)
	w.provider.Slow(150 * time.Millisecond)
	var keys []string
	for range 4 {
		_, key := w.customer("studio") // Three at once each, so twelve want five places.
		keys = append(keys, key)
	}
	voice := w.voice(keys[0], "dev")
	var group sync.WaitGroup
	for i := range 20 {
		group.Go(func() {
			r := w.send("POST", "/v1/speech", keys[i%4], map[string]any{"voice_id": voice, "text": "Hello"})
			if r.status != 200 {
				t.Errorf("%d %s", r.status, r.body)
			}
		})
	}
	group.Wait()
	if w.provider.Busiest > 5 {
		t.Errorf("%d requests at once: the provider allows 5", w.provider.Busiest)
	}
	var taken int
	if err := w.pool.QueryRow(t.Context(), "SELECT count(*) FROM speech_slots").Scan(&taken); err != nil || taken != 0 {
		t.Errorf("%d slots were never freed, %v", taken, err)
	}
}

func TestHangingUpStillFreesTheSlotAndIsCharged(t *testing.T) {
	w := newWorld(t)
	workspace, key := w.customer("creator")
	voice := w.voice(key, "dev")
	w.provider.Slow(time.Second)
	raw, err := json.Marshal(map[string]any{"voice_id": voice, "text": "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, hangUp := context.WithCancel(t.Context())
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url+"/v1/speech", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set("Content-Type", "application/json")
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := answer.Body.Read(make([]byte, 4)); n == 0 {
		t.Fatal("audio did not start to arrive early")
	}
	hangUp()
	_ = answer.Body.Close()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		var taken int
		if err := w.pool.QueryRow(t.Context(), "SELECT count(*) FROM speech_slots").Scan(&taken); err != nil {
			t.Fatal(err)
		}
		available, held := w.credits(key)
		if taken == 0 && held == 0 && available == 150_000-5 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d slots, %d available, %d held", taken, available, held)
		}
	}
	w.balanced(workspace)
}

func TestTooManyRequestsInAMinute(t *testing.T) {
	w := newWorld(t)
	_, key := w.customer("creator") // 60 a minute.
	limited := 0
	for range 130 { // Enough even when the minute turns in the middle.
		if r := w.send("GET", "/v1/voices", key, nil); r.code() == "rate_limited" {
			limited++
			if r.header.Get("Retry-After") == "" {
				t.Fatal("no Retry-After")
			}
		}
	}
	if limited < 10 {
		t.Errorf("only %d of 130 requests were refused", limited)
	}
}

type form struct {
	data bytes.Buffer
	kind string
}

func cloneRequest(t *testing.T, clip []byte, fields map[string]string) *form {
	t.Helper()
	all := map[string]string{"name": "Nani", "language": "hi", "speaker": "self", "speaker_name": "Ravi", "consent": "true"}
	for k, v := range fields {
		all[k] = v
	}
	return newForm(t, all, map[string][]byte{"audio": clip})
}

func newForm(t *testing.T, fields map[string]string, files map[string][]byte) *form {
	t.Helper()
	f := &form{}
	m := multipart.NewWriter(&f.data)
	for k, v := range fields {
		if err := m.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range files {
		part, err := m.CreateFormFile(name, "../../evil.exe")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	f.kind = m.FormDataContentType()
	return f
}

func TestCloning(t *testing.T) {
	w := newWorld(t)
	w.work()
	starter, _ := w.customer("starter") // Room for three voices.
	as := []string{"X-Workspace-Id", starter, "X-Source", "web"}
	clone := func(clip []byte, fields map[string]string) reply {
		return w.send("POST", "/v1/voices/clone", "internal", cloneRequest(t, clip, fields), as...)
	}
	good := audiotest.WAV(12 * time.Second)

	w.want(clone(good, map[string]string{"consent": "false"}), 403, "consent_required")
	w.want(clone(audiotest.WAV(4*time.Second), nil), 400, "unsupported_audio")
	w.want(clone(audiotest.WAV(90*time.Second), nil), 400, "unsupported_audio")
	w.want(clone([]byte("this is not audio at all, sorry"), nil), 400, "unsupported_audio")
	w.want(clone(good, map[string]string{"speaker": "someone"}), 400, "invalid_request")
	w.provider.FailNext(500)
	w.want(clone(good, nil), 503, "provider_unavailable") // It must not use up a place.

	var nani Voice
	w.get(clone(good, nil), 201, &nani)
	if nani.Owner != "mine" || nani.Name != "Nani" || strings.Contains(nani.ID, "clone-") {
		t.Errorf("%+v", nani)
	}
	var statement, via string
	if err := w.pool.QueryRow(t.Context(), `SELECT statement_text, accepted_via FROM voice_consents c JOIN voices v ON v.id = c.voice_id
		WHERE v.status = 'ready'`).Scan(&statement, &via); err != nil || statement != core.ConsentStatement || via != "web" {
		t.Errorf("consent: %q %q %v", statement, via, err)
	}
	r := w.send("POST", "/v1/speech", "internal", map[string]any{"voice_id": nani.ID, "text": "Hello"}, as...)
	if r.status != 200 {
		t.Errorf("speaking with it: %d %s", r.status, r.body)
	}

	// Another customer can neither see it, use it, nor delete it.
	_, stranger := w.customer("creator")
	w.want(w.send("GET", "/v1/voices/"+nani.ID, stranger, nil), 404, "not_found")
	w.want(w.send("POST", "/v1/speech", stranger, map[string]any{"voice_id": nani.ID, "text": "Hello"}), 404, "not_found")
	w.want(w.send("PATCH", "/v1/voices/"+nani.ID, stranger, map[string]any{"name": "Mine"}), 404, "not_found")
	w.want(w.send("DELETE", "/v1/voices/"+nani.ID, stranger, nil), 404, "not_found")
	var mine list[Voice]
	w.get(w.send("GET", "/v1/voices?owner=mine", stranger, nil), 200, &mine)
	if len(mine.Items) != 0 {
		t.Errorf("a stranger sees %+v", mine.Items)
	}

	// Two places are left. Six clones at once must not squeeze in a third.
	var group sync.WaitGroup
	var made sync.Map
	for i := range 6 {
		group.Go(func() { made.Store(i, clone(good, nil).status) })
	}
	group.Wait()
	created := 0
	made.Range(func(_, status any) bool {
		if status == 201 {
			created++
		}
		return true
	})
	if created != 2 {
		t.Errorf("%d clones were made, want 2", created)
	}

	if r := w.send("PATCH", "/v1/voices/"+nani.ID, "internal", map[string]any{"name": "Grandma"}, as...); r.status != 200 || !bytes.Contains(r.body, []byte("Grandma")) {
		t.Errorf("rename: %d %s", r.status, r.body)
	}
	if r := w.send("DELETE", "/v1/voices/"+nani.ID, "internal", nil, as...); r.status != 204 {
		t.Fatalf("delete: %d %s", r.status, r.body)
	}
	w.want(w.send("GET", "/v1/voices/"+nani.ID, "internal", nil, as...), 404, "not_found")
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		var status string
		if err := w.pool.QueryRow(t.Context(), "SELECT status FROM voices WHERE name = 'Grandma'").Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status == "deleted" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the voice is still %s", status)
		}
	}
}

func TestVoicePages(t *testing.T) {
	w := newWorld(t)
	_, key := w.customer("creator")
	var first, second list[Voice]
	w.get(w.send("GET", "/v1/voices?limit=1", key, nil), 200, &first)
	w.get(w.send("GET", "/v1/voices?limit=1&cursor="+first.NextCursor, key, nil), 200, &second)
	if first.Items[0].Name != "Asha" || second.Items[0].Name != "Dev" || second.NextCursor != "" {
		t.Errorf("%+v then %+v", first, second)
	}
	w.want(w.send("GET", "/v1/voices?cursor=nonsense", key, nil), 400, "invalid_request")
	var hindi list[Voice]
	w.get(w.send("GET", "/v1/voices?language=hi&gender=feminine", key, nil), 200, &hindi)
	if len(hindi.Items) != 1 {
		t.Errorf("%+v", hindi.Items)
	}
}

func TestLongScripts(t *testing.T) {
	w := newWorld(t)
	workspace, key := w.customer("creator")
	voice := w.voice(key, "dev")
	sentence := "The morning market opens before the sun does. "
	script := strings.TrimSpace(strings.Repeat(sentence, 100))
	cost := int64(len(script))
	queue := func(text string) reply {
		return w.send("POST", "/v1/speech/jobs", key, map[string]any{"voice_id": voice, "text": text, "format": "wav"})
	}

	// Nobody is working yet, so this one can be cancelled.
	var waiting Job
	w.get(queue("Never mind"), 202, &waiting)
	if _, held := w.credits(key); held != 10 {
		t.Errorf("%d credits held, want 10", held)
	}
	w.get(w.send("POST", "/v1/jobs/"+waiting.ID+"/cancel", key, nil), 200, &waiting)
	if available, held := w.credits(key); waiting.Status != "cancelled" || available != 150_000 || held != 0 {
		t.Errorf("%s, %d available, %d held", waiting.Status, available, held)
	}

	var job Job
	w.get(queue(script), 202, &job)
	w.provider.FailNext(500, 500) // One part has to be made again.
	w.work()
	for deadline := time.Now().Add(20 * time.Second); job.Status != "succeeded"; time.Sleep(100 * time.Millisecond) {
		w.get(w.send("GET", "/v1/jobs/"+job.ID, key, nil), 200, &job)
		if job.Status == "failed" || time.Now().After(deadline) {
			t.Fatalf("%+v", job)
		}
	}
	if *job.CreditsUsed != cost || job.Progress == nil || job.Progress.Done != job.Progress.Total || job.Progress.Total < 3 {
		t.Errorf("%+v", job)
	}
	w.want(w.send("POST", "/v1/jobs/"+job.ID+"/cancel", key, nil), 409, "too_late")

	var spoken strings.Builder
	var samples []byte
	for _, part := range w.provider.Said() {
		if len(part) > 1_500 || !strings.HasSuffix(part, ".") {
			t.Errorf("a part was cut badly: %d characters, ending %q", len(part), part[max(0, len(part)-10):])
		}
		spoken.WriteString(part + " ")
		samples = append(samples, cartesiatest.Audio(part)...)
	}
	if strings.TrimSpace(spoken.String()) != script {
		t.Error("the parts do not add up to the script")
	}
	r := w.send("GET", "/v1/jobs/"+job.ID+"/audio", key, nil)
	if string(r.body[:4]) != "RIFF" || !bytes.Equal(r.body[44:], samples) {
		t.Errorf("the file has %d bytes after its header, want %d", len(r.body)-44, len(samples))
	}
	if available, held := w.credits(key); available != 150_000-cost || held != 0 {
		t.Errorf("%d available, %d held", available, held)
	}
	w.balanced(workspace)
}

func TestCodesRenewMonthlyAndEnd(t *testing.T) {
	w := newWorld(t)
	workspace := w.workspace()
	if r := w.redeem(workspace, w.code("creator", 45)); r.status != 204 {
		t.Fatalf("%d %s", r.status, r.body)
	}
	key := w.key(workspace, nil)
	voice := w.voice(key, "dev")
	w.send("POST", "/v1/speech", key, map[string]any{"voice_id": voice, "text": "Hello"})
	pass := func(days int) { // Time passes.
		t.Helper()
		if _, err := w.pool.Exec(t.Context(), `UPDATE subscriptions SET
			current_period_start = current_period_start - make_interval(days => $1),
			current_period_end = current_period_end - make_interval(days => $1),
			access_until = access_until - make_interval(days => $1)`, days); err != nil {
			t.Fatal(err)
		}
		for range 2 { // Running it twice must change nothing more.
			if err := w.rules.Upkeep(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
	pass(31)
	if available, _ := w.credits(key); available != 150_000 {
		t.Errorf("%d credits after a month, want a fresh 150,000", available)
	}
	pass(15)
	var me Me
	w.get(w.send("GET", "/v1/me", key, nil), 200, &me)
	if me.Plan != nil || me.Credits.Available != 0 {
		t.Errorf("still active after 46 of 45 days: %+v", me)
	}
	w.want(w.send("POST", "/v1/speech", key, map[string]any{"voice_id": voice, "text": "Hello"}), 402, "no_active_plan")
	if r := w.redeem(workspace, w.code("starter", 30)); r.status != 204 { // A new code works again.
		t.Errorf("%d %s", r.status, r.body)
	}
	w.balanced(workspace)
}

func TestCrashedWorkGivesCreditsBack(t *testing.T) {
	w := newWorld(t)
	workspace, key := w.customer("creator")
	var job Job
	w.get(w.send("POST", "/v1/speech/jobs", key, map[string]any{"voice_id": w.voice(key, "dev"), "text": "Hello"}), 202, &job)
	if _, err := w.pool.Exec(t.Context(), "UPDATE credit_reservations SET expires_at = now() - interval '1 second'"); err != nil {
		t.Fatal(err)
	}
	if err := w.rules.Upkeep(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.get(w.send("GET", "/v1/jobs/"+job.ID, key, nil), 200, &job)
	if available, held := w.credits(key); job.Status != "failed" || available != 150_000 || held != 0 {
		t.Errorf("%s, %d available, %d held", job.Status, available, held)
	}
	w.balanced(workspace)
}

func TestABrandNewVoiceIsWaitedFor(t *testing.T) {
	w := newWorld(t)
	workspace, key := w.customer("creator")
	var made Voice
	w.get(w.send("POST", "/v1/voices/clone", "internal", cloneRequest(t, audiotest.WAV(20*time.Second), nil), "X-Workspace-Id", workspace, "X-Source", "web"), 201, &made)
	w.provider.FailNext(404, 404) // The provider made it, but does not know it yet.
	say := map[string]any{"voice_id": made.ID, "text": "Namaste"}
	if r := w.send("POST", "/v1/speech", key, say); r.status != 200 {
		t.Errorf("a voice that was just made: %d %s", r.status, r.body)
	}
	w.sql("UPDATE voices SET created_at = now() - interval '1 hour'")
	w.provider.FailNext(404)
	w.want(w.send("POST", "/v1/speech", key, say), 404, "not_found")
	w.balanced(workspace)
}
