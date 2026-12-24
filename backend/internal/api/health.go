package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

type health struct {
	Body struct {
		Status string `json:"status"`
	}
}

type readiness struct {
	Status int
	Body   struct {
		Status string            `json:"status"`
		Parts  map[string]string `json:"parts"`
	}
}

func registerHealth(api huma.API, checks Checks) {
	// Is this process alive? The host restarts it if not, so it must not depend on the database.
	huma.Register(api, huma.Operation{
		OperationID: "health", Method: http.MethodGet, Path: "/healthz", Hidden: true,
	}, func(context.Context, *struct{}) (*health, error) {
		answer := &health{}
		answer.Body.Status = "ok"
		return answer, nil
	})

	// Can it do useful work? For monitoring, and for checking a deploy.
	huma.Register(api, huma.Operation{
		OperationID: "ready", Method: http.MethodGet, Path: "/readyz", Hidden: true,
	}, func(ctx context.Context, _ *struct{}) (*readiness, error) {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var database, worker bool
		var group sync.WaitGroup
		group.Go(func() {
			err := checks.Database(ctx)
			database = err == nil
			logProblem(ctx, "database", err)
		})
		group.Go(func() {
			alive, err := checks.Worker(ctx)
			worker = alive && err == nil
			logProblem(ctx, "worker", err)
		})
		group.Wait()

		answer := &readiness{Status: http.StatusOK}
		answer.Body.Status = word(database && worker)
		answer.Body.Parts = map[string]string{"database": word(database), "worker": word(worker)}
		if !database || !worker {
			answer.Status = http.StatusServiceUnavailable
		}
		return answer, nil
	})
}

func word(ok bool) string {
	if ok {
		return "ok"
	}
	return "down"
}

// logProblem keeps the reason for us. The answer itself is public, so it only says "down".
func logProblem(ctx context.Context, part string, err error) {
	if r, ok := ctx.Value(requestKey{}).(request); ok && err != nil {
		r.log.Error("a part is down", "request_id", r.id, "part", part, "problem", err.Error())
	}
}
