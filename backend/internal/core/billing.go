package core

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
	"github.com/atulhacks/vocabbia/backend/internal/razorpay"
)

const (
	// grace is how long a plan stays open after a payment fails. Razorpay tries again on each of the
	// next three days.
	grace = 4 * 24 * time.Hour

	payWithin = time.Hour        // how long a checkout can be paid
	reuseFor  = 30 * time.Minute // how long the same checkout is offered again
)

// Billing is everything the plans page shows.
type Billing struct {
	Open         bool // this workspace can buy
	Test         bool // no real money moves
	KeyID        string
	Plans        []ForSale
	Subscription *dbgen.Subscription // nil without a plan
	Payments     []dbgen.Payment
}

// ForSale is a plan and whether there is room for one more customer on it.
type ForSale struct {
	dbgen.ListPlansRow
	Room bool
}

// Billing shows a workspace its plan, its payments and what it could buy.
func (c *Core) Billing(ctx context.Context, workspace uuid.UUID) (*Billing, error) {
	open, err := c.canBuy(ctx, workspace)
	if err != nil {
		return nil, err
	}
	b := &Billing{Open: open, Test: !c.till.Live(), KeyID: c.till.KeyID}
	if b.Plans, err = c.plans(ctx, c.queries, workspace); err != nil {
		return nil, err
	}
	has, err := c.queries.LiveSubscription(ctx, workspace)
	if err == nil {
		b.Subscription = &has
	} else if !missing(err) {
		return nil, err
	}
	b.Payments, err = c.queries.ListPayments(ctx, workspace)
	return b, err
}

// canBuy keeps test money away from everyone but testers, because test cards are public.
func (c *Core) canBuy(ctx context.Context, workspace uuid.UUID) (bool, error) {
	if !c.till.On() {
		return false, nil
	}
	if c.till.Live() {
		return true, nil
	}
	return c.queries.IsTester(ctx, workspace)
}

func (c *Core) plans(ctx context.Context, q *dbgen.Queries, workspace uuid.UUID) ([]ForSale, error) {
	rows, err := q.ListPlans(ctx)
	if err != nil {
		return nil, err
	}
	sold, err := q.CreditsSold(ctx, workspace)
	if err != nil {
		return nil, err
	}
	plans := make([]ForSale, len(rows))
	for i, row := range rows {
		plans[i] = ForSale{row, sold+row.MonthlyCredits <= c.forSale}
	}
	return plans, nil
}

// SetTester lets a workspace buy with test money.
func (c *Core) SetTester(ctx context.Context, workspace uuid.UUID, tester bool) error {
	changed, err := c.queries.SetTester(ctx, dbgen.SetTesterParams{ID: workspace, Tester: tester})
	if err == nil && changed == 0 {
		return fail(NotFound, "This workspace does not exist.")
	}
	return err
}

// Checkout starts a purchase and returns Razorpay's id for it. Nothing opens until it is paid.
func (c *Core) Checkout(ctx context.Context, workspace uuid.UUID, plan string) (string, error) {
	open, err := c.canBuy(ctx, workspace)
	if err != nil {
		return "", err
	}
	if !open {
		return "", fail(NotAvailableYet, "Plans are not on sale yet. You can still use an access code.")
	}
	var id string
	err = c.inTx(ctx, func(tx pgx.Tx, q *dbgen.Queries) error {
		// Pressing twice, or in two tabs, waits here and then gets the same checkout.
		if err := q.LockWorkspace(ctx, workspace); err != nil {
			return err
		}
		plans, err := c.plans(ctx, q, workspace)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(plans, func(p ForSale) bool { return p.ID == plan })
		if at < 0 {
			return fail(NotFound, "There is no such plan.")
		}
		if !plans[at].Room {
			return fail(SoldOut, "This plan is full right now. Please try a smaller one, or come back soon.")
		}
		has, err := q.LiveSubscription(ctx, workspace)
		if err != nil && !missing(err) {
			return err
		}
		if err == nil && has.Provider == "telegram_stars" && !has.CancelAtPeriodEnd {
			// Only the bot can stop Telegram from taking Stars, so nobody can end up paying twice.
			return fail(AlreadySubscribed, "You pay for your plan with Stars. Stop it in the Telegram bot first, under My plan, and then choose one here.")
		}
		if err == nil && has.Provider == "razorpay" && has.Live == c.till.Live() && has.PlanID == plan && !has.CancelAtPeriodEnd {
			return fail(AlreadySubscribed, "You already have this plan.")
		}

		waiting, err := q.OpenCheckouts(ctx, workspace)
		if err != nil {
			return err
		}
		for _, w := range waiting {
			if id == "" && w.PlanID == plan && w.Live == c.till.Live() && time.Since(w.CreatedAt) < reuseFor {
				id = *w.ProviderSubscriptionID
				continue
			}
			// They chose something else. The check that follows closes it at Razorpay too, so it
			// cannot be paid from a forgotten tab.
			if err := q.EndSubscription(ctx, dbgen.EndSubscriptionParams{ID: w.ID, Status: "cancelled"}); err != nil {
				return err
			}
			if _, err := c.queue.InsertTx(ctx, tx, CheckPayment{Subscription: *w.ProviderSubscriptionID}, nil); err != nil {
				return err
			}
		}
		if id != "" {
			return nil
		}
		provided, err := c.providerPlan(ctx, q, &plans[at])
		if err != nil {
			return err
		}
		made, err := c.till.Subscribe(ctx, provided, "ws_"+workspace.String(), time.Now().Add(payWithin))
		if err != nil {
			return err
		}
		id = made.ID
		return q.CreateCheckout(ctx, dbgen.CreateCheckoutParams{WorkspaceID: workspace, PlanID: plan, ProviderID: id, Live: c.till.Live()})
	})
	return id, tillError(err)
}

