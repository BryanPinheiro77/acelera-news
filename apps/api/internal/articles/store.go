package articles

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }

type Counts struct {
	Inserted  int `json:"inserted"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Rejected  int `json:"rejected"`
}

func (s Store) AdmitSource(ctx context.Context, source sources.Source) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope)
	VALUES($1,$2,$3,$4,$5,'metadata_and_summary')
	ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name, feed_url=EXCLUDED.feed_url, website_url=EXCLUDED.website_url, permission_url=EXCLUDED.permission_url`, source.ID, source.Name, source.FeedURL, source.WebsiteURL, source.PermissionURL)
	if err != nil {
		return errors.New("source configuration could not be saved")
	}
	return nil
}

// Save stores candidates as withheld. A metadata check does not establish truth.
func (s Store) Save(ctx context.Context, sourceID string, items []Candidate, at time.Time, rejected, duplicates int) (Counts, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Counts{}, errors.New("collection transaction could not start")
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('collection:' || $1, 0))`, sourceID); err != nil {
		return Counts{}, errors.New("source lock unavailable")
	}
	counts := Counts{Rejected: rejected}
	for _, item := range items {
		body, err := json.Marshal(item)
		if err != nil {
			return Counts{}, errors.New("candidate could not be encoded")
		}
		hash := sha256.Sum256(body)
		rows, err := tx.Query(ctx, `SELECT id,content_hash FROM articles WHERE source_id=$1 AND (source_entry_id=$2 OR original_url=$3) FOR UPDATE`, sourceID, item.ExternalID, item.URL)
		if err != nil {
			return Counts{}, errors.New("candidate identity could not be read")
		}
		type existing struct {
			id   int64
			hash []byte
		}
		matches := []existing{}
		for rows.Next() {
			var row existing
			if err := rows.Scan(&row.id, &row.hash); err != nil {
				rows.Close()
				return Counts{}, errors.New("candidate identity could not be read")
			}
			matches = append(matches, row)
		}
		rows.Close()
		if rows.Err() != nil {
			return Counts{}, errors.New("candidate identity could not be read")
		}
		if len(matches) > 1 {
			counts.Rejected++
			continue
		}
		if len(matches) == 0 {
			_, err = tx.Exec(ctx, `INSERT INTO articles(source_id,source_entry_id,original_url,title,summary,author,original_language,published_at,source_updated_at,collected_at,last_seen_at,content_hash)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10,$11)`, sourceID, item.ExternalID, item.URL, item.Title, item.Summary, item.Author, item.Language, item.Published, item.Updated, at, hash[:])
			counts.Inserted++
		} else if bytes.Equal(matches[0].hash, hash[:]) {
			_, err = tx.Exec(ctx, `UPDATE articles SET last_seen_at=$2 WHERE id=$1`, matches[0].id, at)
			counts.Unchanged++
		} else {
			_, err = tx.Exec(ctx, `UPDATE articles SET source_entry_id=$2,original_url=$3,title=$4,summary=$5,author=$6,original_language=$7,published_at=$8,source_updated_at=$9,last_seen_at=$10,content_hash=$11,content_version=content_version+1,evidence_status='not_checked',publication_status='withheld',withheld_reason='evidence_policy_pending' WHERE id=$1`, matches[0].id, item.ExternalID, item.URL, item.Title, item.Summary, item.Author, item.Language, item.Published, item.Updated, at, hash[:])
			counts.Updated++
		}
		if err != nil {
			return Counts{}, errors.New("candidate persistence failed")
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO collection_runs(source_id,started_at,status,fetched,rejected,duplicates,inserted,updated,unchanged) VALUES($1,$2,'completed',$3,$4,$5,$6,$7,$8)`, sourceID, at, len(items)+rejected+duplicates, counts.Rejected, duplicates, counts.Inserted, counts.Updated, counts.Unchanged)
	if err != nil {
		return Counts{}, errors.New("collection outcome could not be saved")
	}
	if err := tx.Commit(ctx); err != nil {
		return Counts{}, errors.New("collection transaction could not commit")
	}
	return counts, nil
}

func (s Store) RecordFailure(ctx context.Context, sourceID string, at time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO collection_runs(source_id,started_at,status,failure_code) VALUES($1,$2,'failed','fetch_failed')`, sourceID, at)
	if err != nil {
		return errors.New("collection failure could not be recorded")
	}
	return nil
}

// ListPublished intentionally excludes technically valid but unverified candidates.
func (s Store) ListPublished(ctx context.Context, limit int, before int64) ([]Article, error) {
	rows, err := s.Pool.Query(ctx, `SELECT a.id,a.source_entry_id,a.original_url,a.title,a.summary,a.author,a.original_language,a.published_at,a.source_updated_at,a.source_id,s.name,a.collected_at,a.language_evidence,a.technical_validation,a.evidence_status
	FROM articles a JOIN sources s ON s.id=a.source_id
	WHERE a.publication_status='published' AND a.evidence_status='passed' AND ($2::bigint=0 OR a.id<$2)
	ORDER BY a.id DESC LIMIT $1`, limit, before)
	if err != nil {
		return nil, errors.New("articles unavailable")
	}
	defer rows.Close()
	items := make([]Article, 0)
	for rows.Next() {
		var item Article
		if err := rows.Scan(&item.ID, &item.ExternalID, &item.URL, &item.Title, &item.Summary, &item.Author, &item.Language, &item.Published, &item.Updated, &item.SourceID, &item.SourceName, &item.CollectedAt, &item.LanguageEvidence, &item.Validation, &item.EvidenceStatus); err != nil {
			return nil, errors.New("articles unavailable")
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		return nil, errors.New("articles unavailable")
	}
	return items, nil
}
