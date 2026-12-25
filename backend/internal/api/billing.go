package api

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Billing is what the plans page shows.
type Billing struct {
	Open     bool        `json:"open" doc:"Plans can be bought."`
	Test     bool        `json:"test" doc:"No real money moves."`
	KeyID    string      `json:"key_id" doc:"Razorpay's public key, for its checkout."`
	Plans    []PlanOffer `json:"plans" nullable:"false"`
	Current  *Paying     `json:"current" doc:"Null without a plan."`
	Payments []Payment   `json:"payments" nullable:"false"`
}

// PlanOffer is a plan with its price.
type PlanOffer struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Price          int64  `json:"price" doc:"In paise, each month."`
	MonthlyCredits int64  `json:"monthly_credits"`
	MaxVoices      int32  `json:"max_voices"`
	MaxCharacters  int32  `json:"max_characters_per_job"`
	AtOnce         int32  `json:"requests_at_once"`
	API            bool   `json:"api"`
	Room           bool   `json:"room" doc:"False while the plan is full."`
}

// Paying is the plan someone has, and how it goes on.
type Paying struct {
	Plan         string    `json:"plan"`
	Paid         bool      `json:"paid" doc:"Paid for on the website."`
	Stars        bool      `json:"stars" doc:"Paid for in Telegram. Without either, it came from an access code."`
	Until        time.Time `json:"until" doc:"When the next payment is due, or when it ends."`
	Cancelled    bool      `json:"cancelled"`
	Failing      bool      `json:"failing" doc:"The last payment failed and is being tried again."`
	Subscription string    `json:"subscription_id,omitempty" doc:"For changing how to pay, in Razorpay's checkout."`
}

// Payment is one month's payment.
type Payment struct {
	ID       string    `json:"id"`
	Amount   int64     `json:"amount"`
	Refunded int64     `json:"refunded"`
	Test     bool      `json:"test"`
	Receipt  string    `json:"receipt,omitempty"`
	PaidAt   time.Time `json:"paid_at"`
}

func registerBilling(api huma.API, rules *core.Core, secrets Secrets) {
	billing := huma.NewGroup(api, "/internal/workspaces/{id}")
	billing.UseMiddleware(withSecret(secrets.Internal))
	billing.UseSimpleModifier(func(op *huma.Operation) {
		op.Hidden = true
		op.Security = []map[string][]string{{"Internal": {}}}
	})
	enter := func(ctx context.Context, public string) (uuid.UUID, error) {
		id, err := parseID("ws", public)
		if err != nil {
			return id, err
		}
		who, err := rules.Enter(ctx, id, "web")
		if err != nil {
			return id, err
		}
		return id, rules.Allow(ctx, who, core.UsageRead)
	}

	huma.Register(billing, huma.Operation{
		OperationID: "billing", Method: http.MethodGet, Path: "/billing",
	}, func(ctx context.Context, in *IDInput) (*body[Billing], error) {
		id, err := enter(ctx, in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		b, err := rules.Billing(ctx, id)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(showBilling(b)), nil
	})

	huma.Register(billing, huma.Operation{
		OperationID: "checkout", Method: http.MethodPost, Path: "/checkout", DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Plan string `json:"plan" maxLength:"40"`
		}
	}) (*body[struct {
		Subscription string `json:"subscription_id"`
	}], error) {
		id, err := enter(ctx, in.ID)
		var made string
		if err == nil {
			made, err = rules.Checkout(ctx, id, in.Body.Plan)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(struct {
			Subscription string `json:"subscription_id"`
		}{made}), nil
	})

	for name, do := range map[string]func(context.Context, uuid.UUID) error{
		"refresh": rules.RefreshBilling, "cancel": rules.CancelPlan,
	} {
		huma.Register(billing, huma.Operation{
			OperationID: name + "-billing", Method: http.MethodPost, Path: "/billing/" + name,
		}, func(ctx context.Context, in *IDInput) (*body[Billing], error) {
			id, err := enter(ctx, in.ID)
			if err == nil {
				err = do(ctx, id)
			}
			if err != nil {
				return nil, explain(ctx, err)
			}
			b, err := rules.Billing(ctx, id)
			if err != nil {
				return nil, explain(ctx, err)
			}
			return answer(showBilling(b)), nil
		})
	}
}

func showBilling(b *core.Billing) Billing {
	shown := Billing{
		Open: b.Open, Test: b.Test, KeyID: b.KeyID,
		Plans: each(b.Plans, func(p *core.ForSale) PlanOffer {
			return PlanOffer{p.ID, p.Name, p.Amount, p.MonthlyCredits, p.MaxVoices, p.MaxCharsPerRequest, p.MaxConcurrency, p.Api, p.Room}
		}),
		Payments: each(b.Payments, func(p *dbgen.Payment) Payment {
			paid := Payment{ID: publicID("pay", p.ID), Amount: p.Amount, Refunded: p.Refunded, Test: !p.Live, PaidAt: p.CreatedAt}
			if p.ReceiptUrl != nil {
				paid.Receipt = *p.ReceiptUrl
			}
			return paid
		}),
	}
	if s := b.Subscription; s != nil {
		now := Paying{Plan: s.PlanID, Paid: s.Provider == "razorpay", Stars: s.Provider == "telegram_stars", Cancelled: s.CancelAtPeriodEnd}
		now.Until = lastDay(s)
		if now.Paid {
			now.Failing = s.ProviderStatus != nil && (*s.ProviderStatus == "pending" || *s.ProviderStatus == "halted")
			now.Subscription = *s.ProviderSubscriptionID
		}
		shown.Current = &now
	}
	return shown
}

// lastDay is when a plan ends or renews.
func lastDay(s *dbgen.Subscription) (last time.Time) {
	for _, end := range []*time.Time{s.CurrentPeriodEnd, s.AccessUntil, s.PaidUntil} { // The last one known wins.
		if end != nil {
			last = *end
		}
	}
	return last
}

// paymentNotice takes Razorpay's notices. It must answer within five seconds, so it only saves
// them: a worker does the rest.
func paymentNotice(rules *core.Core) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeError(w, refuse(r.Context(), core.InvalidRequest, "The request is too large.", nil))
			return
		}
		genuine, err := rules.PaymentNotice(r.Context(), raw, r.Header.Get("X-Razorpay-Signature"), r.Header.Get("X-Razorpay-Event-Id"))
		switch {
		case err != nil:
			writeError(w, explain(r.Context(), err))
		case !genuine:
			writeError(w, refuse(r.Context(), core.InvalidKey, "The signature does not match.", nil))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}
