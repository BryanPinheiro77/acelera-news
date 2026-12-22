package primarysources

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/publication"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sbc"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DailyProceedingsLimit caps SBC papers published per UTC day, so an
	// edition's proceedings arrive over days (Bryan, 2026-12-22).
	DailyProceedingsLimit = 20
	// ProceedingsWindow bounds how old a paper may be, so activation does not
	// publish years of proceedings.
	ProceedingsWindow = 180 * 24 * time.Hour
)

// Proceedings harvests SBC OpenLib events and publishes up to the day's
// remaining allowance, newest first and one event at a time (ADR 0052).
type Proceedings struct {
	Pool    *pgxpool.Pool
	Events  []string
	Fetch   func(ctx context.Context, sourceID string, since time.Time) (sbc.Batch, error)
	Publish Publisher
}

func NewProceedings(pool *pgxpool.Pool, events []string, publish Publisher) Proceedings {
	return Proceedings{Pool: pool, Events: events, Fetch: sbc.NewProduction().Fetch, Publish: publish}
}

// Run collects every event even when one fails; it reports the first failure
// after publishing what was collected.
func (p Proceedings) Run(ctx context.Context) (Result, error) {
	store := articles.Store{Pool: p.Pool}
	since := time.Now().UTC().Add(-ProceedingsWindow)
	var result Result
	var failed error
	for _, id := range p.Events {
		source, err := sources.Find(id)
		if err != nil || !sources.IsSBC(id) {
			return result, errors.New("not an SBC OpenLib source")
		}
		if err := store.AdmitSource(ctx, source); err != nil {
			return result, err
		}
		batch, err := p.Fetch(ctx, id, since)
		if err == nil {
			var counts articles.Counts
			counts, err = store.Save(ctx, id, batch.Items, batch.FetchedAt, batch.Rejected, batch.Duplicates)
			result.Collected += counts.Inserted + counts.Updated
		} else if ctx.Err() == nil {
			err = errors.Join(err, store.RecordFailure(ctx, id, time.Now().UTC()))
		}
		if err != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			failed = errors.Join(failed, err)
		}
	}
	var published int
	if err := p.Pool.QueryRow(ctx, `SELECT count(*) FROM publication_events e JOIN articles a ON a.id=e.article_id
		WHERE a.source_id=ANY($1) AND e.reason='primary_source' AND e.action_key LIKE 'primary:%'
		AND e.occurred_at >= date_trunc('day', clock_timestamp() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`,
		sources.SBCIDs()).Scan(&published); err != nil {
		return result, errors.New("proceedings allowance unavailable")
	}
	remaining := DailyProceedingsLimit - published
	if remaining <= 0 {
		return result, failed
	}
	rows, err := p.Pool.Query(ctx, `SELECT a.id,a.content_version,a.content_hash,a.source_id FROM articles a
		WHERE a.source_id=ANY($1) AND a.publication_status='withheld' AND a.evidence_status='not_checked'
		AND a.published_at >= $2 ORDER BY a.published_at DESC, a.id DESC`, p.Events, since)
	if err != nil {
		return result, errors.New("proceedings candidates unavailable")
	}
	var all []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.version, &c.hash, &c.category); err != nil {
			rows.Close()
			return result, errors.New("proceedings candidates unavailable")
		}
		all = append(all, c)
	}
	rows.Close()
	if rows.Err() != nil {
		return result, errors.New("proceedings candidates unavailable")
	}
	for _, c := range balance(all, remaining) {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if _, err := p.Publish(ctx, c.id, c.version, c.hash); err == nil {
			result.Published++
		} else if !errors.Is(err, publication.ErrConflict) {
			return result, err
		}
	}
	return result, failed
}
