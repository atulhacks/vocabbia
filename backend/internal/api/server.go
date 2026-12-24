// Package api is the only door into Vocabbia: every business rule is behind it.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/google/uuid"
)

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
		if status >= http.StatusInternalServerError {
			if r, ok := ctx.Value(requestKey{}).(request); ok {
				r.log.Error("unexpected error", "request_id", r.id, "errors", errs)
			}
			return Fail(ctx, Internal, "Something went wrong on our side. Please try again.", nil)
		}
		if status != http.StatusUnprocessableEntity {
			return Fail(ctx, InvalidRequest, "The request is not valid: "+message+".", nil)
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
		return Fail(ctx, InvalidRequest, "Some of the request needs fixing.", map[string]any{"problems": problems})
	}
	// Used only to describe the error body in the API reference.
	huma.NewError = func(int, string, ...error) huma.StatusError { return &Error{} }
}

// New builds the API.
func New(log *slog.Logger, checks Checks) http.Handler {
	mux := http.NewServeMux()
	settings := huma.DefaultConfig("Vocabbia API", "1.0.0")
	settings.DocsPath = ""
	settings.CreateHooks = nil // No "$schema" field in every answer.
	settings.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"ApiKey": {Type: "http", Scheme: "bearer", Description: "An API key from the Vocabbia studio."},
	}
	api := humago.New(mux, settings)
	registerHealth(api, checks)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, Fail(r.Context(), NotFound, "There is nothing at this address.", nil))
	})
	return observe(log, mux)
}

func writeError(w http.ResponseWriter, err *Error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(err.GetStatus())
	_ = json.NewEncoder(w).Encode(err)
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
					writeError(recorder, Fail(ctx, Internal, "Something went wrong on our side. Please try again.", nil))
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
