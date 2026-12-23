package deepseek

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

// This spy only records the transport/ledger boundary. PostgreSQL behavior is
// tested separately against real isolated schemas in internal/providerbudget.
type fakeLedger struct {
	mu                                 sync.Mutex
	reserveErr, dispatchErr, finishErr error
	onReserve                          func()
	operations, outcomes               []string
	usages                             []*providerbudget.Usage
	dispatched, canceled               int
	finishContextErr                   error
}

func (f *fakeLedger) Reserve(_ context.Context, run, id, operation string, _ ...providerbudget.Quote) (providerbudget.Reservation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.operations = append(f.operations, operation)
	if f.onReserve != nil {
		f.onReserve()
	}
	return providerbudget.Reservation{ID: id, RunID: run, Operation: operation, Owner: "synthetic-owner", Deadline: time.Now().Add(5 * time.Minute)}, f.reserveErr
}
func (f *fakeLedger) Dispatch(context.Context, string, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dispatched++
	return f.dispatchErr
}
func (f *fakeLedger) Cancel(context.Context, string, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.canceled++
	return nil
}
func (f *fakeLedger) Finish(ctx context.Context, _ string, _ string, outcome string, usage *providerbudget.Usage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.outcomes = append(f.outcomes, outcome)
	f.usages = append(f.usages, usage)
	f.finishContextErr = ctx.Err()
	return f.finishErr
}

func TestAllProviderMethodsRequireBudgetBeforeHTTP(t *testing.T) {
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
	f := &fakeLedger{reserveErr: providerbudget.ErrDayLimit}
	c.budget = f
	_, _ = c.Search(context.Background(), "synthetic", 1)
	_, _ = c.Fetch(context.Background(), "https://vendor.invalid/release")
	_, _, _ = c.Extract(context.Background(), modelInput())
	_, _, _ = c.Assess(context.Background(), modelRequest())
	if calls.Load() != 0 || f.dispatched != 0 || len(f.operations) != 4 {
		t.Fatal("exhausted budget reached provider")
	}
	for i, op := range []string{"search", "fetch", "extract", "assess"} {
		if f.operations[i] != op {
			t.Fatal("wrong provider budget operation")
		}
	}
	c.budget = nil
	if _, err := c.Search(context.Background(), "synthetic", 1); err == nil {
		t.Fatal("missing ledger allowed request")
	}
	if calls.Load() != 0 {
		t.Fatal("missing ledger reached provider")
	}
	if _, err := NewBudgeted("synthetic-key", providerbudget.Store{}, "run").Search(context.Background(), "synthetic", 1); !errors.Is(err, ErrDisabled) {
		t.Fatal("budget constructor enabled paid execution")
	}
}

func TestDispatchFailureAndCancellationNeverSend(t *testing.T) {
	for _, kind := range []string{"dispatch_failure", "cancel_before_dispatch"} {
		t.Run(kind, func(t *testing.T) {
			var calls atomic.Int32
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
			f := &fakeLedger{}
			c.budget = f
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "dispatch_failure" {
				f.dispatchErr = providerbudget.ErrUnavailable
			} else {
				f.onReserve = cancel
			}
			if _, err := c.Search(ctx, "synthetic", 1); err == nil {
				t.Fatal("failed dispatch succeeded")
			}
			if calls.Load() != 0 || len(f.outcomes) != 0 {
				t.Fatal("uncommitted dispatch sent or finished")
			}
			if kind == "cancel_before_dispatch" && (f.canceled != 1 || f.dispatched != 0) {
				t.Fatal("known unsent cancellation was not released")
			}
			if kind == "dispatch_failure" && f.canceled != 0 {
				t.Fatal("uncertain dispatch was refunded")
			}
		})
	}
}

func TestCompletionAccountingSurvivesContractRejection(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(completion("invalid contract"))
	})
	f := &fakeLedger{}
	c.budget = f
	_, _, err := c.Extract(context.Background(), modelInput())
	if err == nil || len(f.outcomes) != 1 || f.outcomes[0] != "succeeded" || f.usages[0] == nil || f.usages[0].Total != 120 {
		t.Fatal("HTTP completion usage was lost on invalid semantic output")
	}
}

