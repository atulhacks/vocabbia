// Package razorpay talks to Razorpay, which takes the money on the website. It asks for facts and
// never decides anything.
package razorpay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// What went wrong, in terms the rest of the program can act on.
var (
	ErrNotSetUp    = errors.New("razorpay is not set up")
	ErrUnavailable = errors.New("razorpay is not answering")
	ErrRefused     = errors.New("razorpay refused the request")
)

// Settings come from the environment.
type Settings struct {
	KeyID         string `env:"RAZORPAY_KEY_ID"`
	KeySecret     string `env:"RAZORPAY_KEY_SECRET"`
	WebhookSecret string `env:"RAZORPAY_WEBHOOK_SECRET"`
	URL           string `env:"RAZORPAY_URL" envDefault:"https://api.razorpay.com"` // Only tests change this.
}

// Client is safe for use by many goroutines.
type Client struct {
	Settings
	http *http.Client
}

// New returns a client. Without keys, it always answers ErrNotSetUp.
func New(s Settings) *Client {
	return &Client{s, &http.Client{Timeout: 15 * time.Second}}
}

// On says whether money can be taken.
func (c *Client) On() bool { return c.KeyID != "" && c.KeySecret != "" }

// Live says whether the money is real. Anything that is not clearly a live key counts as a test.
func (c *Client) Live() bool { return strings.HasPrefix(c.KeyID, "rzp_live_") }

// Status is a subscription's state in Razorpay's words.
type Status string

// Over means it will never charge again.
func (s Status) Over() bool { return s == "cancelled" || s == "completed" || s == "expired" }

// Subscription is what someone agreed to pay each month.
type Subscription struct {
	ID           string `json:"id"`
	PlanID       string `json:"plan_id"`
	Status       Status `json:"status"`
	CurrentStart int64  `json:"current_start"`
	CurrentEnd   int64  `json:"current_end"`
}

// Invoice is one month of a subscription.
type Invoice struct {
	ID           string `json:"id"`
	PaymentID    string `json:"payment_id"`
	Status       string `json:"status"`
	AmountPaid   int64  `json:"amount_paid"`
	Currency     string `json:"currency"`
	URL          string `json:"short_url"`
	BillingStart int64  `json:"billing_start"`
	BillingEnd   int64  `json:"billing_end"`
	PaidAt       int64  `json:"paid_at"`
}

// Payment is money that arrived, and how much of it went back.
type Payment struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Refunded int64  `json:"amount_refunded"`
}

// CreatePlan makes a monthly plan. Razorpay never lets one be changed or deleted.
func (c *Client) CreatePlan(ctx context.Context, name string, amount int64) (string, error) {
	var made struct{ ID string }
	err := c.ask(ctx, http.MethodPost, "/v1/plans", map[string]any{
		"period": "monthly", "interval": 1,
		"item": map[string]any{"name": name, "amount": amount, "currency": "INR"},
	}, &made)
	return made.ID, err
}

// Months is how long a subscription goes on if nobody cancels it.
const Months = 60

// Subscribe starts a subscription that waits to be paid for.
func (c *Client) Subscribe(ctx context.Context, plan, workspace string, payBefore time.Time) (*Subscription, error) {
	var made Subscription
	err := c.ask(ctx, http.MethodPost, "/v1/subscriptions", map[string]any{
		"plan_id": plan, "total_count": Months, "quantity": 1, "expire_by": payBefore.Unix(),
		"customer_notify": true, "notes": map[string]string{"workspace": workspace},
	}, &made)
	if err == nil && made.ID == "" {
		err = fmt.Errorf("%w: a subscription without an id", ErrUnavailable)
	}
	return &made, err
}

// Subscription asks how one is doing.
func (c *Client) Subscription(ctx context.Context, id string) (*Subscription, error) {
	var s Subscription
	return &s, c.ask(ctx, http.MethodGet, "/v1/subscriptions/"+url.PathEscape(id), nil, &s)
}

// Invoices lists the months of a subscription.
func (c *Client) Invoices(ctx context.Context, subscription string) ([]Invoice, error) {
	var page struct{ Items []Invoice }
	err := c.ask(ctx, http.MethodGet, "/v1/invoices?count=100&subscription_id="+url.QueryEscape(subscription), nil, &page)
	return page.Items, err
}

// Cancel stops the payments, now or once the month that is paid for ends. It cannot be undone.
func (c *Client) Cancel(ctx context.Context, id string, atMonthEnd bool) error {
	return c.ask(ctx, http.MethodPost, "/v1/subscriptions/"+url.PathEscape(id)+"/cancel",
		map[string]any{"cancel_at_cycle_end": atMonthEnd}, &struct{}{})
}

// Payment looks one up.
func (c *Client) Payment(ctx context.Context, id string) (*Payment, error) {
	var p Payment
	return &p, c.ask(ctx, http.MethodGet, "/v1/payments/"+url.PathEscape(id), nil, &p)
}

// Refund sends money back. Asking again with the same key does nothing more.
func (c *Client) Refund(ctx context.Context, payment string, amount int64, key string) error {
	return c.ask(ctx, http.MethodPost, "/v1/payments/"+url.PathEscape(payment)+"/refund",
		map[string]any{"amount": amount, "speed": "normal"}, &struct{}{}, "X-Refund-Idempotency", key)
}

func (c *Client) ask(ctx context.Context, method, path string, send, into any, headers ...string) error {
	if !c.On() {
		return ErrNotSetUp
	}
	var body io.Reader
	if send != nil {
		raw, err := json.Marshal(send)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.URL+path, body)
	if err != nil {
		return err
	}
	request.SetBasicAuth(c.KeyID, c.KeySecret)
	request.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	answer, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = answer.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(answer.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if answer.StatusCode/100 != 2 {
		var said struct {
			Error struct{ Code, Description string }
		}
		_ = json.Unmarshal(raw, &said)
		kind := ErrRefused
		if answer.StatusCode >= 500 || answer.StatusCode == http.StatusTooManyRequests {
			kind = ErrUnavailable
		}
		return fmt.Errorf("%w: %d %s %s", kind, answer.StatusCode, said.Error.Code, said.Error.Description)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return nil
}

// Event is a notice that something changed. It only says where to look: notices can be late, repeated
// or out of order, so what really happened is always asked for.
type Event struct {
	ID           string `json:"-"`
	Type         string `json:"type"`
	Subscription string `json:"subscription,omitempty"`
	Payment      string `json:"payment,omitempty"`
}

// Read checks that a notice really came from Razorpay.
func (c *Client) Read(raw []byte, signature, id string) (Event, bool) {
	sum := hmac.New(sha256.New, []byte(c.WebhookSecret))
	sum.Write(raw)
	got, err := hex.DecodeString(signature)
	if err != nil || c.WebhookSecret == "" || !hmac.Equal(got, sum.Sum(nil)) {
		return Event{}, false
	}
	var said struct {
		Event   string
		Payload struct {
			Subscription, Payment struct{ Entity struct{ ID string } }
		}
	}
	if json.Unmarshal(raw, &said) != nil {
		return Event{}, false
	}
	if id == "" { // It should always be there. The same words then count as the same notice.
		id = hex.EncodeToString(sum.Sum(nil))
	}
	return Event{id, said.Event, said.Payload.Subscription.Entity.ID, said.Payload.Payment.Entity.ID}, true
}
