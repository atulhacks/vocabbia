package api

import (
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/audio/audiotest"
	"github.com/atulhacks/vocabbia/backend/internal/cartesia/cartesiatest"
	"github.com/atulhacks/vocabbia/backend/internal/signin"
)

func (w *world) signIn(email string) (session string) {
	w.t.Helper()
	var in SignedIn
	w.get(w.send("POST", "/internal/sign-in/anyone", "internal", map[string]any{"email": email}), 200, &in)
	return in.Token
}

// person is someone signed in on the website, with a plan if one is named.
func (w *world) person(email, plan string) (session string) {
	w.t.Helper()
	session = w.signIn(email)
	if plan != "" {
		if r := w.redeem(w.who(session).WorkspaceID, w.code(plan, 30)); r.status != 204 {
			w.t.Fatalf("redeem: %d %s", r.status, r.body)
		}
	}
	return session
}

func (w *world) who(session string) (who Session) {
	w.t.Helper()
	w.get(w.send("GET", "/internal/session", "internal", nil, "X-Session", session), 200, &who)
	return who
}

// as sends a request the way the website does for someone signed in.
func (w *world) as(session, method, path string, body any) reply {
	w.t.Helper()
	return w.send(method, path, "internal", body, "X-Session", session)
}

func TestSigningInAndOut(t *testing.T) {
	w := newWorld(t)
	phone, laptop := w.signIn("Meera@example.com"), w.signIn("Meera@example.com")
	who := w.who(phone)
	if who.Email != "Meera@example.com" || who.WorkspaceID == "" || w.who(laptop) != who {
		t.Errorf("two devices should be one person: %+v and %+v", who, w.who(laptop))
	}
	if other := w.who(w.signIn("dev@example.com")); other.WorkspaceID == who.WorkspaceID {
		t.Error("two people share a workspace")
	}
	if r := w.as(phone, "DELETE", "/internal/session", nil); r.status != 204 {
		t.Fatalf("sign out: %d", r.status)
	}
	w.want(w.as(phone, "GET", "/v1/me", nil), 401, "signed_out")
	if r := w.as(laptop, "GET", "/v1/me", nil); r.status != 200 {
		t.Errorf("signing out on the phone reached the laptop: %d", r.status)
	}
	if _, err := w.pool.Exec(t.Context(), "UPDATE sessions SET expires_at = now()"); err != nil {
		t.Fatal(err)
	}
	w.want(w.as(laptop, "GET", "/v1/me", nil), 401, "signed_out")
	// A session is worth nothing without the website's own key.
	w.want(w.send("GET", "/v1/me", laptop, nil, "X-Session", laptop), 401, "invalid_key")
}

func TestSigningInTwiceAtOnceMakesOneAccount(t *testing.T) {
	w := newWorld(t)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() { w.signIn("twice@example.com") })
	}
	group.Wait()
	var workspaces int
	if err := w.pool.QueryRow(t.Context(), "SELECT count(*) FROM workspaces").Scan(&workspaces); err != nil || workspaces != 1 {
		t.Errorf("%d workspaces, want 1 (%v)", workspaces, err)
	}
}

