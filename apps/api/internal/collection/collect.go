package collection

import (
	"context"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/pipelinelog"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

type Repository interface {
	AdmitSource(context.Context, sources.Source) error
	Save(context.Context, string, []articles.Candidate, time.Time, int, int) (articles.Counts, error)
	RecordFailure(context.Context, string, time.Time) error
}

type Report struct {
	Source         string           `json:"source"`
	Accepted       int              `json:"accepted_metadata"`
	Rejected       int              `json:"rejected"`
	Duplicates     int              `json:"duplicates_in_feed"`
	Filtered       int              `json:"filtered_by_source"`
	DryRun         bool             `json:"dry_run"`
	Published      int              `json:"published"`
	WithheldReason string           `json:"withheld_reason"`
	Counts         *articles.Counts `json:"persistence,omitempty"`
}

func Collect(ctx context.Context, source sources.Source, fetcher Fetcher, repository Repository) (_ Report, resultErr error) {
	started := time.Now()
	defer func() {
		outcome := pipelinelog.ErrorOutcome(resultErr)
		if resultErr != nil && ctx.Err() != nil {
			outcome = pipelinelog.ErrorOutcome(ctx.Err())
		}
		pipelinelog.Record(ctx, "collection", outcome, started)
	}()
	if repository != nil {
		if err := repository.AdmitSource(ctx, source); err != nil {
			return Report{}, err
		}
	}
	batch, err := fetcher.Fetch(ctx, source)
	if err != nil {
		if repository != nil {
			// Record the controlled failure even if the request context expired.
			recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			if recordErr := repository.RecordFailure(recordCtx, source.ID, started.UTC()); recordErr != nil {
				return Report{}, recordErr
			}
		}
		return Report{}, err
	}
	report := Report{Source: source.ID, Accepted: len(batch.Items), Rejected: batch.Rejected, Duplicates: batch.Duplicates, Filtered: batch.Filtered, DryRun: repository == nil, WithheldReason: "evidence_policy_pending"}
	if repository != nil {
		counts, err := repository.Save(ctx, source.ID, batch.Items, batch.FetchedAt, batch.Rejected, batch.Duplicates)
		if err != nil {
			return Report{}, err
		}
		report.Counts = &counts
	}
	return report, nil
}
