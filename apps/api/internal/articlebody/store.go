package articlebody

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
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
	// Kind is KindNews, KindPaper or KindAdvisory. Metadata is the paper's
	// or advisory's stored record (paper_metadata or kev_advisories JSON),
	// empty for news and SBC papers, whose record is the title and summary.
	Kind     string
	Metadata []byte
}

type Source struct {
	URL  string `json:"url"`
	Role string `json:"role"`
}

// Body is a stored body for one story version and language. Sections is
// set for explanations only (see Parts).
type Body struct {
	Kind       string
	Paragraphs []string
	Sections   []int
	Sources    []Source
}

type Store struct{ Pool *pgxpool.Pool }

// missingLanguages lists, in Languages order ($3), the languages a story
// version still needs: no body, no final "insufficient", no try within
// RetryAfter ($4) and fewer than MaxAttempts ($5) counted tries. A deferred
// try (a budget refusal before sending), a rejection under the former 12-word
// copy guard (migration 032) and an unreadable page before publisher
// redirects were followed (migration 033) space retries but do not count.
const missingLanguages = `ARRAY(SELECT l FROM unnest($3::text[]) WITH ORDINALITY AS langs(l, ord)
      WHERE NOT EXISTS (SELECT 1 FROM article_bodies b
          WHERE b.article_id = a.id AND b.content_version = a.content_version AND b.language = l)
        AND NOT EXISTS (SELECT 1 FROM article_body_attempts t
          WHERE t.article_id = a.id AND t.content_version = a.content_version AND t.language = l
            AND (t.outcome = 'insufficient' OR t.started_at > clock_timestamp() - $4::bigint * interval '1 microsecond'))
        AND (SELECT count(*) FROM article_body_attempts t
          WHERE t.article_id = a.id AND t.content_version = a.content_version AND t.language = l
            AND t.outcome IS DISTINCT FROM 'deferred'
            AND COALESCE(t.reason, '') NOT IN ('copied_text_strict', 'unreadable_before_redirects')) < $5
      ORDER BY ord)`

// Bodies follow the story's current publication. News: confirmed stories
// offer the registry pages their check cited as support (pages retrieved but
// not cited may be about something else); primary-source and
// outlet-credited stories have none. Stories from news sources qualify unless
// classified as papers. Explanations (ADR 0064): published papers and KEV
// advisories from primary sources ($6), with their current stored record.
const candidateRows = `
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
    ` + missingLanguages + ` AS missing, 'news' AS kind, ''::text AS metadata
  FROM articles a
  WHERE a.publication_status = 'published' AND a.evidence_status = 'passed'
    AND a.source_id = ANY($2::text[]) AND NOT a.source_id = ANY($6::text[])
    AND NOT EXISTS (SELECT 1 FROM paper_metadata p WHERE p.article_id = a.id)
    AND NOT EXISTS (SELECT 1 FROM article_discovery d
      WHERE d.article_id = a.id AND d.content_version = a.content_version AND d.content_hash = a.content_hash
        AND d.content_type = 'paper')
  UNION ALL
  SELECT a.id, a.content_version, a.content_hash, a.source_id, a.original_language, a.title,
    COALESCE(a.display_summary, a.summary), a.original_url, '{}'::text[],
    ` + missingLanguages + `,
    CASE WHEN k.article_id IS NOT NULL THEN 'advisory' ELSE 'paper' END,
    COALESCE(k.metadata, pm.metadata, '{}'::jsonb)::text
  FROM articles a
  LEFT JOIN paper_metadata pm ON pm.article_id = a.id AND pm.content_version = a.content_version AND pm.content_hash = a.content_hash
  LEFT JOIN kev_advisories k ON k.article_id = a.id AND k.content_version = a.content_version AND k.content_hash = a.content_hash
  WHERE a.publication_status = 'published' AND a.evidence_status = 'passed'
    AND a.source_id = ANY($2::text[]) AND a.source_id = ANY($6::text[])
    AND (pm.article_id IS NOT NULL OR k.article_id IS NOT NULL OR a.source_id LIKE 'sbc-%')
) c
WHERE cardinality(c.missing) > 0`

const selectCandidates = candidateRows + `
ORDER BY c.kind = 'paper', c.id DESC
LIMIT $1`

