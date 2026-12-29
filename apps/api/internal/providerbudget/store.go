// Package providerbudget provides durable offline provider-attempt accounting.
// It does not activate a provider or schedule work; paid execution needs an
// enabled client (cmd/qualify, or cmd/worker under ADR 0043) and a price review.
package providerbudget

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/pipelinelog"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const PerRun = 32
const PerDay = 4000

var (
	ErrInvalid     = errors.New("invalid provider budget input")
	ErrUnavailable = errors.New("provider budget storage unavailable")
	ErrDuplicate   = errors.New("provider operation already reserved")
	ErrBusy        = errors.New("an unresolved provider attempt exists")
	ErrRunLimit    = errors.New("provider run limit exhausted")
	ErrDayLimit    = errors.New("provider daily limit exhausted")
	ErrState       = errors.New("provider attempt transition refused")
)

type Usage struct {
	Prompt     int64
	Completion int64
	Total      int64
}

func (u Usage) valid() bool {
	return u.Prompt >= 0 && u.Completion >= 0 && u.Total >= u.Prompt && u.Total-u.Prompt == u.Completion
}

type Reservation struct {
	ID        string
	RunID     string
	Operation string
	Day       time.Time
	Owner     string
	Deadline  time.Time
}

// Store must use the same application database for all provider operations.
// Run and operation IDs are backend-owned; no reader-facing API accepts them.
type Store struct{ Pool *pgxpool.Pool }

func identifier(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// transaction holds the shared gate only for database operations. Errors expose
// no database DSN or provider content. An uncertain commit must never be dispatched.
func (s Store) transaction(ctx context.Context, f func(context.Context, pgx.Tx) error) error {
	if s.Pool == nil {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Each statement after acquiring the gate must see its predecessor's commit.
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		// Rollback is also called after commit, where pgx returns ErrTxClosed.
		_ = tx.Rollback(cleanup)
	}()
	var gate int
	if err := tx.QueryRow(ctx, `SELECT id FROM provider_budget_gate WHERE id=1 FOR UPDATE`).Scan(&gate); err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	if err := f(ctx, tx); err != nil {
		if errors.Is(err, ErrUnavailable) {
			return database.WithContextCause(ctx, err)
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	return nil
}

// Reserve charges the database's UTC day and the entire run atomically. Duplicate
// IDs fail closed; they never grant another dispatch, including after cancellation.
func (s Store) Reserve(ctx context.Context, runID, id, operation string, quotes ...Quote) (_ Reservation, resultErr error) {
	started := time.Now()
	defer func() {
		outcome := pipelinelog.ErrorOutcome(resultErr)
		switch {
		case errors.Is(resultErr, ErrDollars), errors.Is(resultErr, ErrDayLimit), errors.Is(resultErr, ErrRunLimit):
			outcome = "budget_denied"
		case errors.Is(resultErr, ErrHalted):
			outcome = "halted"
		case errors.Is(resultErr, ErrBusy), errors.Is(resultErr, ErrDuplicate), errors.Is(resultErr, ErrPricing):
			outcome = "refused"
		}
		pipelinelog.Record(ctx, "provider_reserve", outcome, started)
	}()
	r := Reservation{ID: id, RunID: runID, Operation: operation, Owner: rand.Text()}
	if !identifier(runID) || !identifier(id) {
		return Reservation{}, ErrInvalid
	}
	switch operation {
	case "search", "fetch", "extract", "assess", "translate", "write":
	default:
		return Reservation{}, ErrInvalid
	}
	if len(quotes) != 1 {
		return Reservation{}, ErrPricing
	}
	q := quotes[0]
	if err := s.Recover(ctx); err != nil {
		return Reservation{}, err
	}
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var halted bool
		if err := tx.QueryRow(ctx, `SELECT halted FROM provider_budget_gate WHERE id=1`).Scan(&halted); err != nil {
			return ErrUnavailable
		}
		if halted {
			return ErrHalted
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return ErrUnavailable
		}
		if !q.valid(operation, now) {
			return ErrPricing
		}
		r.Day = time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
		month := time.Date(r.Day.Year(), r.Day.Month(), 1, 0, 0, 0, 0, time.UTC)
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provider_attempts WHERE id=$1)`, id).Scan(&exists); err != nil {
			return ErrUnavailable
		}
		if exists {
			return ErrDuplicate
		}
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provider_attempts WHERE state IN ('reserved','dispatched','unknown'))`).Scan(&exists); err != nil {
			return ErrUnavailable
		}
		if exists {
			return ErrBusy
		}
		if _, err := tx.Exec(ctx, `INSERT INTO provider_budget_runs(id) VALUES($1) ON CONFLICT DO NOTHING`, runID); err != nil {
			return ErrUnavailable
		}
		if _, err := tx.Exec(ctx, `INSERT INTO provider_budget_days(day) VALUES($1) ON CONFLICT DO NOTHING`, r.Day); err != nil {
			return ErrUnavailable
		}
		if _, err := tx.Exec(ctx, `INSERT INTO provider_budget_months(month) VALUES($1) ON CONFLICT DO NOTHING`, month); err != nil {
			return ErrUnavailable
		}
		run, err := tx.Exec(ctx, `UPDATE provider_budget_runs SET used=used+1 WHERE id=$1 AND used<$2`, runID, PerRun)
		if err != nil {
			return ErrUnavailable
		}
		if run.RowsAffected() != 1 {
			return ErrRunLimit
		}
		day, err := tx.Exec(ctx, `UPDATE provider_budget_days SET used=used+1 WHERE day=$1 AND used<$2`, r.Day, PerDay)
		if err != nil {
			return ErrUnavailable
		}
		if day.RowsAffected() != 1 {
			return ErrDayLimit
		}
		if err := charge(ctx, tx, runID, r.Day, month, q.maximum, true); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO provider_attempts(id,run_id,day,operation,owner_token,month,price_version,model,input_bound,output_bound,input_rate,output_rate,fixed_rate,reserved_nanos,charged_nanos,price_expires_at)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$14,$15)`, id, runID, r.Day, operation, r.Owner, month, q.version, q.model, q.input, q.output, q.inputRate, q.outputRate, q.fixed, q.maximum, q.expires)
		if err != nil {
			return ErrUnavailable
		}
		return nil
	})
	if err != nil {
		return Reservation{}, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT recover_after FROM provider_attempts WHERE id=$1`, id).Scan(&r.Deadline); err != nil {
		return Reservation{}, database.WithContextCause(ctx, ErrUnavailable)
	}
	return r, nil
}

