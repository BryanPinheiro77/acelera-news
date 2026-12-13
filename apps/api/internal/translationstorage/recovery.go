package translationstorage

import (
	"context"
	"errors"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"

	"github.com/jackc/pgx/v5"
)

// RecoverExpiredAttempt reconciles one incomplete current attempt with an
// expired job lease. A canceled provider reservation proves an unsent attempt;
// a still-reserved operation waits for the ledger's pre-dispatch recovery.
// All other provider histories remain uncertain. This operation leaves budget
// records intact and never grants another attempt or send. Repeating it after
// an unconfirmed commit is safe.
func (s *Store) RecoverExpiredAttempt(ctx context.Context, requestID string) (bool, error) {
	operationID, err := translation.OperationID(requestID)
	if err != nil {
		return false, ErrInvalid
	}
	var recorded bool
	err = s.transaction(ctx, requestID, func(ctx context.Context, tx pgx.Tx) error {
		attempt, err := readAttempt(ctx, tx, requestID)
		if err != nil {
			return err
		}
		// Use the same locks as completion and takeover. Recovery appends an
		// execution fact and does not need permission to read the original.
		if _, err := lockArticle(ctx, tx, attempt.Key.ArticleID); err != nil {
			return err
		}
		var state string
		err = tx.QueryRow(ctx, `SELECT COALESCE(p.state,'')
			FROM translations t JOIN translation_job_leases l ON l.translation_id=t.id
			LEFT JOIN provider_attempts p ON p.id=$2 AND p.operation='translate'
			WHERE t.current_attempt_id=$1 AND l.expires_at<=clock_timestamp()
			AND NOT EXISTS (SELECT 1 FROM translation_results r WHERE r.attempt_id=$1)`, attempt.ID, operationID).Scan(&state)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return ErrUnavailable
		}
		// Only the ledger changes a reservation to canceled and releases its
		// charge. Canceled is terminal, so that proof cannot be invalidated
		// by dispatch. A concurrent cancellation of a reserved row simply
		// becomes visible when recovery is called again.
		if state == "reserved" {
			return nil
		}
		outcome := Completion{Outcome: "failed", Reason: "uncertain_execution"}
		if state == "canceled" {
			outcome = Completion{Outcome: "canceled", Reason: "canceled"}
		}
		fingerprint, err := outcome.fingerprint()
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO translation_results(attempt_id,outcome,reason,submission_hash)
			VALUES($1,$2,$3,$4) ON CONFLICT (attempt_id) DO NOTHING`, attempt.ID, outcome.Outcome, outcome.Reason, fingerprint[:])
		if err != nil {
			return ErrUnavailable
		}
		recorded = tag.RowsAffected() == 1
		return nil
	})
	if err != nil {
		return false, err
	}
	return recorded, nil
}
