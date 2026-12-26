// Package razorpaytest is a pretend Razorpay for tests. It follows the answers in Razorpay's docs.
package razorpaytest

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/razorpay"
)

// Secret signs the notices.
const Secret = "webhook-secret"

// Server keeps plans, subscriptions and payments in memory.
type Server struct {
	mu       sync.Mutex
	prices   map[string]int64
	subs     map[string]*razorpay.Subscription
	invoices map[string][]razorpay.Invoice
	payments map[string]*razorpay.Payment
	refunds  map[string]bool
	count    int
	Down     bool // nothing answers
	Plans    int  // how many plans were made
}

// New starts one, and returns a client with test keys.
func New(t *testing.T) (*Server, *razorpay.Client) {
	t.Helper()
	s := Start()
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	return s, razorpay.New(razorpay.Settings{KeyID: "rzp_test_us", KeySecret: "shh", WebhookSecret: Secret, URL: server.URL})
}

// Start returns a server without a listener.
func Start() *Server {
	return &Server{prices: map[string]int64{}, subs: map[string]*razorpay.Subscription{}, invoices: map[string][]razorpay.Invoice{}, payments: map[string]*razorpay.Payment{}, refunds: map[string]bool{}}
}

func (s *Server) id(kind string) string {
	s.count++
	return fmt.Sprintf("%s_%014d", kind, s.count)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	refuse := func(status int, why string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "BAD_REQUEST_ERROR", "description": why}})
	}
	if s.Down {
		refuse(http.StatusBadGateway, "down")
		return
	}
	if key, secret, _ := r.BasicAuth(); key != "rzp_test_us" || secret != "shh" {
		refuse(http.StatusUnauthorized, "Authentication failed")
		return
	}
	var in struct {
		Item struct {
			Amount int64
		}
		Amount int64
		Plan   string `json:"plan_id"`
		Months int    `json:"total_count"`
		AtEnd  bool   `json:"cancel_at_cycle_end"`
	}
	if r.Method == http.MethodPost {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/v1/"), "/")
	var out any
	switch what := r.Method + " " + parts[0]; {
	case what == "POST plans":
		id := s.id("plan")
		s.prices[id], s.Plans = in.Item.Amount, s.Plans+1
		out = map[string]any{"id": id}
	case what == "POST subscriptions" && len(parts) == 1:
		if s.prices[in.Plan] == 0 || in.Months == 0 {
			refuse(http.StatusBadRequest, "The plan id is wrong")
			return
		}
		sub := &razorpay.Subscription{ID: s.id("sub"), PlanID: in.Plan, Status: "created"}
		s.subs[sub.ID] = sub
		out = sub
	case what == "GET invoices":
		out = map[string]any{"items": s.invoices[r.URL.Query().Get("subscription_id")]}
	case what == "GET payments" && s.payments[parts[1]] != nil:
		out = s.payments[parts[1]]
	case what == "POST payments" && len(parts) == 3 && s.payments[parts[1]] != nil:
		paid, key := s.payments[parts[1]], r.Header.Get("X-Refund-Idempotency")
		if len(key) < 10 {
			refuse(http.StatusBadRequest, "The idempotency key is too short")
			return
		}
		if !s.refunds[key] {
			if in.Amount > s.amount(paid.ID)-paid.Refunded {
				refuse(http.StatusBadRequest, "The payment has been fully refunded already")
				return
			}
			s.refunds[key] = true
			paid.Refunded += in.Amount
		}
		out = map[string]any{"id": s.id("rfnd"), "status": "processed"}
	case strings.HasSuffix(what, "subscriptions") && s.subs[parts[1]] != nil:
		sub := s.subs[parts[1]]
		if len(parts) == 3 {
			if sub.Status.Over() || in.AtEnd && sub.Status != "active" {
				refuse(http.StatusBadRequest, "Subscription is not cancellable in "+string(sub.Status)+" status.")
				return
			}
			if !in.AtEnd {
				sub.Status = "cancelled"
			}
		}
		out = sub
	default:
		refuse(http.StatusBadRequest, "The id provided does not exist")
		return
	}
	_ = json.NewEncoder(w).Encode(out)
}

// Pay charges a month that starts at the given moment, and returns the payment's id.
func (s *Server) Pay(subscription string, starts time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub := s.subs[subscription]
	ends := starts.AddDate(0, 1, 0)
	sub.Status, sub.CurrentStart, sub.CurrentEnd = "active", starts.Unix(), ends.Unix()
	paid := &razorpay.Payment{ID: s.id("pay"), Status: "captured"}
	s.payments[paid.ID] = paid
	id := s.id("inv")
	s.invoices[subscription] = slices.Insert(s.invoices[subscription], 0, razorpay.Invoice{ // Newest first.
		ID: id, PaymentID: paid.ID, Status: "paid", AmountPaid: s.prices[sub.PlanID], Currency: "INR",
		URL: "https://rzp.io/i/" + id, BillingStart: starts.Unix(), BillingEnd: ends.Unix(), PaidAt: time.Now().Unix(),
	})
	return paid.ID
}

// amount is what a payment brought in.
func (s *Server) amount(payment string) int64 {
	for _, months := range s.invoices {
		for _, m := range months {
			if m.PaymentID == payment {
				return m.AmountPaid
			}
		}
	}
	return 0
}

// Set changes a subscription's status, as a failed payment or a bank does.
func (s *Server) Set(subscription string, status razorpay.Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subs[subscription].Status = status
}

// Status is how a subscription is doing.
func (s *Server) Status(subscription string) razorpay.Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.subs[subscription].Status
}

// Refund returns part of a payment.
func (s *Server) Refund(payment string, amount int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.payments[payment].Refunded += amount
}

// Break makes it stop answering, or start again.
func (s *Server) Break(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Down = down
}

// Notice writes one the way Razorpay does, with its signature.
func Notice(event, subscription, payment string) (raw []byte, signature string) {
	payload := map[string]any{}
	if subscription != "" {
		payload["subscription"] = map[string]any{"entity": map[string]any{"id": subscription}}
	}
	if payment != "" {
		payload["payment"] = map[string]any{"entity": map[string]any{"id": payment, "email": "private@example.com"}}
	}
	raw, _ = json.Marshal(map[string]any{"entity": "event", "event": event, "payload": payload})
	sum := hmac.New(sha256.New, []byte(Secret))
	sum.Write(raw)
	return raw, hex.EncodeToString(sum.Sum(nil))
}
