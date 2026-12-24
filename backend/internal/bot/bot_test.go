package bot_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	telegram "github.com/go-telegram/bot"

	"github.com/atulhacks/vocabbia/backend/internal/bot"
)

const update = `{"update_id":1,"message":{"message_id":1,"date":0,"text":"/start",
	"chat":{"id":7,"type":"private","first_name":"Ravi"},
	"from":{"id":7,"is_bot":false,"first_name":"Ravi"}}}`

// setup runs the bot against a pretend Telegram, so nothing leaves the test.
func setup(t *testing.T) (send func(secret string) int, calls <-chan string) {
	t.Helper()
	received := make(chan string, 5)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- r.URL.Path + " " + string(body)
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":2,"date":0,"chat":{"id":7,"type":"private"}}}`))
	}))
	t.Cleanup(fake.Close)
	handler, err := bot.New(t.Context(), slog.New(slog.DiscardHandler),
		bot.Settings{Token: "1:test", Secret: "right"}, telegram.WithServerURL(fake.URL))
	if err != nil {
		t.Fatal(err)
	}
	return func(secret string) int {
		request := httptest.NewRequest(http.MethodPost, "/telegram", strings.NewReader(update))
		request.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, request)
		return answer.Code
	}, received
}

func TestAnswersAMessageFromTelegram(t *testing.T) {
	send, calls := setup(t)
	// Telegram sends an update again when we are still starting, so the test does too.
	deadline := time.Now().Add(5 * time.Second)
	for send("right") != http.StatusOK {
		if time.Now().After(deadline) {
			t.Fatal("the bot never accepted the update")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case call := <-calls:
		if !strings.Contains(call, "sendMessage") || !strings.Contains(call, "Bia") {
			t.Errorf("unexpected call: %s", call)
		}
	case <-time.After(5 * time.Second):
		t.Error("no reply was sent")
	}
}

func TestIgnoresAnyoneWithoutTheSecret(t *testing.T) {
	send, calls := setup(t)
	if got := send("wrong"); got != http.StatusUnauthorized {
		t.Errorf("status %d, want 401", got)
	}
	select {
	case call := <-calls:
		t.Errorf("a stranger made the bot call %s", call)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestRunsWithoutAToken(t *testing.T) {
	handler, err := bot.New(t.Context(), slog.New(slog.DiscardHandler), bot.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	answer := httptest.NewRecorder()
	handler.ServeHTTP(answer, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if answer.Code != http.StatusOK {
		t.Errorf("status %d, want 200", answer.Code)
	}
}

func TestTheTokenNeverReachesTheLogs(t *testing.T) {
	var logs lockedBuffer
	handler, err := bot.New(t.Context(), slog.New(slog.NewTextHandler(&logs, nil)),
		bot.Settings{Token: "1:very-private", Secret: "right"}, telegram.WithServerURL("http://127.0.0.1:1"),
		telegram.WithNotAsyncHandlers(), telegram.WithWorkers(1))
	if err != nil {
		t.Fatal(err)
	}
	post := func(body string) int {
		request := httptest.NewRequest(http.MethodPost, "/telegram", strings.NewReader(body))
		request.Header.Set("X-Telegram-Bot-Api-Secret-Token", "right")
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, request)
		return answer.Code
	}
	// With one worker, the second update is taken only after the first reply has failed.
	for range 2 {
		for post(update) != http.StatusOK {
			time.Sleep(10 * time.Millisecond)
		}
	}
	post(`{"message": "my secret words`)
	if text := logs.String(); !strings.Contains(text, "connection refused") ||
		strings.Contains(text, "very-private") || strings.Contains(text, "secret words") {
		t.Errorf("logs: %s", text)
	}
}

// lockedBuffer can be read while the bot is still writing to it.
type lockedBuffer struct {
	mutex sync.Mutex
	text  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.text.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.text.String()
}
