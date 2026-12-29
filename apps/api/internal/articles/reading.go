package articles

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/jackc/pgx/v5"
)

var ErrNotFound = errors.New("publication not found")

// PublishedReading is a single database snapshot, not a candidate lookup.
type PublishedReading struct {
	Article
	Snapshot     readinglanguage.Snapshot
	ContentScope string
	// Advisory is CISA's catalog record for a KEV entry: public data shown in
	// full by the reader, besides the translated title and summary.
	Advisory *KEVRecord
}

// groupReports lists the other published reports of the reading's story
// group (ADR 0067): its primary, when the reading is grouped under one, and
// the primary's grouped reports, first collected first.
var groupReports = `COALESCE((SELECT json_agg(json_build_object('id',x.id,'source_name',left(xs.name,` + strconv.Itoa(maxAlsoInName) + `)) ORDER BY x.collected_at,x.id)
	FROM (SELECT x.id,x.source_id,x.collected_at
		FROM (SELECT r.root AS id UNION SELECT g.article_id FROM story_duplicates_current g WHERE g.primary_id=r.root) m
		JOIN articles x ON x.id=m.id
		WHERE x.publication_status='published' AND x.evidence_status='passed' AND x.id<>a.id
		ORDER BY x.collected_at,x.id LIMIT ` + strconv.Itoa(MaxAlsoIn) + `) x JOIN sources xs ON xs.id=x.source_id),'[]')`

// ReadPublished applies the same visibility boundary as the feed. Guessed IDs
// cannot expose withheld, withdrawn or evidence-invalidated content.
func (s Store) ReadPublished(ctx context.Context, id int64) (PublishedReading, error) {
	var item PublishedReading
	var hash []byte
	var research, advisory, grouped []byte
	var reason string
	var topics []string
	err := s.Pool.QueryRow(ctx, `SELECT a.id,a.original_url,a.title,a.display_summary,a.author,a.original_language,a.published_at,a.source_updated_at,a.source_id,s.name,a.content_version,a.content_hash,s.content_scope,p.metadata,a.display_summary<>a.summary,k.metadata,a.withheld_reason,`+groupReports+`,COALESCE(d.content_type,'unknown'),COALESCE(d.topics,'{}'::text[])
	FROM articles a JOIN sources s ON s.id=a.source_id
	CROSS JOIN LATERAL (SELECT COALESCE((SELECT g.primary_id FROM story_duplicates_current g JOIN articles gp ON gp.id=g.primary_id
		WHERE g.article_id=a.id AND gp.publication_status='published' AND gp.evidence_status='passed'), a.id) AS root) r
	LEFT JOIN paper_metadata p ON p.article_id=a.id AND p.content_version=a.content_version AND p.content_hash=a.content_hash AND a.source_id='arxiv'
	LEFT JOIN kev_advisories k ON k.article_id=a.id AND k.content_version=a.content_version AND k.content_hash=a.content_hash AND a.source_id='cisa-kev'
	LEFT JOIN article_discovery d ON d.article_id=a.id AND d.content_version=a.content_version AND d.content_hash=a.content_hash
	WHERE a.id=$1 AND a.publication_status='published' AND a.evidence_status='passed'`, id).Scan(
		&item.ID, &item.URL, &item.Title, &item.Summary, &item.Author, &item.Language, &item.Published, &item.Updated, &item.SourceID, &item.SourceName,
		&item.Snapshot.ContentVersion, &hash, &item.ContentScope, &research, &item.PartialSummary, &advisory, &reason, &grouped, &item.ContentType, &topics)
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
	if len(advisory) > 0 {
		var record KEVRecord
		if json.Unmarshal(advisory, &record) != nil || record.Validate() != nil {
			return PublishedReading{}, errors.New("advisory unavailable")
		}
		item.Advisory = &record
		item.CatalogAdded = record.DateAdded
	}
	if json.Unmarshal(grouped, &item.AlsoIn) != nil {
		return PublishedReading{}, errors.New("publication unavailable")
	}
	if len(item.AlsoIn) == 0 {
		item.AlsoIn = nil
	}
	for _, topic := range topics {
		item.Topics = append(item.Topics, Topic(topic))
	}
	item.Confirmation = confirmation(item.SourceID, reason)
	item.Snapshot.ArticleID = item.ID
	item.Snapshot.OriginalLanguage = item.Language
	item.Snapshot.Scope = readinglanguage.TitleSummary
	copy(item.Snapshot.ContentHash[:], hash)
	return item, nil
}
