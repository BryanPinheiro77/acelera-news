package publication

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationstorage"
	"github.com/jackc/pgx/v5"
)

// PublishPrimary publishes one primary-source record as collected (ADR 0047):
// an arXiv paper described by its authors or a CISA KEV entry. The reader
// labels it (preprint, official advisory); nothing claims it was checked
// against other sources. Only a withheld, never-checked version of the exact
// content is published, so a later correction is never published blindly.
func (s *Store) PublishPrimary(ctx context.Context, articleID int64, version int, hash []byte) (Result, error) {
	if err := s.gate(); err != nil {
		return Result{}, err
	}
	if articleID < 1 || version < 1 || len(hash) != 32 {
		return Result{}, ErrInvalid
	}
	key := fmt.Sprintf("primary:%d-v%d", articleID, version)
	var result Result
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		result, err = s.publishPrimary(ctx, tx, articleID, version, hash, key)
		return err
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func (s *Store) publishPrimary(ctx context.Context, tx pgx.Tx, articleID int64, version int, hash []byte, key string) (Result, error) {
	var result Result
	a, err := lockArticle(ctx, tx, articleID)
	if err != nil {
		return Result{}, err
	}
	if existing, err := recorded(ctx, tx, key); err == nil {
		result = existing
		return result, nil
	} else if !errors.Is(err, ErrNotFound) {
		return Result{}, err
	}
	if !sources.IsPrimary(a.source) || a.version != version || !bytes.Equal(a.hash, hash) || a.status != "withheld" || a.evidence != "not_checked" {
		return Result{}, ErrConflict
	}
	return s.publishAsCollected(ctx, tx, a, key, "primary_source")
}

// publishAsCollected publishes the locked article's collected text under key,
// recording reason, and enqueues its translation.
func (s *Store) publishAsCollected(ctx context.Context, tx pgx.Tx, a article, key, reason string) (Result, error) {
	if _, err := tx.Exec(ctx, `UPDATE articles SET publication_status='published',evidence_status='passed',withheld_reason=$3,
		publication_action_key=$2,display_summary=COALESCE(display_summary,summary) WHERE id=$1`, a.id, key, reason); err != nil {
		return Result{}, ErrUnavailable
	}
	result, err := recorded(ctx, tx, key)
	if err != nil {
		return Result{}, err
	}
	snapshot := readinglanguage.Snapshot{ArticleID: a.id, ContentVersion: int64(a.version), ContentHash: [32]byte(a.hash),
		OriginalLanguage: a.originalLanguage, Scope: readinglanguage.TitleSummary}
	if _, err := translationstorage.EnqueueInTransaction(ctx, tx, snapshot, s.translationPermissions); err != nil &&
		!errors.Is(err, translationstorage.ErrNotAdmitted) && !errors.Is(err, translationstorage.ErrNotEligible) {
		return Result{}, errors.Join(ErrUnavailable, err)
	}
	return result, nil
}
