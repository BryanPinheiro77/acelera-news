package providerbudget

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// charge changes all four allowances against the attempt's original periods.
// It is called only under the shared transaction gate. No floating-point math.
func charge(ctx context.Context, tx pgx.Tx, run string, day, month time.Time, delta int64, enforce bool) error {
	statements := []struct {
		sql   string
		key   any
		limit int64
	}{
		{`UPDATE provider_budget_runs SET usd_nanos=usd_nanos+$2 WHERE id=$1 AND (NOT $3 OR usd_nanos+$2<=$4)`, run, RunUSDNanos},
		{`UPDATE provider_budget_days SET usd_nanos=usd_nanos+$2 WHERE day=$1 AND (NOT $3 OR usd_nanos+$2<=$4)`, day, DayUSDNanos},
		{`UPDATE provider_budget_months SET usd_nanos=usd_nanos+$2 WHERE month=$1 AND (NOT $3 OR usd_nanos+$2<=$4)`, month, MonthUSDNanos},
		{`UPDATE provider_budget_experiment SET usd_nanos=usd_nanos+$2 WHERE id=$1 AND (NOT $3 OR usd_nanos+$2<=$4)`, 1, ExperimentUSDNanos},
	}
	if !strings.HasPrefix(run, ExperimentRunPrefix) {
		statements = statements[:3] // Production runs never touch the experiment allowance.
	}
	for _, statement := range statements {
		r, err := tx.Exec(ctx, statement.sql, statement.key, delta, enforce, statement.limit)
		if err != nil {
			return ErrUnavailable
		}
		if r.RowsAffected() != 1 {
			if enforce {
				return ErrDollars
			}
			return ErrUnavailable
		}
	}
	return nil
}

func refundCurrency(ctx context.Context, tx pgx.Tx, id string) error {
	var run string
	var day time.Time
	var month *time.Time
	var amount int64
	if err := tx.QueryRow(ctx, `SELECT run_id,day,month,charged_nanos FROM provider_attempts WHERE id=$1`, id).Scan(&run, &day, &month, &amount); err != nil {
		return ErrUnavailable
	}
	// Legacy unsent reservations predate monetary accounting.
	if amount == 0 && month == nil {
		return nil
	}
	if month == nil {
		return ErrUnavailable
	}
	if err := charge(ctx, tx, run, day, *month, -amount, false); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE provider_attempts SET charged_nanos=0 WHERE id=$1`, id)
	if err != nil {
		return ErrUnavailable
	}
	return nil
}

// settle retains worst-case charges for missing usage and uncertain/late results.
// A usage overrun is persisted along with a global stop flag, not rolled back.
func settle(ctx context.Context, tx pgx.Tx, id, outcome string, usage *Usage, late bool) (bool, error) {
	if usage == nil {
		return false, nil
	}
	var run string
	var day time.Time
	var month *time.Time
	var reserved, current, input, output, inputRate, outputRate, fixed int64
	err := tx.QueryRow(ctx, `SELECT run_id,day,month,reserved_nanos,charged_nanos,
        COALESCE(input_bound,0),COALESCE(output_bound,0),COALESCE(input_rate,0),COALESCE(output_rate,0),COALESCE(fixed_rate,0)
        FROM provider_attempts WHERE id=$1`, id).Scan(&run, &day, &month, &reserved, &current, &input, &output, &inputRate, &outputRate, &fixed)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrState
	}
	if err != nil || month == nil {
		return false, ErrUnavailable
	}
	// Saturation records an exceptional stop without overflowing bigint arithmetic.
	calculated := fixed
	for _, pair := range [][2]int64{{usage.Prompt, inputRate}, {usage.Completion, outputRate}} {
		if pair[1] > 0 && pair[0] > (math.MaxInt64-calculated)/pair[1] {
			calculated = math.MaxInt64
			break
		}
		calculated += pair[0] * pair[1]
	}
	overrun := usage.Prompt > input || usage.Completion > output || calculated > reserved
	// Search/Fetch are fixed-price. Unexpected token metadata does not authorize
	// repricing an unsupported provider billing contract.
	if fixed > 0 {
		calculated = reserved
		overrun = usage.Total > 0
	}
	target := calculated
	if outcome == "unknown" || late {
		target = max(current, reserved, calculated)
	}
	if overrun {
		target = max(current, reserved, calculated)
		if _, err := tx.Exec(ctx, `UPDATE provider_budget_gate SET halted=true WHERE id=1`); err != nil {
			return false, ErrUnavailable
		}
	}
	// Normal bounds are tiny. Pathological usage cannot safely increment finite
	// counters; retain the reservation and persist the discrepancy/usage instead.
	if target > 1_000_000_000_000 {
		target = max(current, reserved)
	}
	if target != current {
		if err := charge(ctx, tx, run, day, *month, target-current, false); err != nil {
			return false, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE provider_attempts SET charged_nanos=$2,overrun=overrun OR $3 WHERE id=$1`, id, target, overrun); err != nil {
		return false, ErrUnavailable
	}
	return overrun, nil
}
