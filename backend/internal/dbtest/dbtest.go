// Package dbtest gives tests a real Postgres, without Docker.
package dbtest

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"

	embedded "github.com/fergusstrange/embedded-postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/atulhacks/vocabbia/backend/internal/db"
)

var server string

// Main wraps a package's tests. It uses TEST_DATABASE_URL, or starts a throwaway server.
func Main(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	if server = os.Getenv("TEST_DATABASE_URL"); server != "" {
		return m.Run()
	}
	folder, err := os.MkdirTemp("", "vocabbia-test-")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(folder) }()
	port, err := freePort()
	if err != nil {
		panic(err)
	}
	postgres := embedded.NewDatabase(embedded.DefaultConfig().
		Version(embedded.V18).Port(port).RuntimePath(folder).
		Locale("C").Encoding("UTF8").Logger(io.Discard))
	if err := postgres.Start(); err != nil {
		panic(fmt.Errorf("start test Postgres: %w", err))
	}
	defer func() { _ = postgres.Stop() }()
	server = fmt.Sprintf("postgres://postgres:postgres@127.0.0.1:%d/postgres?sslmode=disable", port)
	return m.Run()
}

func freePort() (uint32, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = listener.Close() }()
	return uint32(listener.Addr().(*net.TCPAddr).Port), nil //nolint:gosec // A port always fits.
}

// Empty returns the address of a brand new database, removed when the test ends.
func Empty(t *testing.T) string {
	t.Helper()
	name := "test_" + strings.ToLower(rand.Text()[:12])
	exec := func(query string) {
		conn, err := pgx.Connect(context.Background(), server)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close(context.Background()) }()
		if _, err := conn.Exec(context.Background(), query); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE DATABASE " + name)
	t.Cleanup(func() { exec("DROP DATABASE " + name + " WITH (FORCE)") })
	address, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	address.Path = "/" + name
	return address.String()
}

// Migrated returns a pool on a new database that has every table.
func Migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	address := Empty(t)
	if err := db.Migrate(t.Context(), address); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
