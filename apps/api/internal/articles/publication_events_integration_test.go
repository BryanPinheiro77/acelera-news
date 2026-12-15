package articles_test

import (
	"context"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

func TestCorrectionAuditAndContentInvalidationAreAtomic(t *testing.T) {
	pool := isolatedDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	source, err := sources.Find("infoq")
	if err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: pool}
	if err := store.AdmitSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	c := articles.Candidate{ExternalID: "synthetic-audit", URL: "https://www.infoq.com/news/synthetic-audit/", Title: "Synthetic initial metadata.", Language: "en"}
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{c}, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	// Raw visibility writes occur only in isolated synthetic fixture setup; real
	// application publication still requires a separately approved backend policy.
	if _, err := pool.Exec(ctx, `UPDATE articles SET evidence_status='passed',publication_status='published',display_summary=COALESCE(display_summary,summary),withheld_reason=''`); err != nil {
		t.Fatal(err)
	}
	c.Title = "Synthetic corrected metadata."
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{c}, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	var from, to int
	var before, after string
	if err := pool.QueryRow(ctx, `SELECT from_version,to_version,from_status,to_status FROM publication_events WHERE kind='content_changed'`).Scan(&from, &to, &before, &after); err != nil {
		t.Fatal(err)
	}
	if from != 1 || to != 2 || before != "published" || after != "withheld" {
		t.Fatal("correction lacks its visibility audit")
	}
	for _, query := range []string{`UPDATE publication_events SET reason=reason`, `DELETE FROM publication_events`, `TRUNCATE publication_events`} {
		if _, err := pool.Exec(ctx, query); err == nil {
			t.Fatal("publication audit mutation allowed")
		}
	}
	_, err = pool.Exec(ctx, `CREATE FUNCTION reject_article_audit_fixture() RETURNS trigger AS $$
        BEGIN RAISE EXCEPTION 'synthetic audit rejection'; END; $$ LANGUAGE plpgsql;
        CREATE TRIGGER reject_article_audit_fixture BEFORE INSERT ON publication_events
        FOR EACH ROW EXECUTE FUNCTION reject_article_audit_fixture();`)
	if err != nil {
		t.Fatal(err)
	}
	c.Title = "Synthetic correction that cannot commit."
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{c}, time.Now().UTC(), 0, 0); err == nil {
		t.Fatal("correction committed without its audit event")
	}
	var version int
	var title string
	if err := pool.QueryRow(ctx, `SELECT content_version,title FROM articles`).Scan(&version, &title); err != nil {
		t.Fatal(err)
	}
	if version != 2 || title != "Synthetic corrected metadata." {
		t.Fatal("audit failure left partial article changes")
	}
}

// ADR 0042: readers see display_summary only. It is required to publish, fixed
// for a content version, cleared by a content change, and the public feed and
// reader never return the unverified remainder.
func TestDisplaySummaryIsFixedPerVersionAndServedAlone(t *testing.T) {
	pool := isolatedDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	source, err := sources.Find("infoq")
	if err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: pool}
	if err := store.AdmitSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	c := articles.Candidate{ExternalID: "synthetic-partial", URL: "https://www.infoq.com/news/synthetic-partial/",
		Title: "Synthetic release ships.", Summary: "Verified sentence. Unverified sentence.", Language: "en"}
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{c}, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET evidence_status='passed',publication_status='published',withheld_reason=''`); err == nil {
		t.Fatal("published without a displayed summary")
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET evidence_status='passed',publication_status='published',display_summary='Verified sentence.',withheld_reason='partial_summary'`); err != nil {
		t.Fatal(err)
	}
	items, err := store.ListPublished(ctx, 10, 0)
	if err != nil || len(items) != 1 || items[0].Summary != "Verified sentence." || !items[0].PartialSummary {
		t.Fatalf("feed served %+v err=%v", items, err)
	}
	reading, err := store.ReadPublished(ctx, items[0].ID)
	if err != nil || reading.Summary != "Verified sentence." || !reading.PartialSummary {
		t.Fatalf("reader served %+v err=%v", reading.Article, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET display_summary='Verified sentence. Unverified sentence.'`); err == nil {
		t.Fatal("displayed summary changed within a content version")
	}
	c.Summary = "Corrected sentence."
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{c}, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	var display *string
	var status string
	if err := pool.QueryRow(ctx, `SELECT display_summary,publication_status FROM articles`).Scan(&display, &status); err != nil {
		t.Fatal(err)
	}
	if display != nil || status != "withheld" {
		t.Fatalf("content change kept display=%v status=%s", display, status)
	}
}
