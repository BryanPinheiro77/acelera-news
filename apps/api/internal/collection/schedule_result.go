package collection

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func (s *Schedule) complete(ctx context.Context, claim reservation, response feedResponse) error {
	return s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var expiry time.Time
		var failures int
		err := tx.QueryRow(ctx, `SELECT lease_expires_at, consecutive_failures
			FROM collection_schedule WHERE source_id=$1 AND owner_token=$2 AND feed_url=$3 FOR UPDATE`,
			claim.source.ID, claim.owner, claim.source.FeedURL).Scan(&expiry, &failures)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrScheduleLeaseLost
		}
		if err != nil {
			return ErrScheduleUnavailable
		}
		var currentURL string
		if err := tx.QueryRow(ctx, `SELECT feed_url FROM sources WHERE id=$1 FOR SHARE`, claim.source.ID).Scan(&currentURL); err != nil {
			return ErrScheduleUnavailable
		}
		current, err := s.find(claim.source.ID)
		if err != nil || currentURL != claim.source.FeedURL || current.FeedURL != claim.source.FeedURL {
			return ErrScheduleLeaseLost
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return ErrScheduleUnavailable
		}
		if !expiry.After(now) {
			return ErrScheduleLeaseLost
		}
		if response.failure != "" {
			claim.source.MinCollectionInterval = max(claim.source.MinCollectionInterval, current.MinCollectionInterval)
			return recordScheduledFailure(ctx, tx, claim, now, response.failure, response.transient, response.retryAfter, failures, false)
		}
		var counts articles.Counts
		if response.notModified {
			_, err = tx.Exec(ctx, `INSERT INTO collection_runs(source_id,started_at,status) VALUES($1,$2,'completed')`,
				claim.source.ID, claim.started)
		} else {
			counts, err = articles.SaveInTransaction(ctx, tx, claim.source.ID, response.Items, claim.started, response.FetchedAt, response.Rejected, response.Duplicates)
		}
		if err != nil {
			return ErrScheduleUnavailable
		}
		tag, err := tx.Exec(ctx, `UPDATE collection_schedule SET
			owner_token=NULL,lease_expires_at=NULL,next_due_at=clock_timestamp()+$3::bigint*interval '1 microsecond',
			last_success_at=clock_timestamp(),last_changed_at=CASE WHEN $4 THEN clock_timestamp() ELSE last_changed_at END,
			consecutive_failures=0,last_failure=NULL,etag=$5,last_modified=$6
			WHERE source_id=$1 AND owner_token=$2 AND lease_expires_at>clock_timestamp()`,
			claim.source.ID, claim.owner, sourceInterval(current).Microseconds(), counts.Inserted+counts.Updated > 0,
			response.validators.etag, response.validators.lastModified)
		if err != nil {
			return ErrScheduleUnavailable
		}
		if tag.RowsAffected() != 1 {
			return ErrScheduleLeaseLost
		}
		return nil
	})
}

func recordScheduledFailure(ctx context.Context, tx pgx.Tx, claim reservation, now time.Time,
	failure string, transient bool, retryAfter string, failures int, expired bool) error {
	delay := sourceInterval(claim.source)
	failures = min(failures+1, 3)
	if transient {
		delay = max(delay, collectionInterval<<uint(failures-1))
	}
	due := now.Add(delay)
	if suggested := retryDate(retryAfter, now); suggested.After(due) {
		due = suggested
	}
	if _, err := tx.Exec(ctx, `INSERT INTO collection_runs(source_id,started_at,status,failure_code)
		VALUES($1,$2,'failed',$3)`, claim.source.ID, claim.started, failure); err != nil {
		return ErrScheduleUnavailable
	}
	tag, err := tx.Exec(ctx, `UPDATE collection_schedule SET owner_token=NULL,lease_expires_at=NULL,
		next_due_at=$3,consecutive_failures=$4,last_failure=$5
		WHERE source_id=$1 AND owner_token=$2 AND ($6=(lease_expires_at<=clock_timestamp()))`,
		claim.source.ID, claim.owner, due, failures, failure, expired)
	if err != nil {
		return ErrScheduleUnavailable
	}
	if tag.RowsAffected() != 1 {
		return ErrScheduleLeaseLost
	}
	return nil
}

type SourceHealth struct {
	LastAttempt, LastSuccess, LastChanged *time.Time
	NextDue                               time.Time
	ConsecutiveFailures                   int
	LastFailure                           string
}

// Health returns stored observations without starting or recovering work.
func (s *Schedule) Health(ctx context.Context, sourceID string) (SourceHealth, bool, error) {
	if s == nil || s.pool == nil {
		return SourceHealth{}, false, ErrScheduleUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, scheduleDBTimeout)
	defer cancel()
	var health SourceHealth
	err := s.pool.QueryRow(ctx, `SELECT last_attempt_at,last_success_at,last_changed_at,next_due_at,consecutive_failures,COALESCE(last_failure,'')
		FROM collection_schedule WHERE source_id=$1`, sourceID).
		Scan(&health.LastAttempt, &health.LastSuccess, &health.LastChanged, &health.NextDue, &health.ConsecutiveFailures, &health.LastFailure)
	if errors.Is(err, pgx.ErrNoRows) {
		return SourceHealth{}, false, nil
	}
	if err != nil {
		return SourceHealth{}, false, database.WithContextCause(ctx, ErrScheduleUnavailable)
	}
	return health, true, nil
}
