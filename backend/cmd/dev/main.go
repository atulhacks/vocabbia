// Dev runs everything on one computer: Postgres, the API, the worker, the bot and the website.
// The backend rebuilds and restarts when a Go or SQL file changes.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	embedded "github.com/fergusstrange/embedded-postgres"
	"github.com/joho/godotenv"

	"github.com/atulhacks/vocabbia/backend/internal/db"
)

const databaseURL = "postgres://vocabbia:vocabbia@127.0.0.1:54329/vocabbia?sslmode=disable"

var audioFolder string

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dev:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	root, err := filepath.Abs("..") // Always started from the backend folder.
	if err != nil {
		return err
	}
	data := filepath.Join(root, ".data")
	audioFolder = filepath.Join(data, "audio")
	if err := godotenv.Load(filepath.Join(root, ".env")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf(".env: %w", err)
	}

	fmt.Println("Starting Postgres…")
	postgres := embedded.NewDatabase(embedded.DefaultConfig().
		Version(embedded.V18).Port(54329).
		Username("vocabbia").Password("vocabbia").Database("vocabbia").
		Locale("C").Encoding("UTF8").
		RuntimePath(filepath.Join(data, "runtime")).DataPath(filepath.Join(data, "postgres")).
		Logger(io.Discard))
	if err := postgres.Start(); err != nil {
		return fmt.Errorf("start Postgres: %w", err)
	}
	defer func() { _ = postgres.Stop() }()

	website := command(ctx, filepath.Join(root, "web"), nil, "node_modules/.bin/next", "dev", "--port", "3000")
	if err := website.Start(); err != nil {
		return fmt.Errorf("start the website (did you run pnpm install in web?): %w", err)
	}
	defer func() { _ = website.Wait() }()

	program := filepath.Join(data, "vocabbia")
	for ctx.Err() == nil {
		changed := lastChange()
		backend, cancel := context.WithCancel(ctx)
		var running []*exec.Cmd
		if err := build(ctx, program); err != nil {
			fmt.Fprintln(os.Stderr, "dev: waiting for a fix:", err)
		} else {
			for _, service := range []struct{ name, port string }{{"api", "4000"}, {"worker", ""}, {"bot", "4001"}} {
				c := command(backend, ".", []string{"PORT=" + service.port}, program, service.name)
				if err := c.Start(); err != nil {
					fmt.Fprintln(os.Stderr, "dev:", err)
					continue
				}
				running = append(running, c)
			}
		}
		for ctx.Err() == nil && !lastChange().After(changed) {
			select {
			case <-ctx.Done():
			case <-time.After(500 * time.Millisecond):
			}
		}
		cancel()
		for _, c := range running {
			_ = c.Wait()
		}
	}
	return nil
}

func build(ctx context.Context, program string) error {
	if err := command(ctx, ".", nil, "go", "build", "-o", program, "./cmd/vocabbia").Run(); err != nil {
		return err
	}
	return db.Migrate(ctx, databaseURL)
}

// command starts a program that is asked politely to stop when ctx ends.
func command(ctx context.Context, folder string, extra []string, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	c.Dir = folder
	// The keys are only for this computer. cmd/try knows them too.
	c.Env = append(append(os.Environ(), "DATABASE_URL="+databaseURL, "LOG_FORMAT=text",
		"INTERNAL_KEY=dev-internal", "ADMIN_KEY=dev-admin", "STORAGE_FOLDER="+audioFolder,
		"DEV_SIGN_IN=true", "SECRETS_KEY=dev-secrets", "WEBHOOKS_ANYWHERE=true", "API_URL=http://127.0.0.1:4000"), extra...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGTERM) }
	c.WaitDelay = 10 * time.Second
	return c
}

func lastChange() (latest time.Time) {
	_ = filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if extension := filepath.Ext(path); extension != ".go" && extension != ".sql" {
			return nil
		}
		if info, err := entry.Info(); err == nil && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
		return nil
	})
	return latest
}
