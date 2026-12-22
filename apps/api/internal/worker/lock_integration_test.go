package worker

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func lockFixture(t *testing.T) (AdvisoryLocker, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for worker advisory lock tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	t.Cleanup(pool.Close)
	return AdvisoryLocker{Pool: pool}, ctx
}

// A key outside the worker and migration range keeps parallel suites isolated.
const testLockKey int64 = 7192046299

func TestAdvisoryLockMakesSecondReplicaIdle(t *testing.T) {
	first, ctx := lockFixture(t)
	second, _ := lockFixture(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	done := make(chan error, 1)
	go func() {
		_, err := first.TryRun(ctx, testLockKey, func(context.Context) error {
			close(entered)
			<-release
			return nil
		})
		done <- err
	}()
	<-entered
	ran, err := second.TryRun(ctx, testLockKey, func(context.Context) error {
		t.Error("second replica ran while the first held the lock")
		return nil
	})
	if ran || err != nil {
		t.Fatal(ran, err)
	}
	unblock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ran, err = second.TryRun(ctx, testLockKey, func(context.Context) error { return nil })
	if !ran || err != nil {
		t.Fatal("lock was not released after the pass", ran, err)
	}
}

func TestAdvisoryLockReleasesAfterCanceledOrFailedPass(t *testing.T) {
	locker, ctx := lockFixture(t)
	passErr := errors.New("synthetic pass failure")
	if ran, err := locker.TryRun(ctx, testLockKey, func(context.Context) error { return passErr }); !ran || !errors.Is(err, passErr) {
		t.Fatal(ran, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	ran, err := locker.TryRun(canceled, testLockKey, func(ctx context.Context) error {
		cancel()
		return ctx.Err()
	})
	if !ran || !errors.Is(err, context.Canceled) {
		t.Fatal(ran, err)
	}
	if ran, err := locker.TryRun(ctx, testLockKey, func(context.Context) error { return nil }); !ran || err != nil {
		t.Fatal("lock leaked after cancellation", ran, err)
	}
}

// On a 1-vCPU host pgxpool allows four connections, fewer than concurrent
// stages need: each holds one for its lock and its pass needs more (#123).
func TestSizedPoolRunsAllStagesTogether(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for worker advisory lock tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	cfg.MaxConns = 4
	SizePool(cfg)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	t.Cleanup(pool.Close)
	locker := AdvisoryLocker{Pool: pool}

	const stages = 5
	var holding atomic.Int32
	all := make(chan struct{})
	errs := make(chan error, stages)
	for i := range stages {
		go func() {
			ran, err := locker.TryRun(ctx, 7192046290+int64(i), func(ctx context.Context) error {
				// Hold two pass connections until every stage holds its own.
				for range 2 {
					conn, err := pool.Acquire(ctx)
					if err != nil {
						return err
					}
					defer conn.Release()
				}
				if holding.Add(1) == stages {
					close(all)
				}
				select {
				case <-all:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})
			if err == nil && !ran {
				err = errors.New("stage lock held elsewhere")
			}
			errs <- err
		}()
	}
	for range stages {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}
