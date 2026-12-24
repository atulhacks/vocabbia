package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

const missingTable = "42P01"

// WaitUntilMigrated returns once the database has every table this program expects. Services deploy
// side by side, so a worker can start before the API's deploy has finished migrating.
func WaitUntilMigrated(ctx context.Context, log *slog.Logger, pool *pgxpool.Pool) error {
	for {
		ready, err := migrated(ctx, pool)
		if ready {
			return nil
		}
		if err != nil {
			log.Warn("waiting for the database", "problem", err.Error())
		} else {
			log.Info("waiting for migrations")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func migrated(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	wanted, err := latestMigration()
	if err != nil {
		return false, err
	}
	var current int64
	err = pool.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`).Scan(&current)
	var problem *pgconn.PgError
	if errors.As(err, &problem) && problem.Code == missingTable {
		return false, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if current < wanted {
		return false, nil
	}
	queue, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return false, err
	}
	result, err := queue.Validate(ctx, nil)
	if err != nil {
		return false, err
	}
	return result.OK, nil
}

// latestMigration is the number at the start of our newest migration file.
func latestMigration() (int64, error) {
	files, err := fs.Glob(migrations, "migrations/*.sql") // Glob sorts by name.
	if err != nil || len(files) == 0 {
		return 0, fmt.Errorf("no migrations are built in: %w", err)
	}
	name := strings.TrimPrefix(files[len(files)-1], "migrations/")
	number, _, _ := strings.Cut(name, "_")
	return strconv.ParseInt(number, 10, 64)
}
