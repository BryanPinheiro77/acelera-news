package translationstorage

import (
	"errors"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

// History is append-only, so tests shorten the interval instead of
// backdating results: ageResults lets every recorded result count as old.
func ageResults(t *testing.T, f fixture) {
	t.Helper()
	// The previous execution's one-minute lease also ends.
	expireFixtureLease(t, f)
	retryAfter = 0
	t.Cleanup(func() { retryAfter = RetryAfter })
}

func currentStatus(t *testing.T, f fixture, id int64) (string, string) {
	t.Helper()
	var outcome, reason string
	if err := f.pool.QueryRow(f.ctx, `SELECT r.outcome,r.reason FROM translations t JOIN translation_results r ON r.attempt_id=t.current_attempt_id WHERE t.id=$1`, id).Scan(&outcome, &reason); err != nil {
		t.Fatal(err)
	}
	return outcome, reason
}

func TestQueueRetriesBudgetDenialsAfterTheRetryInterval(t *testing.T) {
	f, store, _, _ := repositoryFixture(t)
	id := f.translation(t, "es")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id) VALUES($1)`, id); err != nil {
		t.Fatal(err)
	}
	generator := &localGenerator{failure: &translation.Failure{Reason: "budget_denied"}}
	if _, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 1); !errors.Is(err, translation.ErrGeneration) {
		t.Fatal(err)
	}
	if outcome, reason := currentStatus(t, f, id); outcome != "failed" || reason != "budget_denied" {
		t.Fatal(outcome, reason)
	}
	// Within the interval nothing is retried, even with the lease gone.
	expireFixtureLease(t, f)
	if result, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 1); err != nil || result.Claimed != 0 {
		t.Fatal("retried before the interval", result, err)
	}
	ageResults(t, f)
	generator.failure = nil
	if result, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 1); err != nil || result.Claimed != 1 {
		t.Fatal("budget denial was not retried", result, err)
	}
	if outcome, _ := currentStatus(t, f, id); outcome != "ready" || generator.calls != 2 {
		t.Fatal(outcome, generator.calls)
	}
	// A ready translation never runs again.
	ageResults(t, f)
	if result, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 1); err != nil || result.Claimed != 0 {
		t.Fatal("ready translation was retried", result, err)
	}
}

func TestQueueBoundsChargedFailuresAndNeverRetriesUncertainSends(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	invalid := f.translation(t, "es")
	uncertain := f.translation(t, "pt-BR")
	// The uncertain key is first in the queue and fails with an unknown error: an uncertain send.
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id,enqueued_at) VALUES($1,now()-interval '1 minute'),($2,now()-interval '2 minutes')`, invalid, uncertain); err != nil {
		t.Fatal(err)
	}
	generator := &localGenerator{failure: errors.New("connection reset after send")}
	if _, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 1); !errors.Is(err, translation.ErrGeneration) {
		t.Fatal(err)
	}
	if _, reason := currentStatus(t, f, uncertain); reason != "uncertain_execution" {
		t.Fatal(reason)
	}
	generator.failure = nil
	generator.invalid = true
	for try := 1; try <= MaxChargedFailures; try++ {
		ageResults(t, f)
		result, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 1)
		if !errors.Is(err, translation.ErrOutput) || result.Claimed != 1 {
			t.Fatalf("try %d: %+v %v", try, result, err)
		}
	}
	ageResults(t, f)
	generator.invalid = false
	if result, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 2); err != nil || result.Claimed != 0 {
		t.Fatal("retried past the charged-failure bound or an uncertain send", result, err)
	}
	if generator.calls != 1+MaxChargedFailures {
		t.Fatal(generator.calls)
	}
	// Explicit claims follow the same policy.
	key.Target = "es"
	if _, err := store.ClaimUnstarted(f.ctx, key); !errors.Is(err, ErrConflict) {
		t.Fatal("explicit claim bypassed the retry bound", err)
	}
}
