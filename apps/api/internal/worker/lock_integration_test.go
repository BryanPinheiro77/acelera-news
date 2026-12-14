package worker

import (
	"context"
	"errors"
	"os"
	"sync"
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
