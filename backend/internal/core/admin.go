package core

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
	"github.com/atulhacks/vocabbia/backend/internal/razorpay"
	"github.com/atulhacks/vocabbia/backend/internal/telegram"
)

// The rules of the admin panel. Everything done here is written down with who did it and why, in
// the same step, so nothing can happen without leaving a trace.

// Staff is someone who may open the admin panel. Support can look, and only an admin can change.
type Staff struct {
	ID   *uuid.UUID // nil for the admin key
	Name string
	Role string
}

// Boss is whoever holds the admin key.
var Boss = &Staff{Name: "Admin key", Role: "admin"}

// EnterAsStaff checks who is signed in. Someone who is not staff learns nothing, not even that there
// is a panel.
func (c *Core) EnterAsStaff(ctx context.Context, token string) (*Staff, error) {
	who, err := c.queries.FindStaff(ctx, hash(token))
	if missing(err) {
		return nil, fail(NotFound, "There is nothing at this address.")
	}
	return &Staff{&who.ID, who.Name, who.Role}, err
}

func (s *Staff) note(ctx context.Context, q *dbgen.Queries, action, kind string, target uuid.UUID, details map[string]any) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return q.Note(ctx, dbgen.NoteParams{ActorID: s.ID, Action: action, TargetType: kind, TargetID: target.String(), Details: raw})
}

// ───────────────────────── Looking ─────────────────────────

// Overview is how Vocabbia is doing right now.
type Overview struct {
	Test    bool // no real money moves
	Monthly []dbgen.MoneyNowRow
	In      []dbgen.MoneyInRow
	People  dbgen.PeopleNowRow
	Health  dbgen.HealthNowRow
	Sold    int64 // credits that all plans promise each month
	ForSale int64
	Usage   []dbgen.AllUsageRow
	Unread  int64 // messages nobody has answered
}

// Overview adds everything up.
func (c *Core) Overview(ctx context.Context, days int32) (*Overview, error) {
	live := c.till.Live()
	o := &Overview{Test: !live, ForSale: c.forSale}
	var problems [7]error
	o.Monthly, problems[0] = c.queries.MoneyNow(ctx, live)
	o.In, problems[1] = c.queries.MoneyIn(ctx, live)
	o.People, problems[2] = c.queries.PeopleNow(ctx)
	o.Health, problems[3] = c.queries.HealthNow(ctx)
	o.Sold, problems[4] = c.queries.CreditsSold(ctx, uuid.Nil)
	o.Usage, problems[5] = c.queries.AllUsage(ctx, days)
	o.Unread, problems[6] = c.queries.CountOpenMessages(ctx)
	return o, errors.Join(problems[:]...)
}

// Provider is what Cartesia says about our account.
type Provider struct {
	On   bool // the admin key is set
	Left int64
	Days []cartesia.Day
}

// Provider asks Cartesia what is left and what we used.
func (c *Core) Provider(ctx context.Context, days int) (*Provider, error) {
	if !c.office.On() {
		return &Provider{}, nil
	}
	left, err := c.office.Balance(ctx)
	var used []cartesia.Day
	if err == nil {
		today := time.Now().UTC().Truncate(24 * time.Hour)
		used, err = c.office.Used(ctx, today.AddDate(0, 0, 1-days), today.AddDate(0, 0, 1))
	}
	if err != nil {
		c.log.Warn("cartesia did not say what we used", "problem", err.Error())
		return nil, fail(ProviderUnavailable, "Cartesia did not answer. Check CARTESIA_ADMIN_KEY, or try again soon.")
	}
	return &Provider{true, left, used}, nil
}

// Search narrows a list of customers or payments.
type Search struct {
	Text, Plan, State, Provider string
	Refunded                    bool
	Workspace, Before           *uuid.UUID
	Limit                       int32
}

// Customers lists workspaces, newest first.
func (c *Core) Customers(ctx context.Context, s Search) ([]dbgen.ListCustomersRow, error) {
	return c.queries.ListCustomers(ctx, dbgen.ListCustomersParams{
		Before: s.Before, Plan: s.Plan, State: s.State, Search: strings.TrimSpace(s.Text), PageSize: s.Limit,
	})
}

