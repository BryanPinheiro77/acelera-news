package translationstorage

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/jackc/pgx/v5"
)

func repositoryFixture(t *testing.T) (fixture, *Store, readinglanguage.TranslationKey, *atomic.Bool) {
	t.Helper()
	f := schemaFixture(t)
	// Visibility/admission overrides exist only in random synthetic test schemas.
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),evidence_status='passed',withheld_reason=''`); err != nil {
		t.Fatal(err)
	}
	allow := &atomic.Bool{}
	allow.Store(true)
	s := New(f.pool)
	s.admit = func(source, storedScope string, scope readinglanguage.Scope) readinglanguage.Permissions {
		return readinglanguage.Permissions{ReadOriginal: source == "synthetic" && storedScope == "metadata_and_summary" && scope == readinglanguage.TitleSummary, Translate: allow.Load()}
	}
	key := keyFixture()
	key.ArticleID = f.articleID
	key.ContentHash = f.hash
	return f, s, key, allow
}

func requireError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("want %v, got %v", want, err)
	}
}

func TestStoreBeginReplayRetryAndReadyReuse(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	if record, err := s.Lookup(f.ctx, key); err != nil || record != nil {
		t.Fatal("missing translation appeared pending", err)
	}
	first, err := s.Begin(f.ctx, "synthetic-request", key)
	if err != nil || !first.Created {
		t.Fatal(first, err)
	}
	replay, err := s.Begin(f.ctx, "synthetic-request", key)
	if err != nil || replay.Created || replay.Attempt != first.Attempt {
		t.Fatal("begin replay changed identity", err)
	}
	if record, err := s.Lookup(f.ctx, key); err != nil || record == nil || record.Descriptor.Status != readinglanguage.TranslationPending || record.Text != nil {
		t.Fatal("pending state incorrect", err)
	}
	_, err = s.Begin(f.ctx, "synthetic-duplicate-work", key)
	requireError(t, err, ErrPending)
	other := key
	other.Target = readinglanguage.Spanish
	_, err = s.Begin(f.ctx, "synthetic-request", other)
	requireError(t, err, ErrConflict)
	failed := Completion{Outcome: "failed", Reason: "provider_failure"}
	completion, err := s.Complete(f.ctx, "synthetic-request", failed)
	if err != nil || completion.Replay || completion.Outcome != "failed" {
		t.Fatal(completion, err)
	}
	completion, err = s.Complete(f.ctx, "synthetic-request", failed)
	if err != nil || !completion.Replay {
		t.Fatal("completion replay rejected", err)
	}
	if record, err := s.Lookup(f.ctx, key); err != nil || record.Descriptor.Status != readinglanguage.TranslationFailed {
		t.Fatal("failed state incorrect", err)
	}
	second, err := s.Begin(f.ctx, "synthetic-new-request", key)
	if err != nil || !second.Created || second.Attempt.ID <= first.Attempt.ID {
		t.Fatal("retry identity missing", err)
	}
	_, err = s.Complete(f.ctx, "synthetic-new-request", readyFixture())
	if err != nil {
		t.Fatal(err)
	}
	record, err := s.Lookup(f.ctx, key)
	if err != nil || record == nil || record.Descriptor.Key != key || record.Descriptor.Status != readinglanguage.TranslationReady || record.Descriptor.Kind != readinglanguage.Machine || record.Text.Title != readyFixture().Text.Title {
		t.Fatal("ready projection incorrect", err)
	}
	_, err = s.Begin(f.ctx, "synthetic-unnecessary-retry", key)
	requireError(t, err, ErrReady)
	changed := readyFixture()
	changed.Text.Summary = "Different synthetic result"
	_, err = s.Complete(f.ctx, "synthetic-new-request", changed)
	requireError(t, err, ErrConflict)
	var count int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_attempts`).Scan(&count); err != nil || count != 2 {
		t.Fatal("blocked/replayed attempts persisted", count, err)
	}
	// Replaying an old completed attempt cannot replace the ready retry.
	_, err = s.Complete(f.ctx, "synthetic-request", failed)
	if err != nil {
		t.Fatal(err)
	}
	record, err = s.Lookup(f.ctx, key)
	if err != nil || record.Descriptor.Status != readinglanguage.TranslationReady {
		t.Fatal("old replay replaced retry", err)
	}
}

