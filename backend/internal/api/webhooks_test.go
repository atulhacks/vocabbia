package api

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/webhook"
)

// shop is a customer's own server.
type shop struct {
	url    string
	mutex  sync.Mutex
	status int
	got    []heard
}

type heard struct {
	header http.Header
	body   []byte
}

func newShop(t *testing.T) *shop {
	t.Helper()
	s := &shop{status: 204}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mutex.Lock()
		defer s.mutex.Unlock()
		s.got = append(s.got, heard{r.Header, body})
		w.WriteHeader(s.status)
	}))
	t.Cleanup(server.Close)
	s.url = server.URL
	return s
}

func (s *shop) answers(status int) { s.mutex.Lock(); defer s.mutex.Unlock(); s.status = status }

func (s *shop) heard() []heard {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return append([]heard{}, s.got...)
}

func (s *shop) waitFor(t *testing.T, n int) []heard {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if got := s.heard(); len(got) >= n {
			return got
		}
	}
	t.Fatalf("heard %d messages, want %d", len(s.heard()), n)
	return nil
}

func (w *world) hook(workspace, address string) (id, secret string) {
	w.t.Helper()
	var made struct {
		Webhook Webhook
		Secret  string
	}
	w.get(w.send("POST", "/internal/workspaces/"+workspace+"/webhooks", "internal", map[string]any{"url": address}), 201, &made)
	return made.Webhook.ID, made.Secret
}

func (w *world) deliveries(workspace, hook string) []Delivery {
	w.t.Helper()
	var sent list[Delivery]
	w.get(w.send("GET", "/internal/workspaces/"+workspace+"/webhooks/"+hook+"/deliveries", "internal", nil), 200, &sent)
	return sent.Items
}

func TestWebhooks(t *testing.T) {
	w := newWorld(t)
	w.work()
	workspace, key := w.customer("creator")
	server := newShop(t)
	hook, secret := w.hook(workspace, server.url)
	path := "/internal/workspaces/" + workspace + "/webhooks"

	// A test, right away.
	var sent Delivery
	w.get(w.send("POST", path+"/"+hook+"/test", "internal", nil), 200, &sent)
	if sent.State != "delivered" || sent.Event != "webhook.test" || *sent.Status != 204 {
		t.Errorf("test: %+v", sent)
	}

	// A long script made with a key.
	script := map[string]any{"voice_id": w.voice(key, "Dev"), "text": strings.Repeat("Once upon a time. ", 100)}
	var job Job
	w.get(w.send("POST", "/v1/speech/jobs", key, script), 202, &job)
	got := server.waitFor(t, 2)[1]
	var event struct {
		Type string
		Data struct {
			ID, Kind, Status string
			Credits          int64 `json:"credits_used"`
		}
	}
	if err := json.Unmarshal(got.body, &event); err != nil {
		t.Fatal(err)
	}
	if event.Type != "job.succeeded" || event.Data.ID != job.ID || event.Data.Status != "succeeded" || event.Data.Credits != 1799 || strings.Contains(string(got.body), "Once upon") {
		t.Errorf("event: %s", got.body)
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	at, _ := strconv.ParseInt(got.header.Get("webhook-timestamp"), 10, 64)
	if want := webhook.Sign(raw, got.header.Get("webhook-id"), time.Unix(at, 0), got.body); got.header.Get("webhook-signature") != want || !strings.HasPrefix(got.header.Get("webhook-id"), "msg_") {
		t.Errorf("signature %s, want %s", got.header.Get("webhook-signature"), want)
	}

	// Live speech, and work from the studio, is no news.
	w.send("POST", "/v1/speech", key, map[string]any{"voice_id": script["voice_id"], "text": "Hello"})
	w.get(w.send("POST", "/v1/speech/jobs", "internal", script, "X-Workspace-Id", workspace, "X-Source", "web"), 202, &job)
	// A failure is. This one comes last, so if the others had sent anything, it would be here first.
	w.finished(key, job.ID)
	w.provider.FailNext(400)
	w.get(w.send("POST", "/v1/speech/jobs", key, script), 202, &job)
	if got := server.waitFor(t, 3); !strings.Contains(string(got[2].body), `"job.failed"`) || !strings.Contains(string(got[2].body), `"invalid_request"`) || len(got) != 3 {
		t.Errorf("after a failure: %s", got[2].body)
	}

	// Nobody else can see or touch it.
	stranger, _ := w.customer("creator")
	for _, r := range []reply{
		w.send("GET", "/internal/workspaces/"+stranger+"/webhooks/"+hook+"/deliveries", "internal", nil),
		w.send("POST", "/internal/workspaces/"+stranger+"/webhooks/"+hook+"/test", "internal", nil),
		w.send("DELETE", "/internal/workspaces/"+stranger+"/webhooks/"+hook, "internal", nil),
	} {
		w.want(r, 404, "not_found")
	}
	w.want(w.send("GET", path, key, nil), 401, "invalid_key") // Not even with the customer's own key.

	starter, _ := w.customer("starter")
	w.want(w.send("POST", "/internal/workspaces/"+starter+"/webhooks", "internal", map[string]any{"url": server.url}), 403, "plan_upgrade_required")
	for range 4 {
		w.hook(workspace, server.url)
	}
	w.want(w.send("POST", path, "internal", map[string]any{"url": server.url}), 409, "too_late")

	if r := w.send("DELETE", path+"/"+hook, "internal", nil); r.status != 204 {
		t.Errorf("delete: %d", r.status)
	}
	w.balanced(workspace)
}

// finished waits for a job to end.
func (w *world) finished(key, id string) {
	w.t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		var job Job
		w.get(w.send("GET", "/v1/jobs/"+id, key, nil), 200, &job)
		if job.Status != "queued" && job.Status != "running" {
			return
		}
	}
	w.t.Fatal("the job never ended")
}