func TestSigningInWithGoogle(t *testing.T) {
	w := newWorld(t)
	claims := map[string]any{}
	pretend := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.FormValue("code") != "good" || r.FormValue("client_secret") != "shh" || r.FormValue("code_verifier") == "" || r.FormValue("redirect_uri") == "" {
			rw.WriteHeader(http.StatusBadRequest)
			_, _ = rw.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		raw, _ := json.Marshal(claims)
		_ = json.NewEncoder(rw).Encode(map[string]string{"id_token": "e30." + base64.RawURLEncoding.EncodeToString(raw) + ".sig"})
	}))
	t.Cleanup(pretend.Close)
	server := httptest.NewServer(New(slog.New(slog.DiscardHandler), healthy(), w.rules, Secrets{
		Internal: "internal", SignIn: signin.Clients{Google: signin.Client{ID: "us", Secret: "shh", URL: pretend.URL}},
	}))
	t.Cleanup(server.Close)
	w.url = server.URL

	var ways struct {
		ID     string `json:"google_client_id"`
		Anyone bool
	}
	w.get(w.send("GET", "/internal/sign-in", "internal", nil), 200, &ways)
	if ways.ID != "us" || ways.Anyone {
		t.Errorf("ways to sign in: %+v", ways)
	}
	if r := w.send("POST", "/internal/sign-in/anyone", "internal", map[string]any{"email": "a@example.com"}); r.status != 404 && r.status != 405 {
		t.Errorf("anyone could sign in on a real server: %d", r.status)
	}

	enter := func(code string, change map[string]any) reply {
		claims = map[string]any{
			"iss": "https://accounts.google.com", "aud": "us", "exp": time.Now().Add(time.Hour).Unix(),
			"sub": "g1", "name": "Meera", "email": "meera@example.com", "email_verified": true,
		}
		for k, v := range change {
			claims[k] = v
		}
		return w.send("POST", "/internal/sign-in/google", "internal", map[string]any{
			"code": code, "redirect_uri": "https://x/back", "verifier": strings.Repeat("v", 43),
		})
	}
	var in SignedIn
	w.get(enter("good", nil), 200, &in)
	first := w.who(in.Token)
	w.get(enter("good", map[string]any{"email": "new@example.com"}), 200, &in) // Same person, new address.
	if w.who(in.Token).WorkspaceID != first.WorkspaceID {
		t.Error("changing an email address made a second account")
	}
	w.want(enter("bad", nil), 401, "signed_out")
	w.want(enter("good", map[string]any{"email_verified": false}), 401, "signed_out")
	w.want(enter("good", map[string]any{"sub": "g2"}), 409, "too_late") // Someone else now has the address.
	w.want(enter("good", map[string]any{"aud": "another app"}), 500, "internal_error")
	w.want(enter("good", map[string]any{"exp": 1}), 500, "internal_error")
	w.want(enter("good", map[string]any{"iss": "https://evil.example"}), 500, "internal_error")
}

func TestSigningInWithTelegram(t *testing.T) {
	w := newWorld(t)
	claims := map[string]any{}
	pretend := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		id, secret, _ := r.BasicAuth() // Telegram wants our secret here, and never in the form.
		if id != "777" || secret != "shh" || r.FormValue("client_secret") != "" || r.FormValue("code") != "good" || r.FormValue("code_verifier") == "" {
			rw.WriteHeader(http.StatusBadRequest)
			_, _ = rw.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		raw, _ := json.Marshal(claims)
		_ = json.NewEncoder(rw).Encode(map[string]string{"id_token": "e30." + base64.RawURLEncoding.EncodeToString(raw) + ".sig"})
	}))
	t.Cleanup(pretend.Close)
	server := httptest.NewServer(New(slog.New(slog.DiscardHandler), healthy(), w.rules, Secrets{
		Internal: "internal", Admin: "admin", SignIn: signin.Clients{Telegram: signin.Client{ID: "777", Secret: "shh", URL: pretend.URL}},
	}))
	t.Cleanup(server.Close)
	w.url = server.URL

	post := func(code string) reply {
		return w.send("POST", "/internal/sign-in/telegram", "internal", map[string]any{
			"code": code, "redirect_uri": "https://x/back", "verifier": strings.Repeat("v", 43),
		})
	}
	enter := func(code string, id int64, change map[string]any) reply {
		claims = map[string]any{
			"iss": "https://oauth.telegram.org", "aud": "777", "exp": time.Now().Add(time.Hour).Unix(), "sub": "1234123412341234123",
			"id": strconv.FormatInt(id, 10), "name": "Ravi", // The real Telegram sends the id as text.
		}
		for k, v := range change {
			claims[k] = v
		}
		return post(code)
	}
	const ravi = 7_000_000_001 // Newer Telegram ids do not fit in 32 bits.
	var in SignedIn
	w.get(enter("good", ravi, nil), 200, &in)
	first := w.who(in.Token)
	if first.Name != "Ravi" || first.Email != "" || first.WorkspaceID == "" {
		t.Errorf("who: %+v", first)
	}
	w.get(enter("good", ravi, map[string]any{"name": "Ravi K"}), 200, &in)
	if again := w.who(in.Token); again.WorkspaceID != first.WorkspaceID || again.Name != "Ravi K" {
		t.Errorf("signing in again: %+v, first %+v", again, first)
	}
	w.get(enter("good", 0, map[string]any{"id": ravi, "aud": 777}), 200, &in) // Its guide shows a number.
	if w.who(in.Token).WorkspaceID != first.WorkspaceID {
		t.Error("an id sent as a number is someone else")
	}
	w.get(enter("good", ravi+1, nil), 200, &in)
	if w.who(in.Token).WorkspaceID == first.WorkspaceID {
		t.Error("two people share a workspace")
	}

	// Someone who used the bot first finds the same workspace on the website.
	fromBot := w.workspace()
	id, err := parseID("ws", fromBot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(t.Context(), "INSERT INTO telegram_accounts (telegram_user_id, workspace_id, chat_id) VALUES (55, $1, 55)", id); err != nil {
		t.Fatal(err)
	}
	w.want(enter("bad", 55, nil), 401, "signed_out") // From here on, Telegram says it is person 55.
	var group sync.WaitGroup
	for range 6 { // All at once must still be one person.
		group.Go(func() {
			if r := post("good"); r.status != 200 {
				t.Errorf("at once: %d %s", r.status, r.body)
			}
		})
	}
	group.Wait()
	w.get(enter("good", 55, nil), 200, &in)
	if got := w.who(in.Token).WorkspaceID; got != fromBot {
		t.Errorf("workspace %s, the bot made %s", got, fromBot)
	}
	var people int
	if err := w.pool.QueryRow(t.Context(), "SELECT count(*) FROM users").Scan(&people); err != nil || people != 3 {
		t.Errorf("%d people, want 3 (%v)", people, err)
	}

	w.want(enter("bad", ravi, nil), 401, "signed_out")
	w.want(enter("good", 0, nil), 500, "internal_error")
	w.want(enter("good", 0, map[string]any{"id": "ravi"}), 500, "internal_error")
	w.want(enter("good", ravi, map[string]any{"aud": "another bot"}), 500, "internal_error")
	w.want(enter("good", ravi, map[string]any{"iss": "https://accounts.google.com"}), 500, "internal_error")
	w.want(enter("good", ravi, map[string]any{"exp": 1}), 500, "internal_error")
	off := w.send("POST", "/internal/sign-in/google", "internal", map[string]any{"code": "x", "redirect_uri": "x", "verifier": strings.Repeat("v", 43)})
	w.want(off, 503, "not_available_yet")
}

