package newsletterdelivery

import (
	"context"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletter"
	"github.com/jackc/pgx/v5"
)

// RunWeekly is a single bounded scheduling pass; the worker's newsletter stage
// calls it every 15 minutes (ADR 0053), and it acts within 24 hours of Monday
// 09:00. The stored ranking, edition and per-recipient reservations survive
// process restarts.
func (s *Service) RunWeekly(ctx context.Context, now time.Time, assessor newsletter.Assessor) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if !s.Enabled() {
		return 0, ErrDisabled
	}
	cutoff, err := ScheduledCutoff(now)
	if err != nil {
		return 0, err
	}
	if now.Sub(cutoff) >= 24*time.Hour {
		return 0, nil
	}
	if _, err = s.Cleanup(ctx); err != nil {
		return 0, err
	}
	var id string
	err = s.store.pool.QueryRow(ctx, `SELECT id FROM newsletter_editions WHERE cutoff=$1`, cutoff).Scan(&id)
	if err == pgx.ErrNoRows {
		selection, err := s.selection(ctx, cutoff, assessor)
		if err != nil {
			return 0, err
		}
		id, err = s.Prepare(ctx, selection)
		if err != nil {
			return 0, err
		}
	} else if err != nil {
		return 0, ErrUnavailable
	}
	return s.DeliverPass(ctx, id, now)
}
