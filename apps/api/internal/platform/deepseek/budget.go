package deepseek

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

type attemptLedger interface {
	Reserve(context.Context, string, string, string) (providerbudget.Reservation, error)
	Dispatch(context.Context, string, string) error
	Cancel(context.Context, string, string) error
	Finish(context.Context, string, string, string, *providerbudget.Usage) error
}

// NewBudgeted still returns a disabled client. The run ID is generated/retained
// by the backend for the entire processing round, never by a reader or model.
func NewBudgeted(apiKey string, store providerbudget.Store, runID string) *Client {
	c := New(apiKey)
	c.budget, c.runID = store, runID
	return c
}

func budgetFailure(err error) error {
	code := "budget_unavailable"
	switch {
	case errors.Is(err, providerbudget.ErrRunLimit):
		code = "budget_run_exhausted"
	case errors.Is(err, providerbudget.ErrDayLimit):
		code = "budget_day_exhausted"
	case errors.Is(err, providerbudget.ErrBusy):
		code = "budget_unresolved"
	case errors.Is(err, providerbudget.ErrDuplicate):
		code = "budget_duplicate"
	case errors.Is(err, providerbudget.ErrInvalid):
		code = "budget_invalid"
	case errors.Is(err, providerbudget.ErrState):
		code = "budget_state"
	}
	return &Failure{Code: code}
}

func (c *Client) reserveAttempt(ctx context.Context, operation string) (providerbudget.Reservation, error) {
	if c.budget == nil {
		return providerbudget.Reservation{}, budgetFailure(providerbudget.ErrUnavailable)
	}
	id := rand.Text()
	r, err := c.budget.Reserve(ctx, c.runID, id, operation)
	if err != nil {
		return providerbudget.Reservation{}, budgetFailure(err)
	}
	if ctx.Err() != nil {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := c.budget.Cancel(cleanup, id, r.Owner); err != nil {
			return providerbudget.Reservation{}, budgetFailure(err)
		}
		return providerbudget.Reservation{}, &Failure{Code: "canceled"}
	}
	if err := c.budget.Dispatch(ctx, id, r.Owner); err != nil {
		// Commit uncertainty must retain the reservation, never trigger a refund
		// or authorize sending again through an automatic retry.
		return providerbudget.Reservation{}, budgetFailure(err)
	}
	return r, nil
}

func completionUsage(payload []byte) *providerbudget.Usage {
	var envelope struct {
		Usage *struct {
			Prompt     *int64 `json:"prompt_tokens"`
			Completion *int64 `json:"completion_tokens"`
			Total      *int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return nil
	}
	u := envelope.Usage
	if u == nil || u.Prompt == nil || u.Completion == nil || u.Total == nil || *u.Prompt < 0 || *u.Completion < 0 || *u.Total < *u.Prompt || *u.Total-*u.Prompt != *u.Completion {
		return nil
	}
	return &providerbudget.Usage{Prompt: *u.Prompt, Completion: *u.Completion, Total: *u.Total}
}
