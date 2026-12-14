package translationstorage

import (
	"context"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
)

const maxRecoverySweep = 32

// RecoverExpired finds current attempts whose job lease expired without a
// result and records their outcome through RecoverExpiredAttempt, so readers
// stop seeing them as in progress. A reservation still pending in the budget
// ledger is left for a later sweep. It never re-dispatches a provider call.
func (s *Store) RecoverExpired(ctx context.Context, limit int) (examined, recorded int, err error) {
	if limit < 1 || limit > maxRecoverySweep {
		return 0, 0, ErrInvalid
	}
	if s == nil || s.pool == nil {
		return 0, 0, ErrUnavailable
	}
	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := s.pool.Query(queryCtx, `SELECT a.request_id
		FROM translations t
		JOIN translation_job_leases l ON l.translation_id=t.id
		JOIN translation_attempts a ON a.id=t.current_attempt_id
		WHERE l.expires_at<=clock_timestamp()
		AND NOT EXISTS (SELECT 1 FROM translation_results r WHERE r.attempt_id=a.id)
		ORDER BY l.expires_at, a.id LIMIT $1`, limit)
	if err != nil {
		return 0, 0, database.WithContextCause(queryCtx, ErrUnavailable)
	}
	var requests []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, 0, ErrUnavailable
		}
		requests = append(requests, id)
	}
	rows.Close()
	if rows.Err() != nil {
		return 0, 0, database.WithContextCause(queryCtx, ErrUnavailable)
	}
	for _, id := range requests {
		done, err := s.RecoverExpiredAttempt(ctx, id)
		if err != nil {
			return examined, recorded, err
		}
		examined++
		if done {
			recorded++
		}
	}
	return examined, recorded, nil
}