// Payments lists money that arrived, newest first.
func (c *Core) Payments(ctx context.Context, s Search) ([]dbgen.AllPaymentsRow, error) {
	return c.queries.AllPayments(ctx, dbgen.AllPaymentsParams{
		Before: s.Before, WorkspaceID: s.Workspace, Provider: s.Provider, Refunded: s.Refunded, Search: strings.TrimSpace(s.Text), PageSize: s.Limit,
	})
}

// Dossier is everything about one customer, except what they said.
type Dossier struct {
	dbgen.Customer
	Payments []dbgen.AllPaymentsRow
	Voices   []dbgen.CustomerVoicesRow
	Jobs     []dbgen.CustomerJobsRow
	Credits  []dbgen.CustomerCreditsRow
	Notes    []dbgen.ListNotesRow
	Totals   dbgen.TotalsRow
	Keys     dbgen.CustomerKeysRow
}

// Dossier opens one customer.
func (c *Core) Dossier(ctx context.Context, workspace uuid.UUID) (*Dossier, error) {
	who, err := c.queries.GetCustomer(ctx, workspace)
	if missing(err) {
		return nil, fail(NotFound, "There is no such customer.")
	}
	if err != nil {
		return nil, err
	}
	d := &Dossier{Customer: who}
	var problems [7]error
	d.Payments, problems[0] = c.Payments(ctx, Search{Workspace: &workspace, Limit: 60})
	d.Voices, problems[1] = c.queries.CustomerVoices(ctx, &workspace)
	d.Jobs, problems[2] = c.queries.CustomerJobs(ctx, workspace)
	d.Credits, problems[3] = c.queries.CustomerCredits(ctx, workspace)
	d.Notes, problems[4] = c.Notes(ctx, &workspace, 0, 20)
	d.Totals, problems[5] = c.queries.Totals(ctx, workspace)
	d.Keys, problems[6] = c.queries.CustomerKeys(ctx, workspace)
	return d, errors.Join(problems[:]...)
}

// Notes is what staff did, newest first, to one customer or to all.
func (c *Core) Notes(ctx context.Context, workspace *uuid.UUID, before int64, limit int32) ([]dbgen.ListNotesRow, error) {
	target := ""
	if workspace != nil {
		target = workspace.String()
	}
	return c.queries.ListNotes(ctx, dbgen.ListNotesParams{Before: before, Target: target, PageSize: limit})
}

// Team is everyone who may open the panel.
func (c *Core) Team(ctx context.Context) ([]dbgen.ListStaffRow, error) {
	return c.queries.ListStaff(ctx)
}

// ───────────────────────── Changing ─────────────────────────

// Suspend closes a customer's workspace everywhere at once, or opens it again.
func (c *Core) Suspend(ctx context.Context, staff *Staff, workspace uuid.UUID, on bool, reason string) error {
	status, action := "active", "customer.restored"
	if on {
		status, action = "suspended", "customer.suspended"
	}
	return c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		who, err := q.GetCustomer(ctx, workspace)
		if missing(err) {
			return fail(NotFound, "There is no such customer.")
		}
		if err != nil {
			return err
		}
		if on && who.Role != "customer" {
			return fail(TooLate, "This person is on the team. Take them off it first.")
		}
		changed, err := q.SetWorkspaceStatus(ctx, dbgen.SetWorkspaceStatusParams{ID: workspace, Status: status})
		if err != nil || changed == 0 {
			return err // It already is what was asked for.
		}
		return staff.note(ctx, q, action, "workspace", workspace, map[string]any{"reason": reason})
	})
}

