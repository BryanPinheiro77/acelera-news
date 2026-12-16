package articles_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/kev"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5/pgxpool"
)

func kevFixture(t *testing.T) (articles.Store, *pgxpool.Pool, articles.KEVCatalog, time.Time) {
	t.Helper()
	pool := isolatedDatabase(t)
	ctx := context.Background()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: pool}
	if err := store.AdmitSource(ctx, sources.Source{ID: sources.KEVSourceID, Name: "Synthetic KEV fixture", FeedURL: sources.KEVFeedURL, WebsiteURL: sources.KEVWebsiteURL, PermissionURL: sources.KEVPermissionURL}); err != nil {
		t.Fatal(err)
	}
	if _, err := sources.Find(sources.KEVSourceID); err != nil {
		t.Fatal("KEV must be admitted as a primary source")
	}
	at := time.Now().UTC().Truncate(time.Second)
	released := at.Add(-3 * time.Hour)
	first := articles.KEVRecord{CVEID: "CVE-2026-99990001", Vendor: "Fictional vendor", Product: "Synthetic product", Name: "Synthetic vulnerability", DateAdded: released.Add(-24 * time.Hour).Format(time.DateOnly), Description: "Synthetic source description.", RequiredAction: "Synthetic remediation.", DueDate: at.AddDate(0, 0, 14).Format(time.DateOnly), RansomwareUse: "Unknown", Notes: "Synthetic reference https://example.com/remediation"}
	second := first
	second.CVEID = "CVE-2026-99990002"
	c := articles.KEVCatalog{Version: "synthetic-v1", Released: released.Format(time.RFC3339), Count: 2, Records: []articles.KEVRecord{first, second}}
	// Exercise the real decoder before the persistence boundary.
	body, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	c, err = kev.Parse(body, at)
	if err != nil {
		t.Fatal(err)
	}
	return store, pool, c, at
}

