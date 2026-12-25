package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
	"github.com/atulhacks/vocabbia/backend/internal/webhook"
)

const (
	maxWebhooks = 5

	jobSucceeded = "job.succeeded"
	jobFailed    = "job.failed"
	testEvent    = "webhook.test"

	// WebhookQueue is apart from the rest, so a customer's slow server never holds up speech.
	WebhookQueue = "webhooks"
)

// WebhookEvents are what a customer's server can hear about.
var WebhookEvents = []string{jobSucceeded, jobFailed}

func (c *Core) webhooksOn(caller *Caller) error {
	if err := NeedPlan(caller); err != nil {
		return err
	}
	if !caller.Plan.Api {
		return fail(PlanUpgradeRequired, "Webhooks are part of the Creator and Studio plans.")
	}
	if !c.webhooks.On() {
		return fail(NotAvailableYet, "Webhooks are not available yet.")
	}
	return nil
}

// CreateWebhook starts telling a customer's server about finished jobs. The secret is shown once.
func (c *Core) CreateWebhook(ctx context.Context, caller *Caller, address string) (secret string, hook dbgen.WebhookEndpoint, err error) {
	if err := c.webhooksOn(caller); err != nil {
		return "", hook, err
	}
	address, err = c.webhooks.Check(address)
	if err != nil {
		return "", hook, fail(InvalidRequest, err.Error())
	}
	id, err := uuid.NewV7()
	if err != nil {
		return "", hook, err
	}
	secret, locked := c.webhooks.NewSecret(id[:])
	err = c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		if err := q.LockWorkspace(ctx, caller.Workspace); err != nil {
			return err
		}
		have, err := q.CountWebhooks(ctx, caller.Workspace)
		if err != nil {
			return err
		}
		if have >= maxWebhooks {
			return fail(TooLate, fmt.Sprintf("You can have %d webhooks. Delete one to make room.", maxWebhooks))
		}
		hook, err = q.CreateWebhook(ctx, dbgen.CreateWebhookParams{ID: id, WorkspaceID: caller.Workspace, Url: address, SecretEncrypted: locked, Events: WebhookEvents})
		return err
	})
	return secret, hook, err
}

// Webhooks lists a customer's webhooks.
func (c *Core) Webhooks(ctx context.Context, caller *Caller) ([]dbgen.WebhookEndpoint, error) {
	return c.queries.ListWebhooks(ctx, caller.Workspace)
}

func (c *Core) webhook(ctx context.Context, caller *Caller, id uuid.UUID) (*dbgen.WebhookEndpoint, error) {
	hook, err := c.queries.GetWebhook(ctx, dbgen.GetWebhookParams{ID: id, WorkspaceID: caller.Workspace})
	if missing(err) {
		return nil, fail(NotFound, "There is no such webhook.")
	}
	return &hook, err
}

// DeleteWebhook stops it at once.
func (c *Core) DeleteWebhook(ctx context.Context, caller *Caller, id uuid.UUID) error {
	changed, err := c.queries.DeleteWebhook(ctx, dbgen.DeleteWebhookParams{ID: id, WorkspaceID: caller.Workspace})
	if err == nil && changed == 0 {
		return fail(NotFound, "There is no such webhook.")
	}
	return err
}

// EnableWebhook starts again after we stopped trying.
func (c *Core) EnableWebhook(ctx context.Context, caller *Caller, id uuid.UUID) error {
	changed, err := c.queries.EnableWebhook(ctx, dbgen.EnableWebhookParams{ID: id, WorkspaceID: caller.Workspace})
	if err == nil && changed == 0 {
		return fail(NotFound, "There is no such webhook.")
	}
	return err
}

// Deliveries are the latest messages to one webhook, newest first.
func (c *Core) Deliveries(ctx context.Context, caller *Caller, id uuid.UUID) ([]dbgen.WebhookDelivery, error) {
	if _, err := c.webhook(ctx, caller, id); err != nil {
		return nil, err
	}
	return c.queries.ListDeliveries(ctx, id)
}

// TestWebhook sends a pretend event now, once, and says how it went.
func (c *Core) TestWebhook(ctx context.Context, caller *Caller, id uuid.UUID) (*dbgen.WebhookDelivery, error) {
	if err := c.webhooksOn(caller); err != nil {
		return nil, err
	}
	if _, err := c.webhook(ctx, caller, id); err != nil {
		return nil, err
	}
	body, err := event(testEvent, map[string]any{"message": "It works!"})
	if err != nil {
		return nil, err
	}
	delivery, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	if err := c.queries.CreateDelivery(ctx, dbgen.CreateDeliveryParams{ID: delivery, EndpointID: id, EventType: testEvent, Payload: body}); err != nil {
		return nil, err
	}
	return c.try(ctx, delivery, true)
}

