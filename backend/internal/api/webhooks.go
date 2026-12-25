package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Webhook is an address of a customer's server that hears about finished jobs.
type Webhook struct {
	ID        string     `json:"id"`
	URL       string     `json:"url"`
	Failing   *time.Time `json:"failing_since,omitempty" doc:"Nothing has got through since then."`
	Stopped   *time.Time `json:"stopped_at,omitempty" doc:"We gave up on this address."`
	CreatedAt time.Time  `json:"created_at"`
}

// Delivery is one message to a webhook.
type Delivery struct {
	ID        string     `json:"id"`
	Event     string     `json:"event"`
	State     string     `json:"state" enum:"delivered,trying,failed"`
	Tries     int32      `json:"tries"`
	Status    *int32     `json:"status,omitempty" doc:"What the server answered."`
	Problem   string     `json:"problem,omitempty"`
	TriedAt   *time.Time `json:"tried_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func showWebhook(h *dbgen.WebhookEndpoint) Webhook {
	return Webhook{publicID("hook", h.ID), h.Url, h.FailingSince, h.DisabledAt, h.CreatedAt}
}

func showDelivery(d *dbgen.WebhookDelivery) Delivery {
	state := "trying"
	if d.DeliveredAt != nil {
		state = "delivered"
	} else if d.GaveUp {
		state = "failed"
	}
	return Delivery{publicID("msg", d.ID), d.EventType, state, d.Attempts, d.ResponseStatus, d.Problem, d.TriedAt, d.CreatedAt}
}

// registerWebhooks is for the studio only. An API key cannot change them, so a leaked key cannot send
// someone's events elsewhere.
func registerWebhooks(api huma.API, rules *core.Core, secrets Secrets) {
	hooks := huma.NewGroup(api, "/internal/workspaces/{id}/webhooks")
	hooks.UseMiddleware(withSecret(secrets.Internal))
	hooks.UseSimpleModifier(func(op *huma.Operation) {
		op.Hidden = true
		op.Security = []map[string][]string{{"Internal": {}}}
	})
	type one struct {
		IDInput
		Hook string `path:"hook"`
	}
	enter := func(ctx context.Context, public string) (*core.Caller, error) {
		id, err := parseID("ws", public)
		if err != nil {
			return nil, err
		}
		who, err := rules.Enter(ctx, id, "web")
		if err != nil {
			return nil, err
		}
		return who, rules.Allow(ctx, who, core.UsageRead)
	}
	open := func(ctx context.Context, in *one) (*core.Caller, uuid.UUID, error) {
		who, err := enter(ctx, in.ID)
		if err != nil {
			return nil, uuid.Nil, err
		}
		hook, err := parseID("hook", in.Hook)
		return who, hook, err
	}

	huma.Register(hooks, huma.Operation{OperationID: "list-webhooks", Method: http.MethodGet, Path: ""},
		func(ctx context.Context, in *IDInput) (*body[list[Webhook]], error) {
			who, err := enter(ctx, in.ID)
			if err != nil {
				return nil, explain(ctx, err)
			}
			found, err := rules.Webhooks(ctx, who)
			if err != nil {
				return nil, explain(ctx, err)
			}
			return answer(list[Webhook]{Items: each(found, showWebhook)}), nil
		})

	type made struct {
		Webhook Webhook `json:"webhook"`
		Secret  string  `json:"secret" doc:"Shown once."`
	}
	huma.Register(hooks, huma.Operation{OperationID: "create-webhook", Method: http.MethodPost, Path: "", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *struct {
			IDInput
			Body struct {
				URL string `json:"url" minLength:"1" maxLength:"2000"`
			}
		}) (*body[made], error) {
			who, err := enter(ctx, in.ID)
			if err != nil {
				return nil, explain(ctx, err)
			}
			secret, hook, err := rules.CreateWebhook(ctx, who, in.Body.URL)
			if err != nil {
				return nil, explain(ctx, err)
			}
			return answer(made{showWebhook(&hook), secret}), nil
		})

	for _, change := range []struct {
		name, method, path string
		do                 func(context.Context, *core.Caller, uuid.UUID) error
	}{
		{"delete-webhook", http.MethodDelete, "/{hook}", rules.DeleteWebhook},
		{"enable-webhook", http.MethodPost, "/{hook}/enable", rules.EnableWebhook},
	} {
		huma.Register(hooks, huma.Operation{OperationID: change.name, Method: change.method, Path: change.path, DefaultStatus: http.StatusNoContent},
			func(ctx context.Context, in *one) (*struct{}, error) {
				who, hook, err := open(ctx, in)
				if err == nil {
					err = change.do(ctx, who, hook)
				}
				if err != nil {
					return nil, explain(ctx, err)
				}
				return nil, nil
			})
	}

	huma.Register(hooks, huma.Operation{OperationID: "test-webhook", Method: http.MethodPost, Path: "/{hook}/test"},
		func(ctx context.Context, in *one) (*body[Delivery], error) {
			who, hook, err := open(ctx, in)
			if err != nil {
				return nil, explain(ctx, err)
			}
			sent, err := rules.TestWebhook(ctx, who, hook)
			if err != nil {
				return nil, explain(ctx, err)
			}
			if sent == nil {
				return nil, refuse(ctx, core.NotFound, "There is no such webhook.", nil)
			}
			return answer(showDelivery(sent)), nil
		})

	huma.Register(hooks, huma.Operation{OperationID: "webhook-deliveries", Method: http.MethodGet, Path: "/{hook}/deliveries"},
		func(ctx context.Context, in *one) (*body[list[Delivery]], error) {
			who, hook, err := open(ctx, in)
			if err != nil {
				return nil, explain(ctx, err)
			}
			sent, err := rules.Deliveries(ctx, who, hook)
			if err != nil {
				return nil, explain(ctx, err)
			}
			return answer(list[Delivery]{Items: each(sent, showDelivery)}), nil
		})
}
