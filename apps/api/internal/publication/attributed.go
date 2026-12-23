package publication

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/trustedevidence"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/jackc/pgx/v5"
)

// SourceAttributed is the publication reason of a technology story that no
// other trusted source confirmed, published credited to its own outlet
// (ADR 0057). Readers see who reported it.
const SourceAttributed = "source_attributed"

// attributable reports whether a check result leaves the story without
// confirmation rather than against it: no usable evidence was found, or the
// evidence found did not support it. Contradictions and out-of-scope stories
// are never attributed.
func attributable(reason string) bool {
	return reason == "retrieval_failure" || reason == "insufficient_evidence"
}

// attributableSource reports whether a story from sourceID at url may be
// credited to its outlet: the source is currently admitted and not a primary
// source, and url is a registry trusted outlet or security authority page, or,
// for an official announcement feed (ADR 0059), the company's own primary page.
// The registry admits evidence pages; publishing the collected title and
// summary still needs the source's current admission.
func attributableSource(sourceID, url string) bool {
	source, err := sources.Find(sourceID)
	if err != nil || sources.IsPrimary(sourceID) {
		return false
	}
	class, ok := trustedevidence.Lookup(url)
	if source.Official {
		// The page must be the company's own: an admitted article URL of
		// this source, within its paths, not another lab's primary page.
		canonical, err := source.ArticleURL(url)
		return ok && err == nil && source.AdmitsItem(canonical, "", "", nil) && class.Tier == verification.TierPrimary
	}
	return ok && (class.Tier == verification.TierTrustedOutlet || class.Tier == verification.TierSecurityAuthority)
}

// publishAttributed publishes the exact checked version when its own URL is a
// trusted outlet or security authority in the registry and attempt ended
// without confirmation. attempt must be the check Apply last applied, with no
// newer check started since: a later or superseded result decides instead.
// Anything else leaves the story withheld.
func (s *Store) publishAttributed(ctx context.Context, attempt string, articleID int64, version int, hash []byte) (Result, error) {
	key := "attributed:" + attempt
	var result Result
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		a, err := lockArticle(ctx, tx, articleID)
		if err != nil {
			return err
		}
		if existing, err := recorded(ctx, tx, key); err == nil {
			result = existing
			return nil
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if a.version != version || !bytes.Equal(a.hash, hash) || a.status != "withheld" ||
			a.lastAttempt == nil || *a.lastAttempt != attempt {
			return ErrConflict
		}
		var url, reason string
		var newer bool
		err = tx.QueryRow(ctx, `SELECT a.original_url,vr.reason,
				va.capture_order <= a.publication_barrier_order OR EXISTS (SELECT 1 FROM verification_attempts n
					WHERE n.article_id=a.id AND n.capture_order>va.capture_order)
			FROM articles a
			JOIN verification_attempts va ON va.article_id=a.id AND va.content_version=a.content_version
			JOIN verification_results vr ON vr.attempt_id=va.id
			JOIN publication_events pe ON pe.action_key='apply:'||va.id AND pe.kind='assessment_applied'
			-- Only current contracts: older extractions never carried the
			-- technology flag, so their results do not prove the gate.
			WHERE a.id=$1 AND va.id=$2 AND va.extraction_contract=$3 AND va.policy_version=$4`, articleID, attempt,
			verification.ExtractionVersion, verification.PolicyVersion).Scan(&url, &reason, &newer)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return ErrUnavailable
		}
		if newer || !attributableSource(a.source, url) || !attributable(reason) {
			return ErrConflict
		}
		result, err = s.publishAsCollected(ctx, tx, a, key, SourceAttributed)
		return err
	})
	return result, err
}

// MaxRecoveredAttributions bounds the publications one recovery pass attempts,
// and recoveryScanTimeout the time its candidate scan may take.
const (
	MaxRecoveredAttributions = 20
	recoveryScanTimeout      = 5 * time.Second
)

// RecoverAttributions completes publications credited to their outlet that a
// failure interrupted after the check result was applied, without any
// provider call. Only insufficient_evidence results qualify: the assessment
// itself proves the story passed the technology gate, and that result is never
// selected for checking again. A retrieval_failure result is retried by the
// next round instead. publishAttributed revalidates everything.
func (s *Store) RecoverAttributions(ctx context.Context) (int, error) {
	if err := s.gate(); err != nil {
		return 0, err
	}
	return s.recoverAttributions(ctx, "")
}

// recoverAttributions limits recovery to attempt when it is not empty. The
// fences are filtered in SQL and the registry in Go before the bound, so
// stories that can never qualify do not block the ones that can. The scan
// reads only withheld insufficient_evidence stories, which grow only with
// checked news.
func (s *Store) recoverAttributions(ctx context.Context, attempt string) (int, error) {
	scan, cancel := context.WithTimeout(ctx, recoveryScanTimeout)
	defer cancel()
	rows, err := s.pool.Query(scan, `SELECT a.id,va.id,a.content_version,a.content_hash,a.source_id,a.original_url FROM articles a
		JOIN verification_attempts va ON va.id=a.last_verification_attempt_id AND va.content_version=a.content_version
		JOIN verification_results vr ON vr.attempt_id=va.id
		JOIN publication_events applied ON applied.action_key='apply:'||va.id AND applied.kind='assessment_applied'
		WHERE a.publication_status='withheld' AND vr.policy_outcome='withheld' AND vr.reason='insufficient_evidence'
		  AND va.capture_order > a.publication_barrier_order
		  AND NOT EXISTS (SELECT 1 FROM verification_attempts n WHERE n.article_id=a.id AND n.capture_order>va.capture_order)
		  AND NOT EXISTS (SELECT 1 FROM publication_events pe WHERE pe.action_key='attributed:'||va.id)
		  AND ($1='' OR va.id=$1) AND va.extraction_contract=$2 AND va.policy_version=$3
		ORDER BY a.id DESC`, attempt, verification.ExtractionVersion, verification.PolicyVersion)
	if err != nil {
		return 0, ErrUnavailable
	}
	type pending struct {
		article int64
		attempt string
		version int
		hash    []byte
	}
	var found []pending
	for rows.Next() && len(found) < MaxRecoveredAttributions {
		var p pending
		var source, url string
		if err := rows.Scan(&p.article, &p.attempt, &p.version, &p.hash, &source, &url); err != nil {
			rows.Close()
			return 0, ErrUnavailable
		}
		if attributableSource(source, url) {
			found = append(found, p)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return 0, ErrUnavailable
	}
	published := 0
	for _, p := range found {
		_, err := s.publishAttributed(ctx, p.attempt, p.article, p.version, p.hash)
		switch {
		case err == nil:
			published++
		case errors.Is(err, ErrConflict):
		default:
			return published, err
		}
	}
	return published, nil
}
