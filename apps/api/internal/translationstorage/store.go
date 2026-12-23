package translationstorage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool  *pgxpool.Pool
	admit func(string, string, readinglanguage.Scope) readinglanguage.Permissions
}

// New uses trusted source admission, never caller-supplied permission flags.
// Current InfoQ policy disallows translation. cmd/api uses Lookup only; no runtime
// caller dispatches domain work through Begin/Complete.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool, admit: sources.ReadingPermissions} }

func (s *Store) transaction(ctx context.Context, requestID string, f func(context.Context, pgx.Tx) error) error {
	if s == nil || s.pool == nil || s.admit == nil {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_ = tx.Rollback(cleanup)
	}()
	if requestID != "" {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('translation-request:'||$1,0))`, requestID); err != nil {
			return database.WithContextCause(ctx, ErrUnavailable)
		}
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

type currentArticle struct {
	key                             readinglanguage.Snapshot
	source, scope, status, evidence string
	original                        reading.Text
}

func lockArticle(ctx context.Context, tx pgx.Tx, id int64) (currentArticle, error) {
	var a currentArticle
	var hash []byte
	a.key.ArticleID = id
	a.key.Scope = readinglanguage.TitleSummary
	err := tx.QueryRow(ctx, `SELECT a.content_version,a.content_hash,a.original_language,a.source_id,s.content_scope,a.publication_status,a.evidence_status,a.title,COALESCE(a.display_summary,'')
        FROM articles a JOIN sources s ON s.id=a.source_id WHERE a.id=$1 FOR UPDATE OF a FOR SHARE OF s`, id).
		Scan(&a.key.ContentVersion, &hash, &a.key.OriginalLanguage, &a.source, &a.scope, &a.status, &a.evidence, &a.original.Title, &a.original.Summary)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	if err != nil || len(hash) != 32 {
		return a, ErrUnavailable
	}
	copy(a.key.ContentHash[:], hash)
	return a, nil
}

// lockArticleScope loads the complete abstract only from matching research metadata.
// All supported research writes lock/update the parent article in the same transaction.
func lockArticleScope(ctx context.Context, tx pgx.Tx, id int64, scope readinglanguage.Scope) (currentArticle, error) {
	a, err := lockArticle(ctx, tx, id)
	if err != nil || scope == readinglanguage.TitleSummary {
		return a, err
	}
	if scope != readinglanguage.ResearchAbstract {
		return a, ErrInvalid
	}
	a.key.Scope = scope
	return loadAbstract(ctx, tx, a)
}

func loadAbstract(ctx context.Context, tx pgx.Tx, a currentArticle) (currentArticle, error) {
	if a.source != "arxiv" {
		return a, ErrNotAdmitted
	}
	var data []byte
	err := tx.QueryRow(ctx, `SELECT metadata FROM paper_metadata WHERE article_id=$1 AND content_version=$2 AND content_hash=$3 FOR SHARE`, a.key.ArticleID, a.key.ContentVersion, a.key.ContentHash[:]).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotAdmitted
	}
	var metadata articles.ResearchMetadata
	if err != nil {
		return a, ErrUnavailable
	}
	if json.Unmarshal(data, &metadata) != nil || articles.ValidateResearch(metadata) != nil {
		return a, ErrNotAdmitted
	}
	a.original = reading.Text{Abstract: metadata.Abstract}
	return a, nil
}

func (s *Store) admitted(a currentArticle) bool {
	return a.admitted(s.admit)
}

func (a currentArticle) admitted(admit func(string, string, readinglanguage.Scope) readinglanguage.Permissions) bool {
	p := admit(a.source, a.scope, a.key.Scope)
	if a.key.Scope == readinglanguage.ResearchAbstract {
		p.ReadOriginal = p.ReadOriginal && p.ReadAbstract
		p.Translate = p.TranslateAbstract && readinglanguage.KnownLanguage(a.key.OriginalLanguage)
	}
	return a.status == "published" && a.evidence == "passed" && p.ReadOriginal && p.Translate
}

const attemptQuery = `SELECT a.id,a.request_id,t.article_id,t.content_version,t.content_hash,t.original_language,t.content_scope,t.target_language
    FROM translation_attempts a JOIN translations t ON t.id=a.translation_id WHERE a.request_id=$1`

func readAttempt(ctx context.Context, tx pgx.Tx, requestID string) (Attempt, error) {
	var a Attempt
	var hash []byte
	err := tx.QueryRow(ctx, attemptQuery, requestID).Scan(&a.ID, &a.RequestID, &a.Key.ArticleID, &a.Key.ContentVersion, &hash, &a.Key.OriginalLanguage, &a.Key.Scope, &a.Key.Target)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	if err != nil || len(hash) != 32 {
		return a, ErrUnavailable
	}
	copy(a.Key.ContentHash[:], hash)
	return a, nil
}

// Begin creates only domain history. Same-ID replays never create new work;
// another pending attempt or uncertain failure blocks automatic retries.
func (s *Store) Begin(ctx context.Context, requestID string, key readinglanguage.TranslationKey) (BeginResult, error) {
	return s.begin(ctx, requestID, key, "")
}

func (s *Store) begin(ctx context.Context, requestID string, key readinglanguage.TranslationKey, owner string) (BeginResult, error) {
	if !token(requestID, false) || !validKey(key) {
		return BeginResult{}, ErrInvalid
	}
	var result BeginResult
	err := s.transaction(ctx, requestID, func(ctx context.Context, tx pgx.Tx) error {
		existing, err := readAttempt(ctx, tx, requestID)
		if err == nil && existing.Key != key {
			return ErrConflict
		}
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		a, err := lockArticleScope(ctx, tx, key.ArticleID, key.Scope)
		if err != nil {
			return err
		}
		if a.key != key.Snapshot {
			return ErrStale
		}
		if !s.admitted(a) {
			return ErrNotAdmitted
		}
		if existing.ID != 0 {
			if err := checkJobLease(ctx, tx, key, owner); err != nil {
				return err
			}
			result.Attempt = existing
			return nil
		}
		if _, err := (translation.Request{Key: key, Original: a.original}).InputID(); err != nil {
			return ErrInvalid
		}
		_, err = tx.Exec(ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language)
            VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, key.ArticleID, key.ContentVersion, key.ContentHash[:], key.OriginalLanguage, key.Scope, key.Target)
		if err != nil {
			return ErrUnavailable
		}
		var translationID int64
		var current *int64
		err = tx.QueryRow(ctx, `SELECT id,current_attempt_id FROM translations WHERE article_id=$1 AND content_version=$2 AND content_hash=$3
            AND original_language=$4 AND content_scope=$5 AND target_language=$6 FOR UPDATE`, key.ArticleID, key.ContentVersion, key.ContentHash[:], key.OriginalLanguage, key.Scope, key.Target).Scan(&translationID, &current)
		if err != nil {
			return ErrUnavailable
		}
		if current != nil {
			if err := checkJobLease(ctx, tx, key, owner); err != nil {
				return err
			}
			var outcome, reason string
			err := tx.QueryRow(ctx, `SELECT outcome,reason FROM translation_results WHERE attempt_id=$1`, *current).Scan(&outcome, &reason)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrPending
			}
			if err != nil {
				return ErrUnavailable
			}
			if outcome == "ready" {
				return ErrReady
			}
			if reason == "uncertain_execution" {
				return ErrUncertain
			}
			if owner != "" {
				// A queued retry runs under a lease only when the policy allows it.
				var retry bool
				if err := tx.QueryRow(ctx, `SELECT `+retryableSQL("t")+` FROM translations t WHERE t.id=$1`, translationID).Scan(&retry); err != nil {
					return ErrUnavailable
				}
				if !retry {
					return ErrConflict
				}
			}
		}
		attempt := Attempt{RequestID: requestID, Key: key}
		err = tx.QueryRow(ctx, `INSERT INTO translation_attempts(translation_id,request_id)
			SELECT $1,$2 WHERE COALESCE((SELECT owner_token=$3 AND expires_at>clock_timestamp()
				FROM translation_job_leases WHERE translation_id=$1),$3='')
			RETURNING id`, translationID, requestID, owner).Scan(&attempt.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrJobLeaseLost
		}
		if err != nil {
			return ErrUnavailable
		}
		if _, err := tx.Exec(ctx, `UPDATE translations SET current_attempt_id=$2 WHERE id=$1`, translationID, attempt.ID); err != nil {
			return ErrUnavailable
		}
		result = BeginResult{Attempt: attempt, Created: true, Original: a.original}
		return nil
	})
	if err != nil {
		return BeginResult{}, err
	}
	return result, nil
}

// Complete stores a single terminal result atomically. Exact submission replays
// return the recorded outcome even if a later source change would transform it.
// Different submitted text/provenance is a conflict, including stale responses.
func (s *Store) Complete(ctx context.Context, requestID string, input Completion) (CompletionResult, error) {
	return s.complete(ctx, requestID, input, "")
}

func (s *Store) complete(ctx context.Context, requestID string, input Completion, owner string) (CompletionResult, error) {
	if !token(requestID, false) {
		return CompletionResult{}, ErrInvalid
	}
	fingerprint, err := input.fingerprint()
	if err != nil {
		return CompletionResult{}, err
	}
	var result CompletionResult
	err = s.transaction(ctx, requestID, func(ctx context.Context, tx pgx.Tx) error {
		attempt, err := readAttempt(ctx, tx, requestID)
		if err != nil {
			return err
		}
		a, err := lockArticle(ctx, tx, attempt.Key.ArticleID)
		a.key.Scope = attempt.Key.Scope
		if err != nil {
			return err
		}
		var savedHash []byte
		err = tx.QueryRow(ctx, `SELECT outcome,reason,submission_hash FROM translation_results WHERE attempt_id=$1`, attempt.ID).Scan(&result.Outcome, &result.Reason, &savedHash)
		if err == nil {
			if err := checkJobLease(ctx, tx, attempt.Key, owner); err != nil {
				return err
			}
			if !bytes.Equal(savedHash, fingerprint[:]) {
				return ErrConflict
			}
			result.AttemptID, result.Replay = attempt.ID, true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return ErrUnavailable
		}
		var translationID int64
		var current *int64
		if err := tx.QueryRow(ctx, `SELECT id,current_attempt_id FROM translations WHERE id=(SELECT translation_id FROM translation_attempts WHERE id=$1) FOR UPDATE`, attempt.ID).Scan(&translationID, &current); err != nil {
			return ErrUnavailable
		}
		if current == nil || *current != attempt.ID {
			return ErrConflict
		}
		outcome := input
		// Revalidate proposed reading bodies, but preserve terminal execution
		// facts. Replacing uncertain_execution with permission_denied would let
		// Begin retry after rights return, losing the uncertain-send barrier.
		if input.Outcome == "ready" {
			if a.key != attempt.Key.Snapshot {
				outcome.Outcome, outcome.Reason = "stale", "snapshot_changed"
			} else {
				if attempt.Key.Scope == readinglanguage.ResearchAbstract {
					scoped, scopeErr := loadAbstract(ctx, tx, a)
					if errors.Is(scopeErr, ErrNotAdmitted) {
						a.status = "unavailable"
					} else if scopeErr != nil {
						return scopeErr
					} else {
						a = scoped
					}
				}
				if !s.admitted(a) {
					outcome.Outcome, outcome.Reason = "unavailable", "permission_denied"
				}
			}
		}

		if input.Outcome == "ready" && !validScopedText(input.Text, attempt.Key.Scope) {
			return ErrInvalid
		}
		var title, summary, abstract, kind, provider, model, prompt any
		if outcome.Outcome == "ready" {
			kind = string(outcome.Kind)
			if attempt.Key.Scope == readinglanguage.ResearchAbstract {
				abstract = outcome.Text.Abstract
			} else {
				title, summary = outcome.Text.Title, outcome.Text.Summary
			}
		}
		if outcome.Provenance != (Provenance{}) {
			provider, model, prompt = outcome.Provenance.Provider, outcome.Provenance.Model, outcome.Provenance.PromptVersion
		}
		tag, err := tx.Exec(ctx, `INSERT INTO translation_results(attempt_id,outcome,reason,translation_kind,title,summary,provider,model,prompt_version,submission_hash,abstract)
			SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$13
			WHERE COALESCE((SELECT owner_token=$12 AND expires_at>clock_timestamp()
				FROM translation_job_leases WHERE translation_id=$11),$12='')`,
			attempt.ID, outcome.Outcome, outcome.Reason, kind, title, summary, provider, model, prompt, fingerprint[:], translationID, owner, abstract)
		if err != nil {
			return ErrUnavailable
		}
		if tag.RowsAffected() == 0 {
			return ErrJobLeaseLost
		}
		result = CompletionResult{AttemptID: attempt.ID, Outcome: outcome.Outcome, Reason: outcome.Reason}
		return nil
	})
	if err != nil {
		return CompletionResult{}, err
	}
	return result, nil
}
