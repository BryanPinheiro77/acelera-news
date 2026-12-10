package providerbudget

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Recover is safe to call from competing workers, including before a new Reserve.
// The database clock and the dispatch gate decide which transition wins. No
// operation ID is replayed and no provider-side cancellation is claimed.
func (s Store) Recover(ctx context.Context) error {
	return s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var id, state, run string
		var day time.Time
		err := tx.QueryRow(ctx, `SELECT id,state,run_id,day FROM provider_attempts
            WHERE state IN ('reserved','dispatched','unknown') AND recover_after<=clock_timestamp()`).
			Scan(&id, &state, &run, &day)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return ErrUnavailable
		}
		if state == "reserved" {
			if err := refundCurrency(ctx, tx, id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE provider_budget_runs SET used=used-1 WHERE id=$1`, run); err != nil {
				return ErrUnavailable
			}
			if _, err := tx.Exec(ctx, `UPDATE provider_budget_days SET used=used-1 WHERE day=$1`, day); err != nil {
				return ErrUnavailable
			}
			state = "canceled"
		} else {
			state = "abandoned_unknown"
		}
		if _, err := tx.Exec(ctx, `UPDATE provider_attempts SET state=$2,updated_at=clock_timestamp() WHERE id=$1`, id, state); err != nil {
			return ErrUnavailable
		}
		return nil
	})
}
