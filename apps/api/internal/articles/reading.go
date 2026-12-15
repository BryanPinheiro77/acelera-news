package articles

import (
	"context"
	"encoding/json"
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
	var research []byte
	err := s.Pool.QueryRow(ctx, `SELECT a.id,a.original_url,a.title,a.display_summary,a.author,a.original_language,a.published_at,a.source_updated_at,a.source_id,s.name,a.content_version,a.content_hash,s.content_scope,p.metadata,a.display_summary<>a.summary
	FROM articles a JOIN sources s ON s.id=a.source_id
	LEFT JOIN paper_metadata p ON p.article_id=a.id AND p.content_version=a.content_version AND p.content_hash=a.content_hash AND a.source_id='arxiv'
	WHERE a.id=$1 AND a.publication_status='published' AND a.evidence_status='passed'`, id).Scan(
		&item.ID, &item.URL, &item.Title, &item.Summary, &item.Author, &item.Language, &item.Published, &item.Updated, &item.SourceID, &item.SourceName,
		&item.Snapshot.ContentVersion, &hash, &item.ContentScope, &research, &item.PartialSummary)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublishedReading{}, ErrNotFound
	}
	if err != nil || len(hash) != 32 {
		return PublishedReading{}, errors.New("publication unavailable")
	}
	if len(research) > 0 {
		var metadata ResearchMetadata
		if json.Unmarshal(research, &metadata) != nil || ValidateResearch(metadata) != nil {
			return PublishedReading{}, errors.New("research unavailable")
		}
		item.Research = &metadata
	}
	item.Snapshot.ArticleID = item.ID
	item.Snapshot.OriginalLanguage = item.Language
	item.Snapshot.Scope = readinglanguage.TitleSummary
	copy(item.Snapshot.ContentHash[:], hash)
	return item, nil
}
