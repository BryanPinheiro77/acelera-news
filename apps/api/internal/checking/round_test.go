package checking

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"
)

var identifierPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func TestRunAndAttemptIDsFitHistoryConstraints(t *testing.T) {
	now := time.Date(2026, 12, 14, 15, 4, 5, 0, time.FixedZone("BRT", -3*3600))
	run := RunID(now)
	if len(run) > 64 || !identifierPattern.MatchString(run) || run[:16] != "check-2026121418" {
		t.Fatal(run)
	}
	if RunID(now) == run {
		t.Fatal("run IDs must not repeat within an hour")
	}
	attempt := AttemptID(run, Candidate{ArticleID: 9_223_372_036_854_775_807, ContentVersion: 2_147_483_647})
	if len(attempt) > 128 || !identifierPattern.MatchString(attempt) {
		t.Fatal(attempt)
	}
}

func TestRunRoundChecksEachCandidateOnceInOrder(t *testing.T) {
	var seen []int64
	var runs = map[string]bool{}
	r := Round{
		Select: func(_ context.Context, limit int) ([]Candidate, error) {
			if limit != MaxPerRound {
				t.Errorf("limit %d", limit)
			}
			return []Candidate{{3, 1}, {2, 1}, {1, 4}}, nil
		},
		Check: func(_ context.Context, runID, attemptID string, c Candidate) error {
			runs[runID] = true
			if attemptID != AttemptID(runID, c) {
				t.Errorf("attempt %s", attemptID)
			}
			seen = append(seen, c.ArticleID)
			if c.ArticleID == 2 {
				return errors.New("synthetic provider failure")
			}
			return nil
		},
		Now: time.Now,
	}
	got, err := r.RunRound(context.Background())
	if err != nil || got != (RoundResult{Selected: 3, Checked: 2, Failed: 1}) || len(runs) != 1 || len(seen) != 3 || seen[0] != 3 {
		t.Fatal(got, err, seen, runs)
	}
}

func TestRunRoundStopsOnGateOrCancellation(t *testing.T) {
	calls := 0
	r := Round{
		Select: func(context.Context, int) ([]Candidate, error) { return []Candidate{{1, 1}, {2, 1}}, nil },
		Check: func(context.Context, string, string, Candidate) error {
			calls++
			return ErrStopRound
		},
		Now: time.Now,
	}
	got, err := r.RunRound(context.Background())
	if err != nil || !got.Stopped || calls != 1 {
		t.Fatal(got, err, calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.RunRound(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	empty := Round{Select: func(context.Context, int) ([]Candidate, error) { return nil, nil },
		Check: func(context.Context, string, string, Candidate) error { t.Fatal("checked nothing"); return nil }, Now: time.Now}
	if got, err := empty.RunRound(context.Background()); err != nil || got.Selected != 0 {
		t.Fatal(got, err)
	}
	failing := Round{Select: func(context.Context, int) ([]Candidate, error) { return nil, ErrUnavailable }, Now: time.Now}
	if _, err := failing.RunRound(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}
