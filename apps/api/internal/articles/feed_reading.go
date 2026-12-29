package articles

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
)

type FeedReading struct {
	Status          readinglanguage.ReadingStatus   `json:"status"`
	DisplayLanguage string                          `json:"display_language"`
	TranslationKind readinglanguage.TranslationKind `json:"translation_kind,omitempty"`
	Content         *FeedText                       `json:"content,omitempty"`
}

type FeedText struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

var errFeedUnavailable = errors.New("articles unavailable")

// LocalizedFeed reads the bounded discovery page and its translation projection
// from one read-only snapshot, with at most two data queries.
func (s Store) LocalizedFeed(ctx context.Context, limit int, before Position, filter Filter, locale readinglanguage.Locale) ([]Article, error) {
	return s.localizedFeed(ctx, limit, before, filter, locale, sources.ReadingPermissions)
}

func (s Store) localizedFeed(ctx context.Context, limit int, before Position, filter Filter, locale readinglanguage.Locale,
	admit func(string, string, readinglanguage.Scope) readinglanguage.Permissions) ([]Article, error) {
	preferences, err := readinglanguage.NewPreferences("").WithPlatform(string(locale))
	if err != nil || limit < 1 || limit > 51 {
		return nil, errFeedUnavailable
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, errFeedUnavailable
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	items, err := discover(ctx, tx, limit, before, filter, string(locale))
	if err != nil {
		return nil, err
	}
	if len(items) > 0 {
		if err := projectFeed(ctx, tx, items, preferences, admit); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, errFeedUnavailable
	}
	return items, nil
}

// maxTranslatedSummaryRunes matches translation.MaxTranslatedSummaryRunes and
// the reader: Portuguese and Spanish run longer than a 1,000-character
// original, and one longer translation must not take the whole feed down.
const maxTranslatedSummaryRunes = 1300

func projectFeed(ctx context.Context, tx pgx.Tx, items []Article, preferences readinglanguage.Preferences,
	admit func(string, string, readinglanguage.Scope) readinglanguage.Permissions) error {
	byID := make(map[int64]*Article, len(items))
	ids := make([]int64, 0, len(items))
	for i := range items {
		item := &items[i]
		ids = append(ids, item.ID)
		byID[item.ID] = item
	}
	rows, err := tx.Query(ctx, `SELECT a.id,a.content_version,a.content_hash,s.content_scope,
		t.status,t.translation_kind,t.title,t.summary
		FROM articles a JOIN sources s ON s.id=a.source_id
		LEFT JOIN translation_reading_current t ON t.article_id=a.id AND t.content_version=a.content_version
			AND t.content_hash=a.content_hash AND t.original_language=a.original_language
			AND t.content_scope='title_summary' AND t.target_language=$2
		WHERE a.id=ANY($1::bigint[]) AND a.publication_status='published' AND a.evidence_status='passed'`,
		ids, preferences.Platform())
	if err != nil {
		return errFeedUnavailable
	}
	defer rows.Close()
	for rows.Next() {
		var id, version int64
		var hash []byte
		var scope string
		var status, kind, title, summary *string
		if err := rows.Scan(&id, &version, &hash, &scope, &status, &kind, &title, &summary); err != nil {
			return errFeedUnavailable
		}
		item, ok := byID[id]
		if !ok || len(hash) != 32 {
			return errFeedUnavailable
		}
		delete(byID, id)
		snapshot := readinglanguage.Snapshot{ArticleID: id, ContentVersion: version,
			ContentHash: [32]byte(hash), OriginalLanguage: item.Language, Scope: readinglanguage.TitleSummary}
		permissions := admit(item.SourceID, scope, snapshot.Scope)
		if !permissions.ReadOriginal {
			return errFeedUnavailable
		}
		item.Reading, err = feedReading(snapshot, preferences, permissions, status, kind, title, summary)
		if err != nil {
			return err
		}
	}
	if rows.Err() != nil || len(byID) != 0 {
		return errFeedUnavailable
	}
	return nil
}

func feedReading(snapshot readinglanguage.Snapshot, preferences readinglanguage.Preferences, permissions readinglanguage.Permissions,
	status, kind, title, summary *string) (*FeedReading, error) {
	var descriptor *readinglanguage.Translation
	if status != nil && permissions.Translate {
		key, err := readinglanguage.NewTranslationKey(snapshot, preferences.Platform())
		if err != nil {
			return nil, errFeedUnavailable
		}
		descriptor = &readinglanguage.Translation{Key: key, Status: readinglanguage.TranslationStatus(*status)}
		if kind != nil {
			descriptor.Kind = readinglanguage.TranslationKind(*kind)
		}
	}
	plan, err := readinglanguage.Resolve(snapshot, preferences, permissions, descriptor)
	if err != nil {
		return nil, errFeedUnavailable
	}
	out := &FeedReading{Status: plan.Status, DisplayLanguage: plan.OriginalLanguage}
	if plan.Status == readinglanguage.Translated {
		if title == nil || summary == nil || strings.TrimSpace(*title) == "" ||
			utf8.RuneCountInString(*title) > 500 || utf8.RuneCountInString(*summary) > maxTranslatedSummaryRunes {
			return nil, errFeedUnavailable
		}
		out.DisplayLanguage = plan.DisplayLanguage
		out.TranslationKind = plan.TranslationKind
		out.Content = &FeedText{Title: *title, Summary: *summary}
	}
	return out, nil
}
