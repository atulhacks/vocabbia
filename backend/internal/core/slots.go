package core

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

const (
	live = "live"
	long = "job"

	slotLasts = 5 * time.Minute // the same as in TakeSlot in jobs.sql
)

var (
	errOwnLimit = &Error{Code: TooManyAtOnce, Message: "Your plan is already making as many clips at once as it allows. Wait for one to finish.", RetryAfter: 5 * time.Second}
	errFull     = &Error{Code: QueueFull, Message: "Lots of people are talking right now. Please try again in a moment.", RetryAfter: 10 * time.Second}
)

// takeSlot waits for one of the provider's few places. Slots are shared through the database, so
// every copy of the API and worker respects the same limit.
func (c *Core) takeSlot(ctx context.Context, workspace uuid.UUID, own int32, lane string, patience time.Duration) (free func(), err error) {
	holder := uuid.New()
	deadline := time.Now().Add(patience)
	for {
		err := c.tryslot(ctx, holder, workspace, own, lane)
		if err == nil {
			return func() {
				ctx, cancel := finishing(ctx)
				defer cancel()
				if err := c.queries.FreeSlot(ctx, holder); err != nil {
					c.log.Error("a speech slot was not freed, so it stays taken until it expires", "problem", err.Error())
				}
			}, nil
		}
		if !errors.Is(err, errOwnLimit) && !errors.Is(err, errFull) || time.Now().After(deadline) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100*time.Millisecond + rand.N(150*time.Millisecond)): //nolint:gosec // Only spreads people out, so nobody always wins.
		}
	}
}

func (c *Core) tryslot(ctx context.Context, holder, workspace uuid.UUID, own int32, lane string) error {
	return c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		if err := q.LockSlots(ctx); err != nil {
			return err
		}
		if err := q.DropExpiredSlots(ctx); err != nil {
			return err
		}
		used, err := q.CountSlots(ctx, workspace)
		if err != nil {
			return err
		}
		if used.Own >= own {
			return errOwnLimit
		}
		// Long scripts use at most two fifths, so someone waiting at a screen always gets a turn.
		if int(used.Total) >= c.slots || lane == long && int(used.Jobs) >= max(1, c.slots*2/5) {
			return errFull
		}
		return q.TakeSlot(ctx, dbgen.TakeSlotParams{Holder: holder, WorkspaceID: workspace, Lane: lane})
	})
}
