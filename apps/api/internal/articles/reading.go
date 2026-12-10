package articles

import (
	"context"
	"errors"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/jackc/pgx/v5"
)

var ErrNotFound = errors.New("publication not found")

// PublishedReading is a single database snapshot, not a candidate lookup.
type PublishedReading struct {
	Article
	Snapshot     readinglanguage.Snapshot
	ContentScope string
}

// ReadPublished applies the same visibility boundary as the feed. Guessed IDs
// cannot expose withheld, withdrawn or evidence-invalidated content.
func (s Store) ReadPublished(ctx context.Context, id int64) (PublishedReading, error) {
	var item PublishedReading
	var hash []byte
	err := s.Pool.QueryRow(ctx, `SELECT a.id,a.original_url,a.title,a.summary,a.author,a.original_language,a.published_at,a.source_updated_at,a.source_id,s.name,a.content_version,a.content_hash,s.content_scope
	FROM articles a JOIN sources s ON s.id=a.source_id
	WHERE a.id=$1 AND a.publication_status='published' AND a.evidence_status='passed'`, id).Scan(
		&item.ID, &item.URL, &item.Title, &item.Summary, &item.Author, &item.Language, &item.Published, &item.Updated, &item.SourceID, &item.SourceName,
		&item.Snapshot.ContentVersion, &hash, &item.ContentScope)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublishedReading{}, ErrNotFound
	}
	if err != nil || len(hash) != 32 {
		return PublishedReading{}, errors.New("publication unavailable")
	}
	item.Snapshot.ArticleID = item.ID
	item.Snapshot.OriginalLanguage = item.Language
	item.Snapshot.Scope = readinglanguage.TitleSummary
	copy(item.Snapshot.ContentHash[:], hash)
	return item, nil
}
