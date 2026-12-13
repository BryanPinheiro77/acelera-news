package translationstorage

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"github.com/jackc/pgx/v5"
)

const maxOfflineCandidates = 32

// QueuePosition is an opaque, backend-only resume position within a sweep.
type QueuePosition struct {
	enqueuedAt    time.Time
	translationID int64
}

type OfflinePassResult struct {
	Examined, Claimed int
	// Next is zero when no candidate is currently visible after the position.
	// Starting from zero again allows a later sweep to see previously locked jobs.
	Next QueuePosition
}

// RunOfflinePass has only synthetic test callers. Each selected row counts
// against the limit, including denied rows. An execution error stops the pass;
// the caller can resume from Next without retrying that execution.
func (s *Store) RunOfflinePass(ctx context.Context, generator translation.Generator, after QueuePosition, limit int) (OfflinePassResult, error) {
	result := OfflinePassResult{Next: after}
	if limit < 1 || limit > maxOfflineCandidates || generator == nil {
		return result, ErrInvalid
	}
	for result.Examined < limit {
		candidate, err := s.claimNext(ctx, result.Next)
		if err != nil {
			return result, err
		}
		result.Next = candidate.position
		if candidate.position.translationID == 0 {
			return result, nil
		}
		result.Examined++
		if candidate.lease.OwnerToken == "" {
			continue
		}
		result.Claimed++
		if _, err := s.ExecuteClaimed(ctx, candidate.lease, generator, rand.Text(), candidate.key); err != nil {
			return result, err
		}
	}
	return result, nil
}

type queuedClaim struct {
	position QueuePosition
	key      readinglanguage.TranslationKey
	lease    JobLease
}

func (s *Store) claimNext(ctx context.Context, after QueuePosition) (queuedClaim, error) {
	var candidate queuedClaim
	var since *time.Time
	if after.translationID != 0 {
		since = &after.enqueuedAt
	}
	err := s.transaction(ctx, "", func(ctx context.Context, tx pgx.Tx) error {
		var hash []byte
		key := &candidate.key
		// Lock the article first, like Enqueue and Begin. The query narrows the
		// candidates; claimLocked remains authoritative about fresh eligibility.
		err := tx.QueryRow(ctx, `SELECT j.enqueued_at,t.id,t.article_id,t.content_version,t.content_hash,t.original_language,t.content_scope,t.target_language
			FROM translation_jobs j JOIN translations t ON t.id=j.translation_id
			JOIN articles a ON a.id=t.article_id
			WHERE ($1::timestamptz IS NULL OR (j.enqueued_at,t.id)>($1,$2))
			AND a.publication_status='published' AND a.evidence_status='passed'
			AND (t.content_version,t.content_hash,t.original_language)=(a.content_version,a.content_hash,a.original_language)
			AND NOT EXISTS (SELECT 1 FROM translation_attempts x WHERE x.translation_id=t.id)
			AND NOT EXISTS (SELECT 1 FROM translation_job_leases l WHERE l.translation_id=t.id AND l.expires_at>clock_timestamp())
			ORDER BY j.enqueued_at,t.id LIMIT 1 FOR UPDATE OF a SKIP LOCKED`, since, after.translationID).
			Scan(&candidate.position.enqueuedAt, &candidate.position.translationID, &key.ArticleID, &key.ContentVersion,
				&hash, &key.OriginalLanguage, &key.Scope, &key.Target)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || len(hash) != len(key.ContentHash) {
			return ErrUnavailable
		}
		copy(key.ContentHash[:], hash)
		if !validKey(*key) {
			return nil
		}
		article, err := lockArticle(ctx, tx, key.ArticleID)
		if err != nil {
			return err
		}
		candidate.lease, err = s.claimLocked(ctx, tx, *key, article)
		if errors.Is(err, ErrNotAdmitted) || errors.Is(err, ErrStale) ||
			errors.Is(err, ErrConflict) || errors.Is(err, ErrJobLeased) {
			return nil
		}
		return err
	})
	if err != nil {
		return queuedClaim{}, err
	}
	return candidate, nil
}
