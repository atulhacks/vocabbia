package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Visit is who sent the bot something.
type Visit struct {
	Again       bool            `json:"again" doc:"This update was handled before."`
	WorkspaceID string          `json:"workspace_id,omitempty"`
	Plan        *Plan           `json:"plan"`
	Credits     int64           `json:"credits"`
	Memory      json.RawMessage `json:"memory,omitempty" doc:"What the bot last saved about them."`
}

// StarShop is what someone can buy with Telegram Stars, and what they have.
type StarShop struct {
	Open    bool       `json:"open"`
	Plans   []StarPlan `json:"plans" nullable:"false"`
	Current *StarPaid  `json:"current" doc:"Null without a plan."`
}

// StarPlan is a plan with its price in Stars.
type StarPlan struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Stars     int64  `json:"stars"`
	Credits   int64  `json:"credits"`
	MaxVoices int32  `json:"max_voices"`
	Room      bool   `json:"room"`
}

// StarPaid is the plan someone has, and how it goes on.
type StarPaid struct {
	Plan      string    `json:"plan"`
	Provider  string    `json:"provider"`
	Until     time.Time `json:"until"`
	Cancelled bool      `json:"cancelled"`
	Bill      string    `json:"bill,omitempty"`
	Charge    string    `json:"charge,omitempty" doc:"Telegram's id for stopping or restarting renewal."`
	Refund    string    `json:"refund,omitempty" doc:"A test payment that can be taken back."`
}

func parseBill(public string) (uuid.UUID, error) {
	id, err := uuid.Parse(public)
	if err != nil {
		return id, &core.Error{Code: core.NotFound, Message: "This bill does not exist. Open My plan to get a new one."}
	}
	return id, nil
}

// registerTelegram is for the bot. It decides nothing itself: everything it learns comes here.
func registerTelegram(api huma.API, rules *core.Core, secrets Secrets) {
	bot := huma.NewGroup(api, "/internal")
	bot.UseMiddleware(withSecret(secrets.Internal))
	bot.UseSimpleModifier(func(op *huma.Operation) {
		op.Hidden = true
		op.Security = []map[string][]string{{"Internal": {}}}
	})

	huma.Register(bot, huma.Operation{
		OperationID: "telegram-visit", Method: http.MethodPost, Path: "/telegram/visit",
	}, func(ctx context.Context, in *struct {
		Body struct {
			Telegram int64  `json:"telegram_id" minimum:"1"`
			Update   int64  `json:"update_id,omitempty" doc:"Left out for updates that may safely be handled twice."`
			Name     string `json:"name" maxLength:"200"`
		}
	}) (*body[Visit], error) {
		name := strings.TrimSpace(in.Body.Name)
		if name == "" {
			name = "Friend"
		}
		v, err := rules.Visit(ctx, in.Body.Telegram, in.Body.Update, name)
		if err != nil {
			return nil, explain(ctx, err)
		}
		if v.Again {
			return answer(Visit{Again: true}), nil
		}
		return answer(Visit{WorkspaceID: publicID("ws", v.Workspace), Plan: showPlan(v.Plan), Credits: v.Credits, Memory: v.Memory}), nil
	})

	huma.Register(bot, huma.Operation{
		OperationID: "telegram-remember", Method: http.MethodPatch, Path: "/telegram/memory", MaxBodyBytes: 16 << 10,
	}, func(ctx context.Context, in *struct {
		Body struct {
			Telegram int64          `json:"telegram_id" minimum:"1"`
			Memory   map[string]any `json:"memory"`
		}
	}) (*struct{}, error) {
		kept, err := json.Marshal(in.Body.Memory)
		if err == nil {
			err = rules.Remember(ctx, in.Body.Telegram, kept)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})

	huma.Register(bot, huma.Operation{
		OperationID: "library", Method: http.MethodGet, Path: "/library",
	}, func(ctx context.Context, _ *struct{}) (*body[list[Voice]], error) {
		voices, err := rules.Library(ctx)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(list[Voice]{Items: each(voices, func(v *dbgen.Voice) Voice { return showVoice(v, false, uuid.Nil) })}), nil
	})

	huma.Register(bot, huma.Operation{
		OperationID: "library-sample", Method: http.MethodGet, Path: "/library/{id}/sample",
	}, func(ctx context.Context, in *IDInput) (*huma.StreamResponse, error) {
		id, err := parseID("voice", in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		sample, kind, err := rules.LibrarySample(ctx, id)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			defer func() { _ = sample.Close() }()
			hc.SetHeader("Content-Type", kind)
			if _, err := io.Copy(hc.BodyWriter(), sample); err != nil {
				panic(http.ErrAbortHandler)
			}
		}}, nil
	})

	registerStars(bot, rules)
}

