package core

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Telegram Stars. Telegram keeps the subscription and takes the Stars, and tells the bot. The bot
// passes that on here. Whatever only the bot can do at Telegram comes back in the answer, and is
// asked for again until the bot says that it is done.

const (
	starMonth = 30 * 24 * time.Hour
	starGrace = 24 * time.Hour // so a renewal that arrives a little late interrupts nothing
	billLasts = time.Hour
)

// StarShop is what someone can buy with Stars, and what they have.
type StarShop struct {
	Open         bool
	Plans        []StarPlan
	Subscription *dbgen.Subscription // nil without a plan
	Refund       string              // the payment a tester can take back
}

// StarPlan is a plan, its price in Stars, and whether there is room for one more customer.
type StarPlan struct {
	dbgen.ListStarPlansRow
	Room bool
}

func (c *Core) starPlans(ctx context.Context, q *dbgen.Queries, workspace uuid.UUID) (map[string]StarPlan, []StarPlan, error) {
	rows, err := q.ListStarPlans(ctx)
	if err != nil {
		return nil, nil, err
	}
	sold, err := q.CreditsSold(ctx, workspace)
	if err != nil {
		return nil, nil, err
	}
	plans, byID := make([]StarPlan, len(rows)), map[string]StarPlan{}
	for i, row := range rows {
		plans[i] = StarPlan{row, sold+row.MonthlyCredits <= c.forSale}
		byID[row.ID] = plans[i]
	}
	return byID, plans, nil
}

// StarShop shows a workspace what it can buy in Telegram.
func (c *Core) StarShop(ctx context.Context, workspace uuid.UUID) (*StarShop, error) {
	tester, err := c.queries.IsTester(ctx, workspace)
	if err != nil {
		return nil, err
	}
	shop := &StarShop{Open: c.stars || tester}
	if _, shop.Plans, err = c.starPlans(ctx, c.queries, workspace); err != nil {
		return nil, err
	}
	has, err := c.queries.LiveSubscription(ctx, workspace)
	if missing(err) {
		return shop, nil
	}
	if err != nil {
		return nil, err
	}
	shop.Subscription = &has
	if tester && has.Provider == "telegram_stars" {
		if shop.Refund, err = c.queries.LatestStarPayment(ctx, &has.ID); missing(err) {
			err = nil
		}
	}
	return shop, err
}

// payable says why a plan cannot be bought with Stars right now, or returns it.
func (c *Core) payable(ctx context.Context, q *dbgen.Queries, workspace uuid.UUID, plan string) (*StarPlan, error) {
	tester, err := q.IsTester(ctx, workspace)
	if err != nil {
		return nil, err
	}
	if !c.stars && !tester {
		return nil, fail(NotAvailableYet, "Plans are not on sale yet. You can still use an access code.")
	}
	byID, _, err := c.starPlans(ctx, q, workspace)
	if err != nil {
		return nil, err
	}
	wanted, found := byID[plan]
	if !found {
		return nil, fail(NotFound, "There is no such plan.")
	}
	if !wanted.Room {
		return nil, fail(SoldOut, "This plan is full right now. Please try a smaller one, or come back soon.")
	}
	has, err := q.LiveSubscription(ctx, workspace)
	if missing(err) {
		return &wanted, nil
	}
	if err != nil {
		return nil, err
	}
	if !has.CancelAtPeriodEnd {
		if has.Provider == "razorpay" {
			return nil, fail(AlreadySubscribed, "You already pay for a plan on the website.")
		}
		if has.Provider == "telegram_stars" && has.PlanID == plan {
			return nil, fail(AlreadySubscribed, "You already have this plan.")
		}
	}
	return &wanted, nil
}

// Bill starts a purchase with Stars. Nothing opens until it is paid.
func (c *Core) Bill(ctx context.Context, workspace uuid.UUID, plan string) (id uuid.UUID, wanted *StarPlan, err error) {
	err = c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		if err := q.LockWorkspace(ctx, workspace); err != nil {
			return err
		}
		if wanted, err = c.payable(ctx, q, workspace, plan); err != nil {
			return err
		}
		id, err = q.FreshBill(ctx, dbgen.FreshBillParams{WorkspaceID: workspace, PlanID: plan})
		if missing(err) {
			id, err = q.CreateBill(ctx, dbgen.CreateBillParams{WorkspaceID: workspace, PlanID: plan})
		}
		return err
	})
	return id, wanted, err
}

// CheckBill is the last look before Telegram takes someone's Stars.
func (c *Core) CheckBill(ctx context.Context, telegram int64, bill uuid.UUID, amount int64) error {
	ours, err := c.queries.GetStarSubscription(ctx, bill)
	if missing(err) {
		return fail(NotFound, "This bill does not exist. Open My plan to get a new one.")
	}
	if err != nil {
		return err
	}
	payer, err := c.queries.GetVisitor(ctx, telegram)
	if missing(err) || err == nil && payer.WorkspaceID != ours.WorkspaceID {
		return fail(NotFound, "This bill belongs to someone else. Open My plan to get your own.")
	}
	if err != nil {
		return err
	}
	if ours.Status != "pending" || time.Since(ours.CreatedAt) > billLasts {
		return fail(TooLate, "This bill was already used, or is too old. Open My plan to get a new one.")
	}
	wanted, err := c.payable(ctx, c.queries, ours.WorkspaceID, ours.PlanID)
	if err != nil {
		return err
	}
	if wanted.Stars != amount {
		return fail(TooLate, "The price has changed. Open My plan to get a new bill.")
	}
	return nil
}

