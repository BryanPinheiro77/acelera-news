package translation

import (
	"bytes"
	"context"
	"errors"
	"io"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/pipelinelog"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

// Repository is a backend-owned attempt boundary, never browser/model authority.
type Repository interface {
	PrepareGeneration(context.Context, string, readinglanguage.TranslationKey) (Work, error)
	FinishGeneration(context.Context, string, Outcome) (Saved, error)
}

type Work struct {
	Request         Request
	Created, Reused bool
}
type Provenance struct{ Provider, Model, PromptVersion string }
type Outcome struct {
	Status, Reason string
	Text           *reading.Text
	Provenance     Provenance
}
type Saved struct {
	Status, Reason string
	Replay         bool
}
type Execution struct {
	Saved   Saved
	Skipped string
}

// Generated carries a bounded completion stream and adapter-owned provenance.
// The model's JSON cannot set model/prompt identity or execution certainty.
type Generated struct {
	Body       io.ReadCloser
	Provenance Provenance
}
type Generator interface {
	Generate(context.Context, Request) (Generated, error)
}

// Failure must be supplied by trusted transport/budget code. Unknown errors,
// including cancellation after calling Generate, are treated as uncertain sends.
type Failure struct{ Reason string }

func (f *Failure) Error() string { return "translation generation failed" }

var ErrExecutor = errors.New("translation generator is not configured")
var ErrGeneration = errors.New("translation generation failed")
var ErrPersistence = errors.New("translation generation outcome could not be recorded")

// Execute processes one explicit backend work item. No runtime command calls it;
// tests inject local fakes. It does not select targets, schedule, fetch sources,
// authorize remote spending or retry automatically. A future live Generator must
// enforce provider dispatch/budget gates before any network call.
func Execute(ctx context.Context, repo Repository, generator Generator, id string, key readinglanguage.TranslationKey) (execution Execution, resultErr error) {
	started := time.Now()
	defer func() {
		outcome := pipelinelog.ErrorOutcome(resultErr)
		if outcome == "canceled" || outcome == "timeout" {
			pipelinelog.Record(ctx, "translation", outcome, started)
			return
		}
		switch {
		case execution.Skipped != "":
			outcome = "reused"
		case execution.Saved.Reason == "uncertain_execution":
			outcome = "uncertain"
		case execution.Saved.Reason == "budget_denied":
			outcome = "budget_denied"
		case execution.Saved.Status == "unavailable" || execution.Saved.Status == "stale":
			outcome = "refused"
		case execution.Saved.Status != "":
			outcome = execution.Saved.Status
		}
		pipelinelog.Record(ctx, "translation", outcome, started)
	}()
	if repo == nil || generator == nil {
		return Execution{}, ErrExecutor
	}
	if err := ctx.Err(); err != nil {
		return Execution{}, err
	}
	work, err := repo.PrepareGeneration(ctx, id, key)
	if err != nil {
		return Execution{}, err
	}
	if work.Reused {
		return Execution{Skipped: "ready_reused"}, nil
	}
	if !work.Created {
		return Execution{Skipped: "request_replayed"}, nil
	}
	finish := func(outcome Outcome, executionError error) (Execution, error) {
		// A canceled caller cannot erase the result of possibly dispatched work.
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		saved, err := repo.FinishGeneration(cleanup, id, outcome)
		if err != nil {
			switch {
			case errors.Is(err, context.Canceled):
				return Execution{}, errors.Join(ErrPersistence, context.Canceled)
			case errors.Is(err, context.DeadlineExceeded):
				return Execution{}, errors.Join(ErrPersistence, context.DeadlineExceeded)
			default:
				return Execution{}, ErrPersistence
			}
		}
		return Execution{Saved: saved}, executionError
	}
	if work.Request.Key != key {
		return finish(Outcome{Status: "canceled", Reason: "canceled"}, ErrInput)
	}
	if _, err := work.Request.InputID(); err != nil {
		return finish(Outcome{Status: "canceled", Reason: "canceled"}, ErrInput)
	}
	if err := ctx.Err(); err != nil {
		return finish(Outcome{Status: "canceled", Reason: "canceled"}, err)
	}
	callCtx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	work.Request.RequestID = id
	generated, err := generator.Generate(callCtx, work.Request)
	if generated.Body != nil {
		defer generated.Body.Close()
	}
	if err != nil {
		reason := "uncertain_execution"
		var failure *Failure
		if errors.As(err, &failure) && failure != nil {
			switch failure.Reason {
			case "budget_denied", "provider_failure", "uncertain_execution":
				reason = failure.Reason
			}
		}
		return finish(Outcome{Status: "failed", Reason: reason}, ErrGeneration)
	}
	// A completed adapter response remains accountable even if the caller was
	// canceled. Do not turn a potentially sent request into a refundable cancel.
	if generated.Body == nil {
		return finish(Outcome{Status: "failed", Reason: "invalid_output"}, ErrOutput)
	}
	body, readErr := io.ReadAll(io.LimitReader(generated.Body, MaxResponseBytes+1))
	if readErr != nil {
		return finish(Outcome{Status: "failed", Reason: "uncertain_execution"}, ErrGeneration)
	}
	result, err := Decode(bytes.NewReader(body), work.Request)
	if err != nil {
		return finish(Outcome{Status: "failed", Reason: "invalid_output"}, ErrOutput)
	}
	if !generated.Provenance.valid() {
		return finish(Outcome{Status: "failed", Reason: "invalid_output"}, ErrOutput)
	}
	return finish(Outcome{Status: "ready", Reason: "translation_completed", Text: &result.Text, Provenance: generated.Provenance}, nil)
}

func (p Provenance) valid() bool {
	return identifier(p.Provider) && identifier(p.Model) && identifier(p.PromptVersion)
}
func identifier(value string) bool {
	if len(value) < 1 || len(value) > 128 {
		return false
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}
