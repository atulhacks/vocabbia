// Package worker does the slow work: anything that should not keep a person waiting.
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

const (
	heartbeatName  = "worker"
	heartbeatEvery = 15 * time.Second
	heartbeatStale = time.Minute
)

// heartbeat proves the whole path works: the queue schedules it, a worker runs it, and the API
// sees the result in /readyz.
type heartbeat struct{}

func (heartbeat) Kind() string { return "heartbeat" }

type heartbeatWorker struct {
	river.WorkerDefaults[heartbeat]
	queries *dbgen.Queries
}

func (w *heartbeatWorker) Work(ctx context.Context, _ *river.Job[heartbeat]) error {
	return w.queries.Beat(ctx, heartbeatName)
}

// Alive reports whether a worker finished a job recently.
func Alive(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	return dbgen.New(pool).IsBeating(ctx, dbgen.IsBeatingParams{Name: heartbeatName, Within: heartbeatStale})
}

// Run works through the queue until ctx ends, then lets running jobs finish.
func Run(ctx context.Context, log *slog.Logger, pool *pgxpool.Pool) error {
	workers := river.NewWorkers()
	river.AddWorker(workers, &heartbeatWorker{queries: dbgen.New(pool)})

	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:  slog.New(warnings{log.Handler()}),
		Workers: workers,
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 5}},
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(river.PeriodicInterval(heartbeatEvery),
				func() (river.JobArgs, *river.InsertOpts) { return heartbeat{}, nil },
				&river.PeriodicJobOpts{RunOnStart: true}),
		},
		CompletedJobRetentionPeriod: time.Hour, // Our own jobs table keeps the history people see.
		SoftStopTimeout:             20 * time.Second,
	})
	if err != nil {
		return err
	}
	if err := client.Start(ctx); err != nil {
		return err
	}
	log.Info("ready")
	<-client.Stopped()
	return nil
}

// warnings drops the queue's routine messages, which would otherwise fill the logs every few
// seconds with nothing to act on.
type warnings struct{ slog.Handler }

func (w warnings) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn && w.Handler.Enabled(ctx, level)
}

func (w warnings) WithAttrs(attrs []slog.Attr) slog.Handler {
	return warnings{w.Handler.WithAttrs(attrs)}
}

func (w warnings) WithGroup(name string) slog.Handler { return warnings{w.Handler.WithGroup(name)} }
