package translationstorage

import (
	"context"
	"testing"
	"time"
)

func TestReconcilePublishedBoundsAndResumesHistoricalSweep(t *testing.T) {
	f, store, _, _ := repositoryFixture(t)
	withheld := addHistoricalArticle(t, f, "withheld", "withheld", "en")
	unknown := addHistoricalArticle(t, f, "unknown", "published", "und")
	last := addHistoricalArticle(t, f, "last", "published", "pt-BR")

	first, err := store.ReconcilePublished(f.ctx, ReconciliationCursor{}, 2)
	if err != nil || first.Done || first.Examined != 2 || first.Ineligible != 1 ||
		first.Next != (ReconciliationCursor{AfterID: unknown, ThroughID: last}) ||
		first.Intents != (EnqueueResult{Created: 2}) {
		t.Fatal(first, err)
	}
	later := addHistoricalArticle(t, f, "later-publication", "published", "en")
	second, err := store.ReconcilePublished(f.ctx, first.Next, 2)
	if err != nil || !second.Done || second.Examined != 1 || second.Ineligible != 0 ||
		second.Next != (ReconciliationCursor{AfterID: last, ThroughID: last}) ||
		second.Intents != (EnqueueResult{Created: 2}) {
		t.Fatal(second, err)
	}
	assertHistoricalJobs(t, f, f.articleID, 2)
	assertHistoricalJobs(t, f, withheld, 0)
	assertHistoricalJobs(t, f, unknown, 0)
	assertHistoricalJobs(t, f, last, 2)
	assertHistoricalJobs(t, f, later, 0)

	replayed, err := store.ReconcilePublished(f.ctx, first.Next, 2)
	if err != nil || !replayed.Done || replayed.Intents != (EnqueueResult{Existing: 2}) {
		t.Fatal(replayed, err)
	}
	fresh, err := store.ReconcilePublished(f.ctx, ReconciliationCursor{}, 32)
	if err != nil || !fresh.Done || fresh.Ineligible != 1 ||
		fresh.Intents != (EnqueueResult{Created: 2, Existing: 4}) {
		t.Fatal(fresh, err)
	}
	assertHistoricalJobs(t, f, later, 2)
	var attempts, provider, events int
	if err := f.pool.QueryRow(f.ctx, `SELECT (SELECT count(*) FROM translation_attempts),
		(SELECT count(*) FROM provider_attempts),(SELECT count(*) FROM publication_events)`).Scan(&attempts, &provider, &events); err != nil {
		t.Fatal(err)
	}
	if attempts != 0 || provider != 0 || events != 1 {
		t.Fatalf("reconciliation changed execution or publication history: %d %d %d", attempts, provider, events)
	}
}

func TestReconcilePublishedStopsBeforeFailedArticleAndResumes(t *testing.T) {
	f, store, _, _ := repositoryFixture(t)
	failed := addHistoricalArticle(t, f, "failed-batch", "published", "en")
	if _, err := f.pool.Exec(f.ctx, `CREATE FUNCTION reject_reconciliation_intent() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (SELECT 1 FROM translations t JOIN articles a ON a.id=t.article_id
				WHERE t.id=NEW.translation_id AND t.target_language='es' AND a.source_entry_id='failed-batch') THEN
				RAISE EXCEPTION 'synthetic reconciliation commit failure';
			END IF;
			RETURN NEW;
		END $$;
		CREATE CONSTRAINT TRIGGER reject_reconciliation_intent AFTER INSERT ON translation_jobs
			DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION reject_reconciliation_intent()`); err != nil {
		t.Fatal(err)
	}
	first, err := store.ReconcilePublished(f.ctx, ReconciliationCursor{}, 2)
	requireError(t, err, ErrUnavailable)
	if first.Done || first.Examined != 1 || first.Intents != (EnqueueResult{Created: 2}) ||
		first.Next != (ReconciliationCursor{AfterID: f.articleID, ThroughID: failed}) {
		t.Fatal(first)
	}
	assertHistoricalJobs(t, f, f.articleID, 2)
	assertHistoricalJobs(t, f, failed, 0)
	if _, err := f.pool.Exec(f.ctx, "DROP TRIGGER reject_reconciliation_intent ON translation_jobs"); err != nil {
		t.Fatal(err)
	}
	retry, err := store.ReconcilePublished(f.ctx, first.Next, 2)
	if err != nil || !retry.Done || retry.Examined != 1 || retry.Intents != (EnqueueResult{Created: 2}) {
		t.Fatal(retry, err)
	}
	assertHistoricalJobs(t, f, failed, 2)
}