func registerStars(bot huma.API, rules *core.Core) {
	huma.Register(bot, huma.Operation{
		OperationID: "star-shop", Method: http.MethodGet, Path: "/workspaces/{id}/stars",
	}, func(ctx context.Context, in *IDInput) (*body[StarShop], error) {
		id, err := parseID("ws", in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		shop, err := rules.StarShop(ctx, id)
		if err != nil {
			return nil, explain(ctx, err)
		}
		shown := StarShop{Open: shop.Open, Plans: each(shop.Plans, func(p *core.StarPlan) StarPlan {
			return StarPlan{p.ID, p.Name, p.Stars, p.MonthlyCredits, p.MaxVoices, p.Room}
		})}
		if s := shop.Subscription; s != nil {
			now := StarPaid{Plan: s.PlanID, Provider: s.Provider, Cancelled: s.CancelAtPeriodEnd, Until: lastDay(s)}
			if s.Provider == "telegram_stars" && s.ProviderSubscriptionID != nil {
				now.Bill, now.Charge, now.Refund = s.ID.String(), *s.ProviderSubscriptionID, shop.Refund
			}
			shown.Current = &now
		}
		return answer(shown), nil
	})

	type bill struct {
		Bill  string `json:"bill"`
		Name  string `json:"name"`
		Stars int64  `json:"stars"`
	}
	huma.Register(bot, huma.Operation{
		OperationID: "star-bill", Method: http.MethodPost, Path: "/workspaces/{id}/stars", DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *struct {
		IDInput
		Body struct {
			Plan string `json:"plan" maxLength:"40"`
		}
	}) (*body[bill], error) {
		id, err := parseID("ws", in.ID)
		if err != nil {
			return nil, explain(ctx, err)
		}
		made, plan, err := rules.Bill(ctx, id, in.Body.Plan)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(bill{made.String(), plan.Name, plan.Stars}), nil
	})

	huma.Register(bot, huma.Operation{
		OperationID: "star-check", Method: http.MethodPost, Path: "/stars/check",
	}, func(ctx context.Context, in *struct {
		Body struct {
			Telegram int64  `json:"telegram_id"`
			Bill     string `json:"bill"`
			Amount   int64  `json:"amount"`
		}
	}) (*struct{}, error) {
		id, err := parseBill(in.Body.Bill)
		if err == nil {
			err = rules.CheckBill(ctx, in.Body.Telegram, id, in.Body.Amount)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})

	type paid struct {
		Plan   string    `json:"plan"`
		Until  time.Time `json:"until"`
		Refund bool      `json:"refund"`
		Stop   []string  `json:"stop" nullable:"false"`
	}
	huma.Register(bot, huma.Operation{
		OperationID: "star-paid", Method: http.MethodPost, Path: "/stars/paid",
	}, func(ctx context.Context, in *struct {
		Body struct {
			Telegram int64  `json:"telegram_id"`
			Bill     string `json:"bill"`
			Charge   string `json:"charge" minLength:"1"`
			Amount   int64  `json:"amount" minimum:"1"`
			Until    int64  `json:"until,omitempty" doc:"Seconds since 1970."`
			First    bool   `json:"first"`
		}
	}) (*body[paid], error) {
		// A payment for something that was never sold here must still be answered, so it goes back.
		id, _ := uuid.Parse(in.Body.Bill)
		done, err := rules.PayWithStars(ctx, core.StarPayment{
			Telegram: in.Body.Telegram, Bill: id, Charge: in.Body.Charge, Amount: in.Body.Amount,
			Until: time.Unix(in.Body.Until, 0), First: in.Body.First,
		})
		if err != nil {
			return nil, explain(ctx, err)
		}
		if done.Stop == nil {
			done.Stop = []string{}
		}
		return answer(paid{done.Plan, done.Until, done.Refund, done.Stop}), nil
	})

	huma.Register(bot, huma.Operation{
		OperationID: "star-renewal", Method: http.MethodPost, Path: "/stars/renewal",
	}, func(ctx context.Context, in *struct {
		Body struct {
			Bill   string `json:"bill"`
			GoesOn bool   `json:"goes_on"`
		}
	}) (*struct{}, error) {
		id, err := parseBill(in.Body.Bill)
		if err == nil {
			err = rules.StarRenewal(ctx, id, in.Body.GoesOn)
		}
		if err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})

	type charge struct {
		Body struct {
			Charge string `json:"charge" minLength:"1"`
		}
	}
	huma.Register(bot, huma.Operation{
		OperationID: "stars-stopped", Method: http.MethodPost, Path: "/stars/stopped",
	}, func(ctx context.Context, in *charge) (*struct{}, error) {
		if err := rules.StarsStopped(ctx, in.Body.Charge); err != nil {
			return nil, explain(ctx, err)
		}
		return nil, nil
	})

	type stop struct {
		Stop string `json:"stop,omitempty" doc:"A renewal to stop at Telegram."`
	}
	huma.Register(bot, huma.Operation{
		OperationID: "stars-refunded", Method: http.MethodPost, Path: "/stars/refunded",
	}, func(ctx context.Context, in *charge) (*body[stop], error) {
		renewal, err := rules.StarsRefunded(ctx, in.Body.Charge)
		if err != nil {
			return nil, explain(ctx, err)
		}
		return answer(stop{renewal}), nil
	})
}
