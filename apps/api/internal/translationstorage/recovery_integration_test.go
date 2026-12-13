package translationstorage

import (
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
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

func TestRecoverExpiredAttemptUsesExactProviderHistory(t *testing.T) {
	for _, scenario := range []struct {
		name, state, outcome, reason string
		released                     bool
	}{
		{"explicit cancellation", "canceled", "canceled", "canceled", true},
		{"reservation expiry", "canceled", "canceled", "canceled", true},
		{"possible send", "dispatched", "failed", "uncertain_execution", false},
		{"dispatch expiry", "abandoned_unknown", "failed", "uncertain_execution", false},
		{"unrelated operation", "canceled", "failed", "uncertain_execution", true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			f, store, key, allow := repositoryFixture(t)
			if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
				t.Fatal(err)
			}
			lease, err := store.ClaimUnstarted(f.ctx, key)
			if err != nil {
				t.Fatal(err)
			}
			const id = "synthetic-recover-exact-translation"
			work, err := store.begin(f.ctx, id, key, lease.OwnerToken)
			if err != nil {
				t.Fatal(err)
			}
			ledger := providerbudget.Store{Pool: f.pool}
			var reservation providerbudget.Reservation
			if scenario.name == "unrelated operation" {
				now := time.Now()
				prices := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: now.Add(-time.Minute), ValidUntil: now.Add(time.Hour)}
				quote, err := prices.Quote("search", "", 0, 0)
				if err != nil {
					t.Fatal(err)
				}
				operation, err := translation.OperationID(id)
				if err != nil {
					t.Fatal(err)
				}
				reservation, err = ledger.Reserve(f.ctx, "synthetic-wrong-operation", operation, "search", quote)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				reservation = reserveTranslation(t, f, id)
			}
			request := translation.Request{RequestID: id, Key: key, Original: work.Original}
			if scenario.name == "possible send" || scenario.name == "dispatch expiry" {
				if err := store.dispatchClaimed(f.ctx, lease, request, reservation); err != nil {
					t.Fatal(err)
				}
			}
			expireFixtureLease(t, f)
			allow.Store(false)
			switch scenario.name {
			case "explicit cancellation", "unrelated operation":
				if err := ledger.Cancel(f.ctx, reservation.ID, reservation.Owner); err != nil {
					t.Fatal(err)
				}
			case "reservation expiry", "dispatch expiry":
				if scenario.name == "reservation expiry" {
					changed, err := store.RecoverExpiredAttempt(f.ctx, id)
					if err != nil || changed {
						t.Fatalf("recorded an outcome before provider reservation was recovered: %v %v", changed, err)
					}
					checkReservationState(t, f, reservation.ID, "reserved")
				}
				if _, err := f.pool.Exec(f.ctx, `UPDATE provider_attempts
					SET recover_after=clock_timestamp()-interval '1 second' WHERE id=$1`, reservation.ID); err != nil {
					t.Fatal(err)
				}
				if err := ledger.Recover(f.ctx); err != nil {
					t.Fatal(err)
				}
			}
			if changed, err := store.RecoverExpiredAttempt(f.ctx, id); err != nil || !changed {
				t.Fatalf("recovery did not record the outcome: %v %v", changed, err)
			}
			if changed, err := store.RecoverExpiredAttempt(f.ctx, id); err != nil || changed {
				t.Fatalf("replayed recovery modified history: %v %v", changed, err)
			}
			var outcome, reason string
			err = f.pool.QueryRow(f.ctx, `SELECT outcome,reason FROM translation_results WHERE attempt_id=$1`, work.Attempt.ID).
				Scan(&outcome, &reason)
			if err != nil || outcome != scenario.outcome || reason != scenario.reason {
				t.Fatalf("recovered %s/%s, want %s/%s: %v", outcome, reason, scenario.outcome, scenario.reason, err)
			}
			var state string
			var reserved, charged int64
			var used int
			err = f.pool.QueryRow(f.ctx, `SELECT p.state,p.reserved_nanos,p.charged_nanos,r.used
				FROM provider_attempts p JOIN provider_budget_runs r ON r.id=p.run_id WHERE p.id=$1`, reservation.ID).
				Scan(&state, &reserved, &charged, &used)
			if err != nil || state != scenario.state || reserved <= 0 {
				t.Fatalf("unexpected provider history: %s %d %v", state, reserved, err)
			}
			if scenario.released && (charged != 0 || used != 0) ||
				!scenario.released && (charged != reserved || used != 1) {
				t.Fatalf("unexpected provider accounting: reserved=%d charged=%d used=%d", reserved, charged, used)
			}
			allow.Store(true)
			_, err = store.ClaimUnstarted(f.ctx, key)
			requireError(t, err, ErrConflict)
			if err := store.dispatchClaimed(f.ctx, lease, request, reservation); err == nil {
				t.Fatal("recovery authorized a send")
			}
		})
	}
}
