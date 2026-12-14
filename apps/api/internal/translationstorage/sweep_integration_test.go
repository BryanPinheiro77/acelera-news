package translationstorage

import "testing"

func TestRecoverExpiredSweepsOnlyExpiredUnfinishedAttempts(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.RecoverExpired(f.ctx, 0); err == nil {
		t.Fatal("accepted an unbounded sweep")
	}
	lease, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	const id = "synthetic-sweep-recovery"
	if _, err := store.begin(f.ctx, id, key, lease.OwnerToken); err != nil {
		t.Fatal(err)
	}
	if examined, recorded, err := store.RecoverExpired(f.ctx, maxRecoverySweep); err != nil || examined != 0 || recorded != 0 {
		t.Fatalf("active lease swept: %d %d %v", examined, recorded, err)
	}
	expireFixtureLease(t, f)
	if examined, recorded, err := store.RecoverExpired(f.ctx, maxRecoverySweep); err != nil || examined != 1 || recorded != 1 {
		t.Fatalf("expired attempt not recovered: %d %d %v", examined, recorded, err)
	}
	if examined, recorded, err := store.RecoverExpired(f.ctx, maxRecoverySweep); err != nil || examined != 0 || recorded != 0 {
		t.Fatalf("recovered attempt swept again: %d %d %v", examined, recorded, err)
	}
	var outcome string
	if err := f.pool.QueryRow(f.ctx, `SELECT r.outcome FROM translation_results r JOIN translation_attempts a ON a.id=r.attempt_id
		WHERE a.request_id=$1`, id).Scan(&outcome); err != nil || outcome != "failed" {
		t.Fatal(outcome, err)
	}
}