func TestSamplesAndFavourites(t *testing.T) {
	w := newWorld(t)
	me, other := w.person("me@example.com", "starter"), w.person("other@example.com", "starter")
	find := func(session, query string) []Voice {
		var page list[Voice]
		w.get(w.as(session, "GET", "/v1/voices?"+query, nil), 200, &page)
		return page.Items
	}
	asha, dev := find(me, "search=asha")[0].ID, find(me, "search=dev")[0].ID

	if r := w.as(me, "GET", "/v1/voices/"+asha+"/sample", nil); r.status != 200 || string(r.body) != string(cartesiatest.Audio("lib-asha")) || r.header.Get("Content-Type") != "audio/wav" {
		t.Errorf("sample: %d %q", r.status, r.body)
	}
	w.want(w.as(me, "GET", "/v1/voices/"+dev+"/sample", nil), 404, "not_found")

	if r := w.as(me, "PUT", "/v1/voices/"+asha+"/favourite", nil); r.status != 204 {
		t.Fatalf("favourite: %d %s", r.status, r.body)
	}
	_ = w.as(me, "PUT", "/v1/voices/"+asha+"/favourite", nil) // Twice is fine.
	if got := find(me, "favourites=true"); len(got) != 1 || got[0].ID != asha || !got[0].Favourite {
		t.Errorf("favourites: %+v", got)
	}
	if len(find(other, "favourites=true")) != 0 || find(other, "search=asha")[0].Favourite {
		t.Error("favourites leaked to someone else")
	}
	_ = w.as(me, "DELETE", "/v1/voices/"+asha+"/favourite", nil)
	if len(find(me, "favourites=true")) != 0 {
		t.Error("the mark was not removed")
	}
}