// AdjustCredits gives credits, or takes them with a negative number. The same reference counts once.
func (c *Core) AdjustCredits(ctx context.Context, staff *Staff, workspace uuid.UUID, credits int64, reason, reference string) error {
	return c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		if _, err := q.GetActivePlan(ctx, workspace); missing(err) {
			return fail(NoActivePlan, "Credits need an active plan. Give this customer a plan first.")
		} else if err != nil {
			return err
		}
		done, err := q.AdjustCredits(ctx, dbgen.AdjustCreditsParams{WorkspaceID: workspace, Delta: credits, Reference: reference})
		if repeated(err) {
			return fail(TooLate, "This was already done.")
		}
		if err != nil {
			return err
		}
		if !done {
			return fail(NotEnoughCredits, "They do not have that many credits left.")
		}
		return staff.note(ctx, q, "credits.adjusted", "workspace", workspace, map[string]any{"credits": credits, "reason": reason})
	})
}

// GivePlan opens a plan without a payment, the way an access code does.
func (c *Core) GivePlan(ctx context.Context, staff *Staff, workspace uuid.UUID, plan string, days int32, reason string) error {
	code, row, err := c.CreateAccessCode(ctx, NewAccessCode{Plan: plan, Days: days, Note: "Given from the admin panel"})
	if err != nil {
		return err
	}
	if err := c.Redeem(ctx, workspace, code); err != nil {
		_ = c.RevokeAccessCode(ctx, row.ID)
		var known *Error
		if errors.As(err, &known) && known.Code == AlreadySubscribed {
			return fail(AlreadySubscribed, "This customer already has a plan.")
		}
		return err
	}
	return staff.note(ctx, c.queries, "plan.given", "workspace", workspace, map[string]any{"plan": plan, "days": days, "reason": reason})
}

// EndPlan stops a plan. A paid one goes on until the month that was paid for ends. One from an
// access code ends at once.
func (c *Core) EndPlan(ctx context.Context, staff *Staff, workspace uuid.UUID, reason string) error {
	has, err := c.queries.LiveSubscription(ctx, workspace)
	if missing(err) {
		return fail(TooLate, "This customer has no plan.")
	}
	if err != nil {
		return err
	}
	switch has.Provider {
	case "razorpay":
		err = c.CancelPlan(ctx, workspace)
	case "telegram_stars":
		if has.ProviderSubscriptionID == nil {
			return errors.New("a stars plan without a payment")
		}
		var payer int64
		if payer, err = c.queries.TelegramPayer(ctx, workspace); err == nil {
			err = telegramError(c.telegram.StopRenewal(ctx, payer, *has.ProviderSubscriptionID))
		}
		if err == nil {
			err = c.StarRenewal(ctx, has.ID, false)
		}
	default:
		err = c.queries.EndSubscription(ctx, dbgen.EndSubscriptionParams{ID: has.ID, Status: "cancelled"})
	}
	if err != nil {
		return refusal(err)
	}
	return staff.note(ctx, c.queries, "plan.ended", "workspace", workspace, map[string]any{"plan": has.PlanID, "provider": has.Provider, "reason": reason})
}

// Refund returns money. All of it closes the plan it paid for, and part of it changes nothing else.
// The same key never returns money twice.
func (c *Core) Refund(ctx context.Context, staff *Staff, payment uuid.UUID, amount int64, reason, key string) error {
	paid, err := c.queries.GetPayment(ctx, payment)
	if missing(err) {
		return fail(NotFound, "There is no such payment.")
	}
	if err != nil {
		return err
	}
	left := paid.Amount - paid.Refunded
	if amount <= 0 || amount > left {
		return &Error{Code: TooLate, Message: "That is more than is left of this payment.", Details: map[string]any{"left": left}}
	}
	if paid.Provider == "razorpay" {
		if paid.Live != c.till.Live() {
			return fail(TooLate, "This was paid with test money, and payments are real now.")
		}
		err = tillError(c.till.Refund(ctx, paid.ProviderPaymentID, amount, key))
	} else {
		if amount != paid.Amount {
			return fail(InvalidRequest, "Telegram can only return all the Stars of a payment.")
		}
		var payer int64
		if payer, err = c.queries.TelegramPayer(ctx, paid.WorkspaceID); err == nil {
			err = telegramError(c.telegram.Refund(ctx, payer, paid.ProviderPaymentID))
		}
	}
	if err != nil {
		return refusal(err)
	}

	// The money is on its way, so this is written down even if whoever asked has gone.
	ctx, cancel := finishing(ctx)
	defer cancel()
	err = staff.note(ctx, c.queries, "payment.refunded", "workspace", paid.WorkspaceID, map[string]any{
		"payment": paid.ProviderPaymentID, "amount": amount, "currency": paid.Currency, "reason": reason,
	})
	if paid.Provider == "razorpay" {
		return errors.Join(err, c.checkRefund(ctx, paid.ProviderPaymentID, false))
	}
	// Telegram tells the bot too, and the bot stops the renewal.
	_, again := c.StarsRefunded(ctx, paid.ProviderPaymentID)
	return errors.Join(err, again)
}