func TestKEVCatalogIdentityRevisionsRemovalAndReappearance(t *testing.T) {
	store, pool, c, at := kevFixture(t)
	ctx := context.Background()
	validators := articles.KEVValidators{ETag: `"synthetic-v1"`}
	save := func(want articles.Counts) {
		t.Helper()
		got, err := store.SaveKEVCatalog(ctx, c, validators, at)
		if err != nil || got != want {
			t.Fatalf("counts=%+v want=%+v err=%v", got, want, err)
		}
		at = at.Add(time.Second)
	}
	save(articles.Counts{Inserted: 2})
	save(articles.Counts{Unchanged: 2})
	var count, urls int
	if err := pool.QueryRow(ctx, `SELECT count(*),count(DISTINCT original_url) FROM articles`).Scan(&count, &urls); err != nil || count != 2 || urls != 1 {
		t.Fatalf("shared catalog URL: count=%d urls=%d err=%v", count, urls, err)
	}
	var original, modified *time.Time
	var metadata []byte
	if err := pool.QueryRow(ctx, `SELECT a.published_at,a.source_updated_at,m.metadata FROM articles a JOIN kev_advisories m ON m.article_id=a.id LIMIT 1`).Scan(&original, &modified, &metadata); err != nil || original != nil || modified != nil || !bytes.Contains(metadata, []byte(c.Records[0].DateAdded)) {
		t.Fatalf("date meanings changed: %v", err)
	}
	items, err := store.ListPublished(ctx, 10, 0)
	if err != nil || len(items) != 0 {
		t.Fatal("discovered advisories published", err)
	}
	// Only synthetic SQL fixtures bypass the dormant publication boundary.
	if _, err := pool.Exec(ctx, `UPDATE articles SET evidence_status='passed',publication_status='published',display_summary=COALESCE(display_summary,summary),withheld_reason=''`); err != nil {
		t.Fatal(err)
	}
	c.Version = "synthetic-v2"
	release, _ := time.Parse(time.RFC3339, c.Released)
	c.Released = release.Add(time.Hour).Format(time.RFC3339)
	save(articles.Counts{Unchanged: 2})
	var version int
	if err := pool.QueryRow(ctx, `SELECT min(content_version) FROM articles`).Scan(&version); err != nil || version != 1 {
		t.Fatal("catalog-only update invalidated every article", err)
	}
	c.Version = "synthetic-v3"
	c.Released = release.Add(2 * time.Hour).Format(time.RFC3339)
	c.Records[0].RequiredAction = "Synthetic corrected remediation outside the card excerpt."
	save(articles.Counts{Updated: 1, Unchanged: 1})
	var status string
	if err := pool.QueryRow(ctx, `SELECT content_version,publication_status FROM articles WHERE source_entry_id=$1`, c.Records[0].CVEID).Scan(&version, &status); err != nil || version != 2 || status != "withheld" {
		t.Fatal("metadata correction kept approval", err)
	}
	removedID := c.Records[1].CVEID
	removed := c.Records[1]
	c.Version = "synthetic-v4"
	c.Released = release.Add(3 * time.Hour).Format(time.RFC3339)
	c.Records, c.Count = c.Records[:1], 1
	save(articles.Counts{Updated: 1, Unchanged: 1})
	var listed bool
	var lastCatalog string
	if err := pool.QueryRow(ctx, `SELECT a.content_version,a.publication_status,m.listed,m.last_catalog_version FROM articles a JOIN kev_advisories m ON m.article_id=a.id WHERE m.cve_id=$1`, removedID).Scan(&version, &status, &listed, &lastCatalog); err != nil || listed || status != "withheld" || version != 2 || lastCatalog != "synthetic-v3" {
		t.Fatal("absence erased identity or retained eligibility", err)
	}
	save(articles.Counts{Unchanged: 1})
	c.Version, c.Released = "synthetic-v5", release.Add(4*time.Hour).Format(time.RFC3339)
	c.Records, c.Count = append(c.Records, removed), 2
	save(articles.Counts{Updated: 1, Unchanged: 1})
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM articles`).Scan(&count); err != nil || count != 2 {
		t.Fatal("reappearance duplicated an advisory", err)
	}
	if err := pool.QueryRow(ctx, `SELECT a.content_version,m.listed FROM articles a JOIN kev_advisories m ON m.article_id=a.id WHERE m.cve_id=$1`, removedID).Scan(&version, &listed); err != nil || version != 3 || !listed {
		t.Fatal("reappearance did not revise existing identity", err)
	}
	var kinds, events int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM article_discovery WHERE content_type='security-advisory' AND topics=ARRAY['security']::text[]`).Scan(&kinds); err != nil || kinds != 2 {
		t.Fatal("classification missing", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM publication_events WHERE kind='content_changed'`).Scan(&events); err != nil || events != 3 {
		t.Fatal("corrections/removal were not audited", err)
	}
}

func TestKEVConditionalFreshnessAndStaleSnapshots(t *testing.T) {
	store, pool, c, at := kevFixture(t)
	ctx := context.Background()
	tooPrecise := c
	tooPrecise.Released = at.Add(-time.Hour).Format(time.RFC3339)[:19] + ".123456789Z"
	if _, err := store.SaveKEVCatalog(ctx, tooPrecise, articles.KEVValidators{}, at); err == nil {
		t.Fatal("sub-microsecond release would lose conflict-ordering precision in PostgreSQL")
	}
	v1 := articles.KEVValidators{ETag: `"synthetic-v1"`}
	if _, err := store.SaveKEVCatalog(ctx, c, v1, at); err != nil {
		t.Fatal(err)
	}
	before, found, err := store.LoadKEVState(ctx)
	if err != nil || !found {
		t.Fatal(err)
	}
	v2 := articles.KEVValidators{ETag: `"synthetic-v2"`}
	if err := store.ConfirmKEVNotModified(ctx, before, v2, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.ConfirmKEVNotModified(ctx, before, v1, at.Add(2*time.Minute)); err == nil {
		t.Fatal("stale 304 changed current validators")
	}
	current, _, err := store.LoadKEVState(ctx)
	if err != nil || !bytes.Equal(current.Hash, before.Hash) || current.Validators != v2 || !current.CheckedAt.Equal(at.Add(time.Minute)) {
		t.Fatal("conditional freshness changed content or lost time", err)
	}
	if _, err := store.SaveKEVCatalog(ctx, c, v1, at); err == nil {
		t.Fatal("older observation rolled validators back")
	}
	c.Records[0].Description = "Synthetic conflicting same-release content"
	if _, err := store.SaveKEVCatalog(ctx, c, v1, at.Add(2*time.Minute)); err == nil {
		t.Fatal("same-release conflict overwrote content")
	}
	c.Released = at.Add(-24 * time.Hour).Format(time.RFC3339)
	if _, err := store.SaveKEVCatalog(ctx, c, v1, at.Add(2*time.Minute)); err == nil {
		t.Fatal("stale catalog overwrote content")
	}
	var runs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM collection_runs`).Scan(&runs); err != nil || runs != 1 {
		t.Fatal("304 or refused snapshots wrote collection changes", err)
	}
}

