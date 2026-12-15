package providerbudget_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

func TestConcurrentDollarFinalSlot(t *testing.T) {
	for _, scope := range []string{"run", "day", "month", "experiment"} {
		t.Run(scope, func(t *testing.T) {
			s, ctx := isolatedStore(t)
			// Only qualification runs count toward the experiment (ADR 0043).
			run := "run"
			if scope == "experiment" {
				run = "qualify-run"
			}
			// Establish period rows through a canceled reservation. Preserve IDs
			// and the experiment row; only synthetic counters are seeded below.
			r, err := s.Reserve(ctx, run, "setup", "search", fixtureQuote(t, "search"))
			must(t, err)
			must(t, s.Cancel(ctx, r.ID, r.Owner))
			const cost int64 = 750_000
			var query string
			switch scope {
			case "run":
				query = `UPDATE provider_budget_runs SET usd_nanos=$2::bigint-$1::bigint`
			case "day":
				query = `UPDATE provider_budget_days SET usd_nanos=$2::bigint-$1::bigint`
			case "month":
				query = `UPDATE provider_budget_months SET usd_nanos=$2::bigint-$1::bigint`
			case "experiment":
				query = `UPDATE provider_budget_experiment SET usd_nanos=$2::bigint-$1::bigint`
			}
			limit := map[string]int64{"run": providerbudget.RunUSDNanos, "day": providerbudget.DayUSDNanos,
				"month": providerbudget.MonthUSDNanos, "experiment": providerbudget.ExperimentUSDNanos}[scope]
			_, err = s.Pool.Exec(ctx, query, cost, limit)
			must(t, err)
			results := make(chan error, 12)
			var wg sync.WaitGroup
			for i := range 12 {
				q := fixtureQuote(t, "search")
				wg.Go(func() {
					r, err := s.Reserve(ctx, run, fmt.Sprintf("currency-%d", i), "search", q)
					if err == nil {
						err = s.Dispatch(ctx, r.ID, r.Owner)
						if err == nil {
							err = s.Finish(ctx, r.ID, r.Owner, "succeeded", nil)
						}
					}
					results <- err
				})
			}
			wg.Wait()
			close(results)
			winners := 0
			for err := range results {
				if err == nil {
					winners++
					continue
				}
				if !errors.Is(err, providerbudget.ErrBusy) {
					want(t, err, providerbudget.ErrDollars)
				}
			}
			if winners != 1 {
				t.Fatalf("currency final slot had %d winners", winners)
			}
			_, err = s.Reserve(ctx, run, "extra", "search", fixtureQuote(t, "search"))
			want(t, err, providerbudget.ErrDollars)
			runs, days, attempts := counts(t, s, ctx)
			if runs != 1 || days != 1 || attempts != 2 {
				t.Fatal("currency rejection left partial attempt charges")
			}
		})
	}
}

func TestCurrencySettlementAndUnknownRetention(t *testing.T) {
	s, ctx := isolatedStore(t)
	r, err := s.Reserve(ctx, "run", "known", "assess", fixtureQuote(t, "assess"))
	must(t, err)
	must(t, s.Dispatch(ctx, r.ID, r.Owner))
	u := &providerbudget.Usage{Prompt: 100, Completion: 20, Total: 120}
	must(t, s.Finish(ctx, r.ID, r.Owner, "failed", u))
	must(t, s.Finish(ctx, r.ID, r.Owner, "failed", u))
	var reserved, charged, runCharge int64
	must(t, s.Pool.QueryRow(ctx, `SELECT reserved_nanos,charged_nanos FROM provider_attempts WHERE id=$1`, r.ID).Scan(&reserved, &charged))
	if charged != 54_000 || reserved <= charged {
		t.Fatalf("incorrect integer settlement: %d / %d", charged, reserved)
	}
	must(t, s.Pool.QueryRow(ctx, `SELECT usd_nanos FROM provider_budget_runs WHERE id='run'`).Scan(&runCharge))
	if runCharge != charged {
		t.Fatal("finish replay charged twice")
	}
	r, err = s.Reserve(ctx, "run", "missing", "assess", fixtureQuote(t, "assess"))
	must(t, err)
	must(t, s.Dispatch(ctx, r.ID, r.Owner))
	must(t, s.Finish(ctx, r.ID, r.Owner, "succeeded", nil))
	must(t, s.Pool.QueryRow(ctx, `SELECT reserved_nanos,charged_nanos FROM provider_attempts WHERE id=$1`, r.ID).Scan(&reserved, &charged))
	if charged != reserved {
		t.Fatal("missing usage refunded estimated cost")
	}
	r, err = s.Reserve(ctx, "run", "unknown", "assess", fixtureQuote(t, "assess"))
	must(t, err)
	must(t, s.Dispatch(ctx, r.ID, r.Owner))
	must(t, s.Finish(ctx, r.ID, r.Owner, "unknown", u))
	expire(t, s, ctx, r.ID)
	must(t, s.Recover(ctx))
	want(t, s.Finish(ctx, r.ID, r.Owner, "succeeded", u), providerbudget.ErrState)
	must(t, s.Pool.QueryRow(ctx, `SELECT reserved_nanos,charged_nanos FROM provider_attempts WHERE id=$1`, r.ID).Scan(&reserved, &charged))
	if charged != reserved {
		t.Fatal("uncertainty or late result released currency")
	}
}