// Dispatch is a single-use transition. Only a successful committed transition
// permits its caller to attempt the network operation; replay is rejected.
func (s Store) Dispatch(ctx context.Context, id, owner string) error {
	return s.dispatch(ctx, id, owner, nil)
}

// DispatchTranslation commits a translation reservation only after its job
// authorizes the same transaction and supplies the locked lease's deadline.
// The guard acquires its domain locks after the shared budget gate.
func (s Store) DispatchTranslation(ctx context.Context, id, owner string, guard func(context.Context, pgx.Tx) (time.Time, error)) error {
	if guard == nil {
		return ErrInvalid
	}
	return s.dispatch(ctx, id, owner, guard)
}

func (s Store) dispatch(ctx context.Context, id, owner string, guard func(context.Context, pgx.Tx) (time.Time, error)) error {
	if !identifier(id) || !identifier(owner) {
		return ErrInvalid
	}
	return s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var leaseDeadline *time.Time
		if guard != nil {
			// Take the reservation row lock before consulting the job. The
			// final UPDATE evaluates time after all locks have been acquired.
			var reservedID string
			err := tx.QueryRow(ctx, `SELECT id FROM provider_attempts
				WHERE id=$1 AND owner_token=$2 AND state='reserved' AND operation='translate'
				FOR UPDATE`, id, owner).Scan(&reservedID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrState
			}
			if err != nil {
				return ErrUnavailable
			}
			deadline, err := guard(ctx, tx)
			if err != nil {
				return err
			}
			leaseDeadline = &deadline
		}
		result, err := tx.Exec(ctx, `UPDATE provider_attempts
			SET state='dispatched',updated_at=clock_timestamp(),recover_after=clock_timestamp()+interval '5 minutes'
			WHERE id=$1 AND owner_token=$2 AND state='reserved'
			AND recover_after>clock_timestamp() AND price_expires_at>clock_timestamp()
			AND NOT (SELECT halted FROM provider_budget_gate WHERE id=1)
			AND ($3::timestamptz IS NULL OR $3>clock_timestamp())`, id, owner, leaseDeadline)
		if err != nil {
			return ErrUnavailable
		}
		if result.RowsAffected() != 1 {
			return ErrState
		}
		return nil
	})
}

