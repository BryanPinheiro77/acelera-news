package collection

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/pipelinelog"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	collectionInterval  = 15 * time.Minute
	collectionLease     = 1 * time.Minute
	scheduleDBTimeout   = 5 * time.Second
	maxScheduledSources = 32
)

var (
	ErrScheduleInput       = errors.New("invalid collection schedule input")
	ErrScheduleUnavailable = errors.New("collection schedule unavailable")
	ErrScheduleLeaseLost   = errors.New("scheduled collection lease lost")
)

// Schedule has no runtime caller. Tests invoke only bounded passes.
type Schedule struct {
	pool    *pgxpool.Pool
	fetcher Fetcher
	find    func(string) (sources.Source, error)
}

func NewSchedule(pool *pgxpool.Pool, fetcher Fetcher) *Schedule {
	return &Schedule{pool: pool, fetcher: fetcher, find: sources.Find}
}

type PassResult struct {
	Claimed, Completed, NotModified, Failed, Skipped int
}

type reservation struct {
	source     sources.Source
	owner      string
	started    time.Time
	sendBy     time.Time
	validators feedValidators
}

// RunPass considers each supplied source at most once. It continues after
// recorded feed failures and stops on storage errors or cancellation.
func (s *Schedule) RunPass(ctx context.Context, sourceIDs []string) (PassResult, error) {
	var result PassResult
	if len(sourceIDs) < 1 || len(sourceIDs) > maxScheduledSources {
		return result, ErrScheduleInput
	}
	if s == nil || s.pool == nil || s.find == nil {
		return result, ErrScheduleUnavailable
	}
	seen := make(map[string]bool, len(sourceIDs))
	for _, id := range sourceIDs {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		source, err := s.find(id)
		if err != nil {
			result.Skipped++
			continue
		}
		claim, err := s.claim(ctx, source)
		if err != nil {
			return result, err
		}
		if claim.owner == "" {
			result.Skipped++
			continue
		}
		result.Claimed++
		response, err := s.collectClaimed(ctx, claim)
		if err != nil {
			return result, err
		}
		switch {
		case response.failure != "":
			result.Failed++
		case response.notModified:
			result.NotModified++
		default:
			result.Completed++
		}
		if err := ctx.Err(); err != nil {
			return result, err
		}
	}
	return result, nil
}

func (s *Schedule) collectClaimed(ctx context.Context, claim reservation) (feedResponse, error) {
	started := time.Now()
	fetchCtx, stop := context.WithDeadline(ctx, claim.sendBy)
	var response feedResponse
	if fetchCtx.Err() == nil {
		response, _ = s.fetcher.fetch(fetchCtx, claim.source, claim.validators)
	}
	fetchContextError := fetchCtx.Err()
	stop()
	if ctx.Err() != nil {
		response = feedResponse{failure: "canceled"}
	} else if fetchContextError != nil {
		response = feedResponse{failure: "fetch_failed", transient: true}
	}
	// Recovery remains available even when the feed request was canceled.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), scheduleDBTimeout)
	defer cancel()
	err := s.complete(saveCtx, claim, response)
	outcome := pipelinelog.ErrorOutcome(err)
	if err == nil && response.failure != "" {
		outcome = "failed"
		if fetchContextError != nil {
			outcome = pipelinelog.ErrorOutcome(fetchContextError)
		}
	}
	pipelinelog.Record(ctx, "collection", outcome, started)
	return response, err
}

func (s *Schedule) transaction(ctx context.Context, action func(context.Context, pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, scheduleDBTimeout)
	defer cancel()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return database.WithContextCause(ctx, ErrScheduleUnavailable)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_ = tx.Rollback(cleanup)
	}()
	if err := action(ctx, tx); err != nil {
		if errors.Is(err, ErrScheduleUnavailable) {
			return database.WithContextCause(ctx, err)
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return database.WithContextCause(ctx, ErrScheduleUnavailable)
	}
	return nil
}

func (s *Schedule) claim(ctx context.Context, source sources.Source) (reservation, error) {
	admitCtx, stop := context.WithTimeout(ctx, scheduleDBTimeout)
	defer stop()
	if err := (articles.Store{Pool: s.pool}).AdmitSource(admitCtx, source); err != nil {
		return reservation{}, database.WithContextCause(admitCtx, ErrScheduleUnavailable)
	}
	var claim reservation
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO collection_schedule(source_id,feed_url)
			VALUES($1,$2) ON CONFLICT (source_id) DO NOTHING`, source.ID, source.FeedURL); err != nil {
			return ErrScheduleUnavailable
		}
		var url string
		var owner *string
		var expiry, attempted *time.Time
		var due time.Time
		var failures int
		var validators feedValidators
		err := tx.QueryRow(ctx, `SELECT feed_url,owner_token,lease_expires_at,last_attempt_at,next_due_at,consecutive_failures,etag,last_modified
			FROM collection_schedule WHERE source_id=$1 FOR UPDATE`, source.ID).
			Scan(&url, &owner, &expiry, &attempted, &due, &failures, &validators.etag, &validators.lastModified)
		if err != nil {
			return ErrScheduleUnavailable
		}
		localStart := time.Now()
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return ErrScheduleUnavailable
		}
		if owner != nil {
			if expiry.After(now) {
				return nil
			}
			return recordScheduledFailure(ctx, tx, reservation{source: source, owner: *owner, started: *attempted},
				now, "interrupted", true, "", failures, true)
		}
		if due.After(now) {
			return nil
		}
		// Reset health and validators for a changed configured feed URL.
		if url != source.FeedURL {
			validators = feedValidators{}
		}
		// The local deadline starts before the database clock sample and
		// leaves room for persistence. A worker paused before transport
		// cannot start a request after its local deadline.
		claim = reservation{source: source, owner: rand.Text(), started: now,
			sendBy: localStart.Add(collectionLease - scheduleDBTimeout), validators: validators}
		_, err = tx.Exec(ctx, `UPDATE collection_schedule SET
			last_success_at=CASE WHEN feed_url=$2 THEN last_success_at END,
			last_changed_at=CASE WHEN feed_url=$2 THEN last_changed_at END,
			consecutive_failures=CASE WHEN feed_url=$2 THEN consecutive_failures ELSE 0 END,
			last_failure=CASE WHEN feed_url=$2 THEN last_failure END,
			feed_url=$2, owner_token=$3, lease_expires_at=$4, last_attempt_at=$5, etag=$6, last_modified=$7
			WHERE source_id=$1`, source.ID, source.FeedURL, claim.owner, now.Add(collectionLease), now, validators.etag, validators.lastModified)
		if err != nil {
			return ErrScheduleUnavailable
		}
		return nil
	})
	if err != nil {
		return reservation{}, err
	}
	return claim, nil
}

func sourceInterval(source sources.Source) time.Duration {
	return max(collectionInterval, source.MinCollectionInterval)
}