func TestKEVAtomicRollbackAndCanceledOwnership(t *testing.T) {
	store, pool, c, at := kevFixture(t)
	ctx := context.Background()
	validators := articles.KEVValidators{ETag: `"synthetic-v1"`}
	if _, err := store.SaveKEVCatalog(ctx, c, validators, at); err != nil {
		t.Fatal(err)
	}
	before, _, _ := store.LoadKEVState(ctx)
	if _, err := pool.Exec(ctx, `CREATE FUNCTION refuse_synthetic_kev() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.cve_id='CVE-2026-99990002' THEN RAISE EXCEPTION 'synthetic refusal'; END IF; RETURN NEW; END $$;
	CREATE TRIGGER refuse_synthetic_kev BEFORE UPDATE ON kev_advisories FOR EACH ROW EXECUTE FUNCTION refuse_synthetic_kev()`); err != nil {
		t.Fatal(err)
	}
	c.Released, c.Version = at.Format(time.RFC3339), "synthetic-v2"
	c.Records[0].Description, c.Records[1].Description = "Synthetic first changed", "Synthetic second changed"
	if _, err := store.SaveKEVCatalog(ctx, c, articles.KEVValidators{ETag: `"synthetic-v2"`}, at.Add(time.Second)); err == nil {
		t.Fatal("partial batch accepted")
	}
	after, _, _ := store.LoadKEVState(ctx)
	if !bytes.Equal(after.Hash, before.Hash) || after.Validators != before.Validators {
		t.Fatal("failed transaction advanced catalog or validators")
	}
	var changed, events, runs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM articles WHERE content_version<>1`).Scan(&changed); err != nil || changed != 0 {
		t.Fatal("partial article changes committed", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM publication_events`).Scan(&events); err != nil || events != 0 {
		t.Fatal("partial audit events committed", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM collection_runs`).Scan(&runs); err != nil || runs != 1 {
		t.Fatal("failed transaction recorded success", err)
	}
	if _, err := pool.Exec(ctx, `DROP TRIGGER refuse_synthetic_kev ON kev_advisories;
	CREATE FUNCTION refuse_synthetic_kev_commit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic commit refusal'; END $$;
	CREATE CONSTRAINT TRIGGER refuse_synthetic_kev_commit AFTER UPDATE ON kev_catalog_state DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION refuse_synthetic_kev_commit()`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveKEVCatalog(ctx, c, validators, at.Add(time.Second)); err == nil {
		t.Fatal("deferred commit refusal accepted")
	}
	after, _, _ = store.LoadKEVState(ctx)
	if !bytes.Equal(after.Hash, before.Hash) || after.Validators != before.Validators {
		t.Fatal("commit refusal advanced durable state")
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM articles WHERE content_version<>1`).Scan(&changed); err != nil || changed != 0 {
		t.Fatal("commit refusal left partial article changes", err)
	}
	blocker, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(ctx)
	if _, err := blocker.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('collection:cisa-kev',0))`); err != nil {
		t.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if _, err := store.SaveKEVCatalog(deadline, c, validators, at.Add(time.Second)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("source lock wait lost cancellation", err)
	}
}

func TestKEVEmptyCatalogInvalidInputSourceDenialAndStaleMetadata(t *testing.T) {
	store, pool, c, at := kevFixture(t)
	ctx := context.Background()
	if _, err := store.SaveKEVCatalog(ctx, c, articles.KEVValidators{}, at); err != nil {
		t.Fatal(err)
	}
	bad := c
	bad.Count++
	if _, err := store.SaveKEVCatalog(ctx, bad, articles.KEVValidators{}, at); err == nil {
		t.Fatal("invalid direct input bypassed complete snapshot validation")
	}
	if _, err := pool.Exec(ctx, `UPDATE sources SET feed_url='https://example.com/denied' WHERE id='cisa-kev'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveKEVCatalog(ctx, c, articles.KEVValidators{}, at); err == nil {
		t.Fatal("changed source config accepted")
	}
	if _, err := pool.Exec(ctx, `UPDATE sources SET feed_url=$1 WHERE id='cisa-kev'`, sources.KEVFeedURL); err != nil {
		t.Fatal(err)
	}
	c.Version, c.Released = "synthetic-empty", at.Format(time.RFC3339)
	c.Count, c.Records = 0, []articles.KEVRecord{}
	counts, err := store.SaveKEVCatalog(ctx, c, articles.KEVValidators{}, at.Add(time.Second))
	if err != nil || counts.Updated != 2 {
		t.Fatalf("complete empty catalog: %+v %v", counts, err)
	}
	var stored, listed int
	if err := pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE listed) FROM kev_advisories`).Scan(&stored, &listed); err != nil || stored != 2 || listed != 0 {
		t.Fatal("empty catalog erased history or kept listing", err)
	}
	// Return one CVE, but a corrupt metadata binding must fail closed before writes.
	c.Records = []articles.KEVRecord{{CVEID: "CVE-2026-99990001", Vendor: "Fictional", Product: "Synthetic", Name: "Synthetic", DateAdded: at.Add(-24 * time.Hour).Format(time.DateOnly), DueDate: at.Format(time.DateOnly), Description: "Synthetic description", RequiredAction: "Synthetic action"}}
	c.Count, c.Released = 1, at.Add(time.Minute).Format(time.RFC3339)
	if _, err := pool.Exec(ctx, `UPDATE kev_advisories SET content_version=99 WHERE cve_id='CVE-2026-99990001'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveKEVCatalog(ctx, c, articles.KEVValidators{}, at.Add(time.Minute)); err == nil {
		t.Fatal("stale metadata binding was silently reused")
	}
}

