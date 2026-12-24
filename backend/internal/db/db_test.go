package db_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/atulhacks/vocabbia/backend/internal/db"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
	"github.com/atulhacks/vocabbia/backend/internal/dbtest"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

const day = 24 * time.Hour

// subscriber makes a workspace on the Starter plan (40,000 credits) and returns its ids.
func subscriber(t *testing.T, pool *pgxpool.Pool, ends time.Time) (workspace, subscription uuid.UUID) {
	t.Helper()
	err := pool.QueryRow(t.Context(), `
		WITH w AS (INSERT INTO workspaces (name) VALUES ('Test') RETURNING id)
		INSERT INTO subscriptions (workspace_id, plan_id, provider, status)
		SELECT id, 'starter', 'access_code', 'pending' FROM w
		RETURNING workspace_id, id`).Scan(&workspace, &subscription)
	if err != nil {
		t.Fatal(err)
	}
	startPeriod(t, pool, subscription, ends, uuid.NewString())
	return workspace, subscription
}

func startPeriod(t *testing.T, pool *pgxpool.Pool, subscription uuid.UUID, ends time.Time, reference string) bool {
	t.Helper()
	ok, err := dbgen.New(pool).StartPeriod(t.Context(), dbgen.StartPeriodParams{
		SubscriptionID: subscription, StartsAt: time.Now(), EndsAt: ends, Reference: reference,
	})
	if err != nil {
		t.Error(err)
	}
	return ok
}

func reserve(t *testing.T, pool *pgxpool.Pool, id, workspace uuid.UUID, amount int64) bool {
	t.Helper()
	ok, err := dbgen.New(pool).ReserveCredits(t.Context(), dbgen.ReserveCreditsParams{
		ID: id, WorkspaceID: workspace, Amount: amount, Lasts: time.Hour,
	})
	if err != nil {
		t.Error(err)
	}
	return ok
}

func settle(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, used int64) bool {
	t.Helper()
	ok, err := dbgen.New(pool).SettleCredits(t.Context(), dbgen.SettleCreditsParams{ID: id, Used: used})
	if err != nil {
		t.Error(err)
	}
	return ok
}

// wantBalance also checks that the history adds up to exactly the credits that exist.
func wantBalance(t *testing.T, pool *pgxpool.Pool, workspace uuid.UUID, available, reserved int64) {
	t.Helper()
	got, err := dbgen.New(pool).GetBalance(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	if got.Available != available || got.Reserved != reserved {
		t.Errorf("balance = %+v, want available %d and reserved %d", got, available, reserved)
	}
	var history int64
	if err := pool.QueryRow(t.Context(),
		`SELECT sum(delta)::bigint FROM credit_ledger WHERE workspace_id = $1`, workspace).Scan(&history); err != nil {
		t.Fatal(err)
	}
	if history != available+reserved {
		t.Errorf("history adds up to %d, want %d", history, available+reserved)
	}
}

func TestCredits(t *testing.T) {
	pool := dbtest.Migrated(t)
	nextMonth := time.Now().Add(30 * day)

	t.Run("50 requests at once can never spend the same credits", func(t *testing.T) {
		workspace, _ := subscriber(t, pool, nextMonth)
		var held atomic.Int32
		var group sync.WaitGroup
		for range 50 {
			group.Go(func() {
				if reserve(t, pool, uuid.New(), workspace, 1_000) {
					held.Add(1)
				}
			})
		}
		group.Wait()
		if held.Load() != 40 {
			t.Errorf("%d holds succeeded, want 40", held.Load())
		}
		wantBalance(t, pool, workspace, 0, 40_000)
	})

	t.Run("unused credits come back, and settling twice changes nothing", func(t *testing.T) {
		workspace, _ := subscriber(t, pool, nextMonth)
		id := uuid.New()
		reserve(t, pool, id, workspace, 500)
		if !settle(t, pool, id, 420) || settle(t, pool, id, 420) {
			t.Error("want the first settle to work and the second to do nothing")
		}
		wantBalance(t, pool, workspace, 39_580, 0)
	})

	t.Run("a failed job costs nothing", func(t *testing.T) {
		workspace, _ := subscriber(t, pool, nextMonth)
		id := uuid.New()
		reserve(t, pool, id, workspace, 500)
		settle(t, pool, id, 0)
		wantBalance(t, pool, workspace, 40_000, 0)
	})

	t.Run("an ended plan cannot spend, even with credits left", func(t *testing.T) {
		workspace, _ := subscriber(t, pool, time.Now().Add(-time.Second))
		if reserve(t, pool, uuid.New(), workspace, 1) {
			t.Error("an ended plan spent credits")
		}
		wantBalance(t, pool, workspace, 40_000, 0)
	})

	t.Run("the same payment never grants credits twice", func(t *testing.T) {
		workspace, subscription := subscriber(t, pool, nextMonth)
		var granted atomic.Int32
		var group sync.WaitGroup
		for range 5 {
			group.Go(func() {
				if startPeriod(t, pool, subscription, nextMonth.Add(30*day), "payment-1") {
					granted.Add(1)
				}
			})
		}
		group.Wait()
		if granted.Load() != 1 {
			t.Errorf("granted %d times, want 1", granted.Load())
		}
		wantBalance(t, pool, workspace, 40_000, 0)
	})

	t.Run("credits held before a renewal expire instead of carrying over", func(t *testing.T) {
		workspace, subscription := subscriber(t, pool, nextMonth)
		id := uuid.New()
		reserve(t, pool, id, workspace, 1_000)
		startPeriod(t, pool, subscription, nextMonth.Add(30*day), uuid.NewString())
		settle(t, pool, id, 300)
		wantBalance(t, pool, workspace, 40_000, 0)
	})
}

func TestTwoDeploysCanMigrateAtOnce(t *testing.T) {
	address := dbtest.Empty(t)
	var group sync.WaitGroup
	for range 3 {
		group.Go(func() {
			if err := db.Migrate(context.Background(), address); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	pool, err := db.Open(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var plans int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM plans`).Scan(&plans); err != nil {
		t.Fatal(err)
	}
	if plans != 3 {
		t.Errorf("%d plans, want 3", plans)
	}
}

func TestWaitUntilMigrated(t *testing.T) {
	address := dbtest.Empty(t)
	pool, err := db.Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	log := slog.New(slog.DiscardHandler)

	soon, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	if err := db.WaitUntilMigrated(soon, log, pool); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("an empty database counted as ready: %v", err)
	}
	if err := db.Migrate(t.Context(), address); err != nil {
		t.Fatal(err)
	}
	if err := db.WaitUntilMigrated(t.Context(), log, pool); err != nil {
		t.Error(err)
	}
}
