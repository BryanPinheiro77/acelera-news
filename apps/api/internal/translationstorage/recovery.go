package translationstorage

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// RecoverExpiredAttempt records an uncertain outcome for an incomplete current
// attempt with an expired job lease. It leaves existing results and all budget
// records intact. No sender or retry is authorized by recovery. A false result
// with no error means there was nothing to record for the supplied attempt.
// After an ambiguous commit, repeating recovery is safe.
func (s *Store) RecoverExpiredAttempt(ctx context.Context, requestID string) (bool, error) {
	if !token(requestID, false) {
		return false, ErrInvalid
	}
	outcome := Completion{Outcome: "failed", Reason: "uncertain_execution"}
	fingerprint, err := outcome.fingerprint()
	if err != nil {
		return false, err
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
		tag, err := tx.Exec(ctx, `INSERT INTO translation_results(attempt_id,outcome,reason,submission_hash)
			SELECT t.current_attempt_id,$2,$3,$4
			FROM translations t JOIN translation_job_leases l ON l.translation_id=t.id
			WHERE t.current_attempt_id=$1 AND l.expires_at<=clock_timestamp()
			ON CONFLICT (attempt_id) DO NOTHING`, attempt.ID, outcome.Outcome, outcome.Reason, fingerprint[:])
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
