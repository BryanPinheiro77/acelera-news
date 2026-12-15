package publication

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/pipelinelog"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationstorage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
	"github.com/jackc/pgx/v5"
)

// Apply uses the immutable stored result, never caller/model visibility flags.
// Offline eligibility is accepted here only by the private test activation gate.
// Every real constructor stays disabled until a production policy is approved.
func (s *Store) Apply(ctx context.Context, attempt string) (Result, error) {
	return s.apply(ctx, attempt, nil)
}

// ApplyObserved revalidates the exact observed evidence under the article
// lock before a new transition. Its clock comes from the database. The
// permission check must use current local policy and must not perform I/O.
func (s *Store) ApplyObserved(ctx context.Context, attempt string, policy evidenceretrieval.Policy,
	excerpts map[string]verificationhistory.ObservedExcerpt) (Result, error) {
	return s.apply(ctx, attempt, &observedApply{policy: policy, excerpts: excerpts})
}

type observedApply struct {
	policy   evidenceretrieval.Policy
	excerpts map[string]verificationhistory.ObservedExcerpt
}

func (s *Store) apply(ctx context.Context, attempt string, observed *observedApply) (result Result, resultErr error) {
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
	version := verificationhistory.LegacyReferencesVersion
	if observed != nil {
		version = verificationhistory.ObservedReferencesVersion
	}
	if !identifier(attempt) {
		return Result{}, ErrInvalid
	}
	key := "apply:" + attempt
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		c, err := loadCheck(ctx, tx, attempt)
		if err != nil {
			return err
		}
		if c.manifestVersion != version {
			return ErrConflict
		}
		a, err := lockArticle(ctx, tx, c.articleID)
		if err != nil {
			return err
		}
		existing, err := recorded(ctx, tx, key)
		if err == nil {
			replay = true
			result = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if c.applicability != "current" || c.version != a.version || !bytes.Equal(c.hash, a.hash) || c.title != a.title || c.summary != a.summary {
			result, err = ignored(ctx, tx, key, attempt, "ignored_stale", "stale_content", a)
			return err
		}
		var lastOrder int64
		if a.lastAttempt != nil {
			if err := tx.QueryRow(ctx, `SELECT capture_order FROM verification_attempts WHERE id=$1`, *a.lastAttempt).Scan(&lastOrder); err != nil {
				return ErrUnavailable
			}
		}
		if c.order <= a.barrier || c.order <= lastOrder {
			result, err = ignored(ctx, tx, key, attempt, "ignored_superseded", "superseded_check", a)
			return err
		}
		var evidenceDeadline *time.Time
		if observed != nil {
			var manifest []byte
			policy := observed.policy
			if err := tx.QueryRow(ctx, `SELECT references_manifest, clock_timestamp()
				FROM verification_results WHERE attempt_id=$1`, attempt).Scan(&manifest, &policy.Now); err != nil {
				return ErrUnavailable
			}
			expires, err := verificationhistory.RevalidateObservedEvidence(manifest, policy, observed.excerpts)
			if err != nil {
				return errors.Join(ErrEvidence, err)
			}
			evidenceDeadline = &expires
		}
		status, evidence, reason := "withheld", "inconclusive", c.reason
		var display *string // The summary readers and translation will see.
		switch {
		case c.outcome == "eligible" && c.reason == "offline_policy_satisfied":
			status, evidence, reason, display = "published", "passed", "", &c.summary
		case c.outcome == "withheld" && c.reason == "insufficient_evidence" && c.verifiedSummary != nil:
			// ADR 0042: title plus only the fully supported sentences. The
			// displayed text passed verification; the rest is never shown. The
			// reason marks the publication event as partial for the audit trail.
			status, evidence, reason, display = "published", "passed", "partial_summary", c.verifiedSummary
		case c.reason == "contradictory_evidence":
			evidence = "failed"
		}
		// The first publication fixes the displayed text for this content
		// version, so stored translations always match it. A later check that
		// would show different text withdraws the article instead.
		if display != nil && a.display != nil && *display != *a.display {
			if verification.KeepsSentences(*display, *a.display) {
				display = a.display // Still fully supported: keep what readers see.
			} else {
				status, evidence, reason, display = "withheld", "inconclusive", "display_changed", nil
			}
		}
		// A research summary is an excerpt of an abstract the reader may show
		// in full, so research items are never published partially.
		if reason == "partial_summary" && a.source == "arxiv" {
			status, evidence, reason, display = "withheld", "inconclusive", c.reason, nil
		}
		if status != "published" && (a.status == "published" || a.status == "withdrawn") {
			status = "withdrawn"
		}
		updated, err := tx.Exec(ctx, `UPDATE articles SET publication_status=$2,evidence_status=$3,withheld_reason=$4,
            last_verification_attempt_id=$5,publication_action_key=$6,display_summary=COALESCE(display_summary,$8)
			WHERE id=$1 AND ($7::timestamptz IS NULL OR clock_timestamp() < $7)`,
			a.id, status, evidence, reason, attempt, key, evidenceDeadline, display)
		if err != nil {
			return ErrUnavailable
		}
		if updated.RowsAffected() != 1 {
			return errors.Join(ErrEvidence, evidenceretrieval.ErrExpired)
		}
		result, err = recorded(ctx, tx, key)
		if err != nil || result.Status != "published" {
			return err
		}
		snapshot := readinglanguage.Snapshot{
			ArticleID: a.id, ContentVersion: int64(a.version), ContentHash: [32]byte(a.hash),
			OriginalLanguage: a.originalLanguage, Scope: readinglanguage.TitleSummary,
		}
		_, err = translationstorage.EnqueueInTransaction(ctx, tx, snapshot, s.translationPermissions)
		if err != nil && !errors.Is(err, translationstorage.ErrNotAdmitted) && !errors.Is(err, translationstorage.ErrNotEligible) {
			return errors.Join(ErrUnavailable, err)
		}
		// Enqueue can wait for source or translation row locks after the
		// UPDATE. Recheck with the database clock after those waits.
		if evidenceDeadline != nil {
			var fresh bool
			if err := tx.QueryRow(ctx, `SELECT clock_timestamp() < $1::timestamptz`, *evidenceDeadline).Scan(&fresh); err != nil {
				return ErrUnavailable
			}
			if !fresh {
				return errors.Join(ErrEvidence, evidenceretrieval.ErrExpired)
			}
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func publicationOutcome(result Result, err error) string {
	switch {
	case errors.Is(err, ErrDisabled), errors.Is(err, ErrEvidence):
		return "refused"
	case err != nil:
		return pipelinelog.ErrorOutcome(err)
	case result.Kind == "ignored_stale" || result.Kind == "ignored_superseded":
		return "ignored"
	default:
		return result.Status
	}
}
