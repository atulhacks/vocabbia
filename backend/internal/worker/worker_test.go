package worker_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/atulhacks/vocabbia/backend/internal/cartesia/cartesiatest"
	"github.com/atulhacks/vocabbia/backend/internal/core"
	"github.com/atulhacks/vocabbia/backend/internal/dbtest"
	"github.com/atulhacks/vocabbia/backend/internal/worker"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

func TestARunningWorkerLeavesAHeartbeat(t *testing.T) {
	pool := dbtest.Migrated(t)
	if alive, err := worker.Alive(t.Context(), pool); err != nil || alive {
		t.Fatalf("alive = %v, %v before any worker ran", alive, err)
	}

	_, provider := cartesiatest.New(t)
	log := slog.New(slog.DiscardHandler)
	rules, err := core.New(log, pool, provider, nil, core.Options{Slots: 5})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- worker.Run(ctx, log, pool, rules) }()

	deadline := time.Now().Add(15 * time.Second)
	for {
		alive, err := worker.Alive(t.Context(), pool)
		if err != nil {
			t.Fatal(err)
		}
		if alive {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no heartbeat after 15 seconds")
		}
		time.Sleep(50 * time.Millisecond)
	}

	stop()
	select {
	case err := <-stopped:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Error("the worker did not stop when asked")
	}
}
