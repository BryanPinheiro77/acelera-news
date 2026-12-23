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
	Reserve(context.Context, string, string, string, ...providerbudget.Quote) (providerbudget.Reservation, error)
	Dispatch(context.Context, string, string) error
	Cancel(context.Context, string, string) error
	Finish(context.Context, string, string, string, *providerbudget.Usage) error
}

// NewBudgeted returns a disabled client; NewQualification and NewProduction
// are the only enabled ones. The run ID is generated/retained
// by the backend for the entire processing round, never by a reader or model.
func NewBudgeted(apiKey string, store providerbudget.Store, runID string, prices ...providerbudget.PriceBook) *Client {
	c := New(apiKey)
	c.budget, c.runID = store, runID
	if len(prices) == 1 {
		c.prices = &prices[0]
	}
	return c
}

// NewQualification returns an ENABLED budgeted client for the qualification
// experiment (#82, ADR 0037). Only cmd/qualify may call it: that command never
// writes articles or publication state, refuses to run without an explicit
// spend confirmation, and every call still passes the persistent run, day,
// month and experiment dollar limits. The worker uses NewProduction (ADR 0043).
func NewQualification(apiKey string, store providerbudget.Store, runID string, prices providerbudget.PriceBook) *Client {
	prices.Production = false // Qualification reviews always last at most 24 hours.
	c := NewBudgeted(apiKey, store, runID, prices)
	c.enabled = true
	return c
}

// NewProduction returns an ENABLED budgeted client for the worker's
// verification stage (ADR 0043). Only cmd/worker may call it, and only when
// WORKER_VERIFICATION_ENABLED, DEEPSEEK_API_KEY and a human price review are
// all configured. Every call still passes the run, day and month limits.
func NewProduction(apiKey string, store providerbudget.Store, runID string, prices providerbudget.PriceBook) *Client {
	if !prices.Production {
		return NewBudgeted(apiKey, store, runID, prices) // Disabled.
	}
	c := NewBudgeted(apiKey, store, runID, prices)
	c.enabled = true
	return c
}

func budgetFailure(err error) error {
	code := "budget_unavailable"
	switch {
	case errors.Is(err, providerbudget.ErrPricing):
		code = "budget_pricing"
	case errors.Is(err, providerbudget.ErrDollars):
		code = "budget_dollars_exhausted"
	case errors.Is(err, providerbudget.ErrHalted):
		code = "budget_halted"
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
	return &Failure{Code: code, cause: err}
}

// The ledger admits one unresolved provider attempt at a time, and the
// verification and translation stages start on the same five-minute tick.
// A reservation refused only because another call is in flight waits briefly
// for its turn instead of ending the round. The wait stops early enough that
// the caller's deadline still covers a full transport timeout plus
// persistence; otherwise a late valid response would be cut off and leave an
// unknown attempt occupying the only slot until recovery. The bound applies
// between attempts: a Reserve already running keeps its own store deadline.
var (
	busyWait         = 20 * time.Second
	busyPoll         = 500 * time.Millisecond
	transportTimeout = 15 * time.Second
	busyMargin       = 5 * time.Second
)

func (c *Client) reserveWhenFree(ctx context.Context, id, operation string, quote providerbudget.Quote) (providerbudget.Reservation, error) {
	stop := time.Now().Add(busyWait)
	deadline, bounded := ctx.Deadline()
	if latest := deadline.Add(-transportTimeout - busyMargin); bounded && latest.Before(stop) {
		stop = latest
	}
	for waited := false; ; waited = true {
		r, err := c.budget.Reserve(ctx, c.runID, id, operation, quote)
		if err == nil && waited && bounded && time.Now().After(deadline.Add(-transportTimeout-busyMargin)) {
			// A slow Reserve after waiting may succeed too late for a full
			// transport. Nothing was sent yet, so release it and refuse.
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			if cancelErr := c.budget.Cancel(cleanup, id, r.Owner); cancelErr != nil {
				return providerbudget.Reservation{}, cancelErr
			}
			return providerbudget.Reservation{}, providerbudget.ErrBusy
		}
		if !errors.Is(err, providerbudget.ErrBusy) || !time.Now().Add(busyPoll).Before(stop) {
			return r, err
		}
		timer := time.NewTimer(busyPoll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return r, err
		case <-timer.C:
		}
	}
}

type dispatchPlan struct {
	id        string
	authorize func(context.Context, providerbudget.Reservation) error
}

func (c *Client) reserveAttempt(ctx context.Context, operation string, input any, plans ...dispatchPlan) (providerbudget.Reservation, error) {
	if len(plans) > 1 || operation == "translate" && len(plans) != 1 {
		return providerbudget.Reservation{}, budgetFailure(providerbudget.ErrInvalid)
	}
	if c.budget == nil {
		return providerbudget.Reservation{}, budgetFailure(providerbudget.ErrUnavailable)
	}
	if c.prices == nil {
		return providerbudget.Reservation{}, budgetFailure(providerbudget.ErrPricing)
	}
	model := ""
	var inputBound, outputBound int64
	if operation == "extract" || operation == "assess" || operation == "translate" || operation == "write" {
		request, ok := input.(chatRequest)
		if !ok {
			return providerbudget.Reservation{}, budgetFailure(providerbudget.ErrInvalid)
		}
		model = request.Model
		// Offline conservative envelope: one token per UTF-8 byte plus a fixed
		// 1024-token framing allowance, confirmed by the qualification runs.
		inputBound = 1024
		for _, message := range request.Messages {
			inputBound += int64(len(message.Content) + len(message.Role))
		}
		outputBound = int64(request.MaxTokens)
	}
	quote, err := c.prices.Quote(operation, model, inputBound, outputBound)
	if err != nil {
		return providerbudget.Reservation{}, budgetFailure(err)
	}
	id := rand.Text()
	if len(plans) == 1 {
		id = plans[0].id
	}
	r, err := c.reserveWhenFree(ctx, id, operation, quote)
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
	var dispatchErr error
	if len(plans) == 1 && plans[0].authorize != nil {
		dispatchErr = plans[0].authorize(ctx, r)
	} else {
		dispatchErr = c.budget.Dispatch(ctx, id, r.Owner)
	}
	if dispatchErr != nil {
		// Commit uncertainty must retain the reservation, never trigger a refund
		// or authorize sending again through an automatic retry.
		return providerbudget.Reservation{}, &executionFailure{err: budgetFailure(dispatchErr)}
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
