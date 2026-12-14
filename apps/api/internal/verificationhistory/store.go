package verificationhistory

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }

func (s Store) transaction(ctx context.Context, id string, f func(context.Context, pgx.Tx) error) error {
	if s.Pool == nil {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		// After commit pgx returns ErrTxClosed; rollback also handles error paths.
		_ = tx.Rollback(cleanup)
	}()
	// Serialize only the same attempt ID, not all articles or remote work.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('verification-history:' || $1,0))`, id); err != nil {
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

func captured(ctx context.Context, tx pgx.Tx, id string) (Capture, error) {
	c := Capture{AttemptID: id}
	err := tx.QueryRow(ctx, `SELECT article_id,content_version,content_hash,title,summary,input_snapshot,
        extraction_prompt,assessment_prompt,model,captured_at,source_id,original_url,original_language,source_published_at,extraction_contract,assessment_contract,policy_version FROM verification_attempts WHERE id=$1`, id).
		Scan(&c.Input.ArticleID, &c.Input.ContentVersion, &c.ContentHash, &c.Input.Title, &c.Input.Summary, &c.InputSnapshot,
			&c.Versions.ExtractionPrompt, &c.Versions.AssessmentPrompt, &c.Versions.Model, &c.CapturedAt, &c.SourceID, &c.OriginalURL, &c.OriginalLanguage, &c.PublishedAt, &c.ExtractionContract, &c.AssessmentContract, &c.PolicyVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return Capture{}, ErrNotFound
	}
	if err != nil {
		return Capture{}, ErrUnavailable
	}
	return c, nil
}

// Begin persists the exact permitted article metadata before any future remote
// work. Repeating the same ID returns its original capture, even after an update;
// another article/model/prompt configuration under that ID is a conflict.
func (s Store) Begin(ctx context.Context, id string, articleID int64, versions Versions) (Capture, error) {
	capture, _, err := s.Start(ctx, id, articleID, versions)
	return capture, err
}

// Start also reports whether this invocation committed a new capture. An
// existing capture never grants another dispatch, even without a result.
func (s Store) Start(ctx context.Context, id string, articleID int64, versions Versions) (Capture, bool, error) {
	if !token(id, false) || articleID < 1 || !versions.valid() {
		return Capture{}, false, ErrInvalid
	}
	var capture Capture
	var created bool
	err := s.transaction(ctx, id, func(ctx context.Context, tx pgx.Tx) error {
		existing, err := captured(ctx, tx, id)
		if err == nil {
			if existing.Input.ArticleID != articleID || existing.Versions != versions {
				return ErrConflict
			}
			capture = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		capture = Capture{AttemptID: id, Versions: versions, ExtractionContract: verification.ExtractionVersion, AssessmentContract: verification.ContractVersion, PolicyVersion: verification.PolicyVersion}
		capture.Input.ArticleID = articleID
		err = tx.QueryRow(ctx, `SELECT content_version,content_hash,title,summary,source_id,original_url,original_language,published_at FROM articles WHERE id=$1 FOR UPDATE`, articleID).
			Scan(&capture.Input.ContentVersion, &capture.ContentHash, &capture.Input.Title, &capture.Input.Summary, &capture.SourceID, &capture.OriginalURL, &capture.OriginalLanguage, &capture.PublishedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return ErrUnavailable
		}
		capture.InputSnapshot, err = capture.Input.SnapshotID()
		if err != nil || len(capture.ContentHash) != 32 {
			return ErrInvalid
		}
		err = tx.QueryRow(ctx, `INSERT INTO verification_attempts(id,article_id,content_version,content_hash,title,summary,input_snapshot,
            extraction_contract,assessment_contract,policy_version,extraction_prompt,assessment_prompt,model,source_id,original_url,original_language,source_published_at)
            VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17) RETURNING captured_at`,
			id, articleID, capture.Input.ContentVersion, capture.ContentHash, capture.Input.Title, capture.Input.Summary, capture.InputSnapshot,
			verification.ExtractionVersion, verification.ContractVersion, verification.PolicyVersion, versions.ExtractionPrompt, versions.AssessmentPrompt, versions.Model, capture.SourceID, capture.OriginalURL, capture.OriginalLanguage, capture.PublishedAt).Scan(&capture.CapturedAt)
		if err != nil {
			return ErrUnavailable
		}
		created = true
		return nil
	})
	if err != nil {
		return Capture{}, false, err
	}
	return capture, created, nil
}
