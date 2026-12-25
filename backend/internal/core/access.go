package core

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

const period = 30 * 24 * time.Hour

// Scopes a key can have.
const (
	SpeechWrite = "speech:write"
	VoicesRead  = "voices:read"
	VoicesWrite = "voices:write"
	UsageRead   = "usage:read"
)

// AllScopes is what the website and bot get, since the person themselves is there.
var AllScopes = []string{SpeechWrite, VoicesRead, VoicesWrite, UsageRead}

// CreateWorkspace starts an empty workspace, with no plan and no credits.
func (c *Core) CreateWorkspace(ctx context.Context, name string) (uuid.UUID, error) {
	return c.queries.CreateWorkspace(ctx, name)
}

// Enter checks a workspace and loads its plan.
func (c *Core) Enter(ctx context.Context, workspace uuid.UUID, source string) (*Caller, error) {
	w, err := c.queries.GetWorkspace(ctx, workspace)
	if missing(err) || err == nil && w.Status == "deleted" {
		return nil, fail(NotFound, "This workspace does not exist.")
	}
	if err != nil {
		return nil, err
	}
	if w.Status != "active" {
		return nil, fail(WorkspaceSuspended, "This workspace is paused. Please contact support.")
	}
	caller := &Caller{Workspace: workspace, Source: source, Scopes: AllScopes}
	plan, err := c.queries.GetActivePlan(ctx, workspace)
	if err == nil {
		caller.Plan = &plan
	} else if !missing(err) {
		return nil, err
	}
	return caller, nil
}

// EnterWithKey does the same for an API key.
func (c *Core) EnterWithKey(ctx context.Context, secret string) (*Caller, error) {
	invalid := fail(InvalidKey, "This API key is not valid. Check it, or create a new one in the studio.")
	if !strings.HasPrefix(secret, keyPrefix) {
		return nil, invalid
	}
	key, err := c.queries.FindKey(ctx, hash(secret))
	if missing(err) {
		return nil, invalid
	}
	if err != nil {
		return nil, err
	}
	if key.ExpiresAt != nil && key.ExpiresAt.Before(time.Now()) {
		return nil, fail(KeyExpired, "This API key has expired. Create a new one in the studio.")
	}
	caller, err := c.Enter(ctx, key.WorkspaceID, "api")
	if err != nil {
		return nil, err
	}
	caller.Scopes, caller.key, caller.keyLimit = key.Scopes, &key.ID, key.CreditLimit
	if caller.Plan != nil && !caller.Plan.Api {
		return nil, fail(PlanUpgradeRequired, "API keys are part of the Creator and Studio plans.")
	}
	return caller, c.queries.TouchKey(ctx, key.ID)
}

// Allow checks a scope and counts the request against the plan's limit for this minute.
func (c *Core) Allow(ctx context.Context, caller *Caller, scope string) error {
	if !slices.Contains(caller.Scopes, scope) {
		return &Error{Code: MissingScope, Message: fmt.Sprintf("This API key needs the %q permission.", scope), Details: map[string]any{"scope": scope}}
	}
	limit := int32(30)
	if caller.Plan != nil {
		limit = caller.Plan.RequestsPerMinute
	}
	if caller.Source != "api" { // One screen makes many small requests. What costs credits is limited by turns.
		limit = max(limit, 300)
	}
	count, err := c.queries.CountRequest(ctx, caller.Workspace)
	if err != nil {
		return err
	}
	if count > limit {
		return &Error{
			Code: RateLimited, Message: fmt.Sprintf("That is more than %d requests in a minute. Please slow down a little.", limit),
			Details: map[string]any{"limit": limit}, RetryAfter: time.Until(time.Now().Truncate(time.Minute).Add(time.Minute)),
		}
	}
	return nil
}

// NeedPlan refuses anyone without an active plan.
func NeedPlan(caller *Caller) error {
	if caller.Plan == nil {
		return fail(NoActivePlan, "This needs an active plan. Choose one, or enter an access code.")
	}
	return nil
}

// NewAccessCode describes a code to make.
type NewAccessCode struct {
	Plan      string
	Days      int32
	Note      string
	ExpiresAt *time.Time
}

// CreateAccessCode returns the code itself, which is never shown again.
func (c *Core) CreateAccessCode(ctx context.Context, n NewAccessCode) (string, dbgen.CreateAccessCodeRow, error) {
	code := newCode()
	row, err := c.queries.CreateAccessCode(ctx, dbgen.CreateAccessCodeParams{
		CodeHash: hash(code), CodeHint: code[len(code)-4:], PlanID: n.Plan, DurationDays: n.Days,
		ExpiresAt: n.ExpiresAt, Note: n.Note,
	})
	return code, row, err
}

// AccessCodes lists the latest codes, without their secrets.
func (c *Core) AccessCodes(ctx context.Context) ([]dbgen.ListAccessCodesRow, error) {
	return c.queries.ListAccessCodes(ctx)
}

