// Package bot is the Telegram client. It only shows screens and calls the API.
package bot

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Settings come from @BotFather and from us. Without a token only the health check exists, so the
// service can be deployed before the bot is created.
type Settings struct {
	Token   string
	API     string // where our own API is
	Key     string // lets the bot in there
	Address string // where Telegram can reach us, or empty on a developer's computer
	Website string // where the full terms are, or empty
	Support string // the Telegram name of whoever helps customers, without the @
	Server  string // Only tests change this.
}

// Bot answers people in Telegram.
type Bot struct {
	log      *slog.Logger
	api      *client
	telegram *bot.Bot
	settings Settings
	mux      *http.ServeMux
	running  sync.WaitGroup
	big      chan struct{} // so a few long recordings cannot fill the memory
	library  library
}

// New returns the bot. It answers web requests, which is how Telegram talks to it.
func New(log *slog.Logger, settings Settings) (*Bot, error) {
	b := &Bot{
		log: log, settings: settings, mux: http.NewServeMux(), big: make(chan struct{}, 2),
		api: &client{address: strings.TrimSuffix(settings.API, "/"), key: settings.Key, http: &http.Client{}},
	}
	b.library.samples = map[string]string{}
	b.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	if settings.Token == "" {
		return b, nil
	}
	options := []bot.Option{
		bot.WithSkipGetMe(), // Telegram being slow must not stop us from starting.
		bot.WithErrorsHandler(func(err error) { b.report("telegram", err) }),
		bot.WithHTTPClient(time.Minute, &http.Client{Timeout: 3 * time.Minute}),
	}
	if settings.Server != "" {
		options = append(options, bot.WithServerURL(settings.Server))
	}
	var err error
	if b.telegram, err = bot.New(settings.Token, options...); err != nil {
		return nil, errors.New(b.safe(err))
	}
	b.mux.HandleFunc("POST /telegram", b.receive)
	return b, nil
}

func (b *Bot) ServeHTTP(w http.ResponseWriter, r *http.Request) { b.mux.ServeHTTP(w, r) }

// Wait returns when every answer that was being made has been sent, or when patience runs out.
func (b *Bot) Wait(patience time.Duration) {
	done := make(chan struct{})
	go func() { b.running.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(patience):
		b.log.Warn("some answers were not finished before stopping")
	}
}

// Secret is what Telegram sends with every update, so nobody else can pretend to be Telegram. It is
// made from the token, so there is no second secret to look after.
func Secret(token string) string {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("vocabbia webhook"))
	return hex.EncodeToString(mac.Sum(nil))
}

var wanted = []string{
	models.AllowedUpdateMessage, models.AllowedUpdateCallbackQuery,
	models.AllowedUpdatePreCheckoutQuery, models.AllowedUpdateSubscription,
}

// Introduce tells Telegram where we are and what we can do, and keeps trying until it listens.
func (b *Bot) Introduce(ctx context.Context) {
	if b.telegram == nil {
		b.log.Warn("TELEGRAM_BOT_TOKEN is not set, so the bot is switched off")
		return
	}
	for wait := 2 * time.Second; ; wait = min(2*wait, time.Minute) {
		err := b.introduce(ctx)
		if err == nil {
			b.log.Info("telegram knows where to find us")
			return
		}
		b.report("introduce", err)
		var slow *bot.TooManyRequestsError
		if errors.As(err, &slow) {
			wait = time.Duration(slow.RetryAfter+1) * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (b *Bot) introduce(ctx context.Context) error {
	if b.settings.Address != "" {
		if _, err := b.telegram.SetWebhook(ctx, &bot.SetWebhookParams{
			URL: strings.TrimSuffix(b.settings.Address, "/") + "/telegram", SecretToken: Secret(b.settings.Token), AllowedUpdates: wanted,
		}); err != nil {
			return err
		}
	}
	if _, err := b.telegram.SetChatMenuButton(ctx, &bot.SetChatMenuButtonParams{MenuButton: models.MenuButtonCommands{Type: models.MenuButtonTypeCommands}}); err != nil {
		return err
	}
	for code, w := range speaking {
		if code == "en" {
			code = "" // for everyone whose language we do not know
		}
		var commands []models.BotCommand
		for _, c := range w.Commands {
			commands = append(commands, models.BotCommand{Command: c[0], Description: c[1]})
		}
		if _, err := b.telegram.SetMyCommands(ctx, &bot.SetMyCommandsParams{Commands: commands, LanguageCode: code}); err != nil {
			return err
		}
		if _, err := b.telegram.SetMyDescription(ctx, &bot.SetMyDescriptionParams{Description: w.About, LanguageCode: code}); err != nil {
			return err
		}
		if _, err := b.telegram.SetMyShortDescription(ctx, &bot.SetMyShortDescriptionParams{ShortDescription: w.AboutShort, LanguageCode: code}); err != nil {
			return err
		}
	}
	return nil
}

// receive takes one update from Telegram. Money is dealt with before we say "got it", because
// Telegram sends an update again if we do not. Everything else is answered afterwards, because
// making speech takes longer than Telegram wants to wait.
func (b *Bot) receive(w http.ResponseWriter, r *http.Request) {
	got := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if subtle.ConstantTimeCompare([]byte(got), []byte(Secret(b.settings.Token))) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	var update models.Update
	if err != nil || json.Unmarshal(raw, &update) != nil {
		b.log.Error("could not read an update from Telegram") // Its words stay out of the logs.
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 25*time.Second)
	defer cancel()
	if handled, err := b.money(ctx, &update); handled {
		if err != nil {
			b.report("payment", err)
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		return
	}
	g := b.guest(&update)
	if g == nil {
		return
	}
	v, err := b.api.visit(ctx, g.id, update.ID, g.name)
	if says(err, "workspace_suspended") {
		g.ctx = ctx
		g.say(g.w.Paused)
		return
	}
	if err != nil {
		b.report("visit", err)
		w.WriteHeader(http.StatusServiceUnavailable) // Telegram asks again soon.
		return
	}
	if v.Again {
		return
	}
	g.enter(v)
	b.running.Go(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Minute)
		defer cancel()
		defer func() {
			if problem := recover(); problem != nil {
				b.log.Error("panic", "problem", problem)
			}
		}()
		g.ctx = ctx
		g.answer()
	})
}

func (b *Bot) report(doing string, err error) {
	b.log.Error(doing, "problem", b.safe(err))
}

// safe keeps the bot's token out of the logs. Network errors and download links quote it.
func (b *Bot) safe(err error) string {
	return strings.ReplaceAll(err.Error(), b.settings.Token, "[hidden]")
}
