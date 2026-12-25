// Vocabbia's backend is one program with a job for each service:
//
//	vocabbia api | worker | bot | migrate
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/atulhacks/vocabbia/backend/internal/api"
	"github.com/atulhacks/vocabbia/backend/internal/bot"
	"github.com/atulhacks/vocabbia/backend/internal/cartesia"
	"github.com/atulhacks/vocabbia/backend/internal/config"
	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db"
	"github.com/atulhacks/vocabbia/backend/internal/razorpay"
	"github.com/atulhacks/vocabbia/backend/internal/signin"
	"github.com/atulhacks/vocabbia/backend/internal/storage"
	"github.com/atulhacks/vocabbia/backend/internal/web"
	"github.com/atulhacks/vocabbia/backend/internal/worker"
)

var services = map[string]func(context.Context, *slog.Logger) error{
	"api": runAPI, "worker": runWorker, "bot": runBot, "migrate": runMigrate,
}

func main() {
	if len(os.Args) != 2 || services[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, "usage: vocabbia api | worker | bot | migrate")
		os.Exit(2)
	}
	name := os.Args[1]
	log := config.NewLogger(name)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := services[name](ctx, log)
	stop()
	if err != nil {
		log.Error("stopped", "problem", err.Error())
		os.Exit(1)
	}
}

// Rules are the settings that the API and the worker share.
type Rules struct {
	DatabaseURL string        `env:"DATABASE_URL,required,notEmpty"`
	CartesiaKey string        `env:"CARTESIA_API_KEY"`
	CartesiaURL string        `env:"CARTESIA_URL"` // Only tests change this.
	Slots       int           `env:"SPEECH_SLOTS" envDefault:"5"`
	Patience    time.Duration `env:"SPEECH_PATIENCE" envDefault:"10s"`
	Storage     storage.Settings
	Razorpay    razorpay.Settings
	ForSale     int64 `env:"CREDITS_FOR_SALE" envDefault:"1100000"` // Each month, all plans together.
}

func (r Rules) open(ctx context.Context, log *slog.Logger) (*pgxpool.Pool, *core.Core, error) {
	store, err := storage.New(r.Storage)
	if err != nil {
		return nil, nil, err
	}
	pool, err := db.Open(ctx, r.DatabaseURL)
	if err != nil {
		return nil, nil, err
	}
	rules, err := core.New(log, pool, cartesia.New(r.CartesiaKey, r.CartesiaURL), store, core.Options{
		Slots: r.Slots, Patience: r.Patience, Till: razorpay.New(r.Razorpay), ForSale: r.ForSale,
	})
	if err != nil {
		pool.Close()
		return nil, nil, err
	}
	if r.CartesiaKey == "" {
		log.Warn("CARTESIA_API_KEY is not set, so speech is switched off")
	}
	if store == nil {
		log.Warn("no file storage is set up, so long scripts and replays are switched off")
	}
	if r.Razorpay.KeyID == "" {
		log.Warn("RAZORPAY_KEY_ID is not set, so plans cannot be bought")
	}
	return pool, rules, nil
}

func runAPI(ctx context.Context, log *slog.Logger) error {
	settings, err := config.Read[struct {
		Rules       Rules
		Port        int    `env:"PORT" envDefault:"4000"`
		InternalKey string `env:"INTERNAL_KEY"`
		AdminKey    string `env:"ADMIN_KEY"`
		SignIn      signin.Clients
		Address     string `env:"RENDER_EXTERNAL_URL" envDefault:"http://localhost:4000"`
		Anyone      bool   `env:"DEV_SIGN_IN"` // Never set this on a real server.
	}]()
	if err != nil {
		return err
	}
	// The pool must outlive ctx, so speech that is playing can still settle its credits.
	pool, rules, err := settings.Rules.open(context.WithoutCancel(ctx), log)
	if err != nil {
		return err
	}
	defer pool.Close()
	return web.Serve(ctx, log, settings.Port, api.New(log, api.Checks{
		Database: pool.Ping,
		Worker:   func(ctx context.Context) (bool, error) { return worker.Alive(ctx, pool) },
	}, rules, api.Secrets{Internal: settings.InternalKey, Admin: settings.AdminKey, SignIn: settings.SignIn, Anyone: settings.Anyone, Address: settings.Address}))
}

func runWorker(ctx context.Context, log *slog.Logger) error {
	settings, err := config.Read[struct{ Rules Rules }]()
	if err != nil {
		return err
	}
	// The pool must outlive ctx, so running jobs can still save their work while stopping.
	pool, rules, err := settings.Rules.open(context.WithoutCancel(ctx), log)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.WaitUntilMigrated(ctx, log, pool); err != nil {
		return err
	}
	return worker.Run(ctx, log, pool, rules)
}

func runBot(ctx context.Context, log *slog.Logger) error {
	settings, err := config.Read[struct {
		Port   int    `env:"PORT" envDefault:"4001"`
		Token  string `env:"TELEGRAM_BOT_TOKEN"`
		Secret string `env:"TELEGRAM_WEBHOOK_SECRET"`
	}]()
	if err != nil {
		return err
	}
	// Without the secret, anyone could send us fake Telegram messages.
	if settings.Token != "" && settings.Secret == "" {
		return errors.New("TELEGRAM_WEBHOOK_SECRET is required with a bot token")
	}
	handler, err := bot.New(ctx, log, bot.Settings{Token: settings.Token, Secret: settings.Secret})
	if err != nil {
		return err
	}
	return web.Serve(ctx, log, settings.Port, handler)
}

func runMigrate(ctx context.Context, log *slog.Logger) error {
	settings, err := config.Read[struct {
		DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
	}]()
	if err != nil {
		return err
	}
	if err := db.Migrate(ctx, settings.DatabaseURL); err != nil {
		return err
	}
	log.Info("the database is up to date")
	return nil
}
