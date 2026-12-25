// Package worker does the slow work: anything that should not keep a person waiting.
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/db/dbgen"
)

const (
	heartbeatName  = "worker"
	heartbeatEvery = 15 * time.Second
	heartbeatStale = time.Minute

	longest = 2 * time.Hour // for one long script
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

type longSpeech struct {
	river.WorkerDefaults[core.LongSpeech]
	rules *core.Core
}

func (*longSpeech) Timeout(*river.Job[core.LongSpeech]) time.Duration { return longest }

func (w *longSpeech) Work(ctx context.Context, job *river.Job[core.LongSpeech]) error {
	return w.rules.MakeLongSpeech(ctx, job.Args.Job, job.Attempt >= job.MaxAttempts)
}

type removeVoice struct {
	river.WorkerDefaults[core.RemoveVoice]
	rules *core.Core
}

func (w *removeVoice) Work(ctx context.Context, job *river.Job[core.RemoveVoice]) error {
	return w.rules.FinishDeletingVoice(ctx, job.Args.ProviderVoice)
}

type checkPayment struct {
	river.WorkerDefaults[core.CheckPayment]
	rules *core.Core
}

func (w *checkPayment) Work(ctx context.Context, job *river.Job[core.CheckPayment]) error {
	return w.rules.CheckPayment(ctx, job.Args)
}

type sendWebhook struct {
	river.WorkerDefaults[core.SendWebhook]
	rules *core.Core
}

func (*sendWebhook) NextRetry(job *river.Job[core.SendWebhook]) time.Time {
	return time.Now().Add(core.WebhookRetry(job.Attempt))
}

func (w *sendWebhook) Work(ctx context.Context, job *river.Job[core.SendWebhook]) error {
	return w.rules.DeliverWebhook(ctx, job.Args.Delivery, job.Attempt >= job.MaxAttempts)
}

type upkeep struct{}

func (upkeep) Kind() string { return "upkeep" }

type upkeepWorker struct {
	river.WorkerDefaults[upkeep]
	rules *core.Core
}

func (w *upkeepWorker) Work(ctx context.Context, _ *river.Job[upkeep]) error {
	return w.rules.Upkeep(ctx)
}

type library struct{}

func (library) Kind() string { return "refresh_library" }

type libraryWorker struct {
	river.WorkerDefaults[library]
	rules *core.Core
}

func (*libraryWorker) Timeout(*river.Job[library]) time.Duration { return 10 * time.Minute }

func (w *libraryWorker) Work(ctx context.Context, _ *river.Job[library]) error {
	return w.rules.RefreshLibrary(ctx)
}

// every runs a job on a schedule. One worker is chosen to do it, however many are running.
func every(interval time.Duration, args river.JobArgs) *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(interval),
		func() (river.JobArgs, *river.InsertOpts) { return args, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

// Alive reports whether a worker finished a job recently.
func Alive(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	return dbgen.New(pool).IsBeating(ctx, dbgen.IsBeatingParams{Name: heartbeatName, Within: heartbeatStale})
}

// Run works through the queue until ctx ends, then lets running jobs finish.
func Run(ctx context.Context, log *slog.Logger, pool *pgxpool.Pool, rules *core.Core) error {
	workers := river.NewWorkers()
	river.AddWorker(workers, &heartbeatWorker{queries: dbgen.New(pool)})
	river.AddWorker(workers, &longSpeech{rules: rules})
	river.AddWorker(workers, &removeVoice{rules: rules})
	river.AddWorker(workers, &checkPayment{rules: rules})
	river.AddWorker(workers, &sendWebhook{rules: rules})
	river.AddWorker(workers, &upkeepWorker{rules: rules})
	river.AddWorker(workers, &libraryWorker{rules: rules})

	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:  slog.New(warnings{log.Handler()}),
		Workers: workers,
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 5}, core.WebhookQueue: {MaxWorkers: 20}},
		PeriodicJobs: []*river.PeriodicJob{
			every(heartbeatEvery, heartbeat{}), every(time.Minute, upkeep{}), every(24*time.Hour, library{}),
		},
		RescueStuckJobsAfter:        longest + time.Hour,
		CompletedJobRetentionPeriod: time.Hour, // Our own jobs table keeps the history people see.
		SoftStopTimeout:             45 * time.Second,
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
