package bot_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/atulhacks/vocabbia/backend/internal/bot"
	"github.com/atulhacks/vocabbia/backend/internal/bot/bottest"
	"github.com/atulhacks/vocabbia/backend/internal/language"
)

func TestRunsWithoutAToken(t *testing.T) {
	b, err := bot.New(slog.New(slog.DiscardHandler), bot.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	b.Introduce(t.Context())
	answer := httptest.NewRecorder()
	b.ServeHTTP(answer, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if answer.Code != http.StatusOK {
		t.Errorf("status %d, want 200", answer.Code)
	}
}

func TestIgnoresAnyoneWhoIsNotTelegram(t *testing.T) {
	telegram := bottest.New(t)
	b, err := bot.New(slog.New(slog.DiscardHandler), bot.Settings{Token: bottest.Token, API: "http://127.0.0.1:1", Server: telegram.URL})
	if err != nil {
		t.Fatal(err)
	}
	stranger := telegram.Person(b, 7, "Ravi", "en")
	stranger.Secret = "wrong"
	if got := stranger.Paid("a bill", 430, "a charge", true); got != http.StatusUnauthorized {
		t.Errorf("status %d, want 401", got)
	}
}

func TestIntroducesItself(t *testing.T) {
	telegram := bottest.New(t)
	b, err := bot.New(slog.New(slog.DiscardHandler), bot.Settings{Token: bottest.Token, Server: telegram.URL, Address: "https://bot.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	b.Introduce(t.Context())
	hooks := telegram.Calls("setWebhook")
	if len(hooks) != 1 || hooks[0].Values["url"] != "https://bot.example.com/telegram" || hooks[0].Values["secret_token"] != bot.Secret(bottest.Token) {
		t.Errorf("webhook: %+v", hooks)
	}
	if n := len(telegram.Calls("setMyCommands")); n != 2 {
		t.Errorf("commands were set %d times, want once for each language", n)
	}
}

// When our API is down, Telegram has to be told to ask again later. The token and people's words
// stay out of the logs.
func TestAsksTelegramToTryAgain(t *testing.T) {
	var logs lockedBuffer
	b, err := bot.New(slog.New(slog.NewTextHandler(&logs, nil)), bot.Settings{Token: bottest.Token, API: "http://127.0.0.1:1", Server: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	post := func(body string) int {
		request := httptest.NewRequest(http.MethodPost, "/telegram", strings.NewReader(body))
		request.Header.Set("X-Telegram-Bot-Api-Secret-Token", bot.Secret(bottest.Token))
		answer := httptest.NewRecorder()
		b.ServeHTTP(answer, request)
		return answer.Code
	}
	if got := post(`{"update_id":1,"message":{"message_id":1,"date":1,"text":"my secret words","chat":{"id":7,"type":"private"},"from":{"id":7,"first_name":"Ravi"}}}`); got != http.StatusServiceUnavailable {
		t.Errorf("status %d, want 503", got)
	}
	if got := post(`{"update_id":2,"message":{"message_id":1,"date":1,"text":"hi","chat":{"id":-7,"type":"group"},"from":{"id":7,"first_name":"Ravi"}}}`); got != http.StatusOK {
		t.Errorf("a group got %d, want to be ignored", got)
	}
	post(`{"message": "my secret words`)
	post(`{"update_id":3,"pre_checkout_query":{"id":"q","from":{"id":7,"first_name":"Ravi"},"currency":"XTR","total_amount":1,"invoice_payload":"x"}}`)
	if text := logs.String(); !strings.Contains(text, "connection refused") || strings.Contains(text, "very-private") || strings.Contains(text, "secret words") {
		t.Errorf("logs: %s", text)
	}
}

// Every language must say everything, with the same blanks to fill in.
func TestNoLanguageIsMissingWords(t *testing.T) {
	all := bot.Words()
	english := reflect.ValueOf(*all["en"])
	blanks := func(text string) string {
		var found []string
		for i := 0; i+1 < len(text); i++ {
			if text[i] == '%' {
				found = append(found, text[i:i+2])
				i++
			}
		}
		return strings.Join(found, "")
	}
	for code, w := range all {
		other := reflect.ValueOf(*w)
		for i := range english.NumField() {
			name, a, b := english.Type().Field(i).Name, english.Field(i), other.Field(i)
			switch a.Kind() {
			case reflect.String:
				if b.String() == "" || blanks(a.String()) != blanks(b.String()) {
					t.Errorf("%s: %s is %q, and in English %q", code, name, b, a)
				}
			case reflect.Map, reflect.Slice, reflect.Array:
				if a.Kind() == reflect.Array {
					for i := range b.Len() {
						if b.Index(i).String() == "" {
							t.Errorf("%s: %s misses number %d", code, name, i)
						}
					}
				}
				if a.Len() == 0 || a.Len() != b.Len() {
					t.Errorf("%s: %s has %d parts, and in English %d", code, name, b.Len(), a.Len())
				}
			}
		}
		if len([]rune(w.About)) > 512 || len([]rune(w.AboutShort)) > 120 || len([]rune(w.BillAbout)) > 255 {
			t.Errorf("%s: Telegram has no room for one of the descriptions", code)
		}
	}
}

func TestGuessesTheLanguage(t *testing.T) {
	for _, c := range []struct{ text, own, want string }{
		{"Hello there", "hi", "en"}, {"नमस्ते", "en", "hi"}, {"नमस्कार", "mr", "mr"}, {"Hola amigo", "es", "es"},
		{"12345", "ta", "ta"}, {"کیسے ہیں", "en", "ur"}, {"مرحبا", "en", "ar"}, {"こんにちは世界", "en", "ja"}, {"Hello नमस्ते", "en", "hi"},
	} {
		if got := language.Guess(c.text, c.own); got != c.want {
			t.Errorf("%q with a voice in %s: %s, want %s", c.text, c.own, got, c.want)
		}
	}
}

func TestSmallThings(t *testing.T) {
	id := "voice_0198c5b2-7f0e-7c11-9f4b-3a1f0a6b2c3d"
	if small := bot.Short(id); len(small) != 22 || bot.Long("voice", small) != id {
		t.Errorf("%s came back as %s", small, bot.Long("voice", small))
	}
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 150000: "1,50,000", 12345678: "1,23,45,678"} {
		if got := bot.Number(n); got != want {
			t.Errorf("%d is %s, want %s", n, got, want)
		}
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
