// Package primarysources collects and publishes primary-source records:
// arXiv papers and CISA KEV entries (ADR 0047). Their text is the source's own
// statement, so they are published directly with a label instead of being
// checked against other sources.
package primarysources

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/arxiv"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/kev"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/publication"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DailyPaperLimit caps papers published per UTC day (Bryan, 2026-12-15).
	DailyPaperLimit = 150
	// AdvisoryWindow publishes only KEV entries added this recently, so
	// activation does not publish the historical catalog.
	AdvisoryWindow = 14 * 24 * time.Hour
	// candidateAge bounds how far back unpublished records are considered.
	candidateAge = 72 * time.Hour
)

// Publisher publishes one exact article version (publication.Store.PublishPrimary).
type Publisher func(ctx context.Context, articleID int64, version int, hash []byte) (publication.Result, error)

type Result struct {
	Collected, Published int
	NotModified          bool
}

type candidate struct {
	id       int64
	version  int
	hash     []byte
	category string
}

// Papers fetches the arXiv announcement feed, stores it and publishes up to
// the day's remaining allowance, taking papers round-robin across primary
// categories so AI/ML volume does not crowd out security or systems papers.
type Papers struct {
	Pool    *pgxpool.Pool
	Fetch   func(context.Context) (arxiv.Batch, error)
	Publish Publisher
}

func NewPapers(pool *pgxpool.Pool, publish Publisher) Papers {
	return Papers{Pool: pool, Fetch: arxiv.NewProduction().Fetch, Publish: publish}
}

func (p Papers) Run(ctx context.Context) (Result, error) {
	store := articles.Store{Pool: p.Pool}
	source, _ := sources.Find(sources.ArxivSourceID)
	if err := store.AdmitSource(ctx, source); err != nil {
		return Result{}, err
	}
	var result Result
	batch, err := p.Fetch(ctx)
	if err != nil {
		return result, err
	}
	counts, err := store.Save(ctx, sources.ArxivSourceID, batch.Items, batch.FetchedAt, batch.Rejected, batch.Duplicates)
	if err != nil {
		return result, err
	}
	result.Collected = counts.Inserted + counts.Updated
	var published int
	if err := p.Pool.QueryRow(ctx, `SELECT count(*) FROM publication_events e JOIN articles a ON a.id=e.article_id
		WHERE a.source_id=$1 AND e.reason='primary_source' AND e.action_key LIKE 'primary:%'
		AND e.occurred_at >= date_trunc('day', clock_timestamp() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`,
		sources.ArxivSourceID).Scan(&published); err != nil {
		return result, errors.New("paper allowance unavailable")
	}
	remaining := DailyPaperLimit - published
	if remaining <= 0 {
		return result, nil
	}
	rows, err := p.Pool.Query(ctx, `SELECT a.id,a.content_version,a.content_hash,COALESCE(NULLIF(m.metadata->>'primary_category',''),m.metadata->'categories'->>0,'')
		FROM articles a JOIN paper_metadata m ON m.article_id=a.id AND m.content_version=a.content_version AND m.content_hash=a.content_hash
		WHERE a.source_id=$1 AND a.publication_status='withheld' AND a.evidence_status='not_checked' AND a.collected_at > clock_timestamp()-make_interval(secs => $2)
		ORDER BY a.id DESC`, sources.ArxivSourceID, candidateAge.Seconds())
	if err != nil {
		return result, errors.New("paper candidates unavailable")
	}
	var all []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.version, &c.hash, &c.category); err != nil {
			rows.Close()
			return result, errors.New("paper candidates unavailable")
		}
		all = append(all, c)
	}
	rows.Close()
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
	return result, nil
}

// balance picks up to limit candidates, newest first, one category at a time.
func balance(all []candidate, limit int) []candidate {
	byCategory := map[string][]candidate{}
	var order []string
	for _, c := range all {
		if _, ok := byCategory[c.category]; !ok {
			order = append(order, c.category)
		}
		byCategory[c.category] = append(byCategory[c.category], c)
	}
	sort.Strings(order)
	var picked []candidate
	for len(picked) < limit {
		progressed := false
		for _, category := range order {
			if len(picked) == limit {
				break
			}
			if queue := byCategory[category]; len(queue) > 0 {
				picked = append(picked, queue[0])
				byCategory[category] = queue[1:]
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	return picked
}

// Advisories fetches the KEV catalog conditionally, stores it and publishes
// entries added within AdvisoryWindow.
type Advisories struct {
	Pool    *pgxpool.Pool
	Fetch   func(context.Context, articles.KEVState) (kev.Response, error)
	Publish Publisher
}

func NewAdvisories(pool *pgxpool.Pool, publish Publisher) Advisories {
	return Advisories{Pool: pool, Fetch: kev.NewProduction().Fetch, Publish: publish}
}

func (a Advisories) Run(ctx context.Context) (Result, error) {
	store := articles.Store{Pool: a.Pool}
	source, _ := sources.Find(sources.KEVSourceID)
	if err := store.AdmitSource(ctx, source); err != nil {
		return Result{}, err
	}
	var result Result
	state, _, err := store.LoadKEVState(ctx)
	if err != nil {
		return result, err
	}
	response, err := a.Fetch(ctx, state)
	if err != nil {
		return result, err
	}
	if response.NotModified {
		result.NotModified = true
		if err := store.ConfirmKEVNotModified(ctx, state, response.Validators, response.CheckedAt); err != nil {
			return result, err
		}
	} else {
		counts, err := store.SaveKEVCatalog(ctx, response.Catalog, response.Validators, response.CheckedAt)
		if err != nil {
			return result, err
		}
		result.Collected = counts.Inserted + counts.Updated
	}
	rows, err := a.Pool.Query(ctx, `SELECT a.id,a.content_version,a.content_hash FROM articles a
		JOIN kev_advisories k ON k.article_id=a.id AND k.content_version=a.content_version AND k.content_hash=a.content_hash
		WHERE a.source_id=$1 AND k.listed AND a.publication_status='withheld' AND a.evidence_status='not_checked'
		AND (k.metadata->>'dateAdded')::date >= (clock_timestamp() - make_interval(secs => $2))::date
		ORDER BY a.id`, sources.KEVSourceID, AdvisoryWindow.Seconds())
	if err != nil {
		return result, errors.New("advisory candidates unavailable")
	}
	var all []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.version, &c.hash); err != nil {
			rows.Close()
			return result, errors.New("advisory candidates unavailable")
		}
		all = append(all, c)
	}
	rows.Close()
	for _, c := range all {
		if _, err := a.Publish(ctx, c.id, c.version, c.hash); err == nil {
			result.Published++
		} else if !errors.Is(err, publication.ErrConflict) {
			return result, err
		}
	}
	return result, nil
}