// Cancel releases only a known not-dispatched reservation. It refunds the
// originally charged day, even after midnight, without allowing ID reuse.
func (s Store) Cancel(ctx context.Context, id, owner string) error {
	if !identifier(id) || !identifier(owner) {
		return ErrInvalid
	}
	return s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var state, run string
		var day time.Time
		if err := tx.QueryRow(ctx, `SELECT state,run_id,day FROM provider_attempts WHERE id=$1 AND owner_token=$2`, id, owner).Scan(&state, &run, &day); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrState
			}
			return ErrUnavailable
		}
		if state == "canceled" {
			return nil
		}
		if state != "reserved" {
			return ErrState
		}
		if err := refundCurrency(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE provider_budget_runs SET used=used-1 WHERE id=$1`, run); err != nil {
			return ErrUnavailable
		}
		if _, err := tx.Exec(ctx, `UPDATE provider_budget_days SET used=used-1 WHERE day=$1`, day); err != nil {
			return ErrUnavailable
		}
		if _, err := tx.Exec(ctx, `UPDATE provider_attempts SET state='canceled',updated_at=clock_timestamp() WHERE id=$1`, id); err != nil {
			return ErrUnavailable
		}
		return nil
	})
}

// Finish records known outcomes or uncertainty without refunding an attempted
// call. Unknown attempts retain their conservative charge after five-minute
// recovery. Missing usage is NULL, never an invented zero or an invoice claim.
func (s Store) Finish(ctx context.Context, id, owner, outcome string, usage *Usage) (resultErr error) {
	started := time.Now()
	defer func() {
		label := pipelinelog.ErrorOutcome(resultErr)
		switch {
		case errors.Is(resultErr, ErrHalted):
			label = "halted"
		case resultErr == nil && outcome == "unknown":
			label = "uncertain"
		case resultErr == nil && outcome == "failed":
			label = "failed"
		}
		pipelinelog.Record(ctx, "provider_finish", label, started)
	}()
	if !identifier(id) || !identifier(owner) || usage != nil && !usage.valid() {
		return ErrInvalid
	}
	switch outcome {
	case "succeeded", "failed", "unknown":
	default:
		return ErrInvalid
	}
	var prompt, completion, total *int64
	if usage != nil {
		prompt, completion, total = &usage.Prompt, &usage.Completion, &usage.Total
	}
	if err := s.Recover(ctx); err != nil {
		return err
	}
	late, overrun := false, false
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var state string
		var recordedOverrun bool
		if err := tx.QueryRow(ctx, `SELECT state,overrun FROM provider_attempts WHERE id=$1 AND owner_token=$2`, id, owner).Scan(&state, &recordedOverrun); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrState
			}
			return ErrUnavailable
		}
		if state == "abandoned_unknown" {
			late = true
			if usage != nil {
				encoded, err := json.Marshal(usage)
				if err != nil {
					return ErrInvalid
				}
				if _, err := tx.Exec(ctx, `UPDATE provider_attempts SET late_usage=COALESCE(late_usage,$2::jsonb) WHERE id=$1`, id, string(encoded)); err != nil {
					return ErrUnavailable
				}
			}
			var err error
			overrun, err = settle(ctx, tx, id, outcome, usage, true)
			return err
		}
		// Identical completion replays are safe after an uncertain database commit.
		var same bool
		err := tx.QueryRow(ctx, `SELECT state=$2 AND prompt_tokens IS NOT DISTINCT FROM $3::bigint AND completion_tokens IS NOT DISTINCT FROM $4::bigint AND total_tokens IS NOT DISTINCT FROM $5::bigint FROM provider_attempts WHERE id=$1 AND owner_token=$6`, id, outcome, prompt, completion, total, owner).Scan(&same)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		}
		if err != nil {
			return ErrUnavailable
		}
		if same {
			overrun = recordedOverrun
			return nil
		}
		result, err := tx.Exec(ctx, `UPDATE provider_attempts SET state=$2,prompt_tokens=$3,completion_tokens=$4,total_tokens=$5,updated_at=clock_timestamp() WHERE id=$1 AND owner_token=$6 AND state='dispatched' AND recover_after>clock_timestamp()`, id, outcome, prompt, completion, total, owner)
		if err != nil {
			return ErrUnavailable
		}
		if result.RowsAffected() != 1 {
			return ErrState
		}
		overrun, err = settle(ctx, tx, id, outcome, usage, false)
		return err
	})
	if err != nil {
		return err
	}
	if overrun {
		return ErrHalted
	}
	if late {
		return ErrState
	}
	return nil
}
