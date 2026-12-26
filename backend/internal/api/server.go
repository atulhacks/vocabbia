// Package api is the only door into Vocabbia: every business rule is behind it.
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/signin"
)

// Secrets open the doors that are not for customers. An empty one keeps its door shut.
type Secrets struct {
	Internal string // the website and the bot
	Admin    string // whoever runs Vocabbia
	SignIn   signin.Clients
	Address  string // where developers reach this API
	Anyone   bool   // sign in as anyone, with no password: only on a developer's computer
}

// Checks say whether each part we depend on is working.
type Checks struct {
	Database func(context.Context) error
	Worker   func(context.Context) (bool, error)
}

type requestKey struct{}

// request is what one request carries through the handlers.
type request struct {
	id  string
	log *slog.Logger
}

func requestID(ctx context.Context) string {
	if r, ok := ctx.Value(requestKey{}).(request); ok {
		return r.id
	}
	return ""
}

func init() {
	// Huma keeps this hook global. It turns the framework's own errors into our shape.
	huma.NewErrorWithContext = func(hc huma.Context, status int, message string, errs ...error) huma.StatusError {
		ctx := hc.Context()
		switch {
		case status >= http.StatusInternalServerError:
			return explain(ctx, errors.Join(append(errs, errors.New(message))...))
		case status == http.StatusRequestEntityTooLarge:
			return refuse(ctx, core.InvalidRequest, "The request is too large.", nil)
		case status != http.StatusUnprocessableEntity:
			return refuse(ctx, core.InvalidRequest, "The request is not valid: "+message+".", nil)
		}
		problems := make([]map[string]string, 0, len(errs))
		for _, err := range errs {
			if d, ok := err.(huma.ErrorDetailer); ok {
				detail := d.ErrorDetail()
				problems = append(problems, map[string]string{
					"field": strings.TrimPrefix(detail.Location, "body."), "message": detail.Message,
				})
			}
		}
		return refuse(ctx, core.InvalidRequest, "Some of the request needs fixing.", map[string]any{"problems": problems})
	}
	// Used only to describe the error body in the API reference.
	huma.NewError = func(int, string, ...error) huma.StatusError { return &Error{} }
}

// New builds the API.
func New(log *slog.Logger, checks Checks, rules *core.Core, secrets Secrets) http.Handler {
	mux := http.NewServeMux()
	settings := huma.DefaultConfig("Vocabbia API", "1.0.0")
	settings.DocsPath = ""
	settings.CreateHooks = nil // No "$schema" field in every answer.
	settings.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"ApiKey":   {Type: "http", Scheme: "bearer", Description: "An API key from the Vocabbia studio."},
		"Internal": {Type: "http", Scheme: "bearer"},
		"Admin":    {Type: "http", Scheme: "bearer"},
	}
	if secrets.Address != "" {
		settings.Servers = []*huma.Server{{URL: secrets.Address}} // The documentation takes the address from here.
	}
	api := humago.New(mux, settings)
	registerHealth(api, checks)
	if rules != nil {
		registerCustomer(api, rules, secrets)
		registerInternal(api, rules, secrets)
		registerPeople(api, rules, secrets)
		registerAdmin(api, rules, secrets)
		registerStaff(api, checks, rules, secrets)
		registerPublic(api, rules, secrets)
		registerBilling(api, rules, secrets)
		registerTelegram(api, rules, secrets)
		registerWebhooks(api, rules, secrets)
		mux.HandleFunc("POST /webhooks/razorpay", paymentNotice(rules))
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, refuse(r.Context(), core.NotFound, "There is nothing at this address.", nil))
	})
	return observe(log, mux)
}

// observe gives each request an id, logs it, and turns a panic into a normal error.
func observe(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		// The id is always ours: accepting one from outside would let callers fake log entries.
		id := "req_" + uuid.NewString()
		ctx := context.WithValue(r.Context(), requestKey{}, request{id, log})
		w.Header().Set("X-Request-Id", id)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		recorder := &recorder{ResponseWriter: w}

		defer func() {
			if problem := recover(); problem != nil {
				if err, ok := problem.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(problem)
				}
				log.Error("panic", "request_id", id, "problem", problem)
				if recorder.status == 0 {
					writeError(recorder, refuse(ctx, core.Internal, surprise, nil))
				}
			}
			if r.URL.Path != "/healthz" {
				log.Info("request", "request_id", id, "method", r.Method, "path", r.URL.Path,
					"status", recorder.status, "ms", time.Since(started).Milliseconds())
			}
		}()
		next.ServeHTTP(recorder, r.WithContext(ctx))
	})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(data)
}

// Unwrap lets handlers flush, which streaming speech needs.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