func TestLateOverrunCannotBeRefundedByAnotherLateReport(t *testing.T) {
	s, ctx := isolatedStore(t)
	r, err := s.Reserve(ctx, "run", "late-overrun", "assess", fixtureQuote(t, "assess"))
	must(t, err)
	must(t, s.Dispatch(ctx, r.ID, r.Owner))
	expire(t, s, ctx, r.ID)
	must(t, s.Recover(ctx))
	large := &providerbudget.Usage{Prompt: 30_000, Total: 30_000}
	want(t, s.Finish(ctx, r.ID, r.Owner, "succeeded", large), providerbudget.ErrHalted)
	var before, after int64
	must(t, s.Pool.QueryRow(ctx, `SELECT charged_nanos FROM provider_attempts WHERE id=$1`, r.ID).Scan(&before))
	want(t, s.Finish(ctx, r.ID, r.Owner, "succeeded", &providerbudget.Usage{Prompt: 100, Total: 100}), providerbudget.ErrState)
	must(t, s.Pool.QueryRow(ctx, `SELECT charged_nanos FROM provider_attempts WHERE id=$1`, r.ID).Scan(&after))
	if before != 9_000_000 || after != before {
		t.Fatal("a late report released an uncertainty charge")
	}
}

func TestUsageOverrunPersistsAndHaltsNewDispatch(t *testing.T) {
	for _, tokens := range []int64{2000, math.MaxInt64} {
		t.Run(fmt.Sprint(tokens), func(t *testing.T) {
			s, ctx := isolatedStore(t)
			r, err := s.Reserve(ctx, "run", "overrun", "extract", fixtureQuote(t, "extract"))
			must(t, err)
			must(t, s.Dispatch(ctx, r.ID, r.Owner))
			u := &providerbudget.Usage{Prompt: tokens, Total: tokens}
			want(t, s.Finish(ctx, r.ID, r.Owner, "succeeded", u), providerbudget.ErrHalted)
			want(t, s.Finish(ctx, r.ID, r.Owner, "succeeded", u), providerbudget.ErrHalted)
			var halted, overrun bool
			var reported int64
			must(t, s.Pool.QueryRow(ctx, `SELECT halted FROM provider_budget_gate`).Scan(&halted))
			must(t, s.Pool.QueryRow(ctx, `SELECT overrun,prompt_tokens FROM provider_attempts WHERE id=$1`, r.ID).Scan(&overrun, &reported))
			if !halted || !overrun || reported != tokens {
				t.Fatal("discrepancy was rolled back")
			}
			_, err = s.Reserve(ctx, "new-run", "new", "search", fixtureQuote(t, "search"))
			want(t, err, providerbudget.ErrHalted)
		})
	}
}

