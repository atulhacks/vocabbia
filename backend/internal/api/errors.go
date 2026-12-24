package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"
)

// Code is one of the error codes explained in docs/API.md.
type Code string

// Every code the API can return. statuses gives each one its HTTP status.
const (
	InvalidRequest      Code = "invalid_request"
	TextTooLong         Code = "text_too_long"
	UnsupportedAudio    Code = "unsupported_audio"
	InvalidKey          Code = "invalid_key"
	KeyExpired          Code = "key_expired"
	NoActivePlan        Code = "no_active_plan"
	NotEnoughCredits    Code = "not_enough_credits"
	MissingScope        Code = "missing_scope"
	ConsentRequired     Code = "consent_required"
	WorkspaceSuspended  Code = "workspace_suspended"
	NotFound            Code = "not_found"
	IdempotencyConflict Code = "idempotency_conflict"
	VoiceLimitReached   Code = "voice_limit_reached"
	RateLimited         Code = "rate_limited"
	TooManyAtOnce       Code = "too_many_at_once"
	Internal            Code = "internal_error"
	ProviderUnavailable Code = "provider_unavailable"
	QueueFull           Code = "queue_full"
)

var statuses = map[Code]int{
	InvalidRequest:      http.StatusBadRequest,
	TextTooLong:         http.StatusBadRequest,
	UnsupportedAudio:    http.StatusBadRequest,
	InvalidKey:          http.StatusUnauthorized,
	KeyExpired:          http.StatusUnauthorized,
	NoActivePlan:        http.StatusPaymentRequired,
	NotEnoughCredits:    http.StatusPaymentRequired,
	MissingScope:        http.StatusForbidden,
	ConsentRequired:     http.StatusForbidden,
	WorkspaceSuspended:  http.StatusForbidden,
	NotFound:            http.StatusNotFound,
	IdempotencyConflict: http.StatusConflict,
	VoiceLimitReached:   http.StatusConflict,
	RateLimited:         http.StatusTooManyRequests,
	TooManyAtOnce:       http.StatusTooManyRequests,
	Internal:            http.StatusInternalServerError,
	ProviderUnavailable: http.StatusServiceUnavailable,
	QueueFull:           http.StatusServiceUnavailable,
}

// Schema lists every code in the API reference, so the website's types know them too.
func (Code) Schema(huma.Registry) *huma.Schema {
	names := make([]string, 0, len(statuses))
	for code := range statuses {
		names = append(names, string(code))
	}
	slices.Sort(names)
	schema := &huma.Schema{Type: huma.TypeString}
	for _, name := range names {
		schema.Enum = append(schema.Enum, name)
	}
	return schema
}

// Error is the body of every failed request. Its message is safe to show a customer.
type Error struct {
	Body ErrorDetails `json:"error"`
}

// ErrorDetails says what went wrong and what to do next.
type ErrorDetails struct {
	Code      Code           `json:"code"`
	Message   string         `json:"message" doc:"What happened and what to do next."`
	RequestID string         `json:"request_id"`
	Details   map[string]any `json:"details,omitempty"`
}

func (e *Error) Error() string { return e.Body.Message }

// GetStatus is the HTTP status that goes with the code.
func (e *Error) GetStatus() int { return statuses[e.Body.Code] }

// Fail builds an error for a handler to return.
func Fail(ctx context.Context, code Code, message string, details map[string]any) *Error {
	return &Error{ErrorDetails{code, message, requestID(ctx), details}}
}
