package translationstorage

import (
	"context"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

func reserveTranslation(t *testing.T, f fixture, requestID string) providerbudget.Reservation {
	t.Helper()
	now := time.Now()
	prices := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: now.Add(-time.Minute), ValidUntil: now.Add(time.Hour)}
	quote, err := prices.Quote("translate", "deepseek-flash", 2048, 4096)
	if err != nil {
		t.Fatal(err)
	}
	id, err := translation.OperationID(requestID)
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := (providerbudget.Store{Pool: f.pool}).Reserve(f.ctx, "synthetic-translation-round", id, "translate", quote)
	if err != nil {
		t.Fatal(err)
	}
	return reservation
}

func TestClaimedDispatchRefusesStaleOrClosedWork(t *testing.T) {
	for _, scenario := range []struct {
		name string
		want error
	}{
		{"job owner", ErrJobLeaseLost},
		{"budget owner", providerbudget.ErrState},
		{"different request", ErrInvalid},
		{"different text", ErrStale},
		{"corrected", ErrStale},
		{"withdrawn", ErrNotAdmitted},
		{"revoked", ErrNotAdmitted},
		{"completed", ErrConflict},
		{"halted", providerbudget.ErrState},
		{"commit refused", providerbudget.ErrUnavailable},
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
			const id = "synthetic-guarded-attempt"
			work, err := store.begin(f.ctx, id, key, lease.OwnerToken)
			if err != nil || !work.Created {
				t.Fatal(work, err)
			}
			request := translation.Request{RequestID: id, Key: key, Original: work.Original}
			reservation := reserveTranslation(t, f, id)
			var query string
			switch scenario.name {
			case "job owner":
				lease.OwnerToken = "other-job-owner"
			case "budget owner":
				reservation.Owner = "other-budget-owner"
			case "different request":
				request.RequestID = "synthetic-other-attempt"
			case "different text":
				request.Original.Title = "Unauthenticated replacement"
			case "corrected":
				query = `UPDATE articles SET content_version=content_version+1`
			case "withdrawn":
				query = `UPDATE articles SET publication_status='withdrawn',withheld_reason='synthetic'`
			case "revoked":
				allow.Store(false)
			case "completed":
				if _, err := store.complete(f.ctx, id, readyFixture(), lease.OwnerToken); err != nil {
					t.Fatal(err)
				}
			case "halted":
				query = `UPDATE provider_budget_gate SET halted=true`
			case "commit refused":
				query = `CREATE FUNCTION refuse_dispatch() RETURNS trigger LANGUAGE plpgsql AS $$
					BEGIN RAISE EXCEPTION 'synthetic commit failure'; END $$;
					CREATE CONSTRAINT TRIGGER refuse_dispatch AFTER UPDATE ON provider_attempts
					DEFERRABLE INITIALLY DEFERRED FOR EACH ROW
					WHEN (NEW.state='dispatched') EXECUTE FUNCTION refuse_dispatch()`
			}
			if query != "" {
				if _, err := f.pool.Exec(f.ctx, query); err != nil {
					t.Fatal(err)
				}
			}
			before := tableCounts(t, f)
			requireError(t, store.DispatchClaimed(f.ctx, lease, request, reservation), scenario.want)
			checkReservationState(t, f, reservation.ID, "reserved")
			if after := tableCounts(t, f); after != before {
				t.Fatalf("refused dispatch changed translation history: %v -> %v", before, after)
			}
		})
	}
}

func TestClaimedDispatchAllowsOnlyOneSend(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	lease, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	const id = "synthetic-single-use"
	generator := &localGenerator{hook: func(request translation.Request) {
		reservation := reserveTranslation(t, f, request.RequestID)
		results := make(chan error, 2)
		for range 2 {
			go func() {
				results <- store.DispatchClaimed(f.ctx, lease, request, reservation)
			}()
		}
		var sends int
		for range 2 {
			if err := <-results; err == nil {
				checkReservationState(t, f, reservation.ID, "dispatched")
				sends++
			} else {
				requireError(t, err, providerbudget.ErrState)
			}
		}
		if sends != 1 {
			t.Fatalf("authorized %d synthetic sends", sends)
		}
	}}
	result, err := store.ExecuteClaimed(f.ctx, lease, generator, id, key)
	if err != nil || result.Saved.Status != "ready" {
		t.Fatal(result, err)
	}
	replay, err := store.ExecuteClaimed(f.ctx, lease, generator, id, key)
	if err != nil || replay.Skipped != "request_replayed" || generator.calls != 1 {
		t.Fatal(replay, err, generator.calls)
	}
}

func TestClaimedDispatchChecksExpiryAfterLockWait(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	if _, err := store.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	lease, err := store.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	const id = "synthetic-expired-dispatch"
	work, err := store.begin(f.ctx, id, key, lease.OwnerToken)
	if err != nil {
		t.Fatal(err)
	}
	reservation := reserveTranslation(t, f, id)
	request := translation.Request{RequestID: id, Key: key, Original: work.Original}

	before := tableCounts(t, f)
	ctx, cancel := context.WithTimeout(f.ctx, 4*time.Second)
	defer cancel()
	lock, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(f.ctx)
	if _, err := lock.Exec(ctx, `SELECT id FROM translations WHERE target_language=$1 FOR UPDATE`, key.Target); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- store.DispatchClaimed(ctx, lease, request, reservation) }()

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
		case err := <-done:
			t.Fatalf("dispatch returned before the lock wait: %v", err)
		case <-ctx.Done():
			t.Fatal("dispatch did not reach the translation lock")
		case <-poll.C:
		}
	}
	if _, err := lock.Exec(ctx, `UPDATE translation_job_leases SET expires_at=clock_timestamp()-interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	requireError(t, <-done, providerbudget.ErrState)
	checkReservationState(t, f, reservation.ID, "reserved")
	if got := tableCounts(t, f); got != before {
		t.Fatalf("expired dispatch changed translation history: %v", got)
	}
}

func checkReservationState(t *testing.T, f fixture, id, want string) {
	t.Helper()
	var got string
	if err := f.pool.QueryRow(f.ctx, `SELECT state FROM provider_attempts WHERE id=$1`, id).Scan(&got); err != nil || got != want {
		t.Fatalf("reservation state=%q, want %q: %v", got, want, err)
	}
}
