package newsletterdelivery

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/erasure"
)

// An unsubscribe recorded after a dump is redone once the dump is restored,
// without the log holding the address; a consent the dump already holds from
// after that erasure is kept (#229).
func TestReplayCancelsOnlyTheSubscriptionsErasedAfterADump(t *testing.T) {
	s, ctx := isolated(t)
	recorder := erasure.NewRecorder("synthetic erasure secret, 32+ bytes long")
	s.WithErasureLog(recorder)
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	active(t, s, ctx, "reader@fixture.invalid")
	active(t, s, ctx, "kept@fixture.invalid")
	active(t, s, ctx, "returned@fixture.invalid")
	edition := syntheticEdition(t, s, ctx)
	cutoff, _ := ScheduledCutoff(time.Now())
	_, err := s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET confirmed_at=$1`, cutoff.Add(-time.Second))
	check(t, err)
	var token string
	for range 3 {
		claim, err := s.claim(ctx, edition)
		check(t, err)
		if claim.email == "reader@fixture.invalid" {
			token = claim.token
		}
	}
	check(t, s.Unsubscribe(ctx, token))
	check(t, s.EraseSubscription(ctx, "returned@fixture.invalid"))
	// A link for an already canceled subscription, or an address that never
	// subscribed, records nothing.
	check(t, s.Unsubscribe(ctx, token))
	check(t, s.EraseSubscription(ctx, "never@fixture.invalid"))
	if strings.Contains(log.String(), "fixture.invalid") {
		t.Fatal("the log holds an address")
	}
	records, err := erasure.ReadRecords(&log)
	check(t, err)
	if records.Count(erasure.Newsletter) != 2 {
		t.Fatalf("read %d records, want 2", records.Count(erasure.Newsletter))
	}

	// The restored dump: "reader" as it was before the unsubscribe, and
	// "returned" with a fresh consent given after its erasure.
	restore := func(address string, generationOffset int64) {
		t.Helper()
		identity := recorder.Lookup(records, erasure.Newsletter, address)[0]
		_, err := s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET email=$2, state='active', generation=$3 WHERE id=$1`,
			identity.ID, address, identity.Generation+generationOffset)
		check(t, err)
	}
	restore("reader@fixture.invalid", -1)
	restore("returned@fixture.invalid", 1)

	if n, err := s.ReplayErasures(ctx, recorder, records, false); err != nil || n != 1 {
		t.Fatalf("dry run matched %d: %v", n, err)
	}
	live := func(email string) int {
		return scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE email=$1 AND state IN ('pending','active')`, email)
	}
	if live("reader@fixture.invalid") != 1 {
		t.Fatal("the dry run changed a subscription")
	}
	// The replay finds rows by their recorded identity, not by the recipient
	// key, so a service with another NEWSLETTER_SECRET still erases them.
	other := New(s.store.pool, []byte(strings.Repeat("o", MinSecretBytes)), "")
	if n, err := other.ReplayErasures(ctx, recorder, records, true); err != nil || n != 1 {
		t.Fatalf("replay erased %d: %v", n, err)
	}
	if live("reader@fixture.invalid") != 0 || live("kept@fixture.invalid") != 1 || live("returned@fixture.invalid") != 1 {
		t.Fatal("replay did not cancel only the subscription erased after the dump")
	}
	if n, err := s.ReplayErasures(ctx, recorder, records, true); err != nil || n != 0 {
		t.Fatalf("second replay matched %d: %v", n, err)
	}
}

// A confirmed erasure must change the row it found; a row that changed in
// between fails the replay instead of being counted (#229 review).
func TestEraseRestoredFailsWhenNothingChanged(t *testing.T) {
	s, ctx := isolated(t)
	active(t, s, ctx, "reader@fixture.invalid")
	var id string
	var generation int64
	check(t, s.store.pool.QueryRow(ctx, `SELECT id, generation FROM newsletter_subscriptions`).Scan(&id, &generation))
	if err := s.store.eraseRestored(ctx, id, generation+1); err == nil {
		t.Fatal("a stale generation was reported as erased")
	}
	check(t, s.store.eraseRestored(ctx, id, generation))
	if err := s.store.eraseRestored(ctx, id, generation); err == nil {
		t.Fatal("an already canceled row was reported as erased")
	}
}
