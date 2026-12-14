package translationstorage

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/jackc/pgx/v5"
)

const maxReconciliationCandidates = 32

// ReconciliationCursor bounds a backend-owned sweep by article ID. Its zero
// value starts a new sweep. ThroughID stays fixed across batches.
type ReconciliationCursor struct {
	AfterID   int64
	ThroughID int64
}

type ReconciliationResult struct {
	Next       ReconciliationCursor
	Done       bool
	Examined   int
	Ineligible int
	Intents    EnqueueResult
}

// ReconcilePublished creates missing intents for a bounded batch of current
// publications. Only explicit synthetic tests invoke it. Each article commits
// independently. On failure, Next stays before the failed article, including
// when its commit could not be confirmed. Replaying that position is safe.
func (s *Store) ReconcilePublished(ctx context.Context, cursor ReconciliationCursor, limit int) (ReconciliationResult, error) {
	result := ReconciliationResult{Next: cursor}
	if limit < 1 || limit > maxReconciliationCandidates || cursor.AfterID < 0 || cursor.ThroughID < cursor.AfterID {
		return result, ErrInvalid
	}
	if s == nil || s.pool == nil || s.admit == nil {
		return result, ErrUnavailable
	}
	candidates, through, err := s.reconciliationCandidates(ctx, cursor, limit)
	if err != nil {
		return result, err
	}
	result.Next.ThroughID = through
	for _, snapshot := range candidates {
		counts, err := s.enqueue(ctx, snapshot)
		switch {
		case err == nil:
			result.Intents.Created += counts.Created
			result.Intents.Existing += counts.Existing
			result.Intents.Skipped += counts.Skipped
		case errors.Is(err, ErrNotFound), errors.Is(err, ErrStale), errors.Is(err, ErrNotAdmitted), errors.Is(err, ErrNotEligible):
			result.Ineligible++
		default:
			return result, err
		}
		result.Examined++
		result.Next.AfterID = snapshot.ArticleID
	}
	if len(candidates) < limit || result.Next.AfterID == through {
		result.Done = true
		result.Next.AfterID = through
	}
	return result, nil
}

func (s *Store) reconciliationCandidates(ctx context.Context, cursor ReconciliationCursor, limit int) ([]readinglanguage.Snapshot, int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	through := cursor.ThroughID
	if through == 0 {
		if err := s.pool.QueryRow(ctx, `SELECT COALESCE(max(id),0) FROM articles`).Scan(&through); err != nil {
			return nil, 0, ErrUnavailable
		}
	}
	rows, err := s.pool.Query(ctx, `SELECT id,content_version,content_hash,original_language
		FROM articles WHERE id>$1 AND id<=$2 AND publication_status='published' AND evidence_status='passed'
		ORDER BY id LIMIT $3`, cursor.AfterID, through, limit)
	if err != nil {
		return nil, 0, ErrUnavailable
	}
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (readinglanguage.Snapshot, error) {
		snapshot := readinglanguage.Snapshot{Scope: readinglanguage.TitleSummary}
		var hash []byte
		if err := row.Scan(&snapshot.ArticleID, &snapshot.ContentVersion, &hash, &snapshot.OriginalLanguage); err != nil || len(hash) != len(snapshot.ContentHash) {
			return readinglanguage.Snapshot{}, ErrUnavailable
		}
		copy(snapshot.ContentHash[:], hash)
		return snapshot, nil
	})
	if err != nil {
		return nil, 0, ErrUnavailable
	}
	return candidates, through, nil
}
