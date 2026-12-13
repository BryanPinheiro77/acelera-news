package translationstorage

import (
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

func TestRecoverExpiredAttemptRecordsUncertaintyOnce(t *testing.T) {
	f, store, key, allow := repositoryFixture(t)
	if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	checkState := func(want readinglanguage.ReadingStatus, reason readinglanguage.Reason) {
		t.Helper()
		response, doc := readHTTP(t, f, integratedReader(f, store), "?language="+string(key.Target))
		if response.Code != 200 || doc.Status != want || doc.Reason != reason || doc.Content != nil ||
			!doc.OriginalAvailable || doc.OriginalTitle == "" {
			t.Fatalf("expected %s (%s), got %d %+v", want, reason, response.Code, doc)
		}
	}
	checkState(readinglanguage.Queued, readinglanguage.TranslationWaiting)
	lease, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	checkState(readinglanguage.Queued, readinglanguage.TranslationWaiting)
	const id = "synthetic-interrupted-recovery"
	if _, err := store.begin(f.ctx, id, key, lease.OwnerToken); err != nil {
		t.Fatal(err)
	}
	checkState(readinglanguage.Pending, readinglanguage.TranslationInProgress)
	if changed, err := store.RecoverExpiredAttempt(f.ctx, id); err != nil || changed {
		t.Fatalf("active lease was reconciled: %v %v", changed, err)
	}
	expireFixtureLease(t, f)
	checkState(readinglanguage.Unavailable, readinglanguage.TranslationNotAvailable)

	// Revocation must not prevent recording a possibly dispatched attempt.
	allow.Store(false)
	type recovery struct {
		changed bool
		err     error
	}
	ch := make(chan recovery, 6)
	for range 6 {
		go func() {
			changed, err := store.RecoverExpiredAttempt(f.ctx, id)
			ch <- recovery{changed, err}
		}()
	}
	writes := 0
	for range 6 {
		r := <-ch
		if r.err != nil {
			t.Error(r.err)
		}
		if r.changed {
			writes++
		}
	}
	if writes != 1 {
		t.Fatalf("expected one uncertain result, got %d", writes)
	}

	allow.Store(true)
	generator := &localGenerator{}
	_, err = store.ExecuteClaimed(f.ctx, lease, generator, id, key)
	requireError(t, err, ErrJobLeaseLost)
	_, err = store.ClaimUnstarted(f.ctx, key)
	requireError(t, err, ErrConflict)
	_, err = translation.Execute(f.ctx, store, generator, "synthetic-new-after-recovery", key)
	requireError(t, err, ErrJobLeaseLost)
	_, err = store.complete(f.ctx, id, readyFixture(), lease.OwnerToken)
	requireError(t, err, ErrJobLeaseLost)

	var outcome, reason string
	err = f.pool.QueryRow(f.ctx, `SELECT r.outcome,r.reason FROM translation_results r
		JOIN translation_attempts a ON a.id=r.attempt_id WHERE a.request_id=$1`, id).Scan(&outcome, &reason)
	if err != nil || outcome != "failed" || reason != "uncertain_execution" ||
		generator.calls != 0 || tableCounts(t, f) != [4]int64{2, 1, 1, 0} {
		t.Fatalf("unexpected recovered history: %s %s %v", outcome, reason, err)
	}
	checkState(readinglanguage.Failed, readinglanguage.TranslationError)
}

func TestRecoverExpiredAttemptPreservesUnleasedAndCompletedAttempts(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	const unleased = "synthetic-unleased-recovery"
	other := key
	other.Target = "es"
	if _, err := store.Begin(f.ctx, unleased, other); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	lease, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	const ready = "synthetic-ready-recovery"
	result, err := store.ExecuteClaimed(f.ctx, lease, &localGenerator{}, ready, key)
	if err != nil || result.Saved.Status != "ready" {
		t.Fatal(result, err)
	}
	expireFixtureLease(t, f)

	for _, id := range []string{ready, unleased} {
		if changed, err := store.RecoverExpiredAttempt(f.ctx, id); err != nil || changed {
			t.Fatalf("recovery changed %s: %v %v", id, changed, err)
		}
	}
	_, err = store.RecoverExpiredAttempt(f.ctx, "synthetic-missing")
	requireError(t, err, ErrNotFound)
	for target, want := range map[readinglanguage.Locale]readinglanguage.TranslationStatus{
		key.Target: readinglanguage.TranslationReady, other.Target: readinglanguage.TranslationPending,
	} {
		key.Target = target
		record, err := store.Lookup(f.ctx, key)
		if err != nil || record == nil || record.Descriptor.Status != want {
			t.Fatalf("translation %s changed: %+v %v", target, record, err)
		}
	}
	if tableCounts(t, f) != [4]int64{2, 2, 1, 0} {
		t.Fatal("recovery modified unrelated history")
	}
}