// providerPlan finds Razorpay's copy of a plan, and makes it the first time.
func (c *Core) providerPlan(ctx context.Context, q *dbgen.Queries, plan *ForSale) (string, error) {
	if err := q.LockPrice(ctx, plan.PriceID); err != nil {
		return "", err
	}
	id, err := q.GetProviderPlan(ctx, dbgen.GetProviderPlanParams{PriceID: plan.PriceID, Live: c.till.Live()})
	if !missing(err) {
		return id, err
	}
	if id, err = c.till.CreatePlan(ctx, "Vocabbia "+plan.Name, plan.Amount); err != nil {
		return "", err
	}
	return id, q.SaveProviderPlan(ctx, dbgen.SaveProviderPlanParams{PriceID: plan.PriceID, Live: c.till.Live(), ProviderPlanID: id})
}

// RefreshBilling asks Razorpay at once, for someone who has just paid and is waiting.
func (c *Core) RefreshBilling(ctx context.Context, workspace uuid.UUID) error {
	id, err := c.queries.NewestCheckout(ctx, dbgen.NewestCheckoutParams{WorkspaceID: workspace, Live: c.till.Live()})
	if missing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return tillError(c.checkSubscription(ctx, id))
}

// CancelPlan stops future payments. What was paid for stays until its month ends.
func (c *Core) CancelPlan(ctx context.Context, workspace uuid.UUID) error {
	has, err := c.queries.LiveSubscription(ctx, workspace)
	if missing(err) || err == nil && has.Provider != "razorpay" {
		return fail(TooLate, "There is no paid plan to cancel.")
	}
	if err != nil || has.CancelAtPeriodEnd {
		return err
	}
	cancelled := dbgen.SaveCheckedParams{ID: has.ID, ProviderStatus: *has.ProviderStatus, Cancelling: true}
	if has.Live != c.till.Live() {
		return c.queries.SaveChecked(ctx, cancelled) // Bought with test money, before real sales began.
	}
	id := *has.ProviderSubscriptionID
	// While a payment is failing there is no month left to finish, so it stops at once.
	if err := c.till.Cancel(ctx, id, *has.ProviderStatus == "active"); err != nil {
		// Perhaps it was already cancelled, in another tab or from a UPI app. Then this puts it right.
		if again := c.checkSubscription(ctx, id); again != nil {
			return tillError(errors.Join(err, again))
		}
		now, again := c.queries.FindSubscription(ctx, id)
		if again != nil || !now.CancelAtPeriodEnd && now.Status == "active" {
			return tillError(errors.Join(err, again))
		}
		return nil
	}
	return c.queries.SaveChecked(ctx, cancelled)
}

// CheckPayment is a notice to look at a subscription, or at a payment that may have been returned.
type CheckPayment struct {
	Event        string `json:"event,omitempty"`
	Subscription string `json:"subscription,omitempty"`
	Payment      string `json:"payment,omitempty"`
	Lost         bool   `json:"lost,omitempty"` // the customer's bank took the money back
}

// Kind names the job in the queue.
func (CheckPayment) Kind() string { return "check_payment" }

// InsertOpts keeps trying for days, in case Razorpay is not answering.
func (CheckPayment) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 20} }

