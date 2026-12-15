package translationrun

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationstorage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type closedGenerator struct{ t *testing.T }

func (g closedGenerator) Enabled() bool { return false }

func (g closedGenerator) GenerateClaimed(context.Context, translation.Request, func(context.Context, providerbudget.Reservation) error) (translation.Generated, error) {
	g.t.Fatal("generator called while the provider gate is closed")
	return translation.Generated{}, nil
}

func roundFixture(t *testing.T) (Round, context.Context, *[]string) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated translation round tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	t.Cleanup(admin.Close)
	var value [8]byte
	_, _ = rand.Read(value[:])
	name := "translationrun_" + hex.EncodeToString(value[:])
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE")
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var runs []string
	return Round{Pool: pool, Store: translationstorage.New(pool), Now: time.Now,
		NewGenerator: func(runID string) Generator { runs = append(runs, runID); return closedGenerator{t} }}, ctx, &runs
}

// publish saves synthetic candidates and marks them published directly; the
// round only reads publication state, it never publishes.
func publish(t *testing.T, r Round, ctx context.Context, from, to int) {
	t.Helper()
	source, err := sources.Find("infoq")
	if err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: r.Pool}
	if err := store.AdmitSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	var items []articles.Candidate
	for i := from; i <= to; i++ {
		id := "p" + strconv.Itoa(i)
		items = append(items, articles.Candidate{ExternalID: id, URL: "https://www.infoq.com/news/synthetic-" + id + "/",
			Title: "Synthetic published " + id + ".", Summary: "Synthetic summary.", Language: "en"})
	}
	if _, err := store.Save(ctx, source.ID, items, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Pool.Exec(ctx, `UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary), evidence_status='passed', withheld_reason=''
		WHERE publication_status='withheld'`); err != nil {
		t.Fatal(err)
	}
}

func cursor(t *testing.T, r Round, ctx context.Context) translationstorage.ReconciliationCursor {
	t.Helper()
	var c translationstorage.ReconciliationCursor
	if err := r.Pool.QueryRow(ctx, `SELECT after_id, through_id FROM worker_cursors WHERE name=$1`, cursorName).Scan(&c.AfterID, &c.ThroughID); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRoundPersistsTheCursorAndSweepsOnlyNewArticles(t *testing.T) {
	r, ctx, runs := roundFixture(t)
	publish(t, r, ctx, 1, 3)
	first, err := r.RunRound(ctx)
	if err != nil || first.Reconciled != 3 || !first.ReconcileDone || !first.ConsumeSkipped || first.Claimed != 0 {
		t.Fatalf("%+v %v", first, err)
	}
	if c := cursor(t, r, ctx); c.AfterID != c.ThroughID || c.AfterID == 0 {
		t.Fatalf("finished sweep not persisted: %+v", c)
	}
	again, err := r.RunRound(ctx)
	if err != nil || again.Reconciled != 0 || !again.ReconcileDone {
		t.Fatalf("finished range swept again: %+v %v", again, err)
	}
	publish(t, r, ctx, 4, 5)
	later, err := r.RunRound(ctx)
	if err != nil || later.Reconciled != 2 || !later.ReconcileDone {
		t.Fatalf("new articles not swept: %+v %v", later, err)
	}
	if len(*runs) != 3 || !strings.HasPrefix((*runs)[0], "translate-") || len((*runs)[0]) > 64 {
		t.Fatalf("unexpected run IDs %v", *runs)
	}
}

func TestRoundResumesAnInterruptedSweepFromTheDatabase(t *testing.T) {
	r, ctx, _ := roundFixture(t)
	publish(t, r, ctx, 1, ReconcileBatch+5)
	first, err := r.RunRound(ctx)
	if err != nil || first.Reconciled != ReconcileBatch || first.ReconcileDone {
		t.Fatalf("%+v %v", first, err)
	}
	// A new round value (as after a restart) resumes from the stored cursor.
	restarted := Round{Pool: r.Pool, Store: translationstorage.New(r.Pool), Now: time.Now, NewGenerator: r.NewGenerator}
	second, err := restarted.RunRound(ctx)
	if err != nil || second.Reconciled != 5 || !second.ReconcileDone {
		t.Fatalf("%+v %v", second, err)
	}
}

// Rights or admission changes can make older published articles eligible, so
// a finished sweep restarts from zero once it is FullSweepInterval old.
func TestRoundRestartsAFullSweepAfterTheInterval(t *testing.T) {
	r, ctx, _ := roundFixture(t)
	publish(t, r, ctx, 1, 4)
	if first, err := r.RunRound(ctx); err != nil || first.Reconciled != 4 || !first.ReconcileDone {
		t.Fatalf("%+v %v", first, err)
	}
	if quiet, err := r.RunRound(ctx); err != nil || quiet.Reconciled != 0 {
		t.Fatalf("fresh sweep repeated: %+v %v", quiet, err)
	}
	if _, err := r.Pool.Exec(ctx, `UPDATE worker_cursors SET sweep_started_at = clock_timestamp() - interval '25 hours'`); err != nil {
		t.Fatal(err)
	}
	full, err := r.RunRound(ctx)
	if err != nil || full.Reconciled != 4 || !full.ReconcileDone {
		t.Fatalf("stale sweep not restarted: %+v %v", full, err)
	}
	var fresh bool
	if err := r.Pool.QueryRow(ctx, `SELECT sweep_started_at > clock_timestamp() - interval '1 minute' FROM worker_cursors`).Scan(&fresh); err != nil || !fresh {
		t.Fatal("restarted sweep did not reset its start time", err)
	}
}
