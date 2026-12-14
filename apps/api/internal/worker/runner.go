package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/pipelinelog"
)

// Stage is one gated pass. LockKey makes the pass exclusive across replicas;
// keys must not collide with the migration lock or another stage.
type Stage struct {
	Name     string
	LockKey  int64
	Interval time.Duration
	Pass     func(context.Context) error
}

// Locker runs fn only while it holds the stage's exclusive lock. It reports
// ran=false without error when another process holds the lock.
type Locker interface {
	TryRun(ctx context.Context, key int64, fn func(context.Context) error) (ran bool, err error)
}

type Runner struct {
	Stages []Stage
	Lock   Locker
}

// Run starts one loop per configured stage, each running a pass immediately and
// then on its interval. A failed pass is logged and retried on the next tick.
// Run returns after ctx is canceled and every in-flight pass has returned.
func (r Runner) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, stage := range r.Stages {
		wg.Go(func() {
			ticker := time.NewTicker(stage.Interval)
			defer ticker.Stop()
			for {
				r.runStage(ctx, stage)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		})
	}
	wg.Wait()
}

// RunOnce runs one pass of each configured stage in order.
func (r Runner) RunOnce(ctx context.Context) {
	for _, stage := range r.Stages {
		if ctx.Err() != nil {
			return
		}
		r.runStage(ctx, stage)
	}
}

func (r Runner) runStage(ctx context.Context, stage Stage) {
	if ctx.Err() != nil {
		return
	}
	started := time.Now()
	ran, err := r.Lock.TryRun(ctx, stage.LockKey, stage.Pass)
	outcome := pipelinelog.ErrorOutcome(err)
	if err == nil && !ran {
		outcome = "skipped_locked"
	}
	// Error values may carry connection details, so only fixed labels are logged.
	slog.LogAttrs(ctx, slog.LevelInfo, "worker stage",
		slog.String("stage", stage.Name), slog.String("outcome", outcome),
		slog.Int64("duration_ms", time.Since(started).Milliseconds()))
}
