// Package db owns the database: its migrations, its connection pool and its queries.
package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate --file ../../sqlc.yaml

// parse refuses an empty address. The driver would take it to mean "whatever Postgres is on this
// computer", which hides a missing setting.
func parse(url string) (*pgxpool.Config, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil || url == "" {
		// The original error can quote the address, which contains the password.
		return nil, errors.New("DATABASE_URL is not a valid Postgres address")
	}
	return config, nil
}

// Open returns a pool. It does not wait for the database, so a process can start before it.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	config, err := parse(url)
	if err != nil {
		return nil, err
	}
	// Render's 100 connections must cover every copy of the API and worker, twice over while a
	// deploy swaps old for new: (4 + 3) x 6 x 2 = 84. See render.yaml before raising this.
	config.MaxConns = 6
	config.ConnConfig.ConnectTimeout = 5 * time.Second
	config.ConnConfig.RuntimeParams["application_name"] = "vocabbia"
	config.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	return pgxpool.NewWithConfig(ctx, config)
}