// StarPayment is Stars that have arrived.
type StarPayment struct {
	Telegram int64
	Bill     uuid.UUID
	Charge   string
	Amount   int64
	Until    time.Time // when the next payment is due
	First    bool      // not a renewal
}

// StarsPaid is what a payment did, and what the bot must still do at Telegram.
type StarsPaid struct {
	Plan   string
	Until  time.Time
	Refund bool     // send these Stars back: they bought nothing
	Stop   []string // renewals to stop, because another plan took their place
}

// PayWithStars opens the month that was paid for. Hearing about the same payment again changes nothing.
func (c *Core) PayWithStars(ctx context.Context, p StarPayment) (*StarsPaid, error) {
	ours, err := c.queries.GetStarSubscription(ctx, p.Bill)
	if missing(err) {
		c.log.Error("stars arrived for a bill that does not exist", "bill", p.Bill, "telegram", p.Telegram)
		return &StarsPaid{Refund: true}, nil
	}
	if err != nil {
		return nil, err
	}
	done := &StarsPaid{Plan: ours.PlanID, Until: p.Until}
	if done.Until.Before(time.Now()) {
		done.Until = time.Now().Add(starMonth)
	}
	err = c.inTx(ctx, func(tx pgx.Tx, q *dbgen.Queries) error {
		if err := q.LockWorkspace(ctx, ours.WorkspaceID); err != nil {
			return err
		}
		if ours, err = q.GetStarSubscription(ctx, p.Bill); err != nil {
			return err
		}
		before, err := q.GetStarPayment(ctx, p.Charge)
		if err != nil && !missing(err) {
			return err
		}
		if err == nil {
			if done.Refund = before.PeriodEnd == nil && before.Status == "captured"; before.PeriodEnd != nil {
				done.Until = *before.PeriodEnd
			}
		} else if err := c.countStars(ctx, tx, q, &ours, &p, done); err != nil {
			return err
		}
		done.Stop, err = q.StarsToStop(ctx, ours.WorkspaceID)
		return err
	})
	return done, err
}

func (c *Core) countStars(ctx context.Context, tx pgx.Tx, q *dbgen.Queries, ours *dbgen.Subscription, p *StarPayment, done *StarsPaid) error {
	has, err := q.LiveSubscription(ctx, ours.WorkspaceID)
	if err != nil && !missing(err) {
		return err
	}
	other := err == nil && has.ID != ours.ID
	first := ours.ProviderSubscriptionID == nil
	// The same bill paid twice, or a plan that renewed just as another one took its place.
	done.Refund = p.First && !first || other && !first
	paid := dbgen.SaveStarPaymentParams{WorkspaceID: ours.WorkspaceID, SubscriptionID: &ours.ID, Charge: p.Charge, Amount: p.Amount}
	if !done.Refund {
		paid.PeriodEnd = &done.Until
	}
	if err := q.SaveStarPayment(ctx, paid); err != nil || done.Refund {
		return err
	}
	if other {
		if err := c.replace(ctx, tx, q, &has); err != nil {
			return err
		}
	}
	if err := q.StarsGoOn(ctx, dbgen.StarsGoOnParams{ID: ours.ID, Charge: p.Charge}); err != nil {
		return err
	}
	if _, err := q.StartPeriod(ctx, dbgen.StartPeriodParams{
		SubscriptionID: ours.ID, StartsAt: time.Now(), EndsAt: done.Until.Add(starGrace), Reference: "stars/" + p.Charge, Keep: other,
	}); err != nil {
		return err
	}
	return q.SetPaidUntil(ctx, dbgen.SetPaidUntilParams{ID: ours.ID, PaidUntil: done.Until})
}

// StarRenewal records that someone stopped or restarted their plan, in the bot or in Telegram's own
// settings.
func (c *Core) StarRenewal(ctx context.Context, bill uuid.UUID, goesOn bool) error {
	return c.queries.SetStarRenewal(ctx, dbgen.SetStarRenewalParams{ID: bill, GoesOn: goesOn})
}

// StarsStopped records that Telegram will not renew a replaced plan any more.
func (c *Core) StarsStopped(ctx context.Context, charge string) error {
	return c.queries.StarsStopped(ctx, charge)
}

// StarsRefunded closes the plan that returned Stars paid for. It returns the renewal to stop, if any.
func (c *Core) StarsRefunded(ctx context.Context, charge string) (stop string, err error) {
	err = c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		payment, err := q.RefundStarPayment(ctx, charge)
		if missing(err) || err == nil && (payment.PeriodEnd == nil || payment.PeriodEnd.Before(time.Now())) {
			return nil
		}
		if err != nil {
			return err
		}
		if payment.SubscriptionID == nil {
			return fmt.Errorf("the stars payment %s has no plan", payment.ID)
		}
		if err := q.LockWorkspace(ctx, payment.WorkspaceID); err != nil {
			return err
		}
		ours, err := q.GetStarSubscription(ctx, *payment.SubscriptionID)
		if err != nil {
			return err
		}
		if ours.ProviderStatus != nil && *ours.ProviderStatus == "active" {
			stop = *ours.ProviderSubscriptionID
		}
		if ours.Status != "active" {
			return nil
		}
		return q.EndSubscription(ctx, dbgen.EndSubscriptionParams{ID: ours.ID, Status: "expired"})
	})
	return stop, err
}
