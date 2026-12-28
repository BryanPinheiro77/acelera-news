package newsletterdelivery

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletter"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/jackc/pgx/v5"
)

// MaxRankingAttempts bounds paid rankings for one Monday edition, across
// restarts and workers (ADR 0053).
const MaxRankingAttempts = 3

var ErrRankingAttempts = errors.New("newsletter ranking attempts exhausted for this edition")

// countingAssessor records whether a ranking reached the provider.
type countingAssessor struct {
	inner   newsletter.Assessor
	calls   int
	refused bool
}

func (a *countingAssessor) AssessNewsletter(ctx context.Context, request newsletter.Request) (newsletter.Response, error) {
	a.calls++
	response, err := a.inner.AssessNewsletter(ctx, request)
	// The budget refuses before any provider request is sent; a provider
	// account refusal (balance, key) is not charged and says nothing about
	// the ranking either.
	a.refused = err != nil && (errors.Is(err, providerbudget.ErrPricing) || errors.Is(err, providerbudget.ErrDollars) ||
		errors.Is(err, providerbudget.ErrHalted) || errors.Is(err, providerbudget.ErrRunLimit) ||
		errors.Is(err, providerbudget.ErrDayLimit) || errors.Is(err, providerbudget.ErrBusy) ||
		errors.Is(err, providerbudget.ErrAccount))
	return response, err
}

// selection returns the stored ranking for cutoff, or ranks it with assessor
// within MaxRankingAttempts. An attempt is reserved and committed before any
// paid call, so a crash still counts it; it is returned only when the ranking
// never reached the provider. A stored selection is reused as is and still
// revalidated by Prepare.
func (s *Service) selection(ctx context.Context, cutoff time.Time, assessor newsletter.Assessor) (newsletter.Selection, error) {
	var stored []byte
	var attempts int
	err := s.store.pool.QueryRow(ctx, `SELECT attempts,selection FROM newsletter_rankings WHERE cutoff=$1`, cutoff).Scan(&attempts, &stored)
	if err != nil && err != pgx.ErrNoRows {
		return newsletter.Selection{}, ErrUnavailable
	}
	if stored != nil {
		var selection newsletter.Selection
		if json.Unmarshal(stored, &selection) != nil || !selection.Cutoff.Equal(cutoff) {
			return newsletter.Selection{}, ErrInvalid
		}
		return selection, nil
	}
	if assessor == nil {
		return newsletter.Selection{}, newsletter.ErrInvalid
	}
	tag, err := s.store.pool.Exec(ctx, `INSERT INTO newsletter_rankings(cutoff,attempts) VALUES($1,1)
		ON CONFLICT(cutoff) DO UPDATE SET attempts=newsletter_rankings.attempts+1,updated_at=now()
		WHERE newsletter_rankings.attempts<$2 AND newsletter_rankings.selection IS NULL`, cutoff, MaxRankingAttempts)
	if err != nil {
		return newsletter.Selection{}, ErrUnavailable
	}
	if tag.RowsAffected() == 0 {
		return newsletter.Selection{}, ErrRankingAttempts
	}
	counted := &countingAssessor{inner: assessor}
	selection, err := newsletter.PrepareRanking(ctx, s.store.pool, cutoff, counted)
	if err != nil {
		if counted.calls == 0 || counted.calls == 1 && counted.refused {
			release, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _ = s.store.pool.Exec(release, `UPDATE newsletter_rankings SET attempts=attempts-1,updated_at=now() WHERE cutoff=$1 AND attempts>0`, cutoff)
		}
		return newsletter.Selection{}, err
	}
	body, err := json.Marshal(selection)
	if err != nil || len(body) > 1<<20 {
		return newsletter.Selection{}, ErrInvalid
	}
	if _, err := s.store.pool.Exec(ctx, `UPDATE newsletter_rankings SET selection=$2::jsonb,updated_at=now() WHERE cutoff=$1`, cutoff, body); err != nil {
		return newsletter.Selection{}, ErrUnavailable
	}
	return selection, nil
}
