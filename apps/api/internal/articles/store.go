package articles

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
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
	counts, err := SaveInTransaction(ctx, tx, sourceID, items, at, at, rejected, duplicates)
	if err != nil {
		return Counts{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Counts{}, errors.New("collection transaction could not commit")
	}
	return counts, nil
}

// SaveInTransaction shares candidate and run persistence with scheduled
// collection. The caller owns the transaction and must roll back on error.
func SaveInTransaction(ctx context.Context, tx pgx.Tx, sourceID string, items []Candidate, startedAt, collectedAt time.Time, rejected, duplicates int) (Counts, error) {
	if sourceID == sources.KEVSourceID {
		return Counts{}, errors.New("KEV requires a complete catalog transaction")
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('collection:' || $1, 0))`, sourceID); err != nil {
		return Counts{}, errors.New("source lock unavailable")
	}
	counts := Counts{Rejected: rejected}
	for _, item := range items {
		if sourceID == "arxiv" && item.Research == nil {
			return Counts{}, errors.New("missing research candidate")
		}
		if item.Research != nil && (sourceID != "arxiv" || ValidateResearch(*item.Research) != nil || item.ExternalID != item.Research.ID || item.URL != "https://arxiv.org/abs/"+item.Research.ID) {
			return Counts{}, errors.New("invalid research candidate")
		}
		body, err := candidateHashBody(item)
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
		if item.Research != nil && len(matches) == 1 {
			var previousVersion int
			var previousGenerated time.Time
			err := tx.QueryRow(ctx, `SELECT arxiv_version,(metadata->>'feed_generated_at')::timestamptz FROM paper_metadata WHERE article_id=$1`, matches[0].id).Scan(&previousVersion, &previousGenerated)
			if err != nil {
				return Counts{}, errors.New("research identity unavailable")
			}
			if previousVersion == item.Research.Version && previousGenerated.Equal(item.Research.FeedGeneratedAt) && !bytes.Equal(matches[0].hash, hash[:]) {
				counts.Rejected++
				continue
			}
			if previousVersion > item.Research.Version || (previousVersion == item.Research.Version && previousGenerated.After(item.Research.FeedGeneratedAt)) {
				counts.Unchanged++
				continue
			}
		}
		var articleID int64
		if len(matches) == 0 {
			err = tx.QueryRow(ctx, `INSERT INTO articles(source_id,source_entry_id,original_url,title,summary,author,original_language,published_at,source_updated_at,collected_at,last_seen_at,content_hash)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10,$11) RETURNING id`, sourceID, item.ExternalID, item.URL, item.Title, item.Summary, item.Author, item.Language, item.Published, item.Updated, collectedAt, hash[:]).Scan(&articleID)
			counts.Inserted++
		} else if bytes.Equal(matches[0].hash, hash[:]) {
			articleID = matches[0].id
			_, err = tx.Exec(ctx, `UPDATE articles SET last_seen_at=$2 WHERE id=$1`, matches[0].id, collectedAt)
			counts.Unchanged++
		} else {
			articleID = matches[0].id
			_, err = tx.Exec(ctx, `UPDATE articles SET source_entry_id=$2,original_url=$3,title=$4,summary=$5,author=$6,original_language=$7,published_at=$8,source_updated_at=$9,last_seen_at=$10,content_hash=$11,content_version=content_version+1,evidence_status='not_checked',publication_status='withheld',withheld_reason='evidence_policy_pending' WHERE id=$1`, matches[0].id, item.ExternalID, item.URL, item.Title, item.Summary, item.Author, item.Language, item.Published, item.Updated, collectedAt, hash[:])
			counts.Updated++
		}
		if err != nil {
			return Counts{}, errors.New("candidate persistence failed")
		}
		// A new or changed story starts with its source's content type and
		// default topics; verification refines news for this exact version.
		// Papers from a paper-only source (SBC proceedings) carry their
		// language in the record's metadata.
		if item.Research == nil && (len(matches) == 0 || !bytes.Equal(matches[0].hash, hash[:])) {
			contentType, languageEvidence := defaultClassification(sourceID)
			_, err = tx.Exec(ctx, `INSERT INTO article_discovery(article_id,content_version,content_hash,content_type,topics)
			SELECT id,content_version,content_hash,$3,$2::text[] FROM articles WHERE id=$1
			ON CONFLICT(article_id) DO UPDATE SET content_version=EXCLUDED.content_version,content_hash=EXCLUDED.content_hash,content_type=EXCLUDED.content_type,topics=EXCLUDED.topics`,
				articleID, defaultTopics(sourceID), contentType)
			if err != nil {
				return Counts{}, errors.New("candidate classification failed")
			}
			if _, err := tx.Exec(ctx, `UPDATE articles SET language_evidence=$2 WHERE id=$1`, articleID, languageEvidence); err != nil {
				return Counts{}, errors.New("candidate language evidence unavailable")
			}
		}
		if item.Research != nil {
			languageEvidence := "unknown"
			if item.Language != "und" {
				languageEvidence = "arxiv_function_words_v1"
			}
			if _, err := tx.Exec(ctx, `UPDATE articles SET language_evidence=$2 WHERE id=$1`, articleID, languageEvidence); err != nil {
				return Counts{}, errors.New("research language evidence unavailable")
			}
			payload, err := json.Marshal(item.Research)
			if err != nil {
				return Counts{}, errors.New("research metadata unavailable")
			}
			_, err = tx.Exec(ctx, `INSERT INTO paper_metadata(article_id,arxiv_id,arxiv_version,content_version,content_hash,metadata)
			SELECT id,$2,$3,content_version,content_hash,$4::jsonb FROM articles WHERE id=$1
			ON CONFLICT(article_id) DO UPDATE SET arxiv_version=EXCLUDED.arxiv_version,content_version=EXCLUDED.content_version,content_hash=EXCLUDED.content_hash,metadata=EXCLUDED.metadata`, articleID, item.Research.ID, item.Research.Version, string(payload))
			if err != nil {
				return Counts{}, errors.New("research persistence failed")
			}
			_, err = tx.Exec(ctx, `INSERT INTO article_discovery(article_id,content_version,content_hash,content_type,topics)
			SELECT id,content_version,content_hash,'paper',$2::text[] FROM articles WHERE id=$1
			ON CONFLICT(article_id) DO UPDATE SET content_version=EXCLUDED.content_version,content_hash=EXCLUDED.content_hash,content_type=EXCLUDED.content_type,topics=EXCLUDED.topics`, articleID, researchTopics(*item.Research))
			if err != nil {
				return Counts{}, errors.New("research classification failed")
			}
		}
	}
	_, err := tx.Exec(ctx, `INSERT INTO collection_runs(source_id,started_at,status,fetched,rejected,duplicates,inserted,updated,unchanged) VALUES($1,$2,'completed',$3,$4,$5,$6,$7,$8)`, sourceID, startedAt, len(items)+rejected+duplicates, counts.Rejected, duplicates, counts.Inserted, counts.Updated, counts.Unchanged)
	if err != nil {
		return Counts{}, errors.New("collection outcome could not be saved")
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

// confirmation labels a published news story from its publication reason.
func confirmation(sourceID, reason string) string {
	switch {
	case sources.IsPrimary(sourceID):
		return ""
	case reason == "source_attributed" && sources.IsOfficial(sourceID):
		// The company's own page is the only source (ADR 0059).
		return "official"
	case reason == "source_attributed":
		return "reported"
	default:
		return "confirmed"
	}
}

// ListPublished intentionally excludes technically valid but unverified candidates.
func (s Store) ListPublished(ctx context.Context, limit int, before int64) ([]Article, error) {
	rows, err := s.Pool.Query(ctx, `WITH boundary AS (SELECT `+feedAt+` AS at FROM articles a `+feedAtJoins+` WHERE a.id=$2)
	SELECT a.id,a.source_entry_id,a.original_url,a.title,a.display_summary,a.author,a.original_language,a.published_at,a.source_updated_at,a.source_id,s.name,a.collected_at,a.language_evidence,a.technical_validation,a.evidence_status,a.display_summary<>a.summary,a.withheld_reason,`+feedAt+` AS feed_at
	FROM articles a JOIN sources s ON s.id=a.source_id
	`+feedAtJoins+`
	WHERE a.publication_status='published' AND a.evidence_status='passed' AND ($2::bigint=0 OR (`+feedAt+`,a.id)<((SELECT at FROM boundary),$2))
	ORDER BY feed_at DESC, a.id DESC LIMIT $1`, limit, before)
	if err != nil {
		return nil, errors.New("articles unavailable")
	}
	defer rows.Close()
	items := make([]Article, 0)
	for rows.Next() {
		var item Article
		var reason string
		if err := rows.Scan(&item.ID, &item.ExternalID, &item.URL, &item.Title, &item.Summary, &item.Author, &item.Language, &item.Published, &item.Updated, &item.SourceID, &item.SourceName, &item.CollectedAt, &item.LanguageEvidence, &item.Validation, &item.EvidenceStatus, &item.PartialSummary, &reason, &item.FeedAt); err != nil {
			return nil, errors.New("articles unavailable")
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

// defaultTopics are the admitted source's catalog topics, or none.
func defaultClassification(sourceID string) (ContentType, string) {
	if source, err := sources.Find(sourceID); err == nil && source.ContentType == string(ContentPaper) {
		return ContentPaper, "record_metadata"
	}
	return ContentNews, "source_default"
}

func defaultTopics(sourceID string) []string {
	source, err := sources.Find(sourceID)
	if err != nil {
		return []string{}
	}
	topics := []string{}
	for _, topic := range source.DefaultTopics {
		if knownTopic(Topic(topic)) {
			topics = append(topics, topic)
		}
	}
	return topics
}
