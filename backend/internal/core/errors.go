package core

import (
	"errors"
	"net/http"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
)

// Code is one of the error codes explained in docs/API.md.
type Code string

// Every code. Statuses gives each one its HTTP status.
const (
	InvalidRequest      Code = "invalid_request"
	TextTooLong         Code = "text_too_long"
	UnsupportedAudio    Code = "unsupported_audio"
	InvalidKey          Code = "invalid_key"
	KeyExpired          Code = "key_expired"
	SignedOut           Code = "signed_out"
	NoActivePlan        Code = "no_active_plan"
	NotEnoughCredits    Code = "not_enough_credits"
	MissingScope        Code = "missing_scope"
	PlanUpgradeRequired Code = "plan_upgrade_required"
	ConsentRequired     Code = "consent_required"
	WorkspaceSuspended  Code = "workspace_suspended"
	NotFound            Code = "not_found"
	IdempotencyConflict Code = "idempotency_conflict"
	VoiceLimitReached   Code = "voice_limit_reached"
	AlreadySubscribed   Code = "already_subscribed"
	TooLate             Code = "too_late"
	RateLimited         Code = "rate_limited"
	TooManyAtOnce       Code = "too_many_at_once"
	Internal            Code = "internal_error"
	ProviderUnavailable Code = "provider_unavailable"
	QueueFull           Code = "queue_full"
	NotAvailableYet     Code = "not_available_yet"
	SoldOut             Code = "sold_out"
)

// Statuses maps every code to its HTTP status.
var Statuses = map[Code]int{
	InvalidRequest:      http.StatusBadRequest,
	TextTooLong:         http.StatusBadRequest,
	UnsupportedAudio:    http.StatusBadRequest,
	InvalidKey:          http.StatusUnauthorized,
	KeyExpired:          http.StatusUnauthorized,
	SignedOut:           http.StatusUnauthorized,
	NoActivePlan:        http.StatusPaymentRequired,
	NotEnoughCredits:    http.StatusPaymentRequired,
	MissingScope:        http.StatusForbidden,
	PlanUpgradeRequired: http.StatusForbidden,
	ConsentRequired:     http.StatusForbidden,
	WorkspaceSuspended:  http.StatusForbidden,
	NotFound:            http.StatusNotFound,
	IdempotencyConflict: http.StatusConflict,
	VoiceLimitReached:   http.StatusConflict,
	AlreadySubscribed:   http.StatusConflict,
	TooLate:             http.StatusConflict,
	RateLimited:         http.StatusTooManyRequests,
	TooManyAtOnce:       http.StatusTooManyRequests,
	Internal:            http.StatusInternalServerError,
	ProviderUnavailable: http.StatusServiceUnavailable,
	QueueFull:           http.StatusServiceUnavailable,
	NotAvailableYet:     http.StatusServiceUnavailable,
	SoldOut:             http.StatusConflict,
}

// Error is safe to show a customer.
type Error struct {
	Code       Code
	Message    string
	Details    map[string]any
	RetryAfter time.Duration
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

func fail(code Code, message string) *Error { return &Error{Code: code, Message: message} }

// providerError explains a provider problem without naming the provider or its limits.
func providerError(err error) error {
	switch {
	case errors.Is(err, cartesia.ErrAudio):
		return fail(UnsupportedAudio, "This recording could not be used. Try a clearer one in WAV, MP3, FLAC or OGG.")
	case errors.Is(err, cartesia.ErrRejected):
		return fail(InvalidRequest, "This voice could not say that. Check the language and the text.")
	case errors.Is(err, cartesia.ErrNotFound):
		return fail(NotFound, "This voice is no longer available. Please choose another.")
	case errors.Is(err, cartesia.ErrBusy):
		return &Error{Code: QueueFull, Message: "Lots of people are talking right now. Please try again in a moment.", RetryAfter: 10 * time.Second}
	case errors.Is(err, cartesia.ErrNotSetUp), errors.Is(err, cartesia.ErrQuota), errors.Is(err, cartesia.ErrUnavailable):
		return &Error{Code: ProviderUnavailable, Message: "Speech is not available right now. You have not been charged. Please try again soon.", RetryAfter: 30 * time.Second}
	}
	return err
}