func TestStoreFreshRightsPublicationAndSourceSnapshot(t *testing.T) {
	for _, scenario := range []string{"version", "hash", "language", "scope", "permission", "withdrawn"} {
		t.Run(scenario, func(t *testing.T) {
			f, s, key, allow := repositoryFixture(t)
			if _, err := s.Begin(f.ctx, "synthetic-change", key); err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "version":
				_, err := f.pool.Exec(f.ctx, `UPDATE articles SET content_version=content_version+1`)
				if err != nil {
					t.Fatal(err)
				}
			case "hash":
				_, err := f.pool.Exec(f.ctx, `UPDATE articles SET content_hash=decode(repeat('02',32),'hex')`)
				if err != nil {
					t.Fatal(err)
				}
			case "language":
				_, err := f.pool.Exec(f.ctx, `UPDATE articles SET original_language='es'`)
				if err != nil {
					t.Fatal(err)
				}
			case "scope":
				s.admit = func(string, string, readinglanguage.Scope) readinglanguage.Permissions {
					return readinglanguage.Permissions{}
				}
			case "permission":
				allow.Store(false)
			case "withdrawn":
				_, err := f.pool.Exec(f.ctx, `UPDATE articles SET publication_status='withdrawn',withheld_reason='synthetic'`)
				if err != nil {
					t.Fatal(err)
				}
			}
			result, err := s.Complete(f.ctx, "synthetic-change", readyFixture())
			if err != nil {
				t.Fatal(err)
			}
			want := "unavailable"
			if scenario == "version" || scenario == "hash" || scenario == "language" {
				want = "stale"
			}
			if result.Outcome != want {
				t.Fatalf("%+v", result)
			}
			if record, err := s.Lookup(f.ctx, key); err != nil || record != nil {
				t.Fatal("stale/revoked text exposed", err)
			}
			// Submission identity survives policy transformation and subsequent changes.
			result, err = s.Complete(f.ctx, "synthetic-change", readyFixture())
			if err != nil || !result.Replay || result.Outcome != want {
				t.Fatal("transformed completion not idempotent", err)
			}
			changed := readyFixture()
			changed.Text.Title = "Different stale synthetic text"
			_, err = s.Complete(f.ctx, "synthetic-change", changed)
			requireError(t, err, ErrConflict)
			var bodies int
			if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_results WHERE title IS NOT NULL OR summary IS NOT NULL`).Scan(&bodies); err != nil || bodies != 0 {
				t.Fatal("non-serving output retained body", err)
			}
		})
	}
}

func TestStoreReadyLookupRevocationAndExactKeys(t *testing.T) {
	f, s, key, allow := repositoryFixture(t)
	if _, err := s.Begin(f.ctx, "synthetic-ready", key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(f.ctx, "synthetic-ready", readyFixture()); err != nil {
		t.Fatal(err)
	}
	allow.Store(false)
	if record, err := s.Lookup(f.ctx, key); err != nil || record != nil {
		t.Fatal("rights revocation ignored", err)
	}
	_, err := s.Begin(f.ctx, "synthetic-denied", key)
	requireError(t, err, ErrNotAdmitted)
	allow.Store(true)
	for _, mutate := range []func(*readinglanguage.TranslationKey){
		func(k *readinglanguage.TranslationKey) { k.Target = readinglanguage.Spanish }, func(k *readinglanguage.TranslationKey) { k.ContentVersion++ },
		func(k *readinglanguage.TranslationKey) { k.ContentHash = [32]byte{3} }, func(k *readinglanguage.TranslationKey) { k.OriginalLanguage = "es" }, func(k *readinglanguage.TranslationKey) { k.ArticleID++ },
	} {
		changed := key
		mutate(&changed)
		if record, err := s.Lookup(f.ctx, changed); err != nil || record != nil {
			t.Fatal("nonmatching key reused", err)
		}
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET publication_status='withheld',withheld_reason='synthetic'`); err != nil {
		t.Fatal(err)
	}
	if record, err := s.Lookup(f.ctx, key); err != nil || record != nil {
		t.Fatal("withheld translation exposed", err)
	}
	// Exact historical completion replay still returns no body, never read authority.
	result, err := s.Complete(f.ctx, "synthetic-ready", readyFixture())
	if err != nil || !result.Replay || result.Outcome != "ready" {
		t.Fatal("historical outcome changed", err)
	}
}

func TestStoreDefaultAdmissionUncertaintyAndCancellation(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	production := New(f.pool)
	_, err := production.Begin(f.ctx, "synthetic-no-admission", key)
	requireError(t, err, ErrNotAdmitted)
	if record, err := production.Lookup(f.ctx, key); err != nil || record != nil {
		t.Fatal("constructor granted rights", err)
	}
	if _, err := s.Begin(f.ctx, "synthetic-uncertain", key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(f.ctx, "synthetic-uncertain", Completion{Outcome: "failed", Reason: "uncertain_execution"}); err != nil {
		t.Fatal(err)
	}
	_, err = s.Begin(f.ctx, "synthetic-replay-uncertain", key)
	requireError(t, err, ErrUncertain)
	spanish := key
	spanish.Target = readinglanguage.Spanish
	if _, err := s.Begin(f.ctx, "synthetic-canceled", spanish); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(f.ctx, "synthetic-canceled", Completion{Outcome: "canceled", Reason: "canceled"}); err != nil {
		t.Fatal(err)
	}
	record, err := s.Lookup(f.ctx, spanish)
	if err != nil || record.Descriptor.Status != readinglanguage.TranslationUnavailable {
		t.Fatal("canceled translation not unavailable", err)
	}
	if _, err := s.Begin(f.ctx, "synthetic-explicit-new", spanish); err != nil {
		t.Fatal("explicit retry after definitive cancellation rejected", err)
	}
}

func TestStoreConcurrentBeginAndCompletion(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	type beginResult struct {
		value BeginResult
		err   error
	}
	ch := make(chan beginResult, 8)
	for range 8 {
		go func() { v, e := s.Begin(f.ctx, "synthetic-shared-id", key); ch <- beginResult{v, e} }()
	}
	created := 0
	var id int64
	for range 8 {
		r := <-ch
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.value.Created {
			created++
		}
		if id != 0 && id != r.value.Attempt.ID {
			t.Fatal("same request has multiple attempts")
		}
		id = r.value.Attempt.ID
	}
	if created != 1 {
		t.Fatal("replay created duplicate work", created)
	}
	type completed struct {
		result CompletionResult
		err    error
	}
	completeCh := make(chan completed, 2)
	for range 2 {
		go func() {
			r, e := s.Complete(f.ctx, "synthetic-shared-id", readyFixture())
			completeCh <- completed{r, e}
		}()
	}
	replayed := 0
	for range 2 {
		r := <-completeCh
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.result.Replay {
			replayed++
		}
	}
	if replayed != 1 {
		t.Fatal("completion not single-assignment")
	}
	other := key
	other.Target = readinglanguage.Spanish
	for _, request := range []string{"synthetic-competing-one", "synthetic-competing-two"} {
		go func(request string) { v, e := s.Begin(f.ctx, request, other); ch <- beginResult{v, e} }(request)
	}
	success, busy := 0, 0
	for range 2 {
		r := <-ch
		if r.err == nil {
			success++
		} else if errors.Is(r.err, ErrPending) {
			busy++
		} else {
			t.Fatal(r.err)
		}
	}
	if success != 1 || busy != 1 {
		t.Fatal("competing requests both created work", success, busy)
	}
}

func TestStoreCanceledContextAndRollback(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	ctx, cancel := context.WithCancel(f.ctx)
	cancel()
	_, err := s.Begin(ctx, "synthetic-context-canceled", key)
	requireError(t, err, ErrUnavailable)
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(f.ctx, `SELECT id FROM articles WHERE id=$1 FOR UPDATE`, key.ArticleID); err != nil {
		t.Fatal(err)
	}
	short, stop := context.WithTimeout(f.ctx, 75*time.Millisecond)
	defer stop()
	start := time.Now()
	_, err = s.Begin(short, "synthetic-lock-timeout", key)
	requireError(t, err, ErrUnavailable)
	if time.Since(start) > 2*time.Second {
		t.Fatal("parent deadline not propagated to lock query")
	}
	if err := tx.Rollback(f.ctx); err != nil {
		t.Fatal(err)
	}
	// A trigger error after identity creation rolls back identity and attempt.
	if _, err := f.pool.Exec(f.ctx, `CREATE FUNCTION synthetic_reject_attempt() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'synthetic rollback'; END; $$ LANGUAGE plpgsql;
        CREATE TRIGGER synthetic_reject_attempt BEFORE INSERT ON translation_attempts FOR EACH ROW EXECUTE FUNCTION synthetic_reject_attempt()`); err != nil {
		t.Fatal(err)
	}
	_, err = s.Begin(f.ctx, "synthetic-trigger-failure", key)
	requireError(t, err, ErrUnavailable)
	var count int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translations`).Scan(&count); err != nil || count != 0 {
		t.Fatal("failed begin left partial identity", count, err)
	}
	if _, err := f.pool.Exec(f.ctx, `DROP TRIGGER synthetic_reject_attempt ON translation_attempts`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Begin(f.ctx, "synthetic-trigger-failure", key); err != nil {
		t.Fatal("rollback poisoned retry", err)
	}
	_, err = s.Complete(ctx, "synthetic-trigger-failure", readyFixture())
	requireError(t, err, ErrUnavailable)
	if _, err := s.Lookup(ctx, key); !errors.Is(err, ErrUnavailable) {
		t.Fatal("canceled lookup ignored context", err)
	}
	if record, err := s.Lookup(f.ctx, key); err != nil || record.Descriptor.Status != readinglanguage.TranslationPending {
		t.Fatal("canceled completion wrote a result", err)
	}
}

func TestStoreStaleBeginMissingAndLegacyCompletion(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	changed := key
	changed.ContentVersion++
	_, err := s.Begin(f.ctx, "synthetic-stale-begin", changed)
	requireError(t, err, ErrStale)
	_, err = s.Complete(f.ctx, "synthetic-missing", readyFixture())
	requireError(t, err, ErrNotFound)
	result, err := s.Begin(f.ctx, "synthetic-legacy", key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, readySQL, result.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.Complete(f.ctx, "synthetic-legacy", readyFixture())
	requireError(t, err, ErrConflict)
	// Existing valid legacy bodies can be read, but cannot assert replay identity.
	if record, err := s.Lookup(f.ctx, key); err != nil || record == nil || record.Descriptor.Status != readinglanguage.TranslationReady {
		t.Fatal("legacy body lost", err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET content_version=content_version+1`); err != nil {
		t.Fatal(err)
	}
	_, err = s.Begin(f.ctx, "synthetic-legacy", key)
	requireError(t, err, ErrStale)
	var id int64
	err = f.pool.QueryRow(f.ctx, `SELECT id FROM translation_attempts WHERE request_id='synthetic-stale-begin'`).Scan(&id)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("stale begin wrote history")
	}
}

