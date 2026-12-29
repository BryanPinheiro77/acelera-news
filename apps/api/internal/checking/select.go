// Package checking selects withheld candidates and runs bounded verification
// rounds for the runtime worker (ADR 0031, ADR 0036). It never activates the
// provider or publication: those keep their own code gates.
package checking

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// Accepted cadence (ADR 0037, raised by ADR 0055 and ADR 0057): newest
	// first, collected in the last 7 days, at most 6 articles per 5-minute
	// round, and at most 2
	// retries after the first attempt. Six checks of at most five provider
	// calls each fit the 32-call run allowance (providerbudget.PerRun).
	// MaxPerRound is the hard selection bound.
	PerRound         = 6
	MaxPerRound      = 8
	CandidateWindow  = 7 * 24 * time.Hour
	MaxAttempts      = 3
	selectionTimeout = 5 * time.Second
)

var ErrUnavailable = errors.New("checking candidates unavailable")

type Candidate struct {
	ArticleID      int64
	ContentVersion int
}

// Terminal outcomes are not retried until the content changes: a withheld
// assessment. Invalid model output is retried like a transient failure,
// because qualification showed it varies between calls. An eligible result that was never applied
// (for example, evidence expired first) is retried like a transient failure;
// one that was applied left the article published. A partial result (ADR 0042,
// verified_summary set) is likewise retried until its apply event exists.
// Transient failures and
// attempts without any result count toward MaxAttempts; a budget refusal
// stops the round and says nothing about the article, so it does not count. Ordering uses the
// earlier of publication and collection time, so a future feed date cannot
// jump the queue.
const selectCandidates = `
SELECT a.id, a.content_version
FROM articles a
WHERE a.publication_status = 'withheld'
  AND a.collected_at >= clock_timestamp() - $2::bigint * interval '1 microsecond'
  AND a.source_id = ANY($4::text[])
  AND NOT EXISTS (
    SELECT 1 FROM verification_attempts va
    JOIN verification_results vr ON vr.attempt_id = va.id
    WHERE va.article_id = a.id AND va.content_version = a.content_version
      AND vr.policy_outcome = 'withheld'
      AND (vr.verified_summary IS NULL
           OR EXISTS (SELECT 1 FROM publication_events pe WHERE pe.action_key = 'apply:' || va.id)))
  AND (SELECT count(*) FROM verification_attempts va
       LEFT JOIN verification_results vr ON vr.attempt_id = va.id
       WHERE va.article_id = a.id AND va.content_version = a.content_version
         AND (vr.reason IS NULL OR vr.reason <> 'budget_exhausted')) < $3
ORDER BY COALESCE(LEAST(a.published_at, a.collected_at), a.collected_at) DESC, a.id DESC
LIMIT $1`

// SelectCandidates returns at most limit articles to check this round. The
// worker's stage lock guarantees no other owner is checking concurrently, so
// an attempt without a result belongs to a stopped owner and may be retried.
func SelectCandidates(ctx context.Context, pool *pgxpool.Pool, limit int) ([]Candidate, error) {
	if pool == nil || limit < 1 || limit > MaxPerRound {
		return nil, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, selectionTimeout)
	defer cancel()
	rows, err := pool.Query(ctx, selectCandidates, limit, CandidateWindow.Microseconds(), MaxAttempts, sources.AdmittedIDs())
	if err != nil {
		return nil, database.WithContextCause(ctx, ErrUnavailable)
	}
	defer rows.Close()
	var candidates []Candidate
	for rows.Next() {
		var c Candidate
		if err := rows.Scan(&c.ArticleID, &c.ContentVersion); err != nil {
			return nil, ErrUnavailable
		}
		candidates = append(candidates, c)
	}
	if rows.Err() != nil {
		return nil, database.WithContextCause(ctx, ErrUnavailable)
	}
	return candidates, nil
}
