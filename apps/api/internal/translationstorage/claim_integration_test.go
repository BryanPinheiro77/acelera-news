package translationstorage

import (
	"errors"
	"testing"
)

func TestClaimUnstartedSerializesAndRecoversExpiredLeases(t *testing.T) {
	f, store, key, allow := repositoryFixture(t)
	if _, err := store.ClaimUnstarted(f.ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("absent intent was claimable: %v", err)
	}
	if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	type result struct {
		lease JobLease
		err   error
	}
	results := make(chan result, 6)
	for range 6 {
		go func() {
			lease, err := store.ClaimUnstarted(f.ctx, key)
			results <- result{lease, err}
		}()
	}
	var first JobLease
	for range 6 {
		result := <-results
		switch {
		case result.err == nil:
			if first.OwnerToken != "" || result.lease.OwnerToken == "" || result.lease.ExpiresAt.IsZero() {
				t.Errorf("invalid or duplicate lease: %+v", result.lease)
			}
			first = result.lease
		case !errors.Is(result.err, ErrJobLeased):
			t.Errorf("unexpected claim error: %v", result.err)
		case result.lease != (JobLease{}):
			t.Error("failed claimant received ownership")
		}
	}
	if first.OwnerToken == "" || t.Failed() {
		t.Fatal("exactly one worker must own the lease")
	}
	// Use the database clock and force expiry without waiting a real minute.
	if _, err := f.pool.Exec(f.ctx, `UPDATE translation_job_leases SET expires_at=clock_timestamp()-interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	allow.Store(false)
	if lease, err := store.ClaimUnstarted(f.ctx, key); !errors.Is(err, ErrNotAdmitted) || lease != (JobLease{}) {
		t.Fatalf("revoked work was claimable: %+v %v", lease, err)
	}
	allow.Store(true)
	stale := key
	stale.ContentVersion++
	if _, err := store.ClaimUnstarted(f.ctx, stale); !errors.Is(err, ErrStale) {
		t.Fatalf("stale snapshot was claimable: %v", err)
	}
	replacement, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil || replacement.OwnerToken == "" || replacement.OwnerToken == first.OwnerToken {
		t.Fatalf("expired work did not obtain a new owner: %+v %v", replacement, err)
	}
	var remaining float64
	if err := f.pool.QueryRow(f.ctx, `SELECT extract(epoch FROM expires_at-clock_timestamp())::double precision FROM translation_job_leases`).Scan(&remaining); err != nil ||
		remaining <= 0 || remaining > 60 {
		t.Fatalf("invalid database lease deadline: %v %v", remaining, err)
	}
	if n := tableCounts(t, f); n != [4]int64{2, 0, 0, 0} || jobCount(t, f) != 2 {
		t.Fatalf("claim changed intent or attempt history: %v", n)
	}
}

func TestClaimUnstartedDoesNotRecoverAnExistingAttempt(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	first, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.begin(f.ctx, "fixture-already-prepared", key, first.OwnerToken); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE translation_job_leases SET expires_at=clock_timestamp()-interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if lease, err := store.ClaimUnstarted(f.ctx, key); !errors.Is(err, ErrConflict) || lease != (JobLease{}) {
		t.Fatalf("attempted job was taken over: %+v %v", lease, err)
	}
	var owner string
	if err := f.pool.QueryRow(f.ctx, `SELECT owner_token FROM translation_job_leases`).Scan(&owner); err != nil || owner != first.OwnerToken {
		t.Fatalf("prior ownership record was replaced: %q %v", owner, err)
	}
	if n := tableCounts(t, f); n != [4]int64{2, 1, 0, 0} {
		t.Fatalf("claim changed history after an attempt existed: %v", n)
	}
}
