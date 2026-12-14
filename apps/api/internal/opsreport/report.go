// Package opsreport reads operational aggregates without changing pipeline state.
package opsreport

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const MaxHours = 168

var (
	ErrWindow      = errors.New("report hours must be between 1 and 168")
	ErrRun         = errors.New("invalid report run selector")
	ErrRunNotFound = errors.New("requested provider run does not exist")
	ErrUnavailable = errors.New("pipeline report unavailable")
	runID          = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
)

type Report struct {
	From         time.Time        `json:"from_utc"`
	To           time.Time        `json:"to_utc"`
	Collection   map[string]int64 `json:"collection"`
	Verification map[string]int64 `json:"verification"`
	Publication  map[string]int64 `json:"publication"`
	Translation  map[string]int64 `json:"translation"`
	Provider     []ProviderTotals `json:"provider_attempts"`
	Allowances   Allowances       `json:"allowances_as_of_utc"`
}

type ProviderTotals struct {
	Operation             string `json:"operation"`
	Attempts              int64  `json:"attempts"`
	Reserved              int64  `json:"reserved"`
	Succeeded             int64  `json:"succeeded"`
	Failed                int64  `json:"failed"`
	Canceled              int64  `json:"canceled"`
	PossiblySent          int64  `json:"possibly_sent"`
	WithReportedUsage     int64  `json:"with_reported_usage"`
	WithoutReportedUsage  int64  `json:"without_reported_usage"`
	WithLateReportedUsage int64  `json:"with_late_reported_usage"`
	// Exact decimal strings avoid overflow in large sums and JSON consumers.
	ReportedTokens    *string `json:"reported_tokens"`
	EstimatedUSDNanos string  `json:"estimated_charge_usd_nanos"`
}

type Allowances struct {
	Halted     bool        `json:"halted"`
	Run        *CountLimit `json:"selected_run,omitempty"`
	Day        CountLimit  `json:"utc_day"`
	Month      MoneyLimit  `json:"utc_month"`
	Experiment MoneyLimit  `json:"experiment"`
}

type MoneyLimit struct {
	EstimatedUsedUSDNanos int64 `json:"estimated_used_usd_nanos"`
	RemainingUSDNanos     int64 `json:"remaining_usd_nanos"`
}

type CountLimit struct {
	MoneyLimit
	UsedAttempts      int `json:"used_attempts"`
	RemainingAttempts int `json:"remaining_attempts"`
}

func Validate(hours int, run string) error {
	if hours < 1 || hours > MaxHours {
		return ErrWindow
	}
	if run != "" && !runID.MatchString(run) {
		return ErrRun
	}
	return nil
}

// Read returns a single read-only snapshot. Every window uses [From, To),
// with To chosen by PostgreSQL. No operation starts or recovers queued work.
func Read(ctx context.Context, pool *pgxpool.Pool, hours int, run string) (Report, error) {
	if err := Validate(hours, run); err != nil {
		return Report{}, err
	}
	if pool == nil {
		return Report{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Report{}, ErrUnavailable
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_ = tx.Rollback(cleanup)
	}()
	var report Report
	if err := tx.QueryRow(ctx, "SELECT transaction_timestamp()").Scan(&report.To); err != nil {
		return Report{}, ErrUnavailable
	}
	report.To = report.To.UTC()
	report.From = report.To.Add(-time.Duration(hours) * time.Hour)
	err = tx.QueryRow(ctx, stageCounts, report.From, report.To).
		Scan(&report.Collection, &report.Verification, &report.Publication, &report.Translation)
	if err != nil {
		return Report{}, ErrUnavailable
	}
	report.Provider, err = providerTotals(ctx, tx, report.From, report.To)
	if err != nil {
		return Report{}, ErrUnavailable
	}
	report.Allowances, err = allowances(ctx, tx, report.To, run)
	if err != nil {
		return Report{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Report{}, ErrUnavailable
	}
	return report, nil
}

func allowances(ctx context.Context, tx pgx.Tx, asOf time.Time, run string) (Allowances, error) {
	var limits Allowances
	var dayUsed, monthUsed, experimentUsed int64
	var dayAttempts int
	err := tx.QueryRow(ctx, `SELECT g.halted, COALESCE(d.used,0), COALESCE(d.usd_nanos,0), COALESCE(m.usd_nanos,0), e.usd_nanos
		FROM provider_budget_gate g CROSS JOIN provider_budget_experiment e
		LEFT JOIN provider_budget_days d ON d.day=($1::timestamptz AT TIME ZONE 'UTC')::date
		LEFT JOIN provider_budget_months m ON m.month=date_trunc('month',$1::timestamptz AT TIME ZONE 'UTC')::date
		WHERE g.id=1 AND e.id=1`, asOf).Scan(&limits.Halted, &dayAttempts, &dayUsed, &monthUsed, &experimentUsed)
	if err != nil {
		return Allowances{}, ErrUnavailable
	}
	limits.Day = CountLimit{moneyLimit(dayUsed, providerbudget.DayUSDNanos), dayAttempts, providerbudget.PerDay - dayAttempts}
	limits.Month = moneyLimit(monthUsed, providerbudget.MonthUSDNanos)
	limits.Experiment = moneyLimit(experimentUsed, providerbudget.ExperimentUSDNanos)
	if run != "" {
		var attempts int
		var used int64
		err := tx.QueryRow(ctx, `SELECT used,usd_nanos FROM provider_budget_runs WHERE id=$1`, run).Scan(&attempts, &used)
		if errors.Is(err, pgx.ErrNoRows) {
			return Allowances{}, ErrRunNotFound
		}
		if err != nil {
			return Allowances{}, ErrUnavailable
		}
		limits.Run = &CountLimit{moneyLimit(used, providerbudget.RunUSDNanos), attempts, providerbudget.PerRun - attempts}
	}
	return limits, nil
}

func moneyLimit(used, ceiling int64) MoneyLimit {
	return MoneyLimit{EstimatedUsedUSDNanos: used, RemainingUSDNanos: max(0, ceiling-used)}
}
