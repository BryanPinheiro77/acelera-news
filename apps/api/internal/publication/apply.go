package publication

import (
	"bytes"
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Apply uses the immutable stored result, never caller/model visibility flags.
// Offline eligibility is accepted here only by the private test activation gate.
// Every real constructor stays disabled until a production policy is approved.
func (s *Store) Apply(ctx context.Context, attempt string) (Result, error) {
	if err := s.gate(); err != nil {
		return Result{}, err
	}
	if !identifier(attempt) {
		return Result{}, ErrInvalid
	}
	key := "apply:" + attempt
	var result Result
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		c, err := loadCheck(ctx, tx, attempt)
		if err != nil {
			return err
		}
		a, err := lockArticle(ctx, tx, c.articleID)
		if err != nil {
			return err
		}
		existing, err := recorded(ctx, tx, key)
		if err == nil {
			result = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if c.applicability != "current" || c.version != a.version || !bytes.Equal(c.hash, a.hash) || c.title != a.title || c.summary != a.summary {
			result, err = ignored(ctx, tx, key, attempt, "ignored_stale", "stale_content", a)
			return err
		}
		var lastOrder int64
		if a.lastAttempt != nil {
			if err := tx.QueryRow(ctx, `SELECT capture_order FROM verification_attempts WHERE id=$1`, *a.lastAttempt).Scan(&lastOrder); err != nil {
				return ErrUnavailable
			}
		}
		if c.order <= a.barrier || c.order <= lastOrder {
			result, err = ignored(ctx, tx, key, attempt, "ignored_superseded", "superseded_check", a)
			return err
		}
		status, evidence, reason := "withheld", "inconclusive", c.reason
		switch {
		case c.outcome == "eligible" && c.reason == "offline_policy_satisfied":
			status, evidence, reason = "published", "passed", ""
		case c.reason == "contradictory_evidence":
			evidence = "failed"
		}
		if status != "published" && (a.status == "published" || a.status == "withdrawn") {
			status = "withdrawn"
		}
		_, err = tx.Exec(ctx, `UPDATE articles SET publication_status=$2,evidence_status=$3,withheld_reason=$4,
            last_verification_attempt_id=$5,publication_action_key=$6 WHERE id=$1`, a.id, status, evidence, reason, attempt, key)
		if err != nil {
			return ErrUnavailable
		}
		result, err = recorded(ctx, tx, key)
		return err
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}
