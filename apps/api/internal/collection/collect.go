package collection

import (
	"context"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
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
	DryRun         bool             `json:"dry_run"`
	Published      int              `json:"published"`
	WithheldReason string           `json:"withheld_reason"`
	Counts         *articles.Counts `json:"persistence,omitempty"`
}

func Collect(ctx context.Context, source sources.Source, fetcher Fetcher, repository Repository) (Report, error) {
	started := time.Now().UTC()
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
			if recordErr := repository.RecordFailure(recordCtx, source.ID, started); recordErr != nil {
				return Report{}, recordErr
			}
		}
		return Report{}, err
	}
	report := Report{Source: source.ID, Accepted: len(batch.Items), Rejected: batch.Rejected, Duplicates: batch.Duplicates, DryRun: repository == nil, WithheldReason: "evidence_policy_pending"}
	if repository != nil {
		counts, err := repository.Save(ctx, source.ID, batch.Items, batch.FetchedAt, batch.Rejected, batch.Duplicates)
		if err != nil {
			return Report{}, err
		}
		report.Counts = &counts
	}
	return report, nil
}
