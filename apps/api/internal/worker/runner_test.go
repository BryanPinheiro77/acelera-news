package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeLocker struct {
	mu     sync.Mutex
	held   map[int64]bool
	err    error
	called atomic.Int32
}

func (l *fakeLocker) TryRun(ctx context.Context, key int64, fn func(context.Context) error) (bool, error) {
	l.called.Add(1)
	if l.err != nil {
		return false, l.err
	}
	l.mu.Lock()
	if l.held[key] {
		l.mu.Unlock()
		return false, nil
	}
	l.mu.Unlock()
	return true, fn(ctx)
}

func TestRunWithoutStagesDoesNoWorkAndReturns(t *testing.T) {
	locker := &fakeLocker{}
	done := make(chan struct{})
	go func() {
		if err := (Runner{Lock: locker}).Run(context.Background()); err != nil {
			t.Error(err)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("runner without stages must return immediately")
	}
	if err := (Runner{Lock: locker}).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if locker.called.Load() != 0 {
		t.Fatal("disabled worker acquired a stage lock")
	}
}

func TestRunPassesImmediatelyThenOnIntervalUntilCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var passes atomic.Int32
	stage := Stage{Name: "collection", LockKey: 1, Interval: 10 * time.Millisecond, Pass: func(ctx context.Context) error {
		if passes.Add(1) == 3 {
			cancel()
		}
		return nil
	}}
	done := make(chan struct{})
	go func() {
		_ = Runner{Stages: []Stage{stage}, Lock: &fakeLocker{}}.Run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not stop after cancellation")
	}
	if got := passes.Load(); got != 3 {
		t.Fatal("unexpected passes", got)
	}
}

func TestRunContinuesAfterFailedPassAndLogsOnlyFixedLabels(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx, cancel := context.WithCancel(context.Background())
	var passes atomic.Int32
	stage := Stage{Name: "collection", LockKey: 1, Interval: time.Millisecond, Pass: func(context.Context) error {
		if passes.Add(1) == 2 {
			cancel()
		}
		return errors.New("postgres://user:secret@db failed")
	}}
	if err := (Runner{Stages: []Stage{stage}, Lock: &fakeLocker{}}).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if passes.Load() != 2 || strings.Contains(logs.String(), "secret") || !strings.Contains(logs.String(), `"outcome":"failed"`) {
		t.Fatal(passes.Load(), logs.String())
	}
}

func TestRunOnceSkipsLockedStagesAndReportsLockErrors(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	var passes atomic.Int32
	pass := func(context.Context) error { passes.Add(1); return nil }
	stages := []Stage{{Name: "collection", LockKey: 1, Interval: time.Hour, Pass: pass}, {Name: "other", LockKey: 2, Interval: time.Hour, Pass: pass}}
	if err := (Runner{Stages: stages, Lock: &fakeLocker{held: map[int64]bool{1: true}}}).RunOnce(context.Background()); err != nil {
		t.Fatal("a stage held by another replica is not a failure", err)
	}
	if passes.Load() != 1 || !strings.Contains(logs.String(), `"outcome":"skipped_locked"`) {
		t.Fatal(passes.Load(), logs.String())
	}
	if err := (Runner{Stages: stages, Lock: &fakeLocker{err: ErrLockUnavailable}}).RunOnce(context.Background()); !errors.Is(err, ErrPassFailed) {
		t.Fatal(err)
	}
	if passes.Load() != 1 {
		t.Fatal("ran a pass without its lock")
	}
	failing := []Stage{{Name: "collection", LockKey: 1, Interval: time.Hour, Pass: func(context.Context) error { return errors.New("synthetic") }}}
	if err := (Runner{Stages: failing, Lock: &fakeLocker{}}).RunOnce(context.Background()); !errors.Is(err, ErrPassFailed) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (Runner{Stages: stages, Lock: &fakeLocker{}}).RunOnce(canceled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if passes.Load() != 1 {
		t.Fatal("ran a pass after cancellation")
	}
}

func TestRunRejectsNonPositiveIntervalBeforeStarting(t *testing.T) {
	locker := &fakeLocker{}
	stage := Stage{Name: "collection", LockKey: 1, Pass: func(context.Context) error { return nil }}
	if err := (Runner{Stages: []Stage{stage}, Lock: locker}).Run(context.Background()); !errors.Is(err, ErrInvalidStage) || locker.called.Load() != 0 {
		t.Fatal(err, locker.called.Load())
	}
}

func TestHealthHandlerSeparatesProcessAndDatabase(t *testing.T) {
	failing := HealthHandler(func(context.Context) error { return errors.New("postgres://user:secret@db") })
	for path, want := range map[string]int{"/healthz": http.StatusOK, "/readyz": http.StatusServiceUnavailable} {
		recorder := httptest.NewRecorder()
		failing.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != want || strings.Contains(recorder.Body.String(), "secret") || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(path, recorder.Code, recorder.Body.String())
		}
	}
	recorder := httptest.NewRecorder()
	HealthHandler(func(context.Context) error { return nil }).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"ready"`) {
		t.Fatal(recorder.Code, recorder.Body.String())
	}
}

func TestRunDelaysAnOffsetStageAndRejectsOffsetsOutsideTheInterval(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := time.Now()
	var first atomic.Int64
	offset := Stage{Name: "article_body", LockKey: 2, Interval: time.Hour, Offset: 50 * time.Millisecond, Pass: func(context.Context) error {
		first.Store(int64(time.Since(started)))
		cancel()
		return nil
	}}
	done := make(chan struct{})
	go func() {
		_ = Runner{Stages: []Stage{offset}, Lock: &fakeLocker{}}.Run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("offset stage never ran")
	}
	if time.Duration(first.Load()) < 50*time.Millisecond {
		t.Fatal("offset stage ran early", time.Duration(first.Load()))
	}
	// Cancellation during the offset returns without a pass.
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	var passes atomic.Int32
	waiting := Stage{Name: "article_body", LockKey: 2, Interval: time.Hour, Offset: time.Minute, Pass: func(context.Context) error { passes.Add(1); return nil }}
	if err := (Runner{Stages: []Stage{waiting}, Lock: &fakeLocker{}}).Run(ctx); err != nil || passes.Load() != 0 {
		t.Fatal("canceled offset stage ran", err, passes.Load())
	}
	for _, bad := range []time.Duration{-time.Second, time.Hour} {
		stage := Stage{Name: "x", LockKey: 3, Interval: time.Hour, Offset: bad, Pass: func(context.Context) error { return nil }}
		if err := (Runner{Stages: []Stage{stage}, Lock: &fakeLocker{}}).Run(context.Background()); !errors.Is(err, ErrInvalidStage) {
			t.Fatal("accepted offset", bad)
		}
	}
}
