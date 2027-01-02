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
// without the log holding the address (#229).
func TestReplayCancelsSubscriptionsErasedAfterADump(t *testing.T) {
	s, ctx := isolated(t)
	recorder := erasure.NewRecorder("synthetic erasure secret, 32+ bytes long")
	s.WithErasureLog(recorder)
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	active(t, s, ctx, "reader@fixture.invalid")
	active(t, s, ctx, "kept@fixture.invalid")
	edition := syntheticEdition(t, s, ctx)
	cutoff, _ := ScheduledCutoff(time.Now())
	_, err := s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET confirmed_at=$1`, cutoff.Add(-time.Second))
	check(t, err)
	var token string
	for range 2 {
		claim, err := s.claim(ctx, edition)
		check(t, err)
		if claim.email == "reader@fixture.invalid" {
			token = claim.token
		}
	}
	check(t, s.Unsubscribe(ctx, token))
	check(t, s.EraseSubscription(ctx, "erased@fixture.invalid"))
	// A link for an already canceled subscription records nothing.
	check(t, s.Unsubscribe(ctx, token))
	if strings.Contains(log.String(), "fixture.invalid") {
		t.Fatal("the log holds an address")
	}

	// Restoring a dump taken before the unsubscribe brings the subscription back.
	_, err = s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET email='reader@fixture.invalid', state='active' WHERE recipient_key=$1`, recipientKey(s.store.secret, "reader@fixture.invalid"))
	check(t, err)
	records, err := erasure.ReadRecords(&log)
	check(t, err)
	if records.Count() != 2 {
		t.Fatalf("read %d records, want 2", records.Count())
	}
	if n, err := s.ReplayErasures(ctx, recorder, records, false); err != nil || n != 1 {
		t.Fatalf("dry run matched %d: %v", n, err)
	}
	live := func(email string) int {
		return scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE email=$1 AND state IN ('pending','active')`, email)
	}
	if live("reader@fixture.invalid") != 1 {
		t.Fatal("the dry run changed a subscription")
	}
	if n, err := s.ReplayErasures(ctx, recorder, records, true); err != nil || n != 1 {
		t.Fatalf("replay erased %d: %v", n, err)
	}
	if live("reader@fixture.invalid") != 0 || live("kept@fixture.invalid") != 1 {
		t.Fatal("replay did not cancel only the erased subscription")
	}
	// Replaying again is harmless.
	if n, err := s.ReplayErasures(ctx, recorder, records, true); err != nil || n != 0 {
		t.Fatalf("second replay matched %d: %v", n, err)
	}
}