// refusal shows staff why a payment company said no. Customers never see these words.
func refusal(err error) error {
	if errors.Is(err, razorpay.ErrRefused) || errors.Is(err, telegram.ErrRefused) {
		return fail(TooLate, "The payment company said no: "+err.Error())
	}
	return err
}

func telegramError(err error) error {
	switch {
	case errors.Is(err, telegram.ErrNotSetUp):
		return fail(NotAvailableYet, "Stars cannot be managed here until TELEGRAM_BOT_TOKEN is set on the API.")
	case errors.Is(err, telegram.ErrUnavailable):
		return &Error{Code: ProviderUnavailable, Message: "Telegram is not answering. Please try again in a moment.", RetryAfter: 30 * time.Second}
	}
	return err
}

// TakeDownVoice deletes a customer's own voice, here and at the provider.
func (c *Core) TakeDownVoice(ctx context.Context, staff *Staff, workspace, voice uuid.UUID, reason string) error {
	if err := c.DeleteVoice(ctx, &Caller{Workspace: workspace}, voice); err != nil {
		return err
	}
	return staff.note(ctx, c.queries, "voice.removed", "workspace", workspace, map[string]any{"voice": "voice_" + voice.String(), "reason": reason})
}

// MarkTester is SetTester, written down.
func (c *Core) MarkTester(ctx context.Context, staff *Staff, workspace uuid.UUID, on bool) error {
	if err := c.SetTester(ctx, workspace, on); err != nil {
		return err
	}
	return staff.note(ctx, c.queries, "customer.tester", "workspace", workspace, map[string]any{"on": on})
}

// SetRole lets someone into the panel, or takes them off the team.
func (c *Core) SetRole(ctx context.Context, staff *Staff, workspace uuid.UUID, role string) error {
	return c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		admins, err := q.LockAdmins(ctx)
		if err != nil {
			return err
		}
		if role != "admin" && len(admins) == 1 && slices.Contains(admins, workspace) {
			return fail(TooLate, "This is the only admin. Make someone else an admin first.")
		}
		changed, err := q.SetRole(ctx, dbgen.SetRoleParams{Role: role, WorkspaceID: workspace})
		if err != nil {
			return err
		}
		if changed == 0 {
			return fail(NotFound, "This person has only used the bot. They need to sign in on the website once.")
		}
		return staff.note(ctx, q, "team.changed", "workspace", workspace, map[string]any{"role": role})
	})
}

// MakeCode is CreateAccessCode, written down.
func (c *Core) MakeCode(ctx context.Context, staff *Staff, n NewAccessCode) (string, uuid.UUID, error) {
	code, row, err := c.CreateAccessCode(ctx, n)
	if err != nil {
		return "", uuid.Nil, err
	}
	return code, row.ID, staff.note(ctx, c.queries, "code.made", "code", row.ID, map[string]any{
		"plan": n.Plan, "days": n.Days, "note": n.Note, "hint": code[len(code)-4:],
	})
}

// EndCode is RevokeAccessCode, written down.
func (c *Core) EndCode(ctx context.Context, staff *Staff, id uuid.UUID) error {
	if err := c.RevokeAccessCode(ctx, id); err != nil {
		return err
	}
	return staff.note(ctx, c.queries, "code.revoked", "code", id, map[string]any{})
}