// selectPending applies the candidate rules to one story ($7) and language
// ($8). The caller passes no retry spacing, so a story between tries still
// counts as pending. A try still running (no outcome, started within $9
// microseconds) counts too, even when it is the last one allowed; an
// abandoned try stops counting after that window.
const selectPending = `SELECT EXISTS (SELECT 1 FROM (` + candidateRows + `) p WHERE p.id = $7 AND $8 = ANY(p.missing) LIMIT $1)
  OR EXISTS (SELECT 1 FROM articles a JOIN article_body_attempts t ON t.article_id = a.id AND t.content_version = a.content_version
    WHERE a.id = $7 AND a.publication_status = 'published' AND t.language = $8 AND t.outcome IS NULL
      AND t.started_at > clock_timestamp() - $9::bigint * interval '1 microsecond'
      AND NOT EXISTS (SELECT 1 FROM article_bodies b
        WHERE b.article_id = a.id AND b.content_version = a.content_version AND b.language = $8))`

// runningWindow bounds how long a try without an outcome counts as running.
const runningWindow = 15 * time.Minute

// Candidates returns up to limit stories, papers and advisories from the
// given sources: stories and advisories first, then papers, each most
// recently collected first, so papers spend what the day leaves. Explanations come from
// those among primary.
func (s Store) Candidates(ctx context.Context, limit int, sourceIDs, primary []string) ([]Candidate, error) {
	if s.Pool == nil || limit < 1 || limit > 20 {
		return nil, ErrUnavailable
	}
	if primary == nil {
		primary = []string{} // NULL would make "= ANY" unknown and drop every row.
	}
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := s.Pool.Query(ctx, selectCandidates, limit, sourceIDs, Languages, RetryAfter.Microseconds(), MaxAttempts, primary)
	if err != nil {
		return nil, database.WithContextCause(ctx, ErrUnavailable)
	}
	defer rows.Close()
	var out []Candidate
	for rows.Next() {
		var c Candidate
		var metadata string
		if err := rows.Scan(&c.ArticleID, &c.ContentVersion, &c.ContentHash, &c.SourceID, &c.Language, &c.Title, &c.Summary, &c.URL, &c.Evidence, &c.Missing, &c.Kind, &metadata); err != nil {
			return nil, ErrUnavailable
		}
		if metadata != "" && metadata != "{}" {
			c.Metadata = []byte(metadata)
		}
		out = append(out, c)
	}
	if rows.Err() != nil {
		return nil, database.WithContextCause(ctx, ErrUnavailable)
	}
	return out, nil
}

// Pending reports whether a body in language is still expected for a story:
// it qualifies under the same rules as Candidates and has tries left. Tries
// spaced by RetryAfter and a try still running count as pending; a final
// "insufficient" or exhausted tries do not. Like Candidates, it says nothing about whether the
// worker is running.
func (s Store) Pending(ctx context.Context, articleID int64, language string, sourceIDs, primary []string) (bool, error) {
	if s.Pool == nil || articleID < 1 || !slices.Contains(Languages, language) {
		return false, ErrUnavailable
	}
	if primary == nil {
		primary = []string{}
	}
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	var pending bool
	if err := s.Pool.QueryRow(ctx, selectPending, 1, sourceIDs, Languages, 0, MaxAttempts, primary, articleID, language, runningWindow.Microseconds()).Scan(&pending); err != nil {
		return false, database.WithContextCause(ctx, ErrUnavailable)
	}
	return pending, nil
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
func (s Store) Save(ctx context.Context, attempt int64, c Candidate, language string, written Response, sources []Source, model string) error {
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
	kind, version := c.Kind, ExplainerVersion
	var sections []int16
	if kind == "" || kind == KindNews {
		kind, version = KindNews, PromptVersion
	} else {
		for _, section := range written.Sections {
			sections = append(sections, int16(section))
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO article_bodies(article_id, content_version, content_hash, language, paragraphs, sources, prompt_version, model, attempt_id, kind, sections)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		c.ArticleID, c.ContentVersion, c.ContentHash, language, written.Paragraphs, encoded, version, model, attempt, kind, sections)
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
	var sections []int16
	err := s.Pool.QueryRow(ctx, `SELECT kind, paragraphs, sections, sources FROM article_bodies
		WHERE article_id = $1 AND content_version = $2 AND language = $3`, articleID, version, language).Scan(&body.Kind, &body.Paragraphs, &sections, &encoded)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, database.WithContextCause(ctx, ErrUnavailable)
	}
	if err := json.Unmarshal(encoded, &body.Sources); err != nil || len(body.Sources) == 0 {
		return nil, ErrUnavailable
	}
	for _, section := range sections {
		body.Sections = append(body.Sections, int(section))
	}
	return &body, nil
}
