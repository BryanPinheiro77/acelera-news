package publication

import (
	"bytes"
	"context"
	"errors"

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

// publishAttributed publishes the exact checked version when its own URL is a
// trusted outlet or security authority in the registry and attempt ended
// without confirmation. Anything else leaves the story withheld.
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
		if sources.IsPrimary(a.source) || a.version != version || !bytes.Equal(a.hash, hash) || a.status != "withheld" {
			return ErrConflict
		}
		var url, reason string
		err = tx.QueryRow(ctx, `SELECT a.original_url,vr.reason FROM articles a
			JOIN verification_attempts va ON va.article_id=a.id AND va.content_version=a.content_version
			JOIN verification_results vr ON vr.attempt_id=va.id
			WHERE a.id=$1 AND va.id=$2`, articleID, attempt).Scan(&url, &reason)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return ErrUnavailable
		}
		class, ok := trustedevidence.Lookup(url)
		if !ok || (class.Tier != verification.TierTrustedOutlet && class.Tier != verification.TierSecurityAuthority) || !attributable(reason) {
			return ErrConflict
		}
		result, err = s.publishAsCollected(ctx, tx, a, key, SourceAttributed)
		return err
	})
	return result, err
}