func TestOwnVoiceSampleIsTheLatestSpeech(t *testing.T) {
	w := newWorld(t)
	me, other := w.person("me@example.com", "starter"), w.person("other@example.com", "starter")
	var voice Voice
	w.get(w.as(me, "POST", "/v1/voices/clone", cloneRequest(t, audiotest.WAV(12*time.Second), map[string]string{"look": "mango"})), 201, &voice)
	if voice.Look != "mango" {
		t.Errorf("look %q", voice.Look)
	}
	sample := "/v1/voices/" + voice.ID + "/sample"
	w.want(w.as(me, "GET", sample, nil), 404, "not_found")
	if r := w.as(me, "POST", "/v1/speech", map[string]any{"voice_id": voice.ID, "text": "It is me"}); r.status != 200 {
		t.Fatalf("speech: %d %s", r.status, r.body)
	}
	if r := w.as(me, "GET", sample, nil); string(r.body) != string(cartesiatest.Audio("It is me")) {
		t.Errorf("sample: %d %q", r.status, r.body)
	}
	w.want(w.as(other, "GET", sample, nil), 404, "not_found")
	w.want(w.as(other, "PUT", "/v1/voices/"+voice.ID+"/favourite", nil), 404, "not_found")
}

func TestTranscribing(t *testing.T) {
	w := newWorld(t)
	me := w.person("me@example.com", "starter")
	send := func(session string, length time.Duration, language string) reply {
		return w.as(session, "POST", "/v1/transcriptions", newForm(t, map[string]string{"language": language}, map[string][]byte{"audio": audiotest.WAV(length)}))
	}
	var job Job
	w.get(send(me, 2500*time.Millisecond, "hi"), 201, &job)
	if job.Text != "Heard in hi." || job.Title != "Heard in hi." || job.Kind != "transcription" || *job.CreditsUsed != 3 {
		t.Errorf("job: %+v", job)
	}
	w.want(send(me, time.Second, "xx"), 400, "invalid_request")
	w.want(send(me, 16*time.Minute, "en"), 400, "unsupported_audio")
	w.want(send(w.person("free@example.com", ""), time.Second, "en"), 402, "no_active_plan")
	w.provider.FailNext(500)
	w.want(send(me, time.Second, "en"), 503, "provider_unavailable")
	w.provider.FailNext(400)
	w.want(send(me, time.Second, "en"), 400, "unsupported_audio")
	w.balanced(w.who(me).WorkspaceID)
	var mine Me
	w.get(w.as(me, "GET", "/v1/me", nil), 200, &mine)
	if mine.Credits.Available != 40_000-3 || mine.Credits.Held != 0 {
		t.Errorf("credits: %+v", mine.Credits)
	}
}