func event(kind string, data any) ([]byte, error) {
	return json.Marshal(map[string]any{"type": kind, "timestamp": time.Now().UTC().Format(time.RFC3339), "data": data})
}

// SendWebhook asks a worker to deliver one message.
type SendWebhook struct {
	Delivery uuid.UUID `json:"delivery"`
}

// Kind names the job in the queue.
func (SendWebhook) Kind() string { return "send_webhook" }

// InsertOpts allows one try and every retry in webhookRetries.
func (SendWebhook) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: WebhookQueue, MaxAttempts: len(webhookRetries) + 1}
}

// About a day altogether.
var webhookRetries = []time.Duration{5 * time.Second, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 5 * time.Hour, 6 * time.Hour, 10 * time.Hour}

// WebhookRetry is how long to wait after a number of tries.
func WebhookRetry(tries int) time.Duration {
	return webhookRetries[min(max(tries, 1), len(webhookRetries))-1]
}

// tell queues a message about a finished job, in the same step that finishes it. Only work made with
// an API key counts: what someone does in the studio or the bot is no news to their server.
func (c *Core) tell(ctx context.Context, tx pgx.Tx, q *dbgen.Queries, job *dbgen.Job) error {
	if !job.Background || job.ApiKeyID == nil {
		return nil
	}
	kind := jobSucceeded
	if job.Status != "succeeded" {
		kind = jobFailed
	}
	hooks, err := q.WebhooksFor(ctx, dbgen.WebhooksForParams{WorkspaceID: job.WorkspaceID, Event: kind})
	if err != nil || len(hooks) == 0 {
		return err
	}
	// The words themselves stay here: the job can be fetched with a key.
	data := map[string]any{"id": "job_" + job.ID.String(), "kind": job.Kind, "status": job.Status, "credits_used": job.CreditsUsed}
	if job.ErrorCode != nil {
		data["error"] = *job.ErrorCode
	}
	body, err := event(kind, data)
	if err != nil {
		return err
	}
	for _, hook := range hooks {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if err := q.CreateDelivery(ctx, dbgen.CreateDeliveryParams{ID: id, EndpointID: hook, EventType: kind, Payload: body}); err != nil {
			return err
		}
		if _, err := c.queue.InsertTx(ctx, tx, SendWebhook{id}, nil); err != nil {
			return err
		}
	}
	return nil
}

var errNotDelivered = errors.New("the customer's server did not take it")

// DeliverWebhook makes one try. An error means it is worth another. last means there will not be one.
func (c *Core) DeliverWebhook(ctx context.Context, delivery uuid.UUID, last bool) error {
	done, err := c.try(ctx, delivery, last)
	if err != nil || done == nil || done.DeliveredAt != nil || done.GaveUp {
		return err
	}
	return errNotDelivered
}

func (c *Core) try(ctx context.Context, delivery uuid.UUID, last bool) (*dbgen.WebhookDelivery, error) {
	row, err := c.queries.GetDelivery(ctx, delivery)
	if missing(err) {
		return nil, nil // The webhook was deleted.
	}
	if err != nil {
		return nil, err
	}
	d, hook := &row.WebhookDelivery, &row.WebhookEndpoint
	test := d.EventType == testEvent
	if d.DeliveredAt != nil || d.GaveUp {
		return d, nil
	}
	if hook.DisabledAt != nil && !test { // Stopped while this one was waiting for another try.
		after, err := c.queries.SaveTry(ctx, dbgen.SaveTryParams{ID: d.ID, ResponseStatus: d.ResponseStatus, Problem: d.Problem, GaveUp: true})
		return &after, err
	}
	answer, err := c.webhooks.Send(ctx, webhook.Message{
		ID: "msg_" + d.ID.String(), URL: hook.Url, Endpoint: hook.ID[:], Locked: hook.SecretEncrypted, Body: d.Payload,
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := finishing(ctx)
	defer cancel()
	worked, gone := answer.Problem == "", answer.Status == http.StatusGone
	saved := dbgen.SaveTryParams{ID: d.ID, Problem: answer.Problem, Delivered: worked, GaveUp: !worked && (last || gone)}
	if answer.Status != 0 {
		status := int32(answer.Status) //nolint:gosec // At most three digits.
		saved.ResponseStatus = &status
	}
	after, err := c.queries.SaveTry(ctx, saved)
	if err != nil {
		return nil, err
	}
	switch {
	case worked:
		err = c.queries.WebhookWorks(ctx, hook.ID)
	case !test:
		err = c.queries.WebhookFails(ctx, dbgen.WebhookFailsParams{ID: hook.ID, Gone: gone})
	}
	return &after, err
}