func TestStoreConflictingCompletionsAndAtomicFailure(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	if _, err := s.Begin(f.ctx, "synthetic-conflict", key); err != nil {
		t.Fatal(err)
	}
	first, second := readyFixture(), readyFixture()
	second.Text.Summary = "Another synthetic translation"
	type result struct {
		completion CompletionResult
		err        error
	}
	ch := make(chan result, 2)
	for _, input := range []Completion{first, second} {
		go func(input Completion) { r, e := s.Complete(f.ctx, "synthetic-conflict", input); ch <- result{r, e} }(input)
	}
	success, conflict := 0, 0
	for range 2 {
		r := <-ch
		if r.err == nil {
			success++
		} else if errors.Is(r.err, ErrConflict) {
			conflict++
		} else {
			t.Fatal(r.err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("different bodies overwrote each other")
	}
	spanish := key
	spanish.Target = readinglanguage.Spanish
	if _, err := s.Begin(f.ctx, "synthetic-complete-rollback", spanish); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `CREATE FUNCTION synthetic_reject_result() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'synthetic result failure'; END; $$ LANGUAGE plpgsql;
        CREATE TRIGGER synthetic_reject_result BEFORE INSERT ON translation_results FOR EACH ROW EXECUTE FUNCTION synthetic_reject_result()`); err != nil {
		t.Fatal(err)
	}
	_, err := s.Complete(f.ctx, "synthetic-complete-rollback", readyFixture())
	requireError(t, err, ErrUnavailable)
	if record, err := s.Lookup(f.ctx, spanish); err != nil || record == nil || record.Descriptor.Status != readinglanguage.TranslationPending {
		t.Fatal("failed completion left partial result", err)
	}
	if _, err := f.pool.Exec(f.ctx, `DROP TRIGGER synthetic_reject_result ON translation_results`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(f.ctx, "synthetic-complete-rollback", readyFixture()); err != nil {
		t.Fatal("completion could not resume after rollback", err)
	}
}

func TestStoreCompletionWaitsForSourceCorrection(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	if _, err := s.Begin(f.ctx, "synthetic-correction-race", key); err != nil {
		t.Fatal(err)
	}
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(f.ctx, `UPDATE articles SET content_version=content_version+1 WHERE id=$1`, key.ArticleID); err != nil {
		t.Fatal(err)
	}
	ch := make(chan error, 1)
	go func() {
		result, err := s.Complete(f.ctx, "synthetic-correction-race", readyFixture())
		if err == nil && result.Outcome != "stale" {
			err = errors.New("completion ignored committed correction")
		}
		ch <- err
	}()
	if err := tx.Commit(f.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-ch; err != nil {
		t.Fatal(err)
	}
	if record, err := s.Lookup(f.ctx, key); err != nil || record != nil {
		t.Fatal("concurrent correction leaked translation", err)
	}
}

func TestStoreSupersededAttemptCannotComplete(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	old, err := s.Begin(f.ctx, "synthetic-old-pending", key)
	if err != nil {
		t.Fatal(err)
	}
	var translationID int64
	if err := f.pool.QueryRow(f.ctx, `SELECT translation_id FROM translation_attempts WHERE id=$1`, old.Attempt.ID).Scan(&translationID); err != nil {
		t.Fatal(err)
	}
	// Direct SQL models a future explicitly authorized recovery procedure; Begin
	// itself refuses to supersede a pending attempt and cannot perform recovery.
	newID := f.attempt(t, translationID, "synthetic-recovery-current")
	f.current(t, translationID, newID)
	_, err = s.Complete(f.ctx, "synthetic-old-pending", readyFixture())
	requireError(t, err, ErrConflict)
	if record, err := s.Lookup(f.ctx, key); err != nil || record.Descriptor.Status != readinglanguage.TranslationPending {
		t.Fatal("old worker replaced recovered attempt", err)
	}
}

func TestStoreUncertaintySurvivesTemporaryPermissionLoss(t *testing.T) {
	f, s, key, allow := repositoryFixture(t)
	if _, err := s.Begin(f.ctx, "synthetic-revoked-uncertain", key); err != nil {
		t.Fatal(err)
	}
	allow.Store(false)
	result, err := s.Complete(f.ctx, "synthetic-revoked-uncertain", Completion{Outcome: "failed", Reason: "uncertain_execution"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != "failed" || result.Reason != "uncertain_execution" {
		t.Fatalf("uncertainty lost after permission change: %+v", result)
	}
	if record, err := s.Lookup(f.ctx, key); err != nil || record != nil {
		t.Fatal("revoked translation exposed", err)
	}
	allow.Store(true)
	_, err = s.Begin(f.ctx, "synthetic-unsafe-retry", key)
	requireError(t, err, ErrUncertain)
}
