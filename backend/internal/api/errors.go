package api

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/atulhacks/vocabbia/backend/internal/core"
)

// code lists every error code in the API reference, so the website's types know them too.
type code string

func (code) Schema(huma.Registry) *huma.Schema {
	names := make([]string, 0, len(core.Statuses))
	for name := range core.Statuses {
		names = append(names, string(name))
	}
	slices.Sort(names)
	schema := &huma.Schema{Type: huma.TypeString}
	for _, name := range names {
		schema.Enum = append(schema.Enum, name)
	}
	return schema
}

// Error is the body of every failed request.
type Error struct {
	Body    ErrorDetails `json:"error"`
	headers http.Header
}

// ErrorDetails says what went wrong and what to do next.
type ErrorDetails struct {
	Code      code           `json:"code"`
	Message   string         `json:"message" doc:"What happened and what to do next."`
	RequestID string         `json:"request_id"`
	Details   map[string]any `json:"details,omitempty"`
}

func (e *Error) Error() string { return e.Body.Message }

// GetStatus is the HTTP status that goes with the code.
func (e *Error) GetStatus() int { return core.Statuses[core.Code(e.Body.Code)] }

// GetHeaders adds Retry-After when waiting helps.
func (e *Error) GetHeaders() http.Header { return e.headers }

const surprise = "Something went wrong on our side. Please try again."

// explain turns any error into an answer. Only our own errors keep their words: everything else is
// logged for us and hidden from the customer.
func explain(ctx context.Context, err error) *Error {
	var known *core.Error
	if !errors.As(err, &known) {
		if r, ok := ctx.Value(requestKey{}).(request); ok && ctx.Err() == nil {
			r.log.Error("unexpected error", "request_id", r.id, "problem", err.Error())
		}
		known = &core.Error{Code: core.Internal, Message: surprise}
	}
	answer := &Error{Body: ErrorDetails{code(known.Code), known.Message, requestID(ctx), known.Details}}
	if known.RetryAfter > 0 {
		answer.headers = http.Header{"Retry-After": {strconv.Itoa(int(math.Ceil(known.RetryAfter.Seconds())))}}
	}
	return answer
}

func refuse(ctx context.Context, c core.Code, message string, details map[string]any) *Error {
	return explain(ctx, &core.Error{Code: c, Message: message, Details: details})
}

// writeError answers outside a handler, where the framework does not do it for us.
func writeError(w http.ResponseWriter, err *Error) {
	for name, values := range err.headers {
		w.Header()[name] = values
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(err.GetStatus())
	_ = json.NewEncoder(w).Encode(err)
}

func deny(hc huma.Context, err error) {
	_, w := humago.Unwrap(hc)
	writeError(w, explain(hc.Context(), err))
}