// PaymentNotice saves a notice from Razorpay and hands it to a worker. False means it was not
// signed by Razorpay.
func (c *Core) PaymentNotice(ctx context.Context, raw []byte, signature, id string) (bool, error) {
	event, genuine := c.till.Read(raw, signature, id)
	if !genuine {
		return false, nil
	}
	// Only the ids are kept. The rest has names, phone numbers and card details in it.
	kept, err := json.Marshal(event)
	if err != nil {
		return true, err
	}
	return true, c.inTx(ctx, func(tx pgx.Tx, q *dbgen.Queries) error {
		added, err := q.SaveEvent(ctx, dbgen.SaveEventParams{EventID: event.ID, Type: event.Type, Payload: kept})
		if err != nil || added == 0 {
			return err // Already seen.
		}
		_, err = c.queue.InsertTx(ctx, tx, CheckPayment{event.ID, event.Subscription, event.Payment, event.Type == "payment.dispute.lost"}, nil)
		return err
	})
}

// CheckPayment does what a notice asks.
func (c *Core) CheckPayment(ctx context.Context, job CheckPayment) error {
	if job.Subscription != "" {
		if err := c.checkSubscription(ctx, job.Subscription); err != nil {
			return err
		}
	} else if job.Payment != "" {
		if err := c.checkRefund(ctx, job.Payment, job.Lost); err != nil {
			return err
		}
	}
	if job.Event == "" {
		return nil
	}
	return c.queries.FinishEvent(ctx, job.Event)
}

// checkSubscriptions catches everything a lost notice would have told us.
func (c *Core) checkSubscriptions(ctx context.Context) error {
	if !c.till.On() {
		return nil
	}
	due, err := c.queries.SubscriptionsToCheck(ctx, c.till.Live())
	if err != nil {
		return err
	}
	var problems []error
	for _, id := range due {
		if ctx.Err() != nil {
			break
		}
		problems = append(problems, c.checkSubscription(ctx, id))
	}
	return errors.Join(problems...)
}

// checkSubscription makes our records match Razorpay's. It can run any number of times, in any
// order: each paid month counts once, and whatever is over here is also ended there.
func (c *Core) checkSubscription(ctx context.Context, id string) error {
	ours, err := c.queries.FindSubscription(ctx, id)
	if missing(err) {
		return nil // Not one of ours, such as a purchase whose answer never reached us. Nobody can pay it.
	}
	if err != nil {
		return err
	}
	if ours.Live != c.till.Live() {
		return nil
	}
	theirs, err := c.till.Subscription(ctx, id)
	if err != nil {
		return err
	}
	invoices, err := c.till.Invoices(ctx, id)
	if err != nil {
		return err
	}
	slices.SortFunc(invoices, func(a, b razorpay.Invoice) int { return int(a.BillingStart - b.BillingStart) })

	err = c.inTx(ctx, func(tx pgx.Tx, q *dbgen.Queries) error {
		if err := q.LockWorkspace(ctx, ours.WorkspaceID); err != nil {
			return err
		}
		for i := range invoices {
			if err := c.countInvoice(ctx, tx, q, &ours, theirs, &invoices[i]); err != nil {
				return err
			}
		}
		if err := q.SaveChecked(ctx, dbgen.SaveCheckedParams{ID: ours.ID, ProviderStatus: string(theirs.Status), Cancelling: theirs.Status.Over()}); err != nil {
			return err
		}
		if ours, err = q.FindSubscription(ctx, id); err != nil {
			return err
		}
		ended := ""
		switch {
		case ours.Status == "pending" && (theirs.Status.Over() || theirs.Status == "created" && time.Since(ours.CreatedAt) > payWithin+time.Minute):
			ended = "cancelled" // Never paid.
		case ours.Status == "active" && theirs.Status == "halted":
			ended = "expired" // Every try failed. They can choose a plan again.
		default:
			return nil
		}
		ours.Status = ended
		return q.EndSubscription(ctx, dbgen.EndSubscriptionParams{ID: ours.ID, Status: ended})
	})
	if err != nil {
		return err
	}
	if (ours.Status == "expired" || ours.Status == "cancelled") && !theirs.Status.Over() {
		// Over here must mean over there, or it would keep taking money.
		if err := c.till.Cancel(ctx, id, false); err != nil {
			return err
		}
		return c.queries.SaveChecked(ctx, dbgen.SaveCheckedParams{ID: ours.ID, ProviderStatus: "cancelled", Cancelling: true})
	}
	return nil
}

