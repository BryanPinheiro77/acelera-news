// Package newsletter prepares weekly highlights from current public news.
// It does not send email or grant publication/provider authority.
package newsletter

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	EditionSize = 5
	// Reject overflow rather than choosing the newest subset before ranking.
	MaxCandidates = 128
	Week          = 7 * 24 * time.Hour
)

var (
	ErrInvalid     = errors.New("invalid newsletter ranking input")
	ErrUnavailable = errors.New("newsletter candidates unavailable")
	ErrOverflow    = errors.New("newsletter candidate window exceeds its limit")
)

// Candidate binds ranking input to the current published version and displayed
// summary, which may be shorter than the originally collected summary.
type Candidate struct {
	ID                int64                `json:"id"`
	Version           int                  `json:"version"`
	Hash              [32]byte             `json:"content_hash"`
	Title             string               `json:"title"`
	Summary           string               `json:"summary"`
	SourceID          string               `json:"source_id"`
	URL               string               `json:"original_url"`
	Language          string               `json:"language"`
	Type              articles.ContentType `json:"content_type"`
	Topics            []articles.Topic     `json:"topics"`
	FirstPublishedAt  time.Time            `json:"first_published_at"`
	SourcePublishedAt *time.Time           `json:"source_published_at,omitempty"`
}

// LoadCandidates loads the entire bounded weekly pool, without a recency
// preselection. Both first site publication and known source dates must be in
// [cutoff-7d,cutoff); unknown source dates stay unknown. Corrections and language
// repairs cannot turn an old article into a fresh weekly candidate.
// Cutoff is an explicit frozen edition instant, not a moving time.Now().
func LoadCandidates(ctx context.Context, pool *pgxpool.Pool, cutoff time.Time) ([]Candidate, error) {
	if pool == nil || cutoff.IsZero() {
		return nil, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, `SELECT a.id,a.content_version,a.content_hash,a.title,a.display_summary,a.source_id,a.original_url,a.original_language,
		d.content_type,d.topics,p.first_published_at,a.published_at,s.content_scope
		FROM articles a JOIN sources s ON s.id=a.source_id
		JOIN article_discovery d ON d.article_id=a.id AND d.content_version=a.content_version AND d.content_hash=a.content_hash
		JOIN LATERAL (SELECT min(e.occurred_at) AS first_published_at FROM publication_events e
			WHERE e.article_id=a.id AND e.to_status='published' AND e.from_status<>'published') p ON true
		WHERE a.publication_status='published' AND a.evidence_status='passed'
		AND btrim(a.display_summary)<>''
		-- A story grouped under another published one (ADR 0067) is the same event.
		AND NOT EXISTS (SELECT 1 FROM story_duplicates_current g JOIN articles pa ON pa.id=g.primary_id
			WHERE g.article_id=a.id AND pa.publication_status='published' AND pa.evidence_status='passed')
		AND d.content_type IN ('news','security-advisory')
		AND p.first_published_at >= $1 AND p.first_published_at < $2
		AND (a.published_at IS NULL OR (a.published_at >= $1 AND a.published_at < $2))
		ORDER BY a.id LIMIT $3`, cutoff.UTC().Add(-Week), cutoff.UTC(), MaxCandidates+1)
	if err != nil {
		return nil, database.WithContextCause(ctx, ErrUnavailable)
	}
	defer rows.Close()
	items := make([]Candidate, 0)
	scanned := 0
	for rows.Next() {
		scanned++
		if scanned > MaxCandidates {
			return nil, ErrOverflow
		}
		var item Candidate
		var hash []byte
		var topics []string
		var scope string
		if err := rows.Scan(&item.ID, &item.Version, &hash, &item.Title, &item.Summary, &item.SourceID, &item.URL, &item.Language,
			&item.Type, &topics, &item.FirstPublishedAt, &item.SourcePublishedAt, &scope); err != nil || len(hash) != 32 {
			return nil, ErrUnavailable
		}
		copy(item.Hash[:], hash)
		if !sources.ReadingPermissions(item.SourceID, scope, readinglanguage.TitleSummary).ReadOriginal {
			continue
		}
		for _, topic := range topics {
			item.Topics = append(item.Topics, articles.Topic(topic))
		}
		if _, err := articles.NormalizeClassification(articles.Classification{Type: item.Type, Topics: item.Topics}); err != nil {
			return nil, ErrUnavailable
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		return nil, database.WithContextCause(ctx, ErrUnavailable)
	}
	return items, nil
}