func TestReconcilePublishedRechecksRowsAfterSelection(t *testing.T) {
	f, store, _, _ := repositoryFixture(t)
	corrected := addHistoricalArticle(t, f, "corrected-after-selection", "published", "en")
	withdrawn := addHistoricalArticle(t, f, "withdrawn-after-selection", "published", "en")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope)
		VALUES('denied-fixture','Synthetic denied','https://denied.invalid/feed','https://denied.invalid','https://denied.invalid/permissions','metadata_and_summary')`); err != nil {
		t.Fatal(err)
	}
	denied := addHistoricalArticle(t, f, "denied-historical", "published", "en")
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET source_id='denied-fixture' WHERE id=$1`, denied); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),evidence_status='passed',withheld_reason='' WHERE id=$1`, denied); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(f.ctx, 4*time.Second)
	defer cancel()
	lock, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(f.ctx)
	if _, err = lock.Exec(ctx, "SELECT id FROM articles WHERE id=$1 FOR UPDATE", f.articleID); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		result ReconciliationResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := store.ReconcilePublished(ctx, ReconciliationCursor{}, 4)
		done <- outcome{result, err}
	}()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var blocked bool
		err := f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
			WHERE $1::integer=ANY(pg_blocking_pids(pid)))`, lock.Conn().PgConn().PID()).Scan(&blocked)
		if err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case early := <-done:
			t.Fatalf("reconciliation returned before locking the first candidate: %+v", early)
		case <-ctx.Done():
			t.Fatal("reconciliation did not reach the article lock")
		case <-poll.C:
		}
	}
	if _, err := lock.Exec(ctx, `UPDATE articles SET title='Synthetic revised title' WHERE id=$1`, corrected); err != nil {
		t.Fatal(err)
	}
	if _, err := lock.Exec(ctx, `UPDATE articles SET publication_status='withdrawn',withheld_reason='synthetic' WHERE id=$1`, withdrawn); err != nil {
		t.Fatal(err)
	}
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	final := <-done
	if final.err != nil || !final.result.Done || final.result.Ineligible != 3 || final.result.Examined != 4 ||
		final.result.Intents != (EnqueueResult{Created: 2}) {
		t.Fatal(final)
	}
	for _, id := range []int64{corrected, withdrawn, denied} {
		assertHistoricalJobs(t, f, id, 0)
	}
}

func TestReconcilePublishedRejectsInvalidBounds(t *testing.T) {
	var store *Store
	for _, limit := range []int{0, 33} {
		_, err := store.ReconcilePublished(context.Background(), ReconciliationCursor{}, limit)
		requireError(t, err, ErrInvalid)
	}
	for _, cursor := range []ReconciliationCursor{{AfterID: -1}, {AfterID: 2, ThroughID: 1}} {
		_, err := store.ReconcilePublished(context.Background(), cursor, 1)
		requireError(t, err, ErrInvalid)
	}
}

func addHistoricalArticle(t *testing.T, f fixture, name, status, language string) int64 {
	t.Helper()
	const insert = `INSERT INTO articles(source_id,source_entry_id,original_url,title,summary,author,original_language,
		collected_at,last_seen_at,content_hash,publication_status,evidence_status,withheld_reason,display_summary)
		VALUES('synthetic',$1,'https://synthetic.invalid/'||$1,'Synthetic historical title','Synthetic historical summary','',$3,
			now(),now(),$4,$2,CASE WHEN $2='published' THEN 'passed' ELSE 'not_checked' END,
			CASE WHEN $2='published' THEN '' ELSE 'synthetic' END,
			CASE WHEN $2 IN ('published','withdrawn') THEN 'Synthetic historical summary' END) RETURNING id`
	var id int64
	if err := f.pool.QueryRow(f.ctx, insert, name, status, language, f.hash[:]).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func assertHistoricalJobs(t *testing.T, f fixture, id int64, want int) {
	t.Helper()
	var got int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_jobs j
		JOIN translations t ON t.id=j.translation_id WHERE t.article_id=$1`, id).Scan(&got); err != nil || got != want {
		t.Fatalf("article %d has %d intents, want %d: %v", id, got, want, err)
	}
}
