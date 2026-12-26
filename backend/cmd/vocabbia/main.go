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
	"strings"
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
	"github.com/atulhacks/vocabbia/backend/internal/telegram"
	"github.com/atulhacks/vocabbia/backend/internal/web"
	"github.com/atulhacks/vocabbia/backend/internal/webhook"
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
	CartesiaURL string        `env:"CARTESIA_URL"`       // Only tests change this.
	OfficeKey   string        `env:"CARTESIA_ADMIN_KEY"` // For the admin panel, to see what Cartesia counted.
	BotToken    string        `env:"TELEGRAM_BOT_TOKEN"` // For the admin panel, to return Stars.
	TelegramURL string        `env:"TELEGRAM_URL"`       // Only tests change this.
	Slots       int           `env:"SPEECH_SLOTS" envDefault:"5"`
	Patience    time.Duration `env:"SPEECH_PATIENCE" envDefault:"10s"`
	Storage     storage.Settings
	Razorpay    razorpay.Settings
	Webhooks    webhook.Settings
	ForSale     int64 `env:"CREDITS_FOR_SALE" envDefault:"1100000"` // Each month, all plans together.
	Stars       bool  `env:"STARS_ON_SALE"`                         // Until then, only testers can pay with Stars.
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
	sender, err := webhook.New(r.Webhooks)
	if err != nil {
		pool.Close()
		return nil, nil, err
	}
	rules, err := core.New(log, pool, cartesia.New(r.CartesiaKey, r.CartesiaURL), store, core.Options{
		Slots: r.Slots, Patience: r.Patience, Till: razorpay.New(r.Razorpay), ForSale: r.ForSale, Stars: r.Stars, Webhooks: sender,
		Office: cartesia.New(r.OfficeKey, r.CartesiaURL), Telegram: telegram.New(r.BotToken, r.TelegramURL),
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
	if !sender.On() {
		log.Warn("SECRETS_KEY is not set, so webhooks are switched off")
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
	alive := func(ctx context.Context) (bool, error) { return worker.Alive(ctx, pool) }
	go watch(ctx, log, func(ctx context.Context) error { return rules.Watch(ctx, alive) })
	return web.Serve(ctx, log, settings.Port, api.New(log, api.Checks{
		Database: pool.Ping,
		Worker:   alive,
	}, rules, api.Secrets{Internal: settings.InternalKey, Admin: settings.AdminKey, SignIn: settings.SignIn, Anyone: settings.Anyone, Address: settings.Address}))
}

// watch looks for trouble every minute until ctx ends. The API does it, because it can also see that
// the worker has stopped.
func watch(ctx context.Context, log *slog.Logger, look func(context.Context) error) {
	for tick := time.Tick(time.Minute); ; {
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
		ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
		if err := look(ctx); err != nil && ctx.Err() == nil {
			log.Error("could not look for trouble", "problem", err.Error())
		}
		cancel()
	}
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
		Port    int    `env:"PORT" envDefault:"4001"`
		Token   string `env:"TELEGRAM_BOT_TOKEN"`
		API     string `env:"API_URL" envDefault:"http://127.0.0.1:4000"`
		Key     string `env:"INTERNAL_KEY"`
		Address string `env:"RENDER_EXTERNAL_URL"` // Without it, Telegram is not told where to find us.
		Support string `env:"SUPPORT_TELEGRAM"`
		Website string `env:"SITE_URL"`
		Server  string `env:"TELEGRAM_URL"` // Only tests change this.
	}]()
	if err != nil {
		return err
	}
	if settings.Token != "" && settings.Key == "" {
		return errors.New("INTERNAL_KEY is required with a bot token")
	}
	if !strings.Contains(settings.API, "://") {
		settings.API = "http://" + settings.API // Render gives a bare name and port on its private network.
	}
	b, err := bot.New(log, bot.Settings{
		Token: settings.Token, API: settings.API, Key: settings.Key, Address: settings.Address,
		Website: strings.TrimSuffix(settings.Website, "/"), Support: strings.TrimPrefix(settings.Support, "@"), Server: settings.Server,
	})
	if err != nil {
		return err
	}
	go b.Introduce(ctx)
	err = web.Serve(ctx, log, settings.Port, b)
	b.Wait(40 * time.Second) // Voices that are being made still get sent.
	return err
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
