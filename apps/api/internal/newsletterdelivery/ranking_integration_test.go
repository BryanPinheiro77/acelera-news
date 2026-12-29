package newsletterdelivery

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletter"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

func syntheticAssessor(calls *int, fail error) newsletter.Assessor {
	return assessFunc(func(_ context.Context, r newsletter.Request) (newsletter.Response, error) {
		*calls++
		if fail != nil {
			return newsletter.Response{}, fail
		}
		c := r.Candidates[0]
		return newsletter.Response{Version: r.Version, InputID: r.InputID, Items: []newsletter.Assessment{{ID: c.ID, Impact: 4, Reach: 4, Consequence: 4, Reason: "Synthetic assessment", Quote: c.Title, Event: &newsletter.Event{Subject: "synthetic", Action: "announced", Object: fmt.Sprint(c.ID), Quote: c.Title}}}}, nil
	})
}

// ADR 0053: a ranking is paid once per edition. While a highlight waits for
// its Portuguese translation, later passes reuse the stored selection.
func TestRankingIsStoredWhileTheEditionWaits(t *testing.T) {
	s, ctx := isolated(t)
	cutoff, err := ScheduledCutoff(time.Now())
	check(t, err)
	seedSelection(t, s, ctx, cutoff, "en")
	calls := 0
	for range 3 {
		if _, err := s.RunWeekly(ctx, cutoff, syntheticAssessor(&calls, nil)); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("an untranslated edition was prepared: %v", err)
		}
	}
	if calls != 1 || scalar(t, s, ctx, `SELECT attempts FROM newsletter_rankings`) != 1 || scalar(t, s, ctx, `SELECT count(*) FROM newsletter_editions`) != 0 {
		t.Fatalf("ranking repeated: %d calls", calls)
	}
}

// Failed rankings that reached the provider are capped per edition, also for
// a restarted worker; a budget refusal before any request is not counted.
func TestRankingAttemptsAreCappedAcrossRestarts(t *testing.T) {
	s, ctx := isolated(t)
	cutoff, err := ScheduledCutoff(time.Now())
	check(t, err)
	seedSelection(t, s, ctx, cutoff)
	calls := 0
	refused := fmt.Errorf("synthetic refusal: %w", providerbudget.ErrBusy)
	if _, err := s.RunWeekly(ctx, cutoff, syntheticAssessor(&calls, refused)); !errors.Is(err, providerbudget.ErrBusy) || scalar(t, s, ctx, `SELECT attempts FROM newsletter_rankings`) != 0 {
		t.Fatalf("budget refusal counted as an attempt: %v", err)
	}
	// A provider account refusal (balance, key) is not charged either (#224).
	account := fmt.Errorf("synthetic balance: %w", providerbudget.ErrAccount)
	if _, err := s.RunWeekly(ctx, cutoff, syntheticAssessor(&calls, account)); !errors.Is(err, providerbudget.ErrAccount) || scalar(t, s, ctx, `SELECT attempts FROM newsletter_rankings`) != 0 {
		t.Fatalf("account refusal counted as an attempt: %v", err)
	}
	failure := errors.New("synthetic provider failure")
	for range MaxRankingAttempts {
		if _, err := s.RunWeekly(ctx, cutoff, syntheticAssessor(&calls, failure)); !errors.Is(err, failure) {
			t.Fatal(err)
		}
	}
	restarted := New(s.store.pool, s.store.secret, s.origin)
	restarted.enabled, restarted.sender = true, s.sender
	before := calls
	if _, err := restarted.RunWeekly(ctx, cutoff, syntheticAssessor(&calls, nil)); !errors.Is(err, ErrRankingAttempts) || calls != before {
		t.Fatalf("restart regained attempts: %v, %d calls", err, calls-before)
	}
	if scalar(t, s, ctx, `SELECT attempts FROM newsletter_rankings`) != MaxRankingAttempts {
		t.Fatal("attempts changed after the cap")
	}
	_, err = s.store.pool.Exec(ctx, `UPDATE newsletter_rankings SET cutoff=cutoff-interval '91 days'`)
	check(t, err)
	check(t, func() error { _, err := s.Cleanup(ctx); return err }())
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_rankings`) != 0 {
		t.Fatal("old rankings kept past 90 days")
	}
}

// Without an assessor a new ranking is refused, not attempted; a stored
// selection still serves later passes.
func TestRankingWithoutAnAssessorIsRefused(t *testing.T) {
	s, ctx := isolated(t)
	cutoff, err := ScheduledCutoff(time.Now())
	check(t, err)
	seedSelection(t, s, ctx, cutoff, "en")
	if _, err := s.RunWeekly(ctx, cutoff, nil); !errors.Is(err, newsletter.ErrInvalid) || scalar(t, s, ctx, `SELECT count(*) FROM newsletter_rankings`) != 0 {
		t.Fatalf("nil assessor: %v", err)
	}
	calls := 0
	_, _ = s.RunWeekly(ctx, cutoff, syntheticAssessor(&calls, nil))
	if _, err := s.RunWeekly(ctx, cutoff, nil); !errors.Is(err, ErrUnavailable) || calls != 1 {
		t.Fatalf("stored selection not reused without an assessor: %v", err)
	}
}
