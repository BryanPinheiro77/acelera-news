package checking

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrStopRound tells RunRound to stop without checking more candidates, for
// example when the publication or provider gate is closed or the budget ran out.
var ErrStopRound = errors.New("checking round stopped")

type RoundResult struct {
	Selected, Checked, Failed int
	Stopped                   bool
}

// Round runs one bounded checking round. Check performs one attempt and is
// expected to record its own outcome; RunRound only orders and bounds them.
type Round struct {
	Select func(context.Context, int) ([]Candidate, error)
	Check  func(ctx context.Context, runID, attemptID string, c Candidate) error
	Now    func() time.Time
}

// RunRound selects candidates and checks each once under a fresh run ID.
func (r Round) RunRound(ctx context.Context) (RoundResult, error) {
	var result RoundResult
	candidates, err := r.Select(ctx, MaxPerRound)
	if err != nil {
		return result, err
	}
	result.Selected = len(candidates)
	if len(candidates) == 0 {
		return result, nil
	}
	runID := RunID(r.Now())
	for _, c := range candidates {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		err := r.Check(ctx, runID, AttemptID(runID, c), c)
		switch {
		case err == nil:
			result.Checked++
		case errors.Is(err, ErrStopRound):
			result.Stopped = true
			return result, nil
		case ctx.Err() != nil:
			return result, ctx.Err()
		default:
			// The attempt recorded its own failure; continue with the next one.
			result.Failed++
		}
	}
	return result, nil
}

// RunID is check-<UTC hour>-<random>, at most 64 identifier characters.
func RunID(now time.Time) string {
	return "check-" + now.UTC().Format("2006010215") + "-" + strings.ToLower(rand.Text()[:8])
}

// AttemptID is <run>-a<article>-v<version>; a later round never reuses it.
func AttemptID(runID string, c Candidate) string {
	return fmt.Sprintf("%s-a%d-v%d", runID, c.ArticleID, c.ContentVersion)
}
