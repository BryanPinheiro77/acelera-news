package translation

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

type fakeRepository struct {
	work                  Work
	prepareErr, finishErr error
	prepares, finishes    int
	outcome               Outcome
	finishHook            func(context.Context)
	prepareHook           func()
}

func (r *fakeRepository) PrepareGeneration(context.Context, string, readinglanguage.TranslationKey) (Work, error) {
	r.prepares++
	if r.prepareHook != nil {
		r.prepareHook()
	}
	return r.work, r.prepareErr
}
func (r *fakeRepository) FinishGeneration(ctx context.Context, _ string, o Outcome) (Saved, error) {
	r.finishes++
	r.outcome = o
	if r.finishHook != nil {
		r.finishHook(ctx)
	}
	return Saved{Status: o.Status, Reason: o.Reason}, r.finishErr
}

type generatorFunc func(context.Context, Request) (Generated, error)

func (f generatorFunc) Generate(ctx context.Context, r Request) (Generated, error) { return f(ctx, r) }

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error { b.closed = true; return nil }

func TestExecutorReadyReplayAndReuse(t *testing.T) {
	r := requestFixture()
	repo := &fakeRepository{work: Work{Request: r, Created: true}}
	body := &trackedBody{Reader: strings.NewReader(wire(t, r, "Tradução sintética", "Resumo sintético"))}
	calls := 0
	g := generatorFunc(func(ctx context.Context, got Request) (Generated, error) {
		calls++
		expected := r
		expected.RequestID = "synthetic-request"
		if got != expected {
			t.Fatal("captured input changed")
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("generation has no deadline")
		}
		return Generated{Body: body, Provenance: Provenance{"synthetic-provider", "synthetic-model", "synthetic-prompt"}}, nil
	})
	result, err := Execute(context.Background(), repo, g, "synthetic-request", r.Key)
	if err != nil || result.Saved.Status != "ready" || repo.outcome.Text == nil || repo.outcome.Text.Title != "Tradução sintética" || calls != 1 || !body.closed {
		t.Fatal(result, err)
	}
	for _, work := range []Work{{Created: false}, {Reused: true}} {
		repo.work = work
		result, err := Execute(context.Background(), repo, g, "synthetic-request", r.Key)
		if err != nil || result.Skipped == "" || calls != 1 || repo.finishes != 1 {
			t.Fatal("skipped work generated or persisted again", err)
		}
	}
}

func TestExecutorFailureClassificationAndCleanup(t *testing.T) {
	r := requestFixture()
	for _, tc := range []struct {
		name       string
		failure    error
		body       io.ReadCloser
		provenance Provenance
		want       string
	}{
		{"budget", &Failure{Reason: "budget_denied"}, nil, Provenance{}, "budget_denied"},
		{"definitive", &Failure{Reason: "provider_failure"}, nil, Provenance{}, "provider_failure"},
		{"unknown", errors.New("sensitive transport detail"), nil, Provenance{}, "uncertain_execution"},
		{"unknown typed", &Failure{Reason: "invalid_external_reason"}, nil, Provenance{}, "uncertain_execution"},
		{"canceled after call", context.Canceled, nil, Provenance{}, "uncertain_execution"},
		{"malformed", nil, io.NopCloser(strings.NewReader(`{"publish":true}`)), Provenance{}, "invalid_output"},
		{"missing provenance", nil, io.NopCloser(strings.NewReader(wire(t, r, "Title", "Summary"))), Provenance{}, "invalid_output"},
		{"stream failure", nil, io.NopCloser(failingReader{}), Provenance{}, "uncertain_execution"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			repo := &fakeRepository{work: Work{Request: r, Created: true}, finishHook: func(cleanup context.Context) {
				if cleanup.Err() != nil {
					t.Fatal("cleanup inherited caller cancellation")
				}
				if _, ok := cleanup.Deadline(); !ok {
					t.Fatal("cleanup is unbounded")
				}
			}}
			g := generatorFunc(func(context.Context, Request) (Generated, error) {
				cancel()
				return Generated{Body: tc.body, Provenance: tc.provenance}, tc.failure
			})
			_, err := Execute(ctx, repo, g, "synthetic-failure", r.Key)
			if err == nil || strings.Contains(err.Error(), "sensitive") || repo.finishes != 1 || repo.outcome.Reason != tc.want || repo.outcome.Text != nil {
				t.Fatal("failure handling incorrect", repo.outcome, err)
			}
		})
	}
}

func TestExecutorBeforeDispatchAndStorageFailure(t *testing.T) {
	r := requestFixture()
	calls := 0
	g := generatorFunc(func(context.Context, Request) (Generated, error) { calls++; return Generated{}, errors.New("unused") })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	repo := &fakeRepository{work: Work{Request: r, Created: true}}
	if _, err := Execute(ctx, repo, g, "synthetic-canceled", r.Key); !errors.Is(err, context.Canceled) || repo.prepares != 0 || calls != 0 {
		t.Fatal("pre-canceled work dispatched", err)
	}
	if _, err := Execute(context.Background(), repo, nil, "synthetic-no-generator", r.Key); !errors.Is(err, ErrExecutor) || repo.prepares != 0 {
		t.Fatal("unconfigured generator created work")
	}
	repo.prepareErr = errors.New("synthetic admission refusal")
	if _, err := Execute(context.Background(), repo, g, "synthetic-denied", r.Key); err == nil || calls != 0 || repo.finishes != 0 {
		t.Fatal("denied input dispatched")
	}
	repo.prepareErr = nil
	repo.work.Request.Key.ContentVersion++
	if _, err := Execute(context.Background(), repo, g, "synthetic-mismatch", r.Key); !errors.Is(err, ErrInput) || calls != 0 || repo.outcome.Status != "canceled" {
		t.Fatal("wrong snapshot dispatched")
	}
	repo.work.Request = r
	repo.finishErr = errors.New("sensitive storage failure")
	_, err := Execute(context.Background(), repo, g, "synthetic-persistence", r.Key)
	if !errors.Is(err, ErrPersistence) || calls != 1 {
		t.Fatal("completion failure not surfaced", err)
	}
}

func TestExecutorCancellationAfterCaptureBeforeCall(t *testing.T) {
	r := requestFixture()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := &fakeRepository{work: Work{Request: r, Created: true}, prepareHook: cancel}
	calls := 0
	g := generatorFunc(func(context.Context, Request) (Generated, error) { calls++; return Generated{}, nil })
	_, err := Execute(ctx, repo, g, "synthetic-captured-cancel", r.Key)
	if !errors.Is(err, context.Canceled) || calls != 0 || repo.finishes != 1 || repo.outcome.Status != "canceled" || repo.outcome.Reason != "canceled" {
		t.Fatal("pre-dispatch cancellation became uncertain or dispatched", repo.outcome, err)
	}
}
