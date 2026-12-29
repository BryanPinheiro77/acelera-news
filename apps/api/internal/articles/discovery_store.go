package articles

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
)

// SetClassification is a dormant trusted-input write boundary, not a classifier,
// publication action or public endpoint. The article lock serializes corrections.
func (s Store) SetClassification(ctx context.Context, id int64, version int, hash []byte, value Classification) error {
	value, err := NormalizeClassification(value)
	if err != nil || id < 1 || version < 1 || len(hash) != 32 {
		return ErrClassification
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return errors.New("classification unavailable")
	}
	defer tx.Rollback(context.Background())
	var currentVersion int
	var currentHash []byte
	err = tx.QueryRow(ctx, `SELECT content_version,content_hash FROM articles WHERE id=$1 FOR UPDATE`, id).Scan(&currentVersion, &currentHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrClassification
	}
	if err != nil {
		return errors.New("classification unavailable")
	}
	if currentVersion != version || !bytes.Equal(currentHash, hash) {
		return ErrClassification
	}
	topics := make([]string, len(value.Topics))
	for i, topic := range value.Topics {
		topics[i] = string(topic)
	}
	_, err = tx.Exec(ctx, `INSERT INTO article_discovery(article_id,content_version,content_hash,content_type,topics)
	VALUES($1,$2,$3,$4,$5) ON CONFLICT(article_id) DO UPDATE SET
	content_version=EXCLUDED.content_version,content_hash=EXCLUDED.content_hash,content_type=EXCLUDED.content_type,topics=EXCLUDED.topics`, id, version, hash, string(value.Type), topics)
	if err != nil {
		return errors.New("classification unavailable")
	}
	if err := tx.Commit(ctx); err != nil {
		return errors.New("classification unavailable")
	}
	return nil
}

// feedAt is the feed's order: the date a card shows (the source's publication,
// the arXiv announcement or the KEV catalog day), falling back to collection
// and never later than it, so a future or missing date cannot pin a story to
// the top. Seconds keep the browser's millisecond dates in the same order.
// Pages continue from an article ID; its position is recomputed here, so
// cursors stay ID-based and unsigned (ADR 0063).
const feedAt = `date_trunc('second', LEAST(COALESCE(a.published_at,
	NULLIF(pm.metadata->>'announced_at','')::timestamptz,
	CASE WHEN k.metadata->>'dateAdded' ~ '^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$' THEN (k.metadata->>'dateAdded')::date::timestamp AT TIME ZONE 'UTC' END,
	a.collected_at), a.collected_at))`

// notGrouped keeps a story grouped under another published one out of feed
// lists (ADR 0067); it stays readable by its own link.
const notGrouped = `NOT EXISTS (SELECT 1 FROM story_duplicates_current g JOIN articles p ON p.id=g.primary_id
	WHERE g.article_id=a.id AND p.publication_status='published' AND p.evidence_status='passed')`

// alsoIn lists the published reports grouped under a story as JSON. Entries
// carry only the internal ID and a bounded source name, so a page of cards
// stays small whatever the reports' URLs are.
var alsoIn = `COALESCE((SELECT json_agg(json_build_object('id',x.id,'source_name',left(xs.name,` + strconv.Itoa(maxAlsoInName) + `)) ORDER BY x.collected_at,x.id)
	FROM (SELECT x.id,x.source_id,x.collected_at FROM story_duplicates_current g JOIN articles x ON x.id=g.article_id
		WHERE g.primary_id=a.id AND x.publication_status='published' AND x.evidence_status='passed'
		ORDER BY x.collected_at,x.id LIMIT ` + strconv.Itoa(MaxAlsoIn) + `) x JOIN sources xs ON xs.id=x.source_id),'[]')`

const feedAtJoins = `LEFT JOIN paper_metadata pm ON pm.article_id=a.id AND pm.content_version=a.content_version AND pm.content_hash=a.content_hash
	LEFT JOIN kev_advisories k ON k.article_id=a.id AND k.content_version=a.content_version AND k.content_hash=a.content_hash`

// Discover filters before keyset pagination. One snapshot query returns bounded
// arrays with no topic joins that could duplicate rows or create N+1 queries.
func (s Store) Discover(ctx context.Context, limit int, before Position, filter Filter) ([]Article, error) {
	return discover(ctx, s.Pool, limit, before, filter)
}

