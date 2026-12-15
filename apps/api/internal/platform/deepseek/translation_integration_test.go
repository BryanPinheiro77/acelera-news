package deepseek

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func translationLedger(t *testing.T) (providerbudget.Store, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated translation transport/accounting tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid integration database configuration")
	}
	t.Cleanup(admin.Close)
	name := "translation_adapter_" + strings.ToLower(rand.Text())
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal("schema creation failed")
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error("schema cleanup failed")
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid integration configuration")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("schema pool creation failed")
	}
	t.Cleanup(pool.Close)
	for range 2 {
		if err := database.Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	return providerbudget.Store{Pool: pool}, ctx
}

// This fixture exercises the executor boundary with real provider accounting.
// Actual translation repository admission/completion is independently covered by
// translationstorage's synthetic PostgreSQL tests; no production rights are added.
type adapterWork struct {
	request translation.Request
	outcome translation.Outcome
}

func (w *adapterWork) PrepareGeneration(context.Context, string, readinglanguage.TranslationKey) (translation.Work, error) {
	return translation.Work{Request: w.request, Created: true}, nil
}
func (w *adapterWork) FinishGeneration(_ context.Context, _ string, o translation.Outcome) (translation.Saved, error) {
	w.outcome = o
	return translation.Saved{Status: o.Status, Reason: o.Reason}, nil
}

func TestTranslationExecutorWithPostgresBudgetAndLocalTLS(t *testing.T) {
	for _, scenario := range []string{"ready", "invalid_output", "missing_usage", "transport", "accounting", "dollar_refusal", "expired_prices"} {
		t.Run(scenario, func(t *testing.T) {
			ledger, ctx := translationLedger(t)
			r := translationInput()
			var calls atomic.Int32
			c := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				content := translatedWire(t, r)
				if scenario == "invalid_output" {
					content = `{"publish":true}`
				}
				data := translationEnvelope(content)
				if scenario == "missing_usage" {
					delete(data, "usage")
				}
				_ = json.NewEncoder(w).Encode(data)
			})
			c.budget = ledger
			if scenario == "transport" {
				c.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("synthetic ambiguous transport") })
			}
			if scenario == "accounting" {
				if _, err := ledger.Pool.Exec(ctx, `CREATE FUNCTION synthetic_no_accounting() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'synthetic accounting failure'; END; $$ LANGUAGE plpgsql;
    CREATE TRIGGER synthetic_no_accounting BEFORE UPDATE ON provider_attempts FOR EACH ROW WHEN (NEW.state IN ('succeeded','failed','unknown')) EXECUTE FUNCTION synthetic_no_accounting()`); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "dollar_refusal" {
				// The monthly limit binds every run; the experiment allowance only
				// binds qualification runs (ADR 0043).
				if _, err := ledger.Pool.Exec(ctx, `INSERT INTO provider_budget_months(month,usd_nanos)
					VALUES(date_trunc('month', clock_timestamp() AT TIME ZONE 'UTC')::date,$1)
					ON CONFLICT (month) DO UPDATE SET usd_nanos=EXCLUDED.usd_nanos`, providerbudget.MonthUSDNanos); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "expired_prices" {
				c.prices = &providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: time.Now().Add(-2 * time.Hour), ValidUntil: time.Now().Add(-time.Hour)}
			}
			work := &adapterWork{request: r}
			result, err := translation.Execute(ctx, work, c, r.RequestID, r.Key)
			if scenario == "dollar_refusal" || scenario == "expired_prices" {
				if err == nil || work.outcome.Reason != "budget_denied" || calls.Load() != 0 {
					t.Fatal("budget denial reached provider", result, err)
				}
				var count int
				if err := ledger.Pool.QueryRow(ctx, `SELECT count(*) FROM provider_attempts`).Scan(&count); err != nil || count != 0 {
					t.Fatal("refusal retained an attempt", err)
				}
				return
			}
			id, _ := TranslationOperationID(r.RequestID)
			var state, operation string
			var reserved, charged int64
			var total *int64
			if err := ledger.Pool.QueryRow(ctx, `SELECT state,operation,reserved_nanos,charged_nanos,total_tokens FROM provider_attempts WHERE id=$1`, id).Scan(&state, &operation, &reserved, &charged, &total); err != nil {
				t.Fatal(err)
			}
			if operation != "translate" {
				t.Fatal("translation disguised as another operation")
			}
			switch scenario {
			case "ready":
				if err != nil || result.Saved.Status != "ready" || work.outcome.Text == nil {
					t.Fatal("translation not ready", result, err)
				}
			case "invalid_output":
				if err == nil || work.outcome.Reason != "invalid_output" {
					t.Fatal("invalid output accepted", err)
				}
			case "transport", "accounting":
				if err == nil || work.outcome.Reason != "uncertain_execution" {
					t.Fatal("uncertainty erased", err)
				}
			}
			if scenario == "transport" && state != "unknown" || scenario == "accounting" && state != "dispatched" {
				t.Fatal("uncertain provider state erased", state)
			}
			if scenario == "missing_usage" || scenario == "transport" || scenario == "accounting" {
				if total != nil || charged != reserved {
					t.Fatal("unknown usage released reservation", state, charged, reserved)
				}
			} else if state != "succeeded" || total == nil || *total != 120 || charged != 54_000 || charged >= reserved {
				t.Fatal("completed exchange usage lost", state, charged, reserved)
			}
			before := calls.Load()
			_, duplicateErr := c.Generate(ctx, r)
			if duplicateErr == nil || calls.Load() != before {
				t.Fatal("same domain attempt dispatched twice")
			}
			var count int
			if err := ledger.Pool.QueryRow(ctx, `SELECT count(*) FROM provider_attempts`).Scan(&count); err != nil || count != 1 {
				t.Fatal("duplicate changed ledger", err)
			}
		})
	}
}

func TestClaimedTranslationDispatchRefusalNeverReachesTransport(t *testing.T) {
	ledger, ctx := translationLedger(t)
	request := translationInput()
	var calls atomic.Int32
	client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(translationEnvelope(translatedWire(t, request)))
	})
	client.budget = ledger
	if _, err := client.GenerateClaimed(ctx, request, nil); err == nil {
		t.Fatal("missing executor authorization was accepted")
	}
	// This simulates a refusal from the executor after a real reservation.
	authorizations := 0
	result, err := client.GenerateClaimed(ctx, request, func(_ context.Context, r providerbudget.Reservation) error {
		authorizations++
		checkID, err := TranslationOperationID(request.RequestID)
		if err != nil || r.ID != checkID || r.Operation != "translate" {
			t.Fatal("adapter authorized a different operation", r, err)
		}
		return providerbudget.ErrState
	})
	var failure *translation.Failure
	if !errors.As(err, &failure) || failure.Reason != "uncertain_execution" || authorizations != 1 || calls.Load() != 0 || result.Body != nil {
		t.Fatal("refused dispatch reached transport or exposed a completion", err)
	}
	id, err := TranslationOperationID(request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	var state string
	if err := ledger.Pool.QueryRow(ctx, `SELECT state FROM provider_attempts WHERE id=$1`, id).Scan(&state); err != nil || state != "reserved" {
		t.Fatal("dispatch refusal did not preserve the reservation", state, err)
	}
}