func TestKEVConcurrentIdempotenceAndOtherSourceURLRules(t *testing.T) {
	store, pool, c, at := kevFixture(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make(chan articles.Counts, 6)
	errorsCh := make(chan error, 6)
	for range 6 {
		wg.Go(func() {
			got, err := store.SaveKEVCatalog(ctx, c, articles.KEVValidators{}, at)
			results <- got
			errorsCh <- err
		})
	}
	wg.Wait()
	close(results)
	close(errorsCh)
	for err := range errorsCh {
		if err != nil {
			t.Fatal(err)
		}
	}
	inserted, unchanged := 0, 0
	for result := range results {
		inserted += result.Inserted
		unchanged += result.Unchanged
	}
	if inserted != 2 || unchanged != 10 {
		t.Fatalf("inserted=%d unchanged=%d", inserted, unchanged)
	}
	if _, err := store.Save(ctx, sources.KEVSourceID, []articles.Candidate{}, at, 0, 0); err == nil {
		t.Fatal("generic path bypassed complete catalog contract")
	}
	infoq, _ := sources.Find("infoq")
	if err := store.AdmitSource(ctx, infoq); err != nil {
		t.Fatal(err)
	}
	item := articles.Candidate{ExternalID: "synthetic-infoq", URL: "https://www.infoq.com/news/synthetic-kev-url-test/", Title: "Synthetic news mentioning a CVE", Summary: "Synthetic distinct coverage", Language: "en"}
	if _, err := store.Save(ctx, "infoq", []articles.Candidate{item}, at, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO articles(source_id,source_entry_id,original_url,title,summary,author,original_language,collected_at,last_seen_at,content_hash)
	SELECT source_id,'synthetic-collision',original_url,title,summary,author,original_language,collected_at,last_seen_at,content_hash FROM articles WHERE source_id='infoq'`); err == nil {
		t.Fatal("URL uniqueness weakened for other sources")
	}
	var newsAdvisories int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM article_discovery d JOIN articles a ON a.id=d.article_id WHERE a.source_id='infoq' AND d.content_type='security-advisory'`).Scan(&newsAdvisories); err != nil || newsAdvisories != 0 {
		t.Fatal("mentioning CVE classified a news item as an advisory", err)
	}
}
