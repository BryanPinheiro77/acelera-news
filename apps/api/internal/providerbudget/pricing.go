package providerbudget

import (
	"errors"
	"time"
)

// USD amounts are integers in billionths of a dollar. Peak uncached rates from
// the reviewed official table are conservative estimates, never invoice claims.
const (
	RunUSDNanos        int64 = 250_000_000
	DayUSDNanos        int64 = 2_000_000_000
	MonthUSDNanos      int64 = 20_000_000_000
	ExperimentUSDNanos int64 = 5_000_000_000
	PriceVersion             = "deepseek-flash-2026-12-10-peak-v1"
	MaxInputTokens     int64 = 32_768
	MaxOutputTokens    int64 = 4_096
)

var (
	ErrPricing = errors.New("provider pricing unconfirmed or expired")
	ErrDollars = errors.New("provider dollar allowance exhausted")
	ErrHalted  = errors.New("provider accounting discrepancy requires resolution")
)

// PriceBook must be explicitly supplied after reviewing the official prices.
// A constructor or environment value never performs that review automatically.
// The current offline baseline expires after at most 24 hours. No live activation
// path exists, even with a price book. A future live experiment must confirm the
// tokenizer/input-envelope bound as well as rates before using these estimates.
type PriceBook struct {
	Version    string
	ReviewedAt time.Time
	ValidUntil time.Time
}

type Quote struct {
	operation, model, version                            string
	input, output, inputRate, outputRate, fixed, maximum int64
	reviewed, expires                                    time.Time
}

func (b PriceBook) Quote(operation, model string, input, output int64) (Quote, error) {
	q := Quote{operation: operation, model: model, version: b.Version, reviewed: b.ReviewedAt, expires: b.ValidUntil, input: input, output: output}
	if b.Version != PriceVersion || b.ReviewedAt.IsZero() || !b.ValidUntil.After(b.ReviewedAt) || b.ValidUntil.Sub(b.ReviewedAt) > 24*time.Hour {
		return Quote{}, ErrPricing
	}
	switch operation {
	case "search", "fetch":
		if model != "" || input != 0 || output != 0 {
			return Quote{}, ErrInvalid
		}
		q.fixed = 750_000 // $0.75 per 1,000 requests, conservatively reserved for failures too.
	case "extract", "assess", "translate":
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
	want, err := (PriceBook{Version: q.version, ReviewedAt: q.reviewed, ValidUntil: q.expires}).Quote(operation, q.model, q.input, q.output)
	return err == nil && want == q
}