// searchText folds the displayed title and summary, plus the ready translation
// in the reader's language ($6, empty for none), the same way Go folds terms.
const searchText = `translate(lower(a.title || ' ' || a.display_summary || ' ' || COALESCE((
	SELECT t.title || ' ' || t.summary FROM translation_reading_current t
	WHERE t.article_id=a.id AND t.content_version=a.content_version AND t.content_hash=a.content_hash
	AND t.content_scope='title_summary' AND t.target_language=$6 AND t.status='ready' LIMIT 1), '')),
	'` + foldFrom + `', '` + foldTo + `')`

func discover(ctx context.Context, db interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, limit int, before Position, filter Filter, locale ...string) ([]Article, error) {
	target := ""
	if len(locale) == 1 {
		target = locale[0]
	}
	terms := filter.terms
	if terms == nil {
		terms = []string{}
	}
	topics := make([]string, len(filter.topics))
	for i, topic := range filter.topics {
		topics[i] = string(topic)
	}
	types := make([]string, len(filter.types))
	for i, kind := range filter.types {
		types[i] = string(kind)
	}
	boundary, order := `($2::bigint=0 OR a.id<$2)`, `a.id DESC`
	args := []any{limit, before.ID, topics, types, terms, target}
	if filter.byDate {
		// The emitted position, not the boundary row's current date (ADR 0063).
		boundary, order = `($2::bigint=0 OR (`+feedAt+`,a.id)<($7::timestamptz,$2))`, `feed_at DESC, a.id DESC`
		args = append(args, before.At)
	}
	rows, err := db.Query(ctx, `SELECT a.id,a.source_entry_id,a.original_url,a.title,a.display_summary,a.author,a.original_language,a.published_at,a.source_updated_at,a.source_id,s.name,a.collected_at,a.language_evidence,a.technical_validation,a.evidence_status,
	a.display_summary<>a.summary,COALESCE(d.content_type,'unknown'),COALESCE(d.topics,'{}'::text[]),COALESCE(k.metadata->>'dateAdded',''),a.withheld_reason,
	NULLIF(pm.metadata->>'announced_at','')::timestamptz,`+feedAt+` AS feed_at,`+alsoIn+`
	FROM articles a JOIN sources s ON s.id=a.source_id
	`+feedAtJoins+`
	LEFT JOIN article_discovery d ON d.article_id=a.id AND d.content_version=a.content_version AND d.content_hash=a.content_hash
	WHERE a.publication_status='published' AND a.evidence_status='passed' AND `+notGrouped+`
	AND `+boundary+`
	AND (cardinality($3::text[])=0 OR d.topics && $3::text[])
	AND (cardinality($4::text[])=0 OR COALESCE(d.content_type,'unknown')=ANY($4::text[]))
	AND (cardinality($5::text[])=0 OR NOT EXISTS (
		SELECT 1 FROM unnest($5::text[]) term WHERE strpos(`+searchText+`, term)=0))
	ORDER BY `+order+` LIMIT $1`, args...)
	if err != nil {
		return nil, errors.New("articles unavailable")
	}
	defer rows.Close()
	items := []Article{}
	for rows.Next() {
		var item Article
		var raw []string
		var reason string
		var at time.Time
		var grouped []byte
		if err := rows.Scan(&item.ID, &item.ExternalID, &item.URL, &item.Title, &item.Summary, &item.Author, &item.Language, &item.Published, &item.Updated, &item.SourceID, &item.SourceName, &item.CollectedAt, &item.LanguageEvidence, &item.Validation, &item.EvidenceStatus, &item.PartialSummary, &item.ContentType, &raw, &item.CatalogAdded, &reason, &item.AnnouncedAt, &at, &grouped); err != nil {
			return nil, errors.New("articles unavailable")
		}
		if err := json.Unmarshal(grouped, &item.AlsoIn); err != nil {
			return nil, errors.New("articles unavailable")
		}
		if len(item.AlsoIn) == 0 {
			item.AlsoIn = nil
		}
		if filter.byDate {
			item.FeedAt = &at
		}
		item.Topics = make([]Topic, len(raw))
		for i, topic := range raw {
			item.Topics[i] = Topic(topic)
		}
		item.PeerReviewed = sources.PeerReviewed(item.SourceID)
		item.Confirmation = confirmation(item.SourceID, reason)
		items = append(items, item)
	}
	if rows.Err() != nil {
		return nil, errors.New("articles unavailable")
	}
	return items, nil
}
