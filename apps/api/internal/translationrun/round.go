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
// open. Each step is idempotent, so a crash between steps repeats safe work.
func (r Round) RunRound(ctx context.Context) (Result, error) {
	var result Result
	cursor, err := r.loadCursor(ctx)
	if err != nil {
		return result, err
	}
	// A finished sweep extends only over articles created since it ended.
	// Later publications of older articles enqueue atomically (ADR 0026), so
	// the historical range never needs another pass.
	if cursor.AfterID > 0 && cursor.AfterID == cursor.ThroughID {
		if cursor.ThroughID, err = r.maxArticleID(ctx, cursor.AfterID); err != nil {
			return result, err
		}
	}
	if cursor.AfterID == 0 || cursor.ThroughID > cursor.AfterID {
		reconciled, err := r.Store.ReconcilePublished(ctx, cursor, ReconcileBatch)
		if err != nil {
			return result, err
		}
		result.Reconciled, result.Enqueued, result.ReconcileDone = reconciled.Examined, reconciled.Intents.Created, reconciled.Done
		if err := r.saveCursor(ctx, reconciled.Next); err != nil {
			return result, err
		}
	} else {
		result.ReconcileDone = true
	}
	if _, result.Recovered, err = r.Store.RecoverExpired(ctx, RecoverBatch); err != nil {
		return result, err
	}
	generator := r.NewGenerator(RunID(r.Now()))
	if generator == nil || !generator.Enabled() {
		result.ConsumeSkipped = true
		return result, nil
	}
	consumed, err := r.Store.RunOfflinePass(ctx, generator, translationstorage.QueuePosition{}, ConsumeBatch)
	result.Claimed = consumed.Claimed
	return result, err
}

// RunID is translate-<UTC hour>-<random>, within the 64-character budget limit.
func RunID(now time.Time) string {
	return "translate-" + now.UTC().Format("2006010215") + "-" + strings.ToLower(rand.Text()[:8])
}

func (r Round) loadCursor(ctx context.Context) (translationstorage.ReconciliationCursor, error) {
	ctx, cancel := context.WithTimeout(ctx, cursorTimeout)
	defer cancel()
	var cursor translationstorage.ReconciliationCursor
	err := r.Pool.QueryRow(ctx, `SELECT after_id, through_id FROM worker_cursors WHERE name=$1`, cursorName).
		Scan(&cursor.AfterID, &cursor.ThroughID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return cursor, database.WithContextCause(ctx, ErrUnavailable)
	}
	return cursor, nil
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

func (r Round) saveCursor(ctx context.Context, cursor translationstorage.ReconciliationCursor) error {
	ctx, cancel := context.WithTimeout(ctx, cursorTimeout)
	defer cancel()
	_, err := r.Pool.Exec(ctx, `INSERT INTO worker_cursors(name, after_id, through_id) VALUES($1,$2,$3)
		ON CONFLICT (name) DO UPDATE SET after_id=EXCLUDED.after_id, through_id=EXCLUDED.through_id, updated_at=clock_timestamp()`,
		cursorName, cursor.AfterID, cursor.ThroughID)
	if err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	return nil
}
