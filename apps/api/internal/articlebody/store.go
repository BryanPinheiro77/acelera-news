package articlebody

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// MaxAttempts bounds tries per story version and language; a try without
	// an outcome (a stopped worker) counts too.
	MaxAttempts = 3
	// RetryAfter spaces tries so a briefly unreadable page or provider outage
	// does not use every attempt in one round.
	RetryAfter   = 30 * time.Minute
	queryTimeout = 5 * time.Second
)

var (
	ErrUnavailable = errors.New("article body storage unavailable")
	// ErrConflict means the story changed or left publication before the body
	// was saved; the body is discarded.
	ErrConflict = errors.New("article changed before its body was saved")
)

// Candidate is a published news story missing at least one body. Evidence is
// the registry pages its confirming check cited as support; it is empty for
// stories published from a primary source or credited to their outlet.
type Candidate struct {
	ArticleID      int64
	ContentVersion int
	ContentHash    []byte
	SourceID       string
	// Language is the story's original language: its own-language body is
	// translated from another body rather than written from the page.
	Language string
	Title    string
	Summary  string
	URL      string
	Evidence []string
	Missing  []string
}

type Source struct {
	URL  string `json:"url"`
	Role string `json:"role"`
}

// Body is a stored body for one story version and language.
type Body struct {
	Paragraphs []string
	Sources    []Source
}

type Store struct{ Pool *pgxpool.Pool }

// Bodies follow the story's current publication: confirmed stories offer the
// registry pages their check cited as support (pages retrieved but not cited
// may be about something else); primary-source and outlet-credited stories
// have none. Only stories classified as news, or not yet classified (RSS
// sources are news outlets), qualify: papers and advisories keep their own
// reading. A deferred try (a budget refusal before sending), a rejection
// under the former 12-word copy guard (migration 032) and an unreadable page
// before publisher redirects were followed (migration 033) space retries but
// do not count toward MaxAttempts.
const selectCandidates = `
SELECT * FROM (
  SELECT a.id, a.content_version, a.content_hash, a.source_id, a.original_language, a.title,
    COALESCE(a.display_summary, a.summary), a.original_url,
    CASE WHEN COALESCE(a.withheld_reason, '') IN ('primary_source', 'source_attributed') THEN '{}'::text[]
      ELSE COALESCE((SELECT array_agg(e->>'url' ORDER BY ord)
        FROM verification_results vr, jsonb_array_elements(vr.references_manifest->'evidence') WITH ORDINALITY AS x(e, ord)
        WHERE vr.attempt_id = a.last_verification_attempt_id AND e->'provenance'->>'project' = 'web'
          AND EXISTS (SELECT 1 FROM jsonb_array_elements(vr.references_manifest->'assessments') s,
              jsonb_array_elements(s->'citations') cite
            WHERE cite->>'evidence_id' = e->>'id' AND cite->>'relation' = 'supports')), '{}'::text[])
    END,
    ARRAY(SELECT l FROM unnest($3::text[]) WITH ORDINALITY AS langs(l, ord)
      WHERE NOT EXISTS (SELECT 1 FROM article_bodies b
          WHERE b.article_id = a.id AND b.content_version = a.content_version AND b.language = l)
        AND NOT EXISTS (SELECT 1 FROM article_body_attempts t
          WHERE t.article_id = a.id AND t.content_version = a.content_version AND t.language = l
            AND (t.outcome = 'insufficient' OR t.started_at > clock_timestamp() - $4::bigint * interval '1 microsecond'))
        AND (SELECT count(*) FROM article_body_attempts t
          WHERE t.article_id = a.id AND t.content_version = a.content_version AND t.language = l
            AND t.outcome IS DISTINCT FROM 'deferred'
            AND COALESCE(t.reason, '') NOT IN ('copied_text_strict', 'unreadable_before_redirects')) < $5
      ORDER BY ord) AS missing
  FROM articles a
  WHERE a.publication_status = 'published' AND a.evidence_status = 'passed'
    AND a.source_id = ANY($2::text[])
    AND NOT EXISTS (SELECT 1 FROM paper_metadata p WHERE p.article_id = a.id)
    AND NOT EXISTS (SELECT 1 FROM article_discovery d
      WHERE d.article_id = a.id AND d.content_version = a.content_version AND d.content_hash = a.content_hash
        AND d.content_type NOT IN ('news', 'unknown'))
) c
WHERE cardinality(c.missing) > 0
ORDER BY c.id DESC
LIMIT $1`