// RevokeAccessCode stops an unused code from working.
func (c *Core) RevokeAccessCode(ctx context.Context, id uuid.UUID) error {
	changed, err := c.queries.RevokeAccessCode(ctx, id)
	if err == nil && changed == 0 {
		return fail(TooLate, "This code was already used or revoked.")
	}
	return err
}

// Redeem unlocks a plan with an access code.
func (c *Core) Redeem(ctx context.Context, workspace uuid.UUID, typed string) error {
	wrong := fail(NotFound, "This code does not work. Check for typing mistakes, or ask for a new one.")
	code := tidyCode(typed)
	if code == "" {
		return wrong
	}
	return c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		if err := q.LockWorkspace(ctx, workspace); err != nil {
			return err
		}
		if err := q.ExpireEndedSubscriptions(ctx, &workspace); err != nil {
			return err
		}
		if _, err := q.GetActivePlan(ctx, workspace); err == nil {
			// The code is left unused, so it still works later.
			return fail(AlreadySubscribed, "You already have an active plan. Keep this code and use it when your plan ends.")
		} else if !missing(err) {
			return err
		}
		claimed, err := q.ClaimAccessCode(ctx, dbgen.ClaimAccessCodeParams{CodeHash: hash(code), WorkspaceID: workspace})
		if missing(err) {
			return wrong
		}
		if err != nil {
			return err
		}
		now := time.Now()
		until := now.Add(time.Duration(claimed.DurationDays) * 24 * time.Hour)
		reference := claimed.ID.String()
		subscription, err := q.CreateCodeSubscription(ctx, dbgen.CreateCodeSubscriptionParams{
			WorkspaceID: workspace, PlanID: claimed.PlanID, ProviderSubscriptionID: &reference, AccessUntil: &until,
		})
		if err != nil {
			return err
		}
		return startPeriod(ctx, q, subscription, now, until)
	})
}

// startPeriod gives one period of credits. Its start is part of the reference, so the same period
// can never be granted twice.
func startPeriod(ctx context.Context, q *dbgen.Queries, subscription uuid.UUID, starts, until time.Time) error {
	ends := starts.Add(period)
	if ends.After(until) {
		ends = until
	}
	_, err := q.StartPeriod(ctx, dbgen.StartPeriodParams{
		SubscriptionID: subscription, StartsAt: starts, EndsAt: ends, Keep: false,
		Reference: fmt.Sprintf("%s/%d", subscription, starts.Unix()),
	})
	return err
}

// NewKey describes an API key to make.
type NewKey struct {
	Name        string
	Scopes      []string
	CreditLimit *int64
	ExpiresAt   *time.Time
}

// CreateKey returns the key itself, which is never shown again.
func (c *Core) CreateKey(ctx context.Context, caller *Caller, n NewKey) (string, dbgen.CreateKeyRow, error) {
	var row dbgen.CreateKeyRow
	if err := NeedPlan(caller); err != nil {
		return "", row, err
	}
	if !caller.Plan.Api {
		return "", row, fail(PlanUpgradeRequired, "API keys are part of the Creator and Studio plans.")
	}
	if len(n.Scopes) == 0 {
		n.Scopes = []string{SpeechWrite, VoicesRead}
	}
	secret := newKey()
	row, err := c.queries.CreateKey(ctx, dbgen.CreateKeyParams{
		WorkspaceID: caller.Workspace, Name: n.Name, KeyHash: hash(secret),
		KeyHint: keyPrefix + "…" + secret[len(secret)-4:], Scopes: n.Scopes, CreditLimit: n.CreditLimit, ExpiresAt: n.ExpiresAt,
	})
	return secret, row, err
}

// Keys lists the keys that still work, and what each has spent since the plan last renewed.
func (c *Core) Keys(ctx context.Context, caller *Caller) ([]dbgen.ListKeysRow, error) {
	since := time.Now().Add(-period)
	if caller.Plan != nil {
		since = caller.Plan.PeriodStart
	}
	return c.queries.ListKeys(ctx, dbgen.ListKeysParams{WorkspaceID: caller.Workspace, Since: since})
}

// RevokeKey stops a key from its next request on.
func (c *Core) RevokeKey(ctx context.Context, caller *Caller, id uuid.UUID) error {
	changed, err := c.queries.RevokeKey(ctx, dbgen.RevokeKeyParams{ID: id, WorkspaceID: caller.Workspace})
	if err == nil && changed == 0 {
		return fail(NotFound, "There is no such API key.")
	}
	return err
}

// Balance is what is left to spend, and what is held for work in progress.
func (c *Core) Balance(ctx context.Context, caller *Caller) (available, held int64, err error) {
	row, err := c.queries.GetBalance(ctx, caller.Workspace)
	if missing(err) {
		return 0, 0, nil
	}
	return row.Available, row.Reserved, err
}

// Usage is what was spent on each day that had any use, in one place or everywhere.
func (c *Core) Usage(ctx context.Context, caller *Caller, days int32, source string) ([]dbgen.ListUsageRow, error) {
	return c.queries.ListUsage(ctx, dbgen.ListUsageParams{WorkspaceID: caller.Workspace, Days: days, Source: source})
}
