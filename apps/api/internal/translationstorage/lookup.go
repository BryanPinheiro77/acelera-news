package translationstorage

import (
	"context"
	"errors"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/jackc/pgx/v5"
)

// Lookup rechecks publication, current source snapshot and trusted admission in
// the transaction. Nil means no eligible translation, never implicit progress.
// cmd/api connects it to reading.Service.LookupTranslation. It never creates work.
func (s *Store) Lookup(ctx context.Context, key readinglanguage.TranslationKey) (*reading.TranslationRecord, error) {
	if !validKey(key) {
		return nil, ErrInvalid
	}
	var record *reading.TranslationRecord
	err := s.transaction(ctx, "", func(ctx context.Context, tx pgx.Tx) error {
		a, err := lockArticleScope(ctx, tx, key.ArticleID, key.Scope)
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrNotAdmitted) {
			return nil
		}
		if err != nil {
			return err
		}
		if a.key != key.Snapshot || !s.admitted(a) {
			return nil
		}
		var status string
		var title, summary, kind, abstract *string
		err = tx.QueryRow(ctx, `SELECT status,title,summary,translation_kind,abstract FROM translation_reading_current
            WHERE article_id=$1 AND content_version=$2 AND content_hash=$3 AND original_language=$4 AND content_scope=$5 AND target_language=$6`,
			key.ArticleID, key.ContentVersion, key.ContentHash[:], key.OriginalLanguage, key.Scope, key.Target).Scan(&status, &title, &summary, &kind, &abstract)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return ErrUnavailable
		}
		value := &reading.TranslationRecord{Descriptor: readinglanguage.Translation{Key: key, Status: readinglanguage.TranslationStatus(status)}}
		switch value.Descriptor.Status {
		case readinglanguage.TranslationReady:
			if kind == nil {
				return ErrUnavailable
			}
			if key.Scope == readinglanguage.ResearchAbstract {
				if abstract == nil || title != nil || summary != nil {
					return ErrUnavailable
				}
				value.Text = &reading.Text{Abstract: *abstract}
			} else {
				if title == nil || summary == nil || abstract != nil {
					return ErrUnavailable
				}
				value.Text = &reading.Text{Title: *title, Summary: *summary}
			}
			value.Descriptor.Kind = readinglanguage.TranslationKind(*kind)
			if !validScopedText(value.Text, key.Scope) || (value.Descriptor.Kind != readinglanguage.Machine && value.Descriptor.Kind != readinglanguage.Human) {
				return ErrUnavailable
			}
		case readinglanguage.TranslationQueued, readinglanguage.TranslationPending, readinglanguage.TranslationFailed, readinglanguage.TranslationUnavailable:
			if title != nil || summary != nil || kind != nil || abstract != nil {
				return ErrUnavailable
			}
		default:
			return ErrUnavailable
		}
		record = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	return record, nil
}
