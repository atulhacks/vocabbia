package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/dbtest"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

func healthy() Checks {
	return Checks{
		Database: func(context.Context) error { return nil },
		Worker:   func(context.Context) (bool, error) { return true, nil },
	}
}

func get(handler http.Handler, path string) *httptest.ResponseRecorder {
	answer := httptest.NewRecorder()
	handler.ServeHTTP(answer, httptest.NewRequest(http.MethodGet, path, nil))
	return answer
}

func errorBody(t *testing.T, answer *httptest.ResponseRecorder) ErrorDetails {
	t.Helper()
	var body Error
	if err := json.Unmarshal(answer.Body.Bytes(), &body); err != nil {
		t.Fatalf("not our error shape: %s", answer.Body)
	}
	if body.Body.RequestID == "" || body.Body.RequestID != answer.Header().Get("X-Request-Id") {
		t.Errorf("request id %q does not match the header", body.Body.RequestID)
	}
	return body.Body
}

func TestHealthIgnoresTheDatabase(t *testing.T) {
	checks := healthy()
	checks.Database = func(context.Context) error { return errors.New("down") }
	if got := get(New(slog.New(slog.DiscardHandler), checks, nil, Secrets{}), "/healthz").Code; got != http.StatusOK {
		t.Errorf("status %d: the host would restart us for no reason", got)
	}
}

func TestReadyNamesThePartThatIsDown(t *testing.T) {
	checks := healthy()
	api := New(slog.New(slog.DiscardHandler), checks, nil, Secrets{})
	if got := get(api, "/readyz"); got.Code != http.StatusOK {
		t.Errorf("status %d: %s", got.Code, got.Body)
	}
	// A database that never answers must not hang the check.
	checks.Database = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	got := get(New(slog.New(slog.DiscardHandler), checks, nil, Secrets{}), "/readyz")
	want := `{"status":"down","parts":{"database":"down","worker":"ok"}}`
	if got.Code != http.StatusServiceUnavailable || strings.TrimSpace(got.Body.String()) != want {
		t.Errorf("got %d %s", got.Code, got.Body)
	}
}

func TestErrorsShareOneShapeAndNeverLeak(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test", "1"))
	type input struct {
		Body struct {
			Text string `json:"text" minLength:"3"`
		}
	}
	huma.Post(api, "/say", func(ctx context.Context, in *input) (*struct{}, error) {
		if in.Body.Text == "broken" {
			return nil, explain(ctx, errors.New("password=hunter2"))
		}
		return nil, refuse(ctx, core.NotEnoughCredits, "This needs 10 credits.", map[string]any{"needed": 10})
	})
	mux.HandleFunc("/panic", func(http.ResponseWriter, *http.Request) { panic("hunter2") })
	handler := observe(log, mux)

	for _, test := range []struct {
		name, body string
		status     int
		want       code
	}{
		{"our own error", `{"text":"hello"}`, 402, code(core.NotEnoughCredits)},
		{"a surprise", `{"text":"broken"}`, 500, code(core.Internal)},
		{"a field that breaks a rule", `{"text":"x"}`, 400, code(core.InvalidRequest)},
		{"a body that is not JSON", `{"text":`, 400, code(core.InvalidRequest)},
	} {
		t.Run(test.name, func(t *testing.T) {
			answer := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/say", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(answer, request)
			if body := errorBody(t, answer); answer.Code != test.status || body.Code != test.want {
				t.Errorf("got %d %+v", answer.Code, body)
			}
			if strings.Contains(answer.Body.String(), "hunter2") {
				t.Error("the answer leaked an internal detail")
			}
		})
	}
	t.Run("a panic", func(t *testing.T) {
		answer := get(handler, "/panic")
		if body := errorBody(t, answer); answer.Code != 500 || body.Code != code(core.Internal) {
			t.Errorf("got %d %+v", answer.Code, body)
		}
	})
	if !strings.Contains(logs.String(), "unexpected error") {
		t.Error("the surprise was not logged")
	}
}

func TestUnknownAddress(t *testing.T) {
	answer := get(New(slog.New(slog.DiscardHandler), healthy(), nil, Secrets{}), "/nope")
	if body := errorBody(t, answer); answer.Code != http.StatusNotFound || body.Code != code(core.NotFound) {
		t.Errorf("got %d %+v", answer.Code, body)
	}
}

func TestReferenceIsGenerated(t *testing.T) {
	answer := get(New(slog.New(slog.DiscardHandler), healthy(), nil, Secrets{}), "/openapi.json")
	if answer.Code != http.StatusOK || !strings.Contains(answer.Body.String(), `"openapi":"3.1`) {
		t.Errorf("got %d %.200s", answer.Code, answer.Body)
	}
}
