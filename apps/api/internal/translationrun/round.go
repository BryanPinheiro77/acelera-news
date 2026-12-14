// Package translationrun composes the offline translation passes into one
// bounded worker round (ADR 0031): durable publication-to-enqueue
// reconciliation (ADR 0026), recovery of expired attempts and queue
// consumption (ADR 0025). Provider calls keep their own code gate.
package translationrun

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationstorage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	ReconcileBatch = 32
	RecoverBatch   = 32
	ConsumeBatch   = 8
	cursorName     = "publication_translation_reconciliation"
	cursorTimeout  = 5 * time.Second
	// FullSweepInterval bounds how long a rights or admission change can wait
	// before older published articles are reconsidered.
	FullSweepInterval = 24 * time.Hour
)

var ErrUnavailable = errors.New("translation round unavailable")

// Generator is the budgeted provider client for one run.
type Generator interface {
	translationstorage.ClaimedGenerator
	Enabled() bool
}

type Result struct {
	Reconciled, Enqueued, Recovered, Claimed int
	ReconcileDone, ConsumeSkipped            bool
}

type Round struct {
	Pool         *pgxpool.Pool
	Store        *translationstorage.Store
	NewGenerator func(runID string) Generator
	Now          func() time.Time
}

// RunRound reconciles one batch from the durable cursor, records outcomes for
// expired attempts, then consumes queued jobs only when the provider gate is
// open. Each step is idempotent, so a crash between steps repeats safe work,
// and a failing step does not stop the others.
func (r Round) RunRound(ctx context.Context) (Result, error) {
	var result Result
	reconcileErr := r.reconcile(ctx, &result)
	// Settle budget reservations first (database only, no provider call), so
	// attempts waiting on a reserved charge cannot stall the sweep below.
	if err := (providerbudget.Store{Pool: r.Pool}).Recover(ctx); err != nil {
		return result, errors.Join(reconcileErr, err)
	}
	var err error
	if _, result.Recovered, err = r.Store.RecoverExpired(ctx, RecoverBatch); err != nil {
		return result, errors.Join(reconcileErr, err)
	}
	generator := r.NewGenerator(RunID(r.Now()))
	if generator == nil || !generator.Enabled() {
		result.ConsumeSkipped = true
		return result, reconcileErr
	}
	consumed, err := r.Store.RunOfflinePass(ctx, generator, translationstorage.QueuePosition{}, ConsumeBatch)
	result.Claimed = consumed.Claimed
	return result, errors.Join(reconcileErr, err)
}

// reconcile advances the durable cursor by one batch. A finished sweep then
// extends only over articles created since it ended, because new publications
// enqueue atomically (ADR 0026). Rights or admission changes can make an older
// published article newly eligible, so a full sweep restarts once the last one
// began FullSweepInterval ago.
func (r Round) reconcile(ctx context.Context, result *Result) error {
	cursor, stale, err := r.loadCursor(ctx)
	if err != nil {
		return err
	}
	if cursor.AfterID > 0 && cursor.AfterID == cursor.ThroughID {
		if stale {
			cursor = translationstorage.ReconciliationCursor{}
		} else if cursor.ThroughID, err = r.maxArticleID(ctx, cursor.AfterID); err != nil {
			return err
		}
	}
	if cursor.AfterID != 0 && cursor.ThroughID == cursor.AfterID {
		result.ReconcileDone = true
		return nil
	}
	reconciled, err := r.Store.ReconcilePublished(ctx, cursor, ReconcileBatch)
	if err != nil {
		return err
	}
	result.Reconciled, result.Enqueued, result.ReconcileDone = reconciled.Examined, reconciled.Intents.Created, reconciled.Done
	return r.saveCursor(ctx, reconciled.Next, cursor.AfterID == 0)
}

// RunID is translate-<UTC hour>-<random>, within the 64-character budget limit.
func RunID(now time.Time) string {
	return "translate-" + now.UTC().Format("2006010215") + "-" + strings.ToLower(rand.Text()[:8])
}

func (r Round) loadCursor(ctx context.Context) (cursor translationstorage.ReconciliationCursor, stale bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, cursorTimeout)
	defer cancel()
	err = r.Pool.QueryRow(ctx, `SELECT after_id, through_id, sweep_started_at <= clock_timestamp() - $2::bigint * interval '1 microsecond'
		FROM worker_cursors WHERE name=$1`, cursorName, FullSweepInterval.Microseconds()).Scan(&cursor.AfterID, &cursor.ThroughID, &stale)
	if errors.Is(err, pgx.ErrNoRows) {
		return translationstorage.ReconciliationCursor{}, false, nil
	}
	if err != nil {
		return cursor, false, database.WithContextCause(ctx, ErrUnavailable)
	}
	return cursor, stale, nil
}

func (r Round) maxArticleID(ctx context.Context, floor int64) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, cursorTimeout)
	defer cancel()
	var id int64
	if err := r.Pool.QueryRow(ctx, `SELECT GREATEST(COALESCE(max(id),0),$1) FROM articles`, floor).Scan(&id); err != nil {
		return 0, database.WithContextCause(ctx, ErrUnavailable)
	}
	return id, nil
}

// saveCursor stores the next position. A sweep that started from zero resets
// sweep_started_at; later batches and incremental extensions keep it.
func (r Round) saveCursor(ctx context.Context, cursor translationstorage.ReconciliationCursor, newSweep bool) error {
	ctx, cancel := context.WithTimeout(ctx, cursorTimeout)
	defer cancel()
	_, err := r.Pool.Exec(ctx, `INSERT INTO worker_cursors(name, after_id, through_id) VALUES($1,$2,$3)
		ON CONFLICT (name) DO UPDATE SET after_id=EXCLUDED.after_id, through_id=EXCLUDED.through_id, updated_at=clock_timestamp(),
		sweep_started_at=CASE WHEN $4 THEN clock_timestamp() ELSE worker_cursors.sweep_started_at END`,
		cursorName, cursor.AfterID, cursor.ThroughID, newSweep)
	if err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	return nil
}