// countInvoice records a paid month and opens it, once.
func (c *Core) countInvoice(ctx context.Context, tx pgx.Tx, q *dbgen.Queries, ours *dbgen.Subscription, theirs *razorpay.Subscription, invoice *razorpay.Invoice) error {
	if invoice.Status != "paid" || invoice.AmountPaid <= 0 {
		return nil
	}
	starts, ends := invoice.BillingStart, invoice.BillingEnd
	if starts == 0 || ends <= starts {
		starts, ends = theirs.CurrentStart, theirs.CurrentEnd
	}
	if starts == 0 || ends <= starts {
		return errors.New("a paid invoice without dates")
	}
	reference, from, until := invoice.PaymentID, time.Unix(starts, 0), time.Unix(ends, 0)
	if reference == "" {
		reference = invoice.ID
	}
	paid := time.Now()
	if invoice.PaidAt > 0 {
		paid = time.Unix(invoice.PaidAt, 0)
	}
	var receipt *string
	if invoice.URL != "" {
		receipt = &invoice.URL
	}
	added, err := q.SavePayment(ctx, dbgen.SavePaymentParams{
		WorkspaceID: ours.WorkspaceID, SubscriptionID: &ours.ID, ProviderPaymentID: reference, Currency: invoice.Currency,
		Amount: invoice.AmountPaid, Live: ours.Live, ReceiptUrl: receipt, PeriodEnd: &until, CreatedAt: paid,
	})
	if err != nil || added == 0 || until.Before(time.Now()) {
		return err
	}

	has, err := q.LiveSubscription(ctx, ours.WorkspaceID)
	if err != nil && !missing(err) {
		return err
	}
	replacing := err == nil && has.ID != ours.ID
	if replacing && has.CreatedAt.After(ours.CreatedAt) && has.Provider == "razorpay" {
		// The old plan charged once more just as it was being replaced.
		c.log.Error("a replaced plan was paid again and needs a refund", "payment", reference)
		return nil
	}
	if replacing {
		if err := c.replace(ctx, tx, q, &has); err != nil {
			return err
		}
	}
	if _, err := q.StartPeriod(ctx, dbgen.StartPeriodParams{
		SubscriptionID: ours.ID, StartsAt: from, EndsAt: until.Add(grace), Reference: "razorpay/" + reference, Keep: replacing,
	}); err != nil {
		return err
	}
	return q.SetPaidUntil(ctx, dbgen.SetPaidUntilParams{ID: ours.ID, PaidUntil: until})
}

// replace ends a plan because another one has just been paid for.
func (c *Core) replace(ctx context.Context, tx pgx.Tx, q *dbgen.Queries, has *dbgen.Subscription) error {
	if err := q.EndSubscription(ctx, dbgen.EndSubscriptionParams{ID: has.ID, Status: "expired"}); err != nil {
		return err
	}
	if has.Provider != "razorpay" {
		return nil
	}
	_, err := c.queue.InsertTx(ctx, tx, CheckPayment{Subscription: *has.ProviderSubscriptionID}, nil) // The check ends it at Razorpay.
	return err
}

// checkRefund closes a plan whose money went back. Part of it going back changes nothing else.
func (c *Core) checkRefund(ctx context.Context, id string, lost bool) error {
	theirs, err := c.till.Payment(ctx, id)
	if err != nil {
		return err
	}
	back := theirs.Refunded
	if lost {
		back = int64(^uint64(0) >> 1) // SaveRefund stops at what was paid.
	}
	if back == 0 {
		return nil
	}
	var end string
	err = c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		payment, err := q.SaveRefund(ctx, dbgen.SaveRefundParams{ProviderPaymentID: id, Refunded: back})
		if missing(err) {
			return nil // Razorpay also returns the small amount it uses to check a card.
		}
		if err != nil || payment.Status != "refunded" || payment.PeriodEnd == nil || payment.PeriodEnd.Before(time.Now()) {
			return err
		}
		if err := q.LockWorkspace(ctx, payment.WorkspaceID); err != nil {
			return err
		}
		has, err := q.LiveSubscription(ctx, payment.WorkspaceID)
		if missing(err) || err == nil && (payment.SubscriptionID == nil || has.ID != *payment.SubscriptionID) {
			return nil
		}
		if err != nil {
			return err
		}
		end = *has.ProviderSubscriptionID
		return q.EndSubscription(ctx, dbgen.EndSubscriptionParams{ID: has.ID, Status: "expired"})
	})
	if err != nil || end == "" {
		return err
	}
	return c.checkSubscription(ctx, end)
}

// tillError explains a payment problem without Razorpay's own words, which are for developers.
func tillError(err error) error {
	switch {
	case errors.Is(err, razorpay.ErrUnavailable), errors.Is(err, razorpay.ErrNotSetUp):
		return &Error{Code: ProviderUnavailable, Message: "Payments are not answering right now. Please try again in a moment. If you have already paid, your plan opens by itself.", RetryAfter: 30 * time.Second}
	}
	return err
}

// Prices is the public price list, and what each plan costs in Telegram Stars.
func (c *Core) Prices(ctx context.Context) ([]dbgen.ListPlansRow, map[string]int64, error) {
	plans, err := c.queries.ListPlans(ctx)
	if err != nil {
		return nil, nil, err
	}
	rows, err := c.queries.ListStarPlans(ctx)
	stars := map[string]int64{}
	for _, row := range rows {
		stars[row.ID] = row.Stars
	}
	return plans, stars, err
}
