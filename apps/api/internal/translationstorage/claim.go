package translationstorage

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/jackc/pgx/v5"
)

type JobLease struct {
	OwnerToken string
	ExpiresAt  time.Time
}

var (
	ErrJobLeased    = errors.New("translation job already has an active lease")
	ErrJobLeaseLost = errors.New("translation job requires its current unexpired lease")
)

// ClaimUnstarted reserves one explicit job key after rechecking admission and
// attempt history. It creates no attempt and grants no permission to dispatch.
// A failed commit returns no lease. Any lease that persisted despite that error
// can be recovered through expiry, subject to the same history checks.
func (s *Store) ClaimUnstarted(ctx context.Context, key readinglanguage.TranslationKey) (JobLease, error) {
	if !validKey(key) {
		return JobLease{}, ErrInvalid
	}
	var lease JobLease
	err := s.transaction(ctx, "", func(ctx context.Context, tx pgx.Tx) error {
		// Match Begin and Enqueue: lock the source snapshot before touching the
		// translation identity so a concurrent Begin cannot create an attempt
		// between the history check and the lease commit.
		article, err := lockArticleScope(ctx, tx, key.ArticleID, key.Scope)
		if err != nil {
			return err
		}
		lease, err = s.claimLocked(ctx, tx, key, article)
		return err
	})
	if err != nil {
		return JobLease{}, err
	}
	return lease, nil
}

// claimLocked verifies a candidate and reserves it while its article is locked.
func (s *Store) claimLocked(ctx context.Context, tx pgx.Tx, key readinglanguage.TranslationKey, article currentArticle) (JobLease, error) {
	if article.key != key.Snapshot {
		return JobLease{}, ErrStale
	}
	if !s.admitted(article) {
		return JobLease{}, ErrNotAdmitted
	}
	var id int64
	var attempted bool
	// A translation with history can be claimed again only under the retry policy.
	err := tx.QueryRow(ctx, `SELECT t.id,EXISTS(SELECT 1 FROM translation_attempts a WHERE a.translation_id=t.id) AND NOT `+retryableSQL("t")+`
		FROM translations t JOIN translation_jobs j ON j.translation_id=t.id
		WHERE t.article_id=$1 AND t.content_version=$2 AND t.content_hash=$3 AND t.original_language=$4
		AND t.content_scope=$5 AND t.target_language=$6`,
		key.ArticleID, key.ContentVersion, key.ContentHash[:], key.OriginalLanguage, key.Scope, key.Target).Scan(&id, &attempted)
	if errors.Is(err, pgx.ErrNoRows) {
		return JobLease{}, ErrNotFound
	}
	if err != nil {
		return JobLease{}, ErrUnavailable
	}
	if attempted {
		return JobLease{}, ErrConflict
	}
	lease := JobLease{OwnerToken: rand.Text()}
	err = tx.QueryRow(ctx, `INSERT INTO translation_job_leases(translation_id,owner_token,expires_at)
		VALUES($1,$2,clock_timestamp()+interval '1 minute')
		ON CONFLICT (translation_id) DO UPDATE SET owner_token=EXCLUDED.owner_token,expires_at=EXCLUDED.expires_at
		WHERE translation_job_leases.expires_at<=clock_timestamp()
		RETURNING expires_at`, id, lease.OwnerToken).Scan(&lease.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return JobLease{}, ErrJobLeased
	}
	if err != nil {
		return JobLease{}, ErrUnavailable
	}
	return lease, nil
}

// The caller holds the article lock. Supported lease writers use that lock
// too, so takeover cannot interleave with this check and the attempt write.
func checkJobLease(ctx context.Context, tx pgx.Tx, key readinglanguage.TranslationKey, owner string) error {
	var valid bool
	err := tx.QueryRow(ctx, `SELECT l.owner_token=$7 AND l.expires_at>clock_timestamp()
		FROM translation_job_leases l JOIN translations t ON t.id=l.translation_id
		WHERE t.article_id=$1 AND t.content_version=$2 AND t.content_hash=$3 AND t.original_language=$4
		AND t.content_scope=$5 AND t.target_language=$6`,
		key.ArticleID, key.ContentVersion, key.ContentHash[:], key.OriginalLanguage, key.Scope, key.Target, owner).Scan(&valid)
	if errors.Is(err, pgx.ErrNoRows) {
		valid = owner == ""
	} else if err != nil {
		return ErrUnavailable
	}
	if !valid {
		return ErrJobLeaseLost
	}
	return nil
}
