// Package core holds Vocabbia's rules: who may do what, what it costs, and how work gets done. It
// knows nothing about HTTP.
package core

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
	"github.com/atulhacks/vocabbia/backend/internal/razorpay"
	"github.com/atulhacks/vocabbia/backend/internal/storage"
	"github.com/atulhacks/vocabbia/backend/internal/telegram"
	"github.com/atulhacks/vocabbia/backend/internal/webhook"
)

// Core is safe for use by many goroutines.
type Core struct {
	log      *slog.Logger
	pool     *pgxpool.Pool
	queries  *dbgen.Queries
	provider *cartesia.Client
	store    storage.Store // nil when no storage is set up
	queue    *river.Client[pgx.Tx]
	slots    int
	patience time.Duration
	till     *razorpay.Client
	forSale  int64
	stars    bool
	webhooks *webhook.Sender
	office   *cartesia.Client // knows what we used, but cannot speak
	telegram *telegram.Client
	balance  struct { // what Cartesia last said is left
		sync.Mutex
		asked time.Time
		left  int64
		known bool
	}
	shelf struct { // whether files could be saved when we last looked
		sync.Mutex
		asked  time.Time
		broken bool
	}
}

// Options change how Core behaves.
type Options struct {
	Slots    int           // how many speech requests the provider runs at once
	Patience time.Duration // how long a live request waits for its turn
	Till     *razorpay.Client
	ForSale  int64 // monthly credits that all plans together may promise
	Stars    bool  // anyone may pay with Telegram Stars, and not only testers
	Webhooks *webhook.Sender
	Office   *cartesia.Client // with an admin key
	Telegram *telegram.Client
}

// New builds the rules on top of a database, a speech provider and, if there is one, file storage.
func New(log *slog.Logger, pool *pgxpool.Pool, provider *cartesia.Client, store storage.Store, o Options) (*Core, error) {
	queue, err := river.NewClient(riverpgxv5.New(pool), &river.Config{}) // Only adds jobs.
	if err != nil {
		return nil, err
	}
	if o.Slots <= 0 {
		return nil, errors.New("there must be at least one speech slot")
	}
	if o.Till == nil {
		o.Till = razorpay.New(razorpay.Settings{})
	}
	if o.Webhooks == nil {
		if o.Webhooks, err = webhook.New(webhook.Settings{}); err != nil {
			return nil, err
		}
	}
	if o.Office == nil {
		o.Office = cartesia.New("", "")
	}
	if o.Telegram == nil {
		o.Telegram = telegram.New("", "")
	}
	return &Core{
		log: log, pool: pool, queries: dbgen.New(pool), provider: provider, store: store, queue: queue, slots: o.Slots, patience: o.Patience,
		till: o.Till, forSale: o.ForSale, stars: o.Stars, webhooks: o.Webhooks, office: o.Office, telegram: o.Telegram,
	}, nil
}

// Caller is who a request acts for, already checked.
type Caller struct {
	Workspace uuid.UUID
	Source    string // web, telegram or api
	Scopes    []string
	Plan      *dbgen.GetActivePlanRow // nil without an active plan
	key       *uuid.UUID
	keyLimit  *int64
}

// inTx runs work in one transaction: all of it happens, or none.
func (c *Core) inTx(ctx context.Context, work func(pgx.Tx, *dbgen.Queries) error) error {
	return pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error { return work(tx, c.queries.WithTx(tx)) })
}

// finishing gives a little time to save results even when the customer has gone or we are stopping.
func finishing(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
}

func missing(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// repeated says that something with this name is already there.
func repeated(err error) bool {
	var p *pgconn.PgError
	return errors.As(err, &p) && p.Code == "23505"
}