func TestAccountingFailureDoesNotReturnSuccessfulResponse(t *testing.T) {
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); _, _ = w.Write([]byte(`{"results":[]}`)) })
	f := &fakeLedger{finishErr: providerbudget.ErrUnavailable}
	c.budget = f
	if _, err := c.Search(context.Background(), "synthetic", 1); err == nil {
		t.Fatal("unrecorded completion accepted")
	}
	if calls.Load() != 1 || len(f.outcomes) != 1 {
		t.Fatal("completion was retried")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCanceledTransportRecordsUnknownWithIndependentContext(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected network request") })
	f := &fakeLedger{}
	c.budget = f
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		cancel()
		return nil, errors.New("synthetic transport failure")
	})
	if _, err := c.Search(ctx, "synthetic", 1); err == nil {
		t.Fatal("transport cancellation succeeded")
	}
	if len(f.outcomes) != 1 || f.outcomes[0] != "unknown" || f.finishContextErr != nil || f.usages[0] != nil {
		t.Fatal("uncertain request was refunded or lost to cancellation")
	}
}

func TestMissingPricingAndOversizedPromptNeverReachBudgetOrHTTP(t *testing.T) {
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
	f := &fakeLedger{}
	c.budget = f
	c.prices = nil
	if _, err := c.Search(context.Background(), "synthetic", 1); err == nil {
		t.Fatal("missing pricing accepted")
	}
	c.prices = &providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: time.Now().Add(-time.Minute), ValidUntil: time.Now().Add(time.Hour)}
	input := modelRequest()
	for i := range 3 {
		e := input.Evidence[0]
		e.ID = string(rune('a' + i))
		e.Text = strings.Repeat("x", 12000)
		input.Evidence = append(input.Evidence, e)
	}
	if _, _, err := c.Assess(context.Background(), input); err == nil {
		t.Fatal("unbounded prompt allowed a cost reservation")
	}
	if calls.Load() != 0 || len(f.operations) != 0 {
		t.Fatal("invalid cost bound reached ledger/provider")
	}
}

