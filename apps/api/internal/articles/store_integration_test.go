package articles_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isolatedDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run isolated PostgreSQL behavior tests")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid integration database configuration")
	}
	name := "acelera_test_" + hex.EncodeToString(randomBytes(t, 8))
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		admin.Close()
		t.Fatal("integration test schema could not be created")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid integration database configuration")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("integration pool could not be created")
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := admin.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error("integration schema cleanup failed")
		}
		admin.Close()
	})
	return pool
}

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	value := make([]byte, n)
	if _, err := rand.Read(value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestPostgresCollectionAndPublicationBoundary(t *testing.T) {
	pool := isolatedDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for range 2 {
		if err := database.Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	store := articles.Store{Pool: pool}
	source, _ := sources.Find("infoq")
	if err := store.AdmitSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	fixture := articles.Candidate{ExternalID: "synthetic-fixture-1", URL: "https://www.infoq.com/news/synthetic-fixture-1/", Title: "Synthetic integration fixture", Summary: "Synthetic discovery metadata, not real news.", Language: "en"}
	counts, err := store.Save(ctx, source.ID, []articles.Candidate{fixture}, now, 0, 0)
	if err != nil || counts.Inserted != 1 {
		t.Fatalf("first save: %+v %v", counts, err)
	}
	counts, err = store.Save(ctx, source.ID, []articles.Candidate{fixture}, now.Add(time.Second), 0, 0)
	if err != nil || counts.Inserted != 0 || counts.Unchanged != 1 {
		t.Fatalf("repeat save: %+v %v", counts, err)
	}
	items, err := store.ListPublished(ctx, 10, 0)
	if err != nil || len(items) != 0 {
		t.Fatalf("withheld content leaked: %d %v", len(items), err)
	}
	var published *time.Time
	var languageEvidence string
	if err := pool.QueryRow(ctx, `SELECT published_at,language_evidence FROM articles WHERE source_entry_id=$1`, fixture.ExternalID).Scan(&published, &languageEvidence); err != nil {
		t.Fatal("stored provenance unavailable")
	}
	if published != nil || languageEvidence != "source_default" {
		t.Fatal("unknown date or inferred language was misrepresented")
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary)`); err == nil {
		t.Fatal("database allowed unchecked publication")
	}
	// Only isolated synthetic fixtures bypass the pending production evidence policy.
	if _, err := pool.Exec(ctx, `UPDATE articles SET evidence_status='passed',publication_status='published',display_summary=COALESCE(display_summary,summary),withheld_reason=''`); err != nil {
		t.Fatal("synthetic publication setup failed")
	}
	items, err = store.ListPublished(ctx, 10, 0)
	if err != nil || len(items) != 1 || items[0].SourceName != "InfoQ" {
		t.Fatalf("published query: %d %v", len(items), err)
	}
	if next, err := store.ListPublished(ctx, 10, items[0].ID); err != nil || len(next) != 0 {
		t.Fatal("cursor included its own boundary row")
	}
	fixture.Title = "Synthetic corrected fixture"
	counts, err = store.Save(ctx, source.ID, []articles.Candidate{fixture}, now.Add(2*time.Second), 0, 0)
	if err != nil || counts.Updated != 1 {
		t.Fatalf("update save: %+v %v", counts, err)
	}
	items, err = store.ListPublished(ctx, 10, 0)
	if err != nil || len(items) != 0 {
		t.Fatal("changed content kept its old evidence approval")
	}
	var version int
	if err := pool.QueryRow(ctx, `SELECT content_version FROM articles WHERE source_entry_id=$1`, fixture.ExternalID).Scan(&version); err != nil || version != 2 {
		t.Fatal("content version did not advance")
	}
	second := fixture
	second.ExternalID = "synthetic-fixture-2"
	second.URL = "https://www.infoq.com/news/synthetic-fixture-2/"
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{second}, now, 0, 0); err != nil {
		t.Fatal(err)
	}
	collision := fixture
	collision.URL = second.URL
	counts, err = store.Save(ctx, source.ID, []articles.Candidate{collision}, now, 0, 0)
	if err != nil || counts.Rejected != 1 {
		t.Fatal("ambiguous source identity was merged")
	}
	if err := store.RecordFailure(ctx, source.ID, now); err != nil {
		t.Fatal(err)
	}
	var failures int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM collection_runs WHERE status='failed' AND failure_code='fetch_failed'`).Scan(&failures); err != nil || failures != 1 {
		t.Fatal("failure history missing")
	}
	invalid := fixture
	invalid.ExternalID = "synthetic-rollback"
	invalid.URL = "https://www.infoq.com/news/synthetic-rollback/"
	invalid.Summary = strings.Repeat("x", 1001)
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{invalid}, now, 0, 0); err == nil {
		t.Fatal("invalid persistence unexpectedly succeeded")
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM articles`).Scan(&count); err != nil || count != 2 {
		t.Fatal("failed transaction left partial article records")
	}
	if _, err := pool.Exec(ctx, `UPDATE schema_migrations SET checksum=decode('00','hex')`); err != nil {
		t.Fatal("checksum fixture setup failed")
	}
	if err := database.Migrate(ctx, pool); err == nil {
		t.Fatal("modified applied migration was accepted")
	}
}

func TestConcurrentCollectionIsIdempotent(t *testing.T) {
	pool := isolatedDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: pool}
	source, _ := sources.Find("infoq")
	if err := store.AdmitSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	fixture := articles.Candidate{ExternalID: "synthetic-concurrent", URL: "https://www.infoq.com/news/synthetic-concurrent/", Title: "Synthetic concurrent fixture", Language: "en"}
	type result struct {
		counts articles.Counts
		err    error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			counts, err := store.Save(ctx, source.ID, []articles.Candidate{fixture}, time.Now().UTC(), 0, 0)
			results <- result{counts, err}
		}()
	}
	inserted, unchanged := 0, 0
	for range 2 {
		result := <-results
		if result.err != nil {
			t.Fatal(result.err)
		}
		inserted += result.counts.Inserted
		unchanged += result.counts.Unchanged
	}
	if inserted != 1 || unchanged != 1 {
		t.Fatalf("inserted=%d unchanged=%d", inserted, unchanged)
	}
}