// Candidates returns up to limit stories, newest first, from news sources.
func (s Store) Candidates(ctx context.Context, limit int, sourceIDs []string) ([]Candidate, error) {
	if s.Pool == nil || limit < 1 || limit > 20 {
		return nil, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := s.Pool.Query(ctx, selectCandidates, limit, sourceIDs, Languages, RetryAfter.Microseconds(), MaxAttempts)
	if err != nil {
		return nil, database.WithContextCause(ctx, ErrUnavailable)
	}
	defer rows.Close()
	var out []Candidate
	for rows.Next() {
		var c Candidate
		if err := rows.Scan(&c.ArticleID, &c.ContentVersion, &c.ContentHash, &c.SourceID, &c.Language, &c.Title, &c.Summary, &c.URL, &c.Evidence, &c.Missing); err != nil {
			return nil, ErrUnavailable
		}
		out = append(out, c)
	}
	if rows.Err() != nil {
		return nil, database.WithContextCause(ctx, ErrUnavailable)
	}
	return out, nil
}

// Begin records a try before any provider call.
func (s Store) Begin(ctx context.Context, c Candidate, language string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	var id int64
	err := s.Pool.QueryRow(ctx, `INSERT INTO article_body_attempts(article_id, content_version, language)
		VALUES($1, $2, $3) RETURNING id`, c.ArticleID, c.ContentVersion, language).Scan(&id)
	if err != nil {
		return 0, database.WithContextCause(ctx, ErrUnavailable)
	}
	return id, nil
}

// Finish records a try that produced no body. It ignores the caller's
// cancellation so a stopping worker still records why.
func (s Store) Finish(ctx context.Context, attempt int64, outcome, reason string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), queryTimeout)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `UPDATE article_body_attempts SET outcome = $2, reason = NULLIF($3, ''), finished_at = clock_timestamp()
		WHERE id = $1 AND outcome IS NULL`, attempt, outcome, reason)
	if err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	return nil
}

// Save stores a body only while the story is still published with the same
// content it was written from.
func (s Store) Save(ctx context.Context, attempt int64, c Candidate, language string, paragraphs []string, sources []Source, model string) error {
	encoded, err := json.Marshal(sources)
	if err != nil {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var current bool
	err = tx.QueryRow(ctx, `SELECT publication_status = 'published' AND evidence_status = 'passed'
			AND content_version = $2 AND content_hash = $3
		FROM articles WHERE id = $1 FOR SHARE`, c.ArticleID, c.ContentVersion, c.ContentHash).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !current) {
		return ErrConflict
	}
	if err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	_, err = tx.Exec(ctx, `INSERT INTO article_bodies(article_id, content_version, content_hash, language, paragraphs, sources, prompt_version, model, attempt_id)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		c.ArticleID, c.ContentVersion, c.ContentHash, language, paragraphs, encoded, PromptVersion, model, attempt)
	if err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	tag, err := tx.Exec(ctx, `UPDATE article_body_attempts SET outcome = 'written', finished_at = clock_timestamp()
		WHERE id = $1 AND outcome IS NULL`, attempt)
	if err != nil || tag.RowsAffected() != 1 {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	if err := tx.Commit(ctx); err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	return nil
}

// Read returns the stored body for an exact story version, or nil.
func (s Store) Read(ctx context.Context, articleID int64, version int, language string) (*Body, error) {
	if s.Pool == nil {
		return nil, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	var body Body
	var encoded []byte
	err := s.Pool.QueryRow(ctx, `SELECT paragraphs, sources FROM article_bodies
		WHERE article_id = $1 AND content_version = $2 AND language = $3`, articleID, version, language).Scan(&body.Paragraphs, &encoded)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, database.WithContextCause(ctx, ErrUnavailable)
	}
	if err := json.Unmarshal(encoded, &body.Sources); err != nil || len(body.Sources) == 0 {
		return nil, ErrUnavailable
	}
	return &body, nil
}
