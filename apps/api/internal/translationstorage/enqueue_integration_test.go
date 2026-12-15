package translationstorage

import (
	"errors"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func jobCount(t *testing.T, f fixture) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_jobs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestEnqueueAtomicLocalesAndConcurrentReplay(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	type result struct {
		counts EnqueueResult
		err    error
	}
	ch := make(chan result, 8)
	for range 8 {
		go func() {
			counts, err := store.Enqueue(f.ctx, key.Snapshot)
			ch <- result{counts, err}
		}()
	}
	created, existing := 0, 0
	for range 8 {
		r := <-ch
		if r.err != nil {
			t.Error(r.err)
		}
		if r.counts.Skipped != 0 || r.counts.Created+r.counts.Existing != 2 {
			t.Errorf("incomplete locale batch: %+v", r.counts)
		}
		created += r.counts.Created
		existing += r.counts.Existing
	}
	if t.Failed() {
		return
	}
	if created != 2 || existing != 14 || jobCount(t, f) != 2 {
		t.Fatalf("duplicate intent: created=%d existing=%d", created, existing)
	}
	rows, err := f.pool.Query(f.ctx, `SELECT t.target_language,t.content_version,t.content_hash FROM translation_jobs j
        JOIN translations t ON t.id=j.translation_id ORDER BY t.target_language`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var targets []string
	for rows.Next() {
		var target string
		var version int64
		var hash []byte
		if err := rows.Scan(&target, &version, &hash); err != nil {
			t.Fatal(err)
		}
		if version != key.ContentVersion || string(hash) != string(key.ContentHash[:]) {
			t.Fatal("job lost exact source version")
		}
		targets = append(targets, target)
	}
	if err := rows.Err(); err != nil || len(targets) != 2 || targets[0] != "es" || targets[1] != "pt-BR" {
		t.Fatal("wrong locale set", targets, err)
	}
	if n := tableCounts(t, f); n != [4]int64{2, 0, 0, 0} {
		t.Fatal("enqueue dispatched or recorded attempts", n)
	}
	before := jobCount(t, f)
	response, doc := readHTTP(t, f, integratedReader(f, store), "?language=pt-BR")
	if response.Code != 200 || doc.Status != readinglanguage.Queued || jobCount(t, f) != before {
		t.Fatal("reading queued work changed state or reported execution", response.Code, doc.Status)
	}
}

func TestEnqueueAdmissionAndExactSnapshot(t *testing.T) {
	for _, scenario := range []string{"withheld", "failed evidence while withheld", "rights", "production policy", "stale version", "stale hash", "stale language", "missing", "invalid scope", "unknown language", "invalid text"} {
		t.Run(scenario, func(t *testing.T) {
			f, store, key, allow := repositoryFixture(t)
			want := ErrNotAdmitted
			var sql string
			switch scenario {
			case "withheld":
				sql = `UPDATE articles SET publication_status='withheld'`
			case "failed evidence while withheld":
				// SQL forbids published+failed. The independent evidence predicate
				// is exercised directly in admission_test.go.
				sql = `UPDATE articles SET publication_status='withheld',evidence_status='failed'`
			case "rights":
				allow.Store(false)
			case "production policy":
				store = New(f.pool) // Synthetic sources have no production admission.
			case "stale version":
				key.ContentVersion++
				want = ErrStale
			case "stale hash":
				key.ContentHash[0]++
				want = ErrStale
			case "stale language":
				key.OriginalLanguage = "es"
				want = ErrStale
			case "missing":
				key.ArticleID += 1000
				want = ErrNotFound
			case "invalid scope":
				key.Scope = readinglanguage.FullText
				want = ErrInvalid
			case "unknown language":
				sql = `UPDATE articles SET original_language='mul'`
				key.OriginalLanguage = "mul"
				want = ErrInvalid
			case "invalid text":
				sql = `UPDATE articles SET title='   '`
				want = ErrInvalid
			}
			if sql != "" {
				if _, err := f.pool.Exec(f.ctx, sql); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "unknown language" || scenario == "invalid text" {
				// Source changes invalidate publication and bump the version. Re-admit
				// only this synthetic fixture to reach input validation on a fresh key.
				if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),evidence_status='passed',withheld_reason=''`); err != nil {
					t.Fatal(err)
				}
				if err := f.pool.QueryRow(f.ctx, `SELECT content_version FROM articles WHERE id=$1`, key.ArticleID).Scan(&key.ContentVersion); err != nil {
					t.Fatal(err)
				}
			}
			counts, err := store.Enqueue(f.ctx, key.Snapshot)
			if !errors.Is(err, want) || counts != (EnqueueResult{}) || jobCount(t, f) != 0 || tableCounts(t, f) != [4]int64{} {
				t.Fatal("rejected enqueue changed storage or exposed partial counts", counts, err)
			}
		})
	}
}

func TestEnqueueSkipsEveryExistingAttempt(t *testing.T) {
	for _, outcome := range []string{"pending", "ready", "provider_failure", "uncertain_execution", "canceled"} {
		t.Run(outcome, func(t *testing.T) {
			f, store, key, _ := repositoryFixture(t)
			if _, err := store.Begin(f.ctx, "synthetic-before-enqueue", key); err != nil {
				t.Fatal(err)
			}
			var completion Completion
			switch outcome {
			case "ready":
				completion = readyFixture()
			case "provider_failure", "uncertain_execution":
				completion = Completion{Outcome: "failed", Reason: outcome}
			case "canceled":
				completion = Completion{Outcome: "canceled", Reason: "canceled"}
			}
			if outcome != "pending" {
				if _, err := store.Complete(f.ctx, "synthetic-before-enqueue", completion); err != nil {
					t.Fatal(err)
				}
			}
			before := tableCounts(t, f)
			counts, err := store.Enqueue(f.ctx, key.Snapshot)
			if err != nil || counts != (EnqueueResult{Created: 1, Skipped: 1}) || jobCount(t, f) != 1 {
				t.Fatal("enqueue retried existing work", counts, err)
			}
			after := tableCounts(t, f)
			if after[0] != before[0]+1 || after[1] != before[1] || after[2] != before[2] || after[3] != before[3] {
				t.Fatal("enqueue changed attempt/result/budget history", before, after)
			}
			counts, err = store.Enqueue(f.ctx, key.Snapshot)
			if err != nil || counts != (EnqueueResult{Existing: 1, Skipped: 1}) {
				t.Fatal("replay changed skip/reuse behavior", counts, err)
			}
		})
	}
}