func TestRemovedWorkCanComeBackForADay(t *testing.T) {
	w := newWorld(t)
	me, other := w.person("me@example.com", "starter"), w.person("other@example.com", "starter")
	var page list[Voice]
	w.get(w.as(me, "GET", "/v1/voices?search=asha", nil), 200, &page)
	r := w.as(me, "POST", "/v1/speech", map[string]any{"voice_id": page.Items[0].ID, "text": "A secret"})
	job := "/v1/jobs/" + r.header.Get("X-Job-Id")

	w.want(w.as(other, "DELETE", job, nil), 404, "not_found")
	if r := w.as(me, "DELETE", job, nil); r.status != 204 {
		t.Fatalf("remove: %d %s", r.status, r.body)
	}
	w.want(w.as(me, "GET", job+"/audio", nil), 404, "not_found")
	var jobs list[Job]
	w.get(w.as(me, "GET", "/v1/jobs", nil), 200, &jobs)
	if len(jobs.Items) != 0 {
		t.Error("removed work is still listed")
	}
	w.want(w.as(other, "POST", job+"/restore", nil), 404, "not_found")
	if r := w.as(me, "POST", job+"/restore", nil); r.status != 200 {
		t.Fatalf("restore: %d %s", r.status, r.body)
	}
	if r := w.as(me, "GET", job+"/audio", nil); r.status != 200 {
		t.Errorf("audio after restoring: %d", r.status)
	}

	_ = w.as(me, "DELETE", job, nil)
	if _, err := w.pool.Exec(t.Context(), "UPDATE jobs SET removed_at = now() - interval '25 hours'"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := w.rules.Upkeep(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	w.want(w.as(me, "POST", job+"/restore", nil), 404, "not_found")
	var left int
	err := w.pool.QueryRow(t.Context(), "SELECT count(*) FROM jobs WHERE input::text LIKE '%secret%' OR title <> '' OR output_asset_id IS NOT NULL").Scan(&left)
	if err != nil || left != 0 {
		t.Errorf("%d jobs still hold what was removed (%v)", left, err)
	}
	w.balanced(w.who(me).WorkspaceID)
}

// Nobody gets anything without a plan. This walks every operation there is, so a new one cannot be
// left open by mistake.
func TestNothingOpensWithoutAPlan(t *testing.T) {
	w := newWorld(t)
	stranger, ended := w.person("new@example.com", ""), w.person("old@example.com", "creator")
	if who := w.who(stranger); who.Active || who.Returning {
		t.Errorf("new: %+v", who)
	}
	if who := w.who(ended); !who.Active || !who.Returning {
		t.Errorf("paying: %+v", who)
	}
	key := w.key(w.who(ended).WorkspaceID, nil)
	w.want(w.as(ended, "GET", "/v1/voices", nil), 200, "")
	if _, err := w.pool.Exec(t.Context(), "UPDATE subscriptions SET current_period_start = now() - interval '31 days', current_period_end = now() - interval '1 second', access_until = now() - interval '1 second'"); err != nil {
		t.Fatal(err)
	}
	if who := w.who(ended); who.Active || !who.Returning { // The very second it ends, before any upkeep.
		t.Errorf("ended: %+v", who)
	}

	var spec struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	w.get(w.send("GET", "/openapi.json", "", nil), 200, &spec)
	tried := 0
	for path, methods := range spec.Paths {
		if !strings.HasPrefix(path, "/v1/") || path == "/v1/me" {
			continue
		}
		for method := range methods {
			if len(method) > 6 { // "parameters" is not a method.
				continue
			}
			tried++
			w.sql("DELETE FROM request_counts") // There are more operations than someone may try in a minute.
			at := strings.NewReplacer("{id}", publicID("voice", uuid.New()), "{accent}", "british", "{code}", "ABC").Replace(path)
			for name, r := range map[string]reply{
				"new":   w.as(stranger, strings.ToUpper(method), at, nil),
				"ended": w.as(ended, strings.ToUpper(method), at, nil),
			} {
				if r.status != 402 || r.code() != "no_active_plan" {
					t.Errorf("%s: %s %s is open: %d %s", name, method, path, r.status, r.body)
				}
			}
		}
	}
	w.want(w.send("GET", "/v1/voices", key, nil), 402, "no_active_plan")
	if tried < 15 {
		t.Errorf("only %d operations tried", tried)
	}
	var me Me
	w.get(w.as(stranger, "GET", "/v1/me", nil), 200, &me)
	if me.Plan != nil || me.Credits.Available != 0 {
		t.Errorf("me: %+v", me)
	}
}

func TestFindingEarlierWork(t *testing.T) {
	w := newWorld(t)
	me, other := w.person("meera@example.com", "creator"), w.person("other@example.com", "creator")
	voice := w.voiceAs(me, "asha")
	for _, text := range []string{"Good morning. The parcel leaves today, and the MANGO sweets are in it.", "नमस्ते दुनिया", "100% sure_thing"} {
		if r := w.as(me, "POST", "/v1/speech", map[string]any{"voice_id": voice, "text": text}); r.status != 200 {
			t.Fatal(r.status)
		}
	}
	if r := w.as(other, "POST", "/v1/speech", map[string]any{"voice_id": voice, "text": "a mango of someone else"}); r.status != 200 {
		t.Fatal(r.status)
	}
	for query, found := range map[string]int{
		"": 3, "?search=mango": 1, "?search=" + url.QueryEscape("दुनिया"): 1, "?search=" + url.QueryEscape("%"): 1, "?search=_": 1, "?search=nowhere": 0,
		"?kind=speech": 3, "?kind=transcription": 0, "?source=web": 3, "?source=telegram": 0, "?source=web&search=sure": 1,
	} {
		var jobs list[Job]
		w.get(w.as(me, "GET", "/v1/jobs"+query, nil), 200, &jobs)
		if len(jobs.Items) != found {
			t.Errorf("%s found %d, want %d", query, len(jobs.Items), found)
		}
	}
	w.want(w.as(me, "GET", "/v1/jobs?kind=dance", nil), 400, "invalid_request")
}
