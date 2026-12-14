package translationstorage

import (
	"context"
	"errors"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"github.com/jackc/pgx/v5"
)

type EnqueueResult struct {
	Created, Existing int
	// Skipped counts keys with domain attempts but no job intent. Enqueue never
	// retries ready, failed, pending or uncertain work, even after cancellation.
	Skipped int
}

// Enqueue atomically records the accepted locale intents for an exact snapshot.
// Caller-supplied identity is only an expectation: publication, source permissions
// and original text are reloaded under locks. No runtime caller is connected.
// Errors report zero counts, not proof of absent writes: a lost commit response
// may leave durable intents. Retrying this method is idempotent and rechecks admission.
func (s *Store) Enqueue(ctx context.Context, snapshot readinglanguage.Snapshot) (EnqueueResult, error) {
	if !validKey(readinglanguage.TranslationKey{Snapshot: snapshot, Target: readinglanguage.Portuguese}) {
		return EnqueueResult{}, ErrInvalid
	}
	result, err := s.enqueue(ctx, snapshot)
	if errors.Is(err, ErrNotEligible) {
		return EnqueueResult{}, ErrInvalid
	}
	return result, err
}

func (s *Store) enqueue(ctx context.Context, snapshot readinglanguage.Snapshot) (EnqueueResult, error) {
	var result EnqueueResult
	err := s.transaction(ctx, "", func(ctx context.Context, tx pgx.Tx) error {
		var err error
		result, err = EnqueueInTransaction(ctx, tx, snapshot, s.admit)
		return err
	})
	if err != nil {
		return EnqueueResult{}, err
	}
	return result, nil
}

// ErrNotEligible describes source text or language that cannot be translated by
// the current contract, even when the original can be published.
var ErrNotEligible = errors.New("publication is not eligible for translation")

// EnqueueInTransaction creates intents inside the caller's transaction. It
// reloads and locks the exact published snapshot and source before writing.
// A nil admission resolver uses current source policy. An explicit resolver is
// trusted backend policy, must use no I/O, and never comes from a caller request.
// Storage failure requires rollback by the caller; this method never commits.
func EnqueueInTransaction(ctx context.Context, tx pgx.Tx, snapshot readinglanguage.Snapshot,
	admit func(string, string, readinglanguage.Scope) readinglanguage.Permissions) (EnqueueResult, error) {
	article, err := lockArticleScope(ctx, tx, snapshot.ArticleID, snapshot.Scope)
	if err != nil {
		return EnqueueResult{}, err
	}
	if article.key != snapshot {
		return EnqueueResult{}, ErrStale
	}
	if admit == nil {
		admit = sources.ReadingPermissions
	}
	if !article.admitted(admit) {
		return EnqueueResult{}, ErrNotAdmitted
	}
	keys, err := translation.PlanJobs(article.key)
	if err != nil {
		return EnqueueResult{}, ErrNotEligible
	}
	// Establish eligibility for the whole locale set before writing any rows.
	for _, key := range keys {
		if _, err := (translation.Request{Key: key, Original: article.original}).InputID(); err != nil {
			return EnqueueResult{}, ErrNotEligible
		}
	}
	var result EnqueueResult
	for _, key := range keys {
		_, err := tx.Exec(ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language)
                VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, key.ArticleID, key.ContentVersion, key.ContentHash[:], key.OriginalLanguage, key.Scope, key.Target)
		if err != nil {
			return EnqueueResult{}, ErrUnavailable
		}
		var id int64
		var current *int64
		var exists bool
		err = tx.QueryRow(ctx, `SELECT t.id,t.current_attempt_id,
                EXISTS(SELECT 1 FROM translation_jobs j WHERE j.translation_id=t.id)
                FROM translations t WHERE article_id=$1 AND content_version=$2 AND content_hash=$3
                AND original_language=$4 AND content_scope=$5 AND target_language=$6 FOR UPDATE OF t`,
			key.ArticleID, key.ContentVersion, key.ContentHash[:], key.OriginalLanguage, key.Scope, key.Target).Scan(&id, &current, &exists)
		if err != nil {
			return EnqueueResult{}, ErrUnavailable
		}
		if exists {
			result.Existing++
			continue
		}
		if current != nil {
			result.Skipped++
			continue
		}
		tag, err := tx.Exec(ctx, `INSERT INTO translation_jobs(translation_id) VALUES($1) ON CONFLICT DO NOTHING`, id)
		if err != nil {
			return EnqueueResult{}, ErrUnavailable
		}
		if tag.RowsAffected() == 1 {
			result.Created++
		} else {
			result.Existing++
		}
	}
	return result, nil
}
