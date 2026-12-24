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
	_ "time/tzdata"

	"github.com/atulhacks/vocabbia/backend/internal/api"
	"github.com/atulhacks/vocabbia/backend/internal/bot"
	"github.com/atulhacks/vocabbia/backend/internal/config"
	"github.com/atulhacks/vocabbia/backend/internal/db"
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

func runAPI(ctx context.Context, log *slog.Logger) error {
	settings, err := config.Read[struct {
		DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
		Port        int    `env:"PORT" envDefault:"4000"`
	}]()
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, settings.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return web.Serve(ctx, log, settings.Port, api.New(log, api.Checks{
		Database: pool.Ping,
		Worker:   func(ctx context.Context) (bool, error) { return worker.Alive(ctx, pool) },
	}))
}

func runWorker(ctx context.Context, log *slog.Logger) error {
	settings, err := config.Read[struct {
		DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
	}]()
	if err != nil {
		return err
	}
	// The pool must outlive ctx, so running jobs can still save their work while stopping.
	pool, err := db.Open(context.WithoutCancel(ctx), settings.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.WaitUntilMigrated(ctx, log, pool); err != nil {
		return err
	}
	return worker.Run(ctx, log, pool)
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
