package translationstorage

import (
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

func TestClaimedExecutionRequiresCurrentOwnerAndReplaysWithoutGenerating(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	first, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	expireFixtureLease(t, f)
	current, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}

	generator := &localGenerator{}
	const id = "synthetic-leased-generation"
	_, err = store.ExecuteClaimed(f.ctx, first, generator, id, key)
	requireError(t, err, ErrJobLeaseLost)
	_, err = store.ExecuteClaimed(f.ctx, JobLease{}, generator, id, key)
	requireError(t, err, ErrJobLeaseLost)
	_, err = translation.Execute(f.ctx, store, generator, id, key)
	requireError(t, err, ErrJobLeaseLost)
	other := key
	other.Target = "es"
	_, err = store.ExecuteClaimed(f.ctx, current, generator, "synthetic-wrong-key", other)
	requireError(t, err, ErrJobLeaseLost)
	if generator.calls != 0 || tableCounts(t, f) != [4]int64{2, 0, 0, 0} {
		t.Fatal("rejected workers created an attempt or generated output")
	}

	result, err := store.ExecuteClaimed(f.ctx, current, generator, id, key)
	if err != nil || result.Saved.Status != "ready" || generator.calls != 1 {
		t.Fatal(result, err)
	}
	replay, err := store.ExecuteClaimed(f.ctx, current, generator, id, key)
	if err != nil || replay.Skipped != "request_replayed" || generator.calls != 1 {
		t.Fatal(replay, err)
	}
	record, err := store.Lookup(f.ctx, key)
	if err != nil || record == nil || record.Text == nil ||
		record.Text.Title != "Tradução sintética do executor" || tableCounts(t, f) != [4]int64{2, 1, 1, 0} {
		t.Fatal("ready result or offline history mismatch", err)
	}
}

func TestClaimedExecutionRejectsLateCompletionAndPreservesAttempt(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	lease, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	const id = "synthetic-expired-during-generation"
	generator := &localGenerator{hook: func(translation.Request) {
		_, err := store.Complete(f.ctx, id, readyFixture())
		requireError(t, err, ErrJobLeaseLost)
		expireFixtureLease(t, f)
	}}
	_, err = store.ExecuteClaimed(f.ctx, lease, generator, id, key)
	requireError(t, err, translation.ErrPersistence)
	_, err = store.ClaimUnstarted(f.ctx, key)
	requireError(t, err, ErrConflict)
	_, err = store.ExecuteClaimed(f.ctx, lease, generator, id, key)
	requireError(t, err, ErrJobLeaseLost)
	if generator.calls != 1 || tableCounts(t, f) != [4]int64{2, 1, 0, 0} {
		t.Fatal("late worker wrote a result, erased history or ran again")
	}
}

func TestClaimedExecutionDoesNotRestartFailedAttempt(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	lease, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	generator := &localGenerator{invalid: true}
	_, err = store.ExecuteClaimed(f.ctx, lease, generator, "synthetic-invalid-output", key)
	requireError(t, err, translation.ErrOutput)
	_, err = store.ExecuteClaimed(f.ctx, lease, generator, "synthetic-new-attempt", key)
	requireError(t, err, ErrConflict)
	if generator.calls != 1 || tableCounts(t, f) != [4]int64{2, 1, 1, 0} {
		t.Fatal("failed work was retried or history changed")
	}
}

func expireFixtureLease(t *testing.T, f fixture) {
	t.Helper()
	if _, err := f.pool.Exec(f.ctx, `UPDATE translation_job_leases SET expires_at=clock_timestamp()-interval '1 second'`); err != nil {
		t.Fatal(err)
	}
}
