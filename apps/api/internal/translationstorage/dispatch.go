package translationstorage

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"github.com/jackc/pgx/v5"
)

// dispatchClaimed authorizes a single send for the exact current attempt and
// source text. It returns success only after the shared budget commit.
func (s *Store) dispatchClaimed(ctx context.Context, lease JobLease, request translation.Request, reservation providerbudget.Reservation) error {
	id, err := translation.OperationID(request.RequestID)
	if err != nil || id != reservation.ID || reservation.Operation != "translate" || !validKey(request.Key) {
		return ErrInvalid
	}
	if !token(lease.OwnerToken, false) {
		return ErrJobLeaseLost
	}
	if s == nil || s.pool == nil || s.admit == nil {
		return ErrUnavailable
	}
	ledger := providerbudget.Store{Pool: s.pool}
	return ledger.DispatchTranslation(ctx, id, reservation.Owner, func(ctx context.Context, tx pgx.Tx) (time.Time, error) {
		var deadline time.Time
		article, err := lockArticleScope(ctx, tx, request.Key.ArticleID, request.Key.Scope)
		if err != nil {
			return deadline, err
		}
		if article.key != request.Key.Snapshot || article.original != request.Original {
			return deadline, ErrStale
		}
		if !s.admitted(article) {
			return deadline, ErrNotAdmitted
		}
		attempt, err := readAttempt(ctx, tx, request.RequestID)
		if err != nil {
			return deadline, err
		}
		if attempt.Key != request.Key {
			return deadline, ErrConflict
		}
		// Completion and takeover also lock the article. The lease row lock
		// keeps its deadline stable until the budget mutation tests DB time.
		var incomplete bool
		err = tx.QueryRow(ctx, `SELECT l.expires_at,
			NOT EXISTS (SELECT 1 FROM translation_results r WHERE r.attempt_id=$1)
			FROM translations t JOIN translation_job_leases l ON l.translation_id=t.id
			WHERE t.current_attempt_id=$1 AND l.owner_token=$2
			FOR UPDATE OF t FOR SHARE OF l`, attempt.ID, lease.OwnerToken).Scan(&deadline, &incomplete)
		if errors.Is(err, pgx.ErrNoRows) {
			return deadline, ErrJobLeaseLost
		}
		if err != nil {
			return deadline, ErrUnavailable
		}
		if !incomplete {
			return deadline, ErrConflict
		}
		return deadline, nil
	})
}
