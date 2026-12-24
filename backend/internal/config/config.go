// Package config reads settings from the environment and sets up logging.
package config

import (
	"log/slog"
	"os"
	"strings"

	"github.com/caarlos0/env/v11"
)

// Read fills T from the environment, naming every missing setting at once.
func Read[T any]() (T, error) { return env.ParseAs[T]() }

// Script text, keys and audio links must never reach the logs.
var hidden = map[string]bool{
	"authorization": true, "cookie": true, "key": true, "secret": true,
	"text": true, "token": true, "url": true,
}

// NewLogger writes JSON in production and plain lines when LOG_FORMAT=text.
func NewLogger(service string) *slog.Logger {
	options := &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if hidden[strings.ToLower(a.Key)] {
				return slog.String(a.Key, "[hidden]")
			}
			return a
		},
	}
	var handler slog.Handler = slog.NewJSONHandler(os.Stdout, options)
	if os.Getenv("LOG_FORMAT") == "text" {
		handler = slog.NewTextHandler(os.Stdout, options)
	}
	return slog.New(handler).With("service", service)
}
