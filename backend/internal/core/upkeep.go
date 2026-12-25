package core

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

// Upkeep runs every minute. It renews access-code periods, ends finished plans, and cleans up after
// anything that crashed halfway. Each step is safe to run twice.
func (c *Core) Upkeep(ctx context.Context) error {
	return errors.Join(
		c.renewCodes(ctx),
		c.queries.ExpireEndedSubscriptions(ctx, nil),
		c.checkSubscriptions(ctx),
		c.queries.ForgetOldEvents(ctx),
		c.queries.ForgetOldUpdates(ctx),
		c.queries.DropOldBills(ctx),
		c.queries.ForgetOldDeliveries(ctx),
		c.returnLostCredits(ctx),
		c.queries.FailStuckVoices(ctx),
		c.queries.ForgetOldRequests(ctx),
		c.queries.ForgetOldSessions(ctx),
		c.queries.WipeRemovedJobs(ctx),
		c.deleteOldAudio(ctx),
	)
}

func (c *Core) renewCodes(ctx context.Context) error {
	return c.inTx(ctx, func(_ pgx.Tx, q *dbgen.Queries) error {
		due, err := q.DueCodeSubscriptions(ctx)
		if err != nil {
			return err
		}
		for _, s := range due {
			// The next period starts where the last one ended, so no day is lost or given twice.
			if err := startPeriod(ctx, q, s.ID, s.PeriodEnd, s.AccessUntil); err != nil {
				return err
			}
		}
		return nil
	})
}

func (c *Core) returnLostCredits(ctx context.Context) error {
	lost, err := c.queries.StaleReservations(ctx)
	if err != nil {
		return err
	}
	for _, id := range lost {
		_ = c.giveBack(ctx, id, errors.New("the work stopped without finishing"))
	}
	return nil
}

func (c *Core) deleteOldAudio(ctx context.Context) error {
	if c.store == nil {
		return nil
	}
	old, err := c.queries.ExpiredAssets(ctx)
	if err != nil {
		return err
	}
	for _, asset := range old {
		if err := c.store.Delete(ctx, asset.StorageKey); err != nil {
			return err
		}
		if err := c.queries.DeleteAsset(ctx, asset.ID); err != nil {
			return err
		}
	}
	return nil
}
