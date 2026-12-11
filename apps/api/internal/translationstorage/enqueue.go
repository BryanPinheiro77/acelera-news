package translationstorage

import (
	"context"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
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
	var result EnqueueResult
	err := s.transaction(ctx, "", func(ctx context.Context, tx pgx.Tx) error {
		article, err := lockArticle(ctx, tx, snapshot.ArticleID)
		if err != nil {
			return err
		}
		if article.key != snapshot {
			return ErrStale
		}
		if !s.admitted(article) {
			return ErrNotAdmitted
		}
		keys, err := translation.PlanJobs(article.key)
		if err != nil {
			return ErrInvalid
		}
		for _, key := range keys {
			if _, err := (translation.Request{Key: key, Original: article.original}).InputID(); err != nil {
				return ErrInvalid
			}
			_, err := tx.Exec(ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language)
                VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, key.ArticleID, key.ContentVersion, key.ContentHash[:], key.OriginalLanguage, key.Scope, key.Target)
			if err != nil {
				return ErrUnavailable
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
				return ErrUnavailable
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
				return ErrUnavailable
			}
			if tag.RowsAffected() == 1 {
				result.Created++
			} else {
				result.Existing++
			}
		}
		return nil
	})
	if err != nil {
		return EnqueueResult{}, err
	}
	return result, nil
}
