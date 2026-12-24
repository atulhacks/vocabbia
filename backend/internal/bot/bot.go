// Package bot is the Telegram client. It only shows screens and calls the API.
package bot

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Settings come from @BotFather and from us. Without a token only the health check exists, so the
// service can be deployed before the bot is created.
type Settings struct {
	Token  string
	Secret string
}

const comingSoon = "Hi! I'm Bia. I'm still learning to talk. Please come back soon!"

// New returns the web handler Telegram calls. It works until ctx ends.
func New(ctx context.Context, log *slog.Logger, settings Settings, options ...bot.Option) (http.Handler, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	if settings.Token == "" {
		return mux, nil
	}

	report := func(err error) { log.Error("telegram", "problem", safe(err, settings.Token)) }
	telegram, err := bot.New(settings.Token, append([]bot.Option{
		bot.WithSkipGetMe(), // Telegram being slow must not stop us from starting.
		bot.WithDefaultHandler(func(ctx context.Context, b *bot.Bot, update *models.Update) {
			if err := reply(ctx, b, update); err != nil {
				report(err)
			}
		}),
		bot.WithErrorsHandler(report),
	}, options...)...)
	if err != nil {
		return nil, err
	}
	go telegram.StartWebhook(ctx)
	mux.Handle("POST /telegram", requireSecret(settings.Secret, telegram.WebhookHandler()))
	return mux, nil
}

// The real screens arrive in phase 4. Until then, nobody who finds the bot is left in silence.
func reply(ctx context.Context, b *bot.Bot, update *models.Update) error {
	if update.Message == nil || update.Message.Chat.Type != models.ChatTypePrivate {
		return nil
	}
	_, err := b.SendMessage(ctx, &bot.SendMessageParams{ChatID: update.Message.Chat.ID, Text: comingSoon})
	return err
}

// requireSecret turns away anyone who is not Telegram.
func requireSecret(secret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		next.ServeHTTP(w, r)
	})
}

// safe keeps private things out of the logs: network errors quote the bot token, and decoding
// errors quote the whole message someone sent.
func safe(err error, token string) string {
	text := strings.ReplaceAll(err.Error(), token, "[hidden]")
	if strings.HasPrefix(text, "error decode request body") {
		return "could not read an update from Telegram"
	}
	return text
}
