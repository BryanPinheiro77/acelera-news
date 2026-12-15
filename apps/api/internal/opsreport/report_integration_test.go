package opsreport

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReportReadsOnlyBoundedOperationalAggregates(t *testing.T) {
	ctx, pool, readOnly := reportFixture(t)
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	const seed = `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope)
		VALUES('synthetic-secret-source','Synthetic secret name','https://fixture.invalid/feed','https://fixture.invalid','https://fixture.invalid/rights','metadata_and_summary');
		INSERT INTO articles(source_id,source_entry_id,original_url,title,summary,author,original_language,
			collected_at,last_seen_at,content_hash,publication_status,evidence_status,withheld_reason)
		VALUES('synthetic-secret-source','synthetic-secret-entry','https://fixture.invalid/secret','Synthetic secret title',
			'Synthetic secret summary','','en',now(),now(),decode(repeat('01',32),'hex'),'withheld','not_checked','synthetic');
		INSERT INTO collection_runs(source_id,started_at,status,fetched,rejected)
		VALUES('synthetic-secret-source',now(),'completed',4,1),('synthetic-secret-source',now(),'failed',0,0),
			('synthetic-secret-source',now()-interval '2 hours','completed',99,0);
		INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language)
		SELECT id,content_version,content_hash,original_language,'title_summary','pt-BR' FROM articles;
		INSERT INTO translation_jobs(translation_id) SELECT id FROM translations;
		INSERT INTO translation_attempts(translation_id,request_id)
		SELECT id,'synthetic-secret-translation' FROM translations;
		INSERT INTO translation_results(attempt_id,outcome,reason)
		SELECT id,'failed','uncertain_execution' FROM translation_attempts;`
	if _, err := pool.Exec(ctx, seed); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := pool.QueryRow(ctx, "SELECT id FROM articles").Scan(&id); err != nil {
		t.Fatal(err)
	}
	versions := verificationhistory.Versions{ExtractionPrompt: "synthetic", AssessmentPrompt: "synthetic", Model: "synthetic"}
	history := verificationhistory.Store{Pool: pool}
	for _, operation := range []string{"synthetic-secret-assessed", "synthetic-secret-incomplete"} {
		if _, err := history.Begin(ctx, operation, id, versions); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := history.RecordFailure(ctx, "synthetic-secret-assessed", "budget_exhausted"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),evidence_status='passed',withheld_reason=''`); err != nil {
		t.Fatal(err)
	}

	ledger := providerbudget.Store{Pool: pool}
	now := time.Now()
	prices := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: now.Add(-time.Minute), ValidUntil: now.Add(time.Hour)}
	quote, err := prices.Quote("translate", "deepseek-flash", 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	const run = "synthetic-secret-run"
	for _, tt := range []struct {
		id    string
		usage *providerbudget.Usage
	}{
		{"synthetic-secret-known", &providerbudget.Usage{Prompt: 2, Completion: 3, Total: 5}},
		{"synthetic-secret-unknown", nil},
	} {
		attempt, err := ledger.Reserve(ctx, run, tt.id, "translate", quote)
		if err != nil {
			t.Fatal(err)
		}
		if err := ledger.Dispatch(ctx, attempt.ID, attempt.Owner); err != nil {
			t.Fatal(err)
		}
		outcome := "succeeded"
		if tt.usage == nil {
			outcome = "unknown"
		}
		if err := ledger.Finish(ctx, attempt.ID, attempt.Owner, outcome, tt.usage); err != nil {
			t.Fatal(err)
		}
	}

	report, err := Read(ctx, readOnly, 1, run)
	if err != nil {
		t.Fatal(err)
	}
	if report.From.Location() != time.UTC || report.To.Sub(report.From) != time.Hour ||
		report.Collection["completed_runs"] != 1 || report.Collection["failed_runs"] != 1 || report.Collection["fetched_candidates"] != 4 ||
		report.Verification["captured"] != 2 || report.Verification["failed"] != 1 || report.Verification["budget_denied"] != 1 || report.Verification["incomplete"] != 1 ||
		report.Publication["other_state_changes"] != 1 || report.Translation["intents_recorded"] != 1 || report.Translation["uncertain"] != 1 {
		t.Fatalf("unexpected cohorts: %+v", report)
	}
	if len(report.Provider) != 1 || report.Provider[0].Operation != "translate" ||
		report.Provider[0].ReportedTokens == nil || *report.Provider[0].ReportedTokens != "5" || report.Provider[0].WithoutReportedUsage != 1 ||
		report.Provider[0].PossiblySent != 1 || report.Provider[0].EstimatedUSDNanos != "154200" {
		t.Fatalf("unexpected usage or charge: %+v", report.Provider)
	}
	if report.Allowances.Run == nil || report.Allowances.Run.UsedAttempts != 2 ||
		report.Allowances.Run.RemainingAttempts != providerbudget.PerRun-2 ||
		report.Allowances.Experiment.EstimatedUsedUSDNanos != 154200 ||
		report.Allowances.Experiment.RemainingUSDNanos != providerbudget.ExperimentUSDNanos-154200 {
		t.Fatalf("unexpected allowances: %+v", report.Allowances)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(encoded)), "secret") {
		t.Fatal("report serialized fixture content or identity")
	}
	if _, err := Read(ctx, readOnly, 1, "synthetic-missing"); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("unknown run did not return a controlled error: %v", err)
	}

	// Expiry can be observed without the report canceling recovered claims.
	if _, err := pool.Exec(ctx, `UPDATE provider_attempts SET recover_after=clock_timestamp()-interval '1 second' WHERE state='unknown'`); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(ctx, readOnly, 1, run); err != nil {
		t.Fatal(err)
	}
	var unknown int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM provider_attempts WHERE state='unknown'").Scan(&unknown); err != nil || unknown != 1 {
		t.Fatalf("report recovered an expired provider attempt: unknown=%d, err=%v", unknown, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE provider_budget_runs SET used=$2 WHERE id=$1`, run, providerbudget.PerRun); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Reserve(ctx, run, "synthetic-secret-refused", "translate", quote); !errors.Is(err, providerbudget.ErrRunLimit) {
		t.Fatalf("fixture did not exercise budget denial: %v", err)
	}
	if text := logs.String(); strings.Contains(text, "secret") ||
		!strings.Contains(text, `"outcome":"budget_denied"`) || !strings.Contains(text, `"outcome":"uncertain"`) {
		t.Fatal("provider operation logs omitted controlled outcomes or leaked identity")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	expired, stop := context.WithDeadline(ctx, time.Now().Add(-time.Second))
	defer stop()
	for _, test := range []struct {
		ctx  context.Context
		err  error
		want string
	}{
		{canceled, context.Canceled, "canceled"},
		{expired, context.DeadlineExceeded, "timeout"},
	} {
		logs.Reset()
		if _, err := ledger.Reserve(test.ctx, run, "synthetic-secret-refused", "translate", quote); !errors.Is(err, test.err) {
			t.Fatalf("reservation lost context cause: %v", err)
		}
		if err := ledger.Finish(test.ctx, "synthetic-secret-known", "synthetic-secret-owner", "unknown", nil); !errors.Is(err, test.err) {
			t.Fatalf("completion lost context cause: %v", err)
		}
		for _, stage := range []string{"provider_reserve", "provider_finish"} {
			if !strings.Contains(logs.String(), `"stage":"`+stage+`","outcome":"`+test.want+`"`) {
				t.Fatalf("%s did not emit %s", stage, test.want)
			}
		}
	}

}

func TestReportRejectsInvalidInputBeforeDatabaseAccess(t *testing.T) {
	for _, test := range []struct {
		hours int
		run   string
		want  error
	}{
		{0, "", ErrWindow},
		{MaxHours + 1, "", ErrWindow},
		{1, "https://fixture.invalid/secret", ErrRun},
		{1, "", ErrUnavailable},
	} {
		if report, err := Read(context.Background(), nil, test.hours, test.run); !errors.Is(err, test.want) || !report.To.IsZero() {
			t.Fatal(report, err)
		}
	}
}

func reportFixture(t *testing.T) (context.Context, *pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated PostgreSQL report tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid report test database configuration")
	}
	t.Cleanup(admin.Close)
	schema := strings.ToLower("pipeline_report_" + rand.Text())
	name := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		t.Fatal("could not create test report schema")
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Error("could not drop report test schema")
		}
	})
	newPool := func(readOnly bool) *pgxpool.Pool {
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			t.Fatal("invalid report test pool configuration")
		}
		cfg.ConnConfig.RuntimeParams["search_path"] = schema
		if readOnly {
			cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
		}
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal("could not create report test pool")
		}
		t.Cleanup(pool.Close)
		return pool
	}
	pool := newPool(false)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return ctx, pool, newPool(true)
}
