package providerbudget

import (
	"errors"
	"time"
)

// USD amounts are integers in billionths of a dollar. Peak uncached rates from
// the reviewed official table are conservative estimates, never invoice claims.
const (
	RunUSDNanos        int64 = 250_000_000
	DayUSDNanos        int64 = 6_000_000_000
	MonthUSDNanos      int64 = 30_000_000_000
	ExperimentUSDNanos int64 = 5_000_000_000
	PriceVersion             = "deepseek-flash-2026-12-14-peak-v1"
	MaxInputTokens     int64 = 32_768
	MaxOutputTokens    int64 = 4_096
	// ProductionPriceValidity bounds a human price review used by the worker
	// (ADR 0043). Qualification reviews stay valid for at most 24 hours.
	ProductionPriceValidity = 30 * 24 * time.Hour
	// ExperimentRunPrefix marks qualification runs; only they count toward
	// the cumulative experiment allowance.
	ExperimentRunPrefix = "qualify-"
)

var (
	ErrPricing = errors.New("provider pricing unconfirmed or expired")
	ErrDollars = errors.New("provider dollar allowance exhausted")
	ErrHalted  = errors.New("provider accounting discrepancy requires resolution")
	// ErrAccount marks a provider refusal of the account itself, such as an
	// exhausted balance or a rejected key. Like a budget refusal, it says
	// nothing about the request being made, so callers do not charge it to
	// the article or translation (issue #224).
	ErrAccount = errors.New("provider account refused the request")
)

// PriceBook must be explicitly supplied after reviewing the official prices.
// A constructor or environment value never performs that review automatically.
// A qualification review expires after at most 24 hours; the worker's production
// review (ADR 0043) after at most ProductionPriceValidity.
type PriceBook struct {
	Version    string
	ReviewedAt time.Time
	ValidUntil time.Time
	// Production allows a review to stay valid up to ProductionPriceValidity.
	Production bool
}

type Quote struct {
	operation, model, version                            string
	input, output, inputRate, outputRate, fixed, maximum int64
	reviewed, expires                                    time.Time
	production                                           bool
}

func (b PriceBook) Quote(operation, model string, input, output int64) (Quote, error) {
	q := Quote{operation: operation, model: model, version: b.Version, reviewed: b.ReviewedAt, expires: b.ValidUntil, input: input, output: output, production: b.Production}
	validity := 24 * time.Hour
	if b.Production {
		validity = ProductionPriceValidity
	}
	if b.Version != PriceVersion || b.ReviewedAt.IsZero() || !b.ValidUntil.After(b.ReviewedAt) || b.ValidUntil.Sub(b.ReviewedAt) > validity {
		return Quote{}, ErrPricing
	}
	switch operation {
	case "search", "fetch":
		if model != "" || input != 0 || output != 0 {
			return Quote{}, ErrInvalid
		}
		q.fixed = 750_000 // $0.75 per 1,000 requests, conservatively reserved for failures too.
	case "extract", "assess", "translate", "write":
		if model != "deepseek-flash" || input <= 0 || input > MaxInputTokens || output <= 0 || output > MaxOutputTokens {
			return Quote{}, ErrInvalid
		}
		q.inputRate, q.outputRate = 300, 1200 // $0.30 / $1.20 per million tokens.
	default:
		return Quote{}, ErrInvalid
	}
	q.maximum = q.fixed + q.input*q.inputRate + q.output*q.outputRate
	return q, nil
}

func (q Quote) valid(operation string, now time.Time) bool {
	if q.operation != operation || q.maximum <= 0 || now.Before(q.reviewed) || !now.Before(q.expires) {
		return false
	}
	// Recompute instead of trusting a caller-provided currency estimate.
	want, err := (PriceBook{Version: q.version, ReviewedAt: q.reviewed, ValidUntil: q.expires, Production: q.production}).Quote(operation, q.model, q.input, q.output)
	return err == nil && want == q
}
