// Package publication contains dormant, version-bound publication transitions.
// Public constructors are disabled; only isolated same-package tests enable the
// offline policy. No production authority is inferred from offline eligibility.
package publication

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/pipelinelog"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrDisabled    = errors.New("publication transitions are disabled")
	ErrInvalid     = errors.New("invalid publication transition")
	ErrUnavailable = errors.New("publication storage unavailable")
	ErrNotFound    = errors.New("publication input not found")
	ErrConflict    = errors.New("publication action conflicts with recorded input")
	ErrEvidence    = errors.New("publication evidence could not be revalidated")
)

type Store struct {
	pool                   *pgxpool.Pool
	enabled                bool
	translationPermissions func(string, string, readinglanguage.Scope) readinglanguage.Permissions
}

// New never enables publication; only NewProduction does (ADR 0043).
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// NewProduction returns an ENABLED store for the worker's verification stage
// (ADR 0043): an eligible or partial result is published automatically. Only
// cmd/worker may call it, behind WORKER_VERIFICATION_ENABLED.
func NewProduction(pool *pgxpool.Pool) *Store { return &Store{pool: pool, enabled: true} }

func (s *Store) gate() error {
	if s == nil || !s.enabled {
		return ErrDisabled
	}
	return nil
}

type Result struct {
	EventID        int64
	ArticleID      int64
	Kind           string
	Status         string
	ContentVersion int
	Reason         string
	OccurredAt     time.Time
}

func identifier(id string) bool {
	if len(id) < 1 || len(id) > 128 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func (s *Store) transaction(ctx context.Context, f func(context.Context, pgx.Tx) error) error {
	if s.pool == nil {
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
		// After commit pgx returns ErrTxClosed; this also bounds failure cleanup.
		_ = tx.Rollback(cleanup)
	}()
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

type article struct {
	id               int64
	version          int
	hash             []byte
	title, summary   string
	originalLanguage string
	status, evidence string
	lastAttempt      *string
	barrier          int64
	display          *string
	source           string
}

func lockArticle(ctx context.Context, tx pgx.Tx, id int64) (article, error) {
	a := article{id: id}
	err := tx.QueryRow(ctx, `SELECT content_version,content_hash,title,summary,original_language,publication_status,evidence_status,last_verification_attempt_id,publication_barrier_order,display_summary,source_id
        FROM articles WHERE id=$1 FOR UPDATE`, id).Scan(&a.version, &a.hash, &a.title, &a.summary, &a.originalLanguage, &a.status, &a.evidence, &a.lastAttempt, &a.barrier, &a.display, &a.source)
	if errors.Is(err, pgx.ErrNoRows) {
		return article{}, ErrNotFound
	}
	if err != nil || len(a.hash) != 32 {
		return article{}, ErrUnavailable
	}
	return a, nil
}

func recorded(ctx context.Context, tx pgx.Tx, key string) (Result, error) {
	var r Result
	err := tx.QueryRow(ctx, `SELECT id,article_id,kind,to_status,to_version,reason,occurred_at FROM publication_events WHERE action_key=$1`, key).
		Scan(&r.EventID, &r.ArticleID, &r.Kind, &r.Status, &r.ContentVersion, &r.Reason, &r.OccurredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, ErrNotFound
	}
	if err != nil {
		return Result{}, ErrUnavailable
	}
	return r, nil
}

// ignored records why a result could not change visibility. Its Status is the
// historical unchanged status; Kind must be read to distinguish a skipped apply.
func ignored(ctx context.Context, tx pgx.Tx, key, attempt, kind, reason string, a article) (Result, error) {
	_, err := tx.Exec(ctx, `INSERT INTO publication_events(action_key,article_id,verification_attempt_id,kind,reason,
        from_version,to_version,from_hash,to_hash,from_status,to_status,from_evidence,to_evidence)
        VALUES($1,$2,$3,$4,$5,$6,$6,$7,$7,$8,$8,$9,$9)`, key, a.id, attempt, kind, reason, a.version, a.hash, a.status, a.evidence)
	if err != nil {
		return Result{}, ErrUnavailable
	}
	return recorded(ctx, tx, key)
}

// Withdraw is intended for future automated source/correction signals, not an
// editorial approval endpoint. Version binding protects a newer corrected article.
func (s *Store) Withdraw(ctx context.Context, operation string, articleID int64, version int, reason string) (result Result, resultErr error) {
	started := time.Now()
	var replay bool
	defer func() {
		outcome := publicationOutcome(result, resultErr)
		if replay && resultErr == nil {
			outcome = "reused"
		}
		pipelinelog.Record(ctx, "publication", outcome, started)
	}()
	if err := s.gate(); err != nil {
		return Result{}, err
	}
	if !identifier(operation) || articleID < 1 || version < 1 {
		return Result{}, ErrInvalid
	}
	switch reason {
	case "source_withdrawn", "correction_pending", "source_not_admitted":
	default:
		return Result{}, ErrInvalid
	}
	key := "withdraw:" + operation
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		a, err := lockArticle(ctx, tx, articleID)
		if err != nil {
			return err
		}
		existing, err := recorded(ctx, tx, key)
		if err == nil {
			if existing.ArticleID != articleID || existing.ContentVersion != version || existing.Reason != reason {
				return ErrConflict
			}
			replay = true
			result = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if a.version != version {
			return ErrConflict
		}
		// Retire all already-captured checks so an old eligible response cannot
		// resurrect an article after an explicit withdrawal/correction signal.
		_, err = tx.Exec(ctx, `UPDATE articles SET publication_status='withdrawn',evidence_status='inconclusive',withheld_reason=$2,
            publication_action_key=$3,publication_barrier_order=GREATEST(publication_barrier_order,
            COALESCE((SELECT max(capture_order) FROM verification_attempts WHERE article_id=$1),0)) WHERE id=$1`, articleID, reason, key)
		if err != nil {
			return ErrUnavailable
		}
		result, err = recorded(ctx, tx, key)
		return err
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

type checked struct {
	articleID                      int64
	version                        int
	hash                           []byte
	title, summary                 string
	order                          int64
	outcome, reason, applicability string
	policy                         string
	manifestVersion                string
	verifiedSummary                *string
}

func loadCheck(ctx context.Context, tx pgx.Tx, id string) (checked, error) {
	var c checked
	err := tx.QueryRow(ctx, `SELECT a.article_id,a.content_version,a.content_hash,a.title,a.summary,a.capture_order,
        r.policy_outcome,r.reason,r.applicability,a.policy_version,COALESCE(r.references_manifest->>'version',''),r.verified_summary
        FROM verification_attempts a JOIN verification_results r ON r.attempt_id=a.id WHERE a.id=$1`, id).
		Scan(&c.articleID, &c.version, &c.hash, &c.title, &c.summary, &c.order, &c.outcome, &c.reason, &c.applicability, &c.policy, &c.manifestVersion, &c.verifiedSummary)
	if errors.Is(err, pgx.ErrNoRows) {
		return checked{}, ErrNotFound
	}
	if err != nil {
		return checked{}, ErrUnavailable
	}
	if c.policy != verification.PolicyVersion {
		return checked{}, ErrConflict
	}
	return c, nil
}