func TestWebhooksThatFail(t *testing.T) {
	w := newWorld(t)
	workspace, key := w.customer("creator")
	server := newShop(t)
	hook, _ := w.hook(workspace, server.url)
	script := map[string]any{"voice_id": w.voice(key, "Dev"), "text": strings.Repeat("Once upon a time. ", 100)}
	w.work()

	// A server that is down for a moment hears about it again, with the same id.
	server.answers(500)
	w.send("POST", "/v1/speech/jobs", key, script)
	server.waitFor(t, 1)
	server.answers(200)
	got := server.waitFor(t, 2)
	if got[0].header.Get("webhook-id") != got[1].header.Get("webhook-id") {
		t.Error("a retry has a new id")
	}
	time.Sleep(200 * time.Millisecond)
	if sent := w.deliveries(workspace, hook); len(sent) != 1 || sent[0].State != "delivered" || sent[0].Tries != 2 {
		t.Errorf("deliveries: %+v", sent)
	}

	// One that is gone for good is left alone, until its owner says otherwise.
	server.answers(410)
	w.send("POST", "/v1/speech/jobs", key, script)
	server.waitFor(t, 3)
	time.Sleep(300 * time.Millisecond)
	var hooks list[Webhook]
	w.get(w.send("GET", "/internal/workspaces/"+workspace+"/webhooks", "internal", nil), 200, &hooks)
	if hooks.Items[0].Stopped == nil {
		t.Error("a server that said it is gone is still called")
	}
	if sent := w.deliveries(workspace, hook); sent[0].State != "failed" {
		t.Errorf("deliveries: %+v", sent[0])
	}
	if r := w.send("POST", "/internal/workspaces/"+workspace+"/webhooks/"+hook+"/enable", "internal", nil); r.status != 204 {
		t.Errorf("enable: %d %s", r.status, r.body)
	}
	server.answers(200)
	w.send("POST", "/v1/speech/jobs", key, script)
	server.waitFor(t, 4)
}

func TestUsageBySourceAndKey(t *testing.T) {
	w := newWorld(t)
	workspace, key := w.customer("creator")
	say := map[string]any{"voice_id": w.voice(key, "Dev"), "text": "Hello"}
	w.send("POST", "/v1/speech", key, say)
	w.send("POST", "/v1/speech", "internal", say, "X-Workspace-Id", workspace, "X-Source", "web")
	for source, want := range map[string]int64{"": 10, "api": 5, "web": 5, "telegram": 0} {
		var days list[UsageDay]
		w.get(w.send("GET", "/v1/usage?days=7&source="+source, key, nil), 200, &days)
		var sum int64
		for _, d := range days.Items {
			sum += d.Credits
		}
		if sum != want {
			t.Errorf("%q used %d, want %d", source, sum, want)
		}
	}
	var keys KeyList
	w.get(w.send("GET", "/internal/workspaces/"+workspace+"/keys", "internal", nil), 200, &keys)
	if keys.Items[0].Used != 5 {
		t.Errorf("the key used %d", keys.Items[0].Used)
	}
}