func TestUnconfirmedExpiredPricingCannotReserveOrDispatch(t *testing.T) {
	s, ctx := isolatedStore(t)
	_, err := s.Reserve(ctx, "run", "missing", "search")
	want(t, err, providerbudget.ErrPricing)
	_, err = s.Reserve(ctx, "run", "zero", "search", providerbudget.Quote{})
	want(t, err, providerbudget.ErrPricing)
	now := time.Now().Add(-2 * time.Hour)
	q, err := (providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: now, ValidUntil: now.Add(time.Hour)}).Quote("search", "", 0, 0)
	must(t, err)
	_, err = s.Reserve(ctx, "run", "expired", "search", q)
	want(t, err, providerbudget.ErrPricing)
	r, err := s.Reserve(ctx, "run", "pending", "search", fixtureQuote(t, "search"))
	must(t, err)
	_, err = s.Pool.Exec(ctx, `UPDATE provider_attempts SET price_expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, r.ID)
	must(t, err)
	want(t, s.Dispatch(ctx, r.ID, r.Owner), providerbudget.ErrState)
	must(t, s.Cancel(ctx, r.ID, r.Owner))
	var experiment int64
	must(t, s.Pool.QueryRow(ctx, `SELECT usd_nanos FROM provider_budget_experiment`).Scan(&experiment))
	if experiment != 0 {
		t.Fatal("unsent pricing rejection consumed money")
	}
}

func TestRefundUsesOriginalMonthAndExperimentNeverResets(t *testing.T) {
	s, ctx := isolatedStore(t)
	r, err := s.Reserve(ctx, "run", "old-month", "search", fixtureQuote(t, "search"))
	must(t, err)
	oldMonth := time.Date(r.Day.Year(), r.Day.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	oldDay := oldMonth.AddDate(0, 0, 3)
	_, err = s.Pool.Exec(ctx, `INSERT INTO provider_budget_months(month,usd_nanos) VALUES($1,750000)`, oldMonth)
	must(t, err)
	_, err = s.Pool.Exec(ctx, `INSERT INTO provider_budget_days(day,used,usd_nanos) VALUES($1,1,750000)`, oldDay)
	must(t, err)
	_, err = s.Pool.Exec(ctx, `UPDATE provider_attempts SET day=$2,month=$3 WHERE id=$1`, r.ID, oldDay, oldMonth)
	must(t, err)
	_, err = s.Pool.Exec(ctx, `UPDATE provider_budget_days SET used=0,usd_nanos=0 WHERE day=$1`, r.Day)
	must(t, err)
	_, err = s.Pool.Exec(ctx, `UPDATE provider_budget_months SET usd_nanos=0 WHERE month<>$1`, oldMonth)
	must(t, err)
	must(t, s.Cancel(ctx, r.ID, r.Owner))
	var total int64
	must(t, s.Pool.QueryRow(ctx, `SELECT sum(usd_nanos) FROM provider_budget_months`).Scan(&total))
	if total != 0 {
		t.Fatal("refund used the current month instead of the charged month")
	}
	_, err = s.Pool.Exec(ctx, `UPDATE provider_budget_experiment SET usd_nanos=5000000000`)
	must(t, err)
	// Recreating a store/run does not reset the experiment, even with all
	// current period balances empty after the synthetic rollover/refund.
	fresh := providerbudget.Store{Pool: s.Pool}
	_, err = fresh.Reserve(ctx, "qualify-new-run", "later-month", "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrDollars)
	// ADR 0043: production runs never count toward the experiment allowance.
	production, err := fresh.Reserve(ctx, "check-new-run", "production", "search", fixtureQuote(t, "search"))
	must(t, err)
	var experiment int64
	must(t, s.Pool.QueryRow(ctx, `SELECT usd_nanos FROM provider_budget_experiment`).Scan(&experiment))
	if experiment != 5000000000 {
		t.Fatal("a production run changed the experiment allowance", experiment)
	}
	must(t, fresh.Cancel(ctx, production.ID, production.Owner))
}

func TestReservationDeadlineCoversStatementsAfterGateAcquisition(t *testing.T) {
	s, ctx := isolatedStore(t)
	// The trigger runs after the shared gate was acquired. This catches accidental
	// use of the caller's unbounded context inside the transaction callback.
	_, err := s.Pool.Exec(ctx, `CREATE FUNCTION slow_budget_insert() RETURNS trigger AS $$
        BEGIN PERFORM pg_sleep(15); RETURN NEW; END;
        $$ LANGUAGE plpgsql;
        CREATE TRIGGER slow_budget_insert BEFORE INSERT ON provider_attempts
        FOR EACH ROW EXECUTE FUNCTION slow_budget_insert();`)
	must(t, err)
	started := time.Now()
	_, err = s.Reserve(context.Background(), "deadline-run", "slow-query", "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrUnavailable)
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("transaction callback exceeded deadline: %s", elapsed)
	}
	runs, days, attempts := counts(t, s, ctx)
	if runs != 0 || days != 0 || attempts != 0 {
		t.Fatal("timed-out insert left partial charges")
	}
	_, err = s.Pool.Exec(ctx, `DROP TRIGGER slow_budget_insert ON provider_attempts`)
	must(t, err)
	// Rollback must release the gate, so later valid work can proceed.
	r, err := s.Reserve(ctx, "after-timeout", "fast-query", "search", fixtureQuote(t, "search"))
	must(t, err)
	must(t, s.Cancel(ctx, r.ID, r.Owner))
}
