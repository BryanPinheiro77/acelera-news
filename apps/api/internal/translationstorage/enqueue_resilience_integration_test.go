package translationstorage

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"
)

func TestEnqueueBatchRollbackAndCorrectedVersion(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	// Fail the second locale insert: the first locale and both new identities
	// must roll back rather than leaving a partially prepared publication.
	_, err := f.pool.Exec(f.ctx, `CREATE FUNCTION synthetic_reject_second_job() RETURNS trigger AS $$ BEGIN
        IF (SELECT target_language FROM translations WHERE id=NEW.translation_id)='es' THEN
            RAISE EXCEPTION 'synthetic enqueue rollback';
        END IF; RETURN NEW; END; $$ LANGUAGE plpgsql;
        CREATE TRIGGER synthetic_reject_second_job BEFORE INSERT ON translation_jobs
        FOR EACH ROW EXECUTE FUNCTION synthetic_reject_second_job()`)
	if err != nil {
		t.Fatal(err)
	}
	counts, err := store.Enqueue(f.ctx, key.Snapshot)
	if !errors.Is(err, ErrUnavailable) || counts != (EnqueueResult{}) || jobCount(t, f) != 0 || tableCounts(t, f) != [4]int64{} {
		t.Fatal("failed batch left partial work", counts, err)
	}
	if _, err := f.pool.Exec(f.ctx, `DROP TRIGGER synthetic_reject_second_job ON translation_jobs`); err != nil {
		t.Fatal(err)
	}
	if counts, err := store.Enqueue(f.ctx, key.Snapshot); err != nil || counts.Created != 2 {
		t.Fatal("batch could not resume after rollback", counts, err)
	}
	newHash := sha256.Sum256([]byte("synthetic enqueue correction"))
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET content_version=2,content_hash=$2 WHERE id=$1`, key.ArticleID, newHash[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Enqueue(f.ctx, key.Snapshot); !errors.Is(err, ErrStale) {
		t.Fatal("old event enqueued a corrected original", err)
	}
	key.ContentVersion, key.ContentHash = 2, newHash
	if _, err := store.Enqueue(f.ctx, key.Snapshot); !errors.Is(err, ErrNotAdmitted) || jobCount(t, f) != 2 {
		t.Fatal("source correction bypassed renewed publication checks", err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),evidence_status='passed',withheld_reason=''`); err != nil {
		t.Fatal(err)
	}
	if counts, err := store.Enqueue(f.ctx, key.Snapshot); err != nil || counts.Created != 2 || jobCount(t, f) != 4 {
		t.Fatal("corrected version overwrote old intent or lost new work", counts, err)
	}
	canceled, stop := context.WithCancel(f.ctx)
	stop()
	if counts, err := store.Enqueue(canceled, key.Snapshot); err == nil || counts != (EnqueueResult{}) || jobCount(t, f) != 4 {
		t.Fatal("canceled enqueue wrote work or reported success", counts, err)
	}
}

func TestEnqueueWaitsForCurrentAdmissionAndCancellation(t *testing.T) {
	for _, scenario := range []string{"corrected", "withheld", "revoked", "canceled"} {
		t.Run(scenario, func(t *testing.T) {
			f, store, key, allow := repositoryFixture(t)
			tx, err := f.pool.Begin(f.ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
				defer stop()
				_ = tx.Rollback(cleanup)
			}()
			if _, err := tx.Exec(f.ctx, `SELECT id FROM articles WHERE id=$1 FOR UPDATE`, key.ArticleID); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(f.ctx, 4*time.Second)
			defer cancel()
			ch := make(chan error, 1)
			go func() {
				_, err := store.Enqueue(ctx, key.Snapshot)
				ch <- err
			}()
			// Observe a real lock wait, rather than assuming a goroutine has reached
			// its SQL statement after an arbitrary sleep.
			poll := time.NewTicker(10 * time.Millisecond)
			defer poll.Stop()
			for {
				var blocked bool
				err := f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
                    WHERE $1::integer=ANY(pg_blocking_pids(pid)))`, tx.Conn().PgConn().PID()).Scan(&blocked)
				if err != nil {
					t.Fatal("could not observe enqueue waiting for article lock", err)
				}
				if blocked {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal("enqueue did not reach the locked article")
				case <-poll.C:
				}
			}
			want := ErrNotAdmitted
			switch scenario {
			case "corrected":
				_, err = tx.Exec(f.ctx, `UPDATE articles SET content_version=content_version+1 WHERE id=$1`, key.ArticleID)
				want = ErrStale
			case "withheld":
				_, err = tx.Exec(f.ctx, `UPDATE articles SET publication_status='withheld' WHERE id=$1`, key.ArticleID)
			case "revoked":
				allow.Store(false)
			case "canceled":
				cancel()
				want = ErrUnavailable
			}
			if err != nil {
				t.Fatal(err)
			}
			if scenario != "canceled" {
				if err := tx.Commit(f.ctx); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case err := <-ch:
				if !errors.Is(err, want) {
					t.Fatalf("enqueue ignored committed state/cancellation: %v, want %v", err, want)
				}
			case <-f.ctx.Done():
				t.Fatal("enqueue did not finish")
			}
			if jobCount(t, f) != 0 || tableCounts(t, f) != [4]int64{} {
				t.Fatal("blocked enqueue wrote partial work")
			}
		})
	}
}
