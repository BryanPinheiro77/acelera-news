package providerbudget_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Each test uses a random schema, never existing articles or provider credentials.
func isolatedStore(t *testing.T) (providerbudget.Store, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated PostgreSQL budget tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid integration database configuration")
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	name := "acelera_budget_test_" + hex.EncodeToString(random[:])
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		admin.Close()
		t.Fatal("integration schema creation failed")
	}
	var pool *pgxpool.Pool
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error("integration schema cleanup failed")
		}
		admin.Close()
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid integration database configuration")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = name
	// Budget days must remain UTC even when a session uses another timezone.
	cfg.ConnConfig.RuntimeParams["timezone"] = "Pacific/Honolulu"
	pool, err = pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("integration pool creation failed")
	}
	for range 2 {
		if err := database.Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	return providerbudget.Store{Pool: pool}, ctx
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func want(t *testing.T, err, expected error) {
	t.Helper()
	if !errors.Is(err, expected) {
		t.Fatalf("got %v, want %v", err, expected)
	}
}

func counts(t *testing.T, s providerbudget.Store, ctx context.Context) (int, int, int) {
	t.Helper()
	var runs, days, attempts int
	must(t, s.Pool.QueryRow(ctx, `SELECT (SELECT COALESCE(sum(used),0) FROM provider_budget_runs),(SELECT COALESCE(sum(used),0) FROM provider_budget_days),(SELECT count(*) FROM provider_attempts)`).Scan(&runs, &days, &attempts))
	return runs, days, attempts
}

func TestPostgresRunAndDayLimitsSurviveNewStores(t *testing.T) {
	s, ctx := isolatedStore(t)
	var utcDay time.Time
	must(t, s.Pool.QueryRow(ctx, `SELECT (clock_timestamp() AT TIME ZONE 'UTC')::date`).Scan(&utcDay))
	for i := range providerbudget.PerDay {
		// Replace the Go store every attempt, as after a process restart. Limits
		// are stored in PostgreSQL, not attached to a client or a local clock.
		fresh := providerbudget.Store{Pool: s.Pool}
		run, id := fmt.Sprintf("run-%d", i/providerbudget.PerRun), fmt.Sprintf("op-%d", i)
		// Model calls are only mixed in early: their worst-case charges would
		// reach the dollar limit before the attempt limit.
		operation := []string{"search", "fetch", "extract", "assess"}[i%4]
		if i >= providerbudget.PerRun*4 {
			operation = []string{"search", "fetch"}[i%2]
		}
		r, err := fresh.Reserve(ctx, run, id, operation, fixtureQuote(t, operation))
		must(t, err)
		if !r.Day.Equal(utcDay) {
			t.Fatal("reservation did not use database UTC day")
		}
		must(t, fresh.Dispatch(ctx, id, owner(t, fresh, ctx, id)))
		must(t, fresh.Finish(ctx, id, owner(t, fresh, ctx, id), "failed", nil))
		if i == providerbudget.PerRun-1 {
			_, err := fresh.Reserve(ctx, run, "run-exhausted", "search", fixtureQuote(t, "search"))
			want(t, err, providerbudget.ErrRunLimit)
			// Drop all application connections and reconnect to the same schema.
			// This exercises durable accounting beyond merely replacing a struct.
			cfg := s.Pool.Config()
			s.Pool.Close()
			reconnected, err := pgxpool.NewWithConfig(ctx, cfg)
			must(t, err)
			t.Cleanup(reconnected.Close)
			s.Pool = reconnected
			_, err = s.Reserve(ctx, run, "run-exhausted-after-reconnect", "search", fixtureQuote(t, "search"))
			want(t, err, providerbudget.ErrRunLimit)
		}
	}
	_, err := s.Reserve(ctx, "new-run", "day-exhausted", "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrDayLimit)
	runs, days, attempts := counts(t, s, ctx)
	if runs != providerbudget.PerDay || days != providerbudget.PerDay || attempts != providerbudget.PerDay {
		t.Fatalf("partial or excess charges: %d %d %d", runs, days, attempts)
	}
	var leaked bool
	must(t, s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provider_budget_runs WHERE id='new-run')`).Scan(&leaked))
	if leaked {
		t.Fatal("rejected reservation left a partial run")
	}
}

func TestConcurrentReservationsAndSingleUseDispatch(t *testing.T) {
	s, ctx := isolatedStore(t)
	type result struct {
		id  string
		err error
	}
	results := make(chan result, 16)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			id := fmt.Sprintf("op-%d", i)
			_, err := s.Reserve(ctx, "run", id, "extract", fixtureQuote(t, "extract"))
			results <- result{id, err}
		})
	}
	wg.Wait()
	close(results)
	winner := ""
	for r := range results {
		if r.err == nil {
			if winner != "" {
				t.Fatal("multiple unresolved reservations")
			}
			winner = r.id
		} else {
			want(t, r.err, providerbudget.ErrBusy)
		}
	}
	if winner == "" {
		t.Fatal("no reservation succeeded")
	}
	_, err := s.Reserve(ctx, "run", winner, "extract", fixtureQuote(t, "extract"))
	want(t, err, providerbudget.ErrDuplicate)
	must(t, s.Dispatch(ctx, winner, owner(t, s, ctx, winner)))
	want(t, s.Dispatch(ctx, winner, owner(t, s, ctx, winner)), providerbudget.ErrState)
	want(t, s.Cancel(ctx, winner, owner(t, s, ctx, winner)), providerbudget.ErrState)
	usage := &providerbudget.Usage{Prompt: 100, Completion: 20, Total: 120}
	must(t, s.Finish(ctx, winner, owner(t, s, ctx, winner), "succeeded", usage))
	must(t, s.Finish(ctx, winner, owner(t, s, ctx, winner), "succeeded", usage))
	want(t, s.Finish(ctx, winner, owner(t, s, ctx, winner), "failed", usage), providerbudget.ErrState)
	var prompt, completion, total int64
	must(t, s.Pool.QueryRow(ctx, `SELECT prompt_tokens,completion_tokens,total_tokens FROM provider_attempts WHERE id=$1`, winner).Scan(&prompt, &completion, &total))
	if prompt != 100 || completion != 20 || total != 120 {
		t.Fatal("reported usage changed")
	}
	runs, days, attempts := counts(t, s, ctx)
	if runs != 1 || days != 1 || attempts != 1 {
		t.Fatal("concurrent reservations overcharged")
	}
}

func TestCancellationAndUncertainDispatchAcrossRestart(t *testing.T) {
	s, ctx := isolatedStore(t)
	_, err := s.Reserve(ctx, "run", "cancel-before-send", "fetch", fixtureQuote(t, "fetch"))
	must(t, err)
	must(t, s.Cancel(ctx, "cancel-before-send", owner(t, s, ctx, "cancel-before-send")))
	must(t, s.Cancel(ctx, "cancel-before-send", owner(t, s, ctx, "cancel-before-send")))
	want(t, s.Dispatch(ctx, "cancel-before-send", owner(t, s, ctx, "cancel-before-send")), providerbudget.ErrState)
	_, err = s.Reserve(ctx, "run", "cancel-before-send", "fetch", fixtureQuote(t, "fetch"))
	want(t, err, providerbudget.ErrDuplicate)
	runs, days, attempts := counts(t, s, ctx)
	if runs != 0 || days != 0 || attempts != 1 {
		t.Fatal("cancellation did not refund exactly once")
	}
	_, err = s.Reserve(ctx, "run", "uncertain", "assess", fixtureQuote(t, "assess"))
	must(t, err)
	must(t, s.Dispatch(ctx, "uncertain", owner(t, s, ctx, "uncertain")))
	fresh := providerbudget.Store{Pool: s.Pool}
	_, err = fresh.Reserve(ctx, "new-run", "after-restart", "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrBusy)
	must(t, fresh.Finish(ctx, "uncertain", owner(t, fresh, ctx, "uncertain"), "unknown", nil))
	want(t, fresh.Cancel(ctx, "uncertain", owner(t, fresh, ctx, "uncertain")), providerbudget.ErrState)
	_, err = fresh.Reserve(ctx, "new-run", "after-unknown", "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrBusy)
	var unknownUsage bool
	must(t, s.Pool.QueryRow(ctx, `SELECT total_tokens IS NULL FROM provider_attempts WHERE id='uncertain'`).Scan(&unknownUsage))
	if !unknownUsage {
		t.Fatal("missing usage was represented as zero")
	}
	runs, days, attempts = counts(t, s, ctx)
	if runs != 1 || days != 1 || attempts != 2 {
		t.Fatal("uncertain dispatch was refunded")
	}
}

func TestCanceledContextAndMissingStorageFailClosed(t *testing.T) {
	s, ctx := isolatedStore(t)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err := s.Reserve(canceled, "run", "canceled", "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrUnavailable)
	want(t, err, context.Canceled)
	// Cancellation while waiting for another transaction must not mutate counters.
	tx, err := s.Pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `SELECT id FROM provider_budget_gate WHERE id=1 FOR UPDATE`)
	must(t, err)
	blocked, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	_, err = s.Reserve(blocked, "run", "blocked", "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrUnavailable)
	want(t, err, context.DeadlineExceeded)
	must(t, tx.Rollback(ctx))
	runs, days, attempts := counts(t, s, ctx)
	if runs != 0 || days != 0 || attempts != 0 {
		t.Fatal("cancellation left partial charges")
	}
	_, err = s.Pool.Exec(ctx, `DELETE FROM provider_budget_gate`)
	must(t, err)
	_, err = s.Reserve(ctx, "run", "missing-gate", "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrUnavailable)
}

func TestCancellationRefundsOriginalDay(t *testing.T) {
	s, ctx := isolatedStore(t)
	r, err := s.Reserve(ctx, "run", "old-day", "fetch", fixtureQuote(t, "fetch"))
	must(t, err)
	// Synthetic rollover fixture: move the reservation and its charge to yesterday.
	// Production obtains the day from PostgreSQL and exposes no clock override.
	old := r.Day.AddDate(0, 0, -1)
	_, err = s.Pool.Exec(ctx, `INSERT INTO provider_budget_days(day,used,usd_nanos) VALUES($1,1,(SELECT charged_nanos FROM provider_attempts WHERE id='old-day'))`, old)
	must(t, err)
	_, err = s.Pool.Exec(ctx, `UPDATE provider_attempts SET day=$1 WHERE id='old-day'`, old)
	must(t, err)
	_, err = s.Pool.Exec(ctx, `UPDATE provider_budget_days SET used=0,usd_nanos=0 WHERE day=$1`, r.Day)
	must(t, err)
	must(t, s.Cancel(ctx, "old-day", owner(t, s, ctx, "old-day")))
	var yesterday, today int
	must(t, s.Pool.QueryRow(ctx, `SELECT used FROM provider_budget_days WHERE day=$1`, old).Scan(&yesterday))
	must(t, s.Pool.QueryRow(ctx, `SELECT used FROM provider_budget_days WHERE day=$1`, r.Day).Scan(&today))
	if yesterday != 0 || today != 0 {
		t.Fatal("refund charged the wrong day")
	}
	_, err = s.Reserve(ctx, "run", "today", "fetch", fixtureQuote(t, "fetch"))
	must(t, err)
}

func TestConcurrentFinalBudgetSlot(t *testing.T) {
	for _, scope := range []string{"run", "day"} {
		t.Run(scope, func(t *testing.T) {
			s, ctx := isolatedStore(t)
			_, err := s.Pool.Exec(ctx, `INSERT INTO provider_budget_runs(id,used) VALUES('run',$1)`, map[string]int{"run": 31, "day": 0}[scope])
			must(t, err)
			_, err = s.Pool.Exec(ctx, `INSERT INTO provider_budget_days(day,used) VALUES((clock_timestamp() AT TIME ZONE 'UTC')::date,$1)`, map[string]int{"run": 31, "day": providerbudget.PerDay - 1}[scope])
			must(t, err)
			results := make(chan error, 16)
			var wg sync.WaitGroup
			for i := range 16 {
				q := fixtureQuote(t, "search")
				wg.Go(func() {
					id := fmt.Sprintf("last-%d", i)
					r, err := s.Reserve(ctx, "run", id, "search", q)
					if err == nil {
						err = s.Dispatch(ctx, id, r.Owner)
						if err == nil {
							err = s.Finish(ctx, id, r.Owner, "succeeded", nil)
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
				limit := providerbudget.ErrRunLimit
				if scope == "day" {
					limit = providerbudget.ErrDayLimit
				}
				if !errors.Is(err, providerbudget.ErrBusy) {
					want(t, err, limit)
				}
			}
			if winners != 1 {
				t.Fatalf("final slot had %d winners", winners)
			}
			limit := map[string]error{"run": providerbudget.ErrRunLimit, "day": providerbudget.ErrDayLimit}[scope]
			_, err = s.Reserve(ctx, "run", "after-final", "search", fixtureQuote(t, "search"))
			want(t, err, limit)
		})
	}
}

func owner(t *testing.T, s providerbudget.Store, ctx context.Context, id string) string {
	t.Helper()
	var token string
	must(t, s.Pool.QueryRow(ctx, `SELECT owner_token FROM provider_attempts WHERE id=$1`, id).Scan(&token))
	return token
}

func fixtureQuote(t *testing.T, operation string) providerbudget.Quote {
	t.Helper()
	now := time.Now().UTC().Add(-time.Minute)
	book := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: now, ValidUntil: now.Add(time.Hour)}
	model := ""
	var input, output int64
	if operation == "extract" || operation == "assess" || operation == "translate" || operation == "write" {
		model = "deepseek-flash"
		input = 1000
		output = 4096
	}
	q, err := book.Quote(operation, model, input, output)
	if operation == "publish" {
		return providerbudget.Quote{}
	}
	must(t, err)
	return q
}

// ADR 0058: the database admits the write operation, and Today reports the
// committed day usage optional stages yield to.
func TestWriteReservationsAndTodayUsage(t *testing.T) {
	s, ctx := isolatedStore(t)
	if usage, err := s.Today(ctx); err != nil || usage != (providerbudget.DayUsage{}) {
		t.Fatal("empty day", usage, err)
	}
	r, err := s.Reserve(ctx, "body-run", "body-op", "write", fixtureQuote(t, "write"))
	must(t, err)
	usage, err := s.Today(ctx)
	if err != nil || usage.Attempts != 1 || usage.USDNanos != 5_215_200 {
		t.Fatal("reserved write", usage, err)
	}
	must(t, s.Cancel(ctx, r.ID, r.Owner))
	if usage, err := s.Today(ctx); err != nil || usage.USDNanos != 0 {
		t.Fatal("cancelled write still charged", usage, err)
	}
}
