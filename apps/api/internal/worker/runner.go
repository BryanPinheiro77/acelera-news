package worker

import (
	"context"
	"errors"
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
	// Offset delays the first pass, and so every later tick, to keep a stage
	// out of phase with others that share the one-at-a-time provider ledger.
	Offset time.Duration
	Pass   func(context.Context) error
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

var (
	ErrInvalidStage = errors.New("worker stage requires a positive interval and an offset within it")
	ErrPassFailed   = errors.New("worker stage pass failed")
)

// Run starts one loop per configured stage, each running a pass immediately and
// then on its interval. A failed pass is logged and retried on the next tick.
// Run returns after ctx is canceled and every in-flight pass has returned.
func (r Runner) Run(ctx context.Context) error {
	for _, stage := range r.Stages {
		if stage.Interval <= 0 || stage.Offset < 0 || stage.Offset >= stage.Interval {
			return ErrInvalidStage
		}
	}
	var wg sync.WaitGroup
	for _, stage := range r.Stages {
		wg.Go(func() {
			if stage.Offset > 0 {
				timer := time.NewTimer(stage.Offset)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
			ticker := time.NewTicker(stage.Interval)
			defer ticker.Stop()
			for {
				_ = r.runStage(ctx, stage)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		})
	}
	wg.Wait()
	return nil
}

// RunOnce runs one pass of each configured stage in order. It reports
// ErrPassFailed when any pass or lock failed, so a one-shot job exits non-zero;
// a stage held by another replica is not a failure.
func (r Runner) RunOnce(ctx context.Context) error {
	var failed bool
	for _, stage := range r.Stages {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.runStage(ctx, stage) != nil {
			failed = true
		}
	}
	if failed {
		return ErrPassFailed
	}
	return nil
}

func (r Runner) runStage(ctx context.Context, stage Stage) error {
	if err := ctx.Err(); err != nil {
		return err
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
	return err
}