func TestLateCompletionCannotReturnSuccessfulSearch(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"results":[]}`)) })
	c.budget = &fakeLedger{finishErr: providerbudget.ErrState}
	if _, err := c.Search(context.Background(), "synthetic", 1); err == nil {
		t.Fatal("retired attempt returned a usable result")
	}
}

func TestBudgetFailuresKeepTheirControlledCause(t *testing.T) {
	for _, cause := range []error{providerbudget.ErrRunLimit, providerbudget.ErrDayLimit, providerbudget.ErrDollars} {
		err := budgetFailure(cause)
		if !errors.Is(err, cause) || strings.Contains(err.Error(), "secret") {
			t.Fatal(err)
		}
	}
}

func shortBusyWait(t *testing.T, wait, poll time.Duration) {
	t.Helper()
	oldWait, oldPoll := busyWait, busyPoll
	busyWait, busyPoll = wait, poll
	t.Cleanup(func() { busyWait, busyPoll = oldWait, oldPoll })
}

const syntheticSearch = `{"results":[{"title":"Synthetic","url":"https://vendor.invalid/release","snippet":"Synthetic."}]}`

func TestBusyLedgerWaitsForTheInFlightCall(t *testing.T) {
	shortBusyWait(t, time.Second, 5*time.Millisecond)
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(syntheticSearch))
	})
	f := &fakeLedger{reserveErr: providerbudget.ErrBusy}
	f.onReserve = func() {
		if len(f.operations) == 3 {
			f.reserveErr = nil // The other stage's call finished.
		}
	}
	c.budget = f
	if _, err := c.Search(context.Background(), "synthetic", 1); err != nil {
		t.Fatal(err)
	}
	if len(f.operations) != 3 || f.dispatched != 1 || calls.Load() != 1 {
		t.Fatalf("reserves=%d dispatched=%d calls=%d", len(f.operations), f.dispatched, calls.Load())
	}
}

func TestBusyLedgerGivesUpAfterTheBoundedWait(t *testing.T) {
	shortBusyWait(t, 50*time.Millisecond, 10*time.Millisecond)
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
	f := &fakeLedger{reserveErr: providerbudget.ErrBusy}
	c.budget = f
	started := time.Now()
	_, err := c.Search(context.Background(), "synthetic", 1)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Code != "budget_unresolved" || !errors.Is(err, providerbudget.ErrBusy) {
		t.Fatalf("got %v", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second || len(f.operations) < 2 || calls.Load() != 0 || f.dispatched != 0 {
		t.Fatalf("elapsed=%s reserves=%d calls=%d", elapsed, len(f.operations), calls.Load())
	}
}

func TestBusyWaitStopsOnCancellation(t *testing.T) {
	shortBusyWait(t, time.Minute, 50*time.Millisecond)
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
	f := &fakeLedger{reserveErr: providerbudget.ErrBusy}
	c.budget = f
	ctx, cancel := context.WithCancel(context.Background())
	f.onReserve = func() { time.AfterFunc(10*time.Millisecond, cancel) } // While the poll timer is pending.
	started := time.Now()
	if _, err := c.Search(ctx, "synthetic", 1); err == nil {
		t.Fatal("busy ledger allowed a request")
	}
	if ctx.Err() == nil || time.Since(started) > time.Second || len(f.operations) != 1 || f.dispatched != 0 || calls.Load() != 0 {
		t.Fatalf("ctx=%v reserves=%d dispatched=%d calls=%d", ctx.Err(), len(f.operations), f.dispatched, calls.Load())
	}
}

// A slot freed too late must not be taken: the caller's deadline would cut
// off a valid response and leave an unknown attempt holding the slot.
func TestBusyWaitLeavesTheCallerDeadlineForTransport(t *testing.T) {
	shortBusyWait(t, time.Minute, 20*time.Millisecond)
	transport, margin := transportTimeout, busyMargin
	transportTimeout, busyMargin = 400*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { transportTimeout, busyMargin = transport, margin })
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(350 * time.Millisecond) // Valid, within the transport timeout.
		_, _ = w.Write([]byte(syntheticSearch))
	})
	started := time.Now()
	f := &fakeLedger{reserveErr: providerbudget.ErrBusy}
	f.onReserve = func() {
		if time.Since(started) > 700*time.Millisecond {
			f.reserveErr = nil
		}
	}
	c.budget = f
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := c.Search(ctx, "synthetic", 1)
	if !errors.Is(err, providerbudget.ErrBusy) || ctx.Err() != nil {
		t.Fatalf("got %v ctx=%v", err, ctx.Err())
	}
	if f.dispatched != 0 || calls.Load() != 0 || len(f.outcomes) != 0 {
		t.Fatalf("dispatched=%d calls=%d outcomes=%v", f.dispatched, calls.Load(), f.outcomes)
	}

	// With room left, the same late response completes once the slot frees.
	f.reserveErr, started = providerbudget.ErrBusy, time.Now()
	f.onReserve = func() {
		if time.Since(started) > 200*time.Millisecond {
			f.reserveErr = nil
		}
	}
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := c.Search(ctx, "synthetic", 1); err != nil || f.dispatched != 1 || len(f.outcomes) != 1 || f.outcomes[0] != "succeeded" {
		t.Fatalf("got %v dispatched=%d outcomes=%v", err, f.dispatched, f.outcomes)
	}
}

// A Reserve that starts in time but succeeds too late is released unsent.
func TestSlowReserveAfterWaitingIsCanceledUnsent(t *testing.T) {
	shortBusyWait(t, time.Minute, 20*time.Millisecond)
	transport, margin := transportTimeout, busyMargin
	transportTimeout, busyMargin = 400*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { transportTimeout, busyMargin = transport, margin })
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(syntheticSearch))
	})
	started := time.Now()
	f := &fakeLedger{reserveErr: providerbudget.ErrBusy}
	f.onReserve = func() {
		if time.Since(started) > 440*time.Millisecond {
			time.Sleep(220 * time.Millisecond) // Slow commit, then success.
			f.reserveErr = nil
		}
	}
	c.budget = f
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := c.Search(ctx, "synthetic", 1)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Code != "budget_unresolved" || ctx.Err() != nil {
		t.Fatalf("got %v ctx=%v", err, ctx.Err())
	}
	if f.canceled != 1 || f.dispatched != 0 || calls.Load() != 0 || len(f.outcomes) != 0 {
		t.Fatalf("canceled=%d dispatched=%d calls=%d outcomes=%v", f.canceled, f.dispatched, calls.Load(), f.outcomes)
	}
}

func TestOtherRefusalsAreNotRetried(t *testing.T) {
	shortBusyWait(t, time.Second, time.Millisecond)
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {})
	f := &fakeLedger{reserveErr: providerbudget.ErrDayLimit}
	c.budget = f
	if _, err := c.Search(context.Background(), "synthetic", 1); !errors.Is(err, providerbudget.ErrDayLimit) || len(f.operations) != 1 {
		t.Fatalf("got %v after %d reserves", err, len(f.operations))
	}
}
