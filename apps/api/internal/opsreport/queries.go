package opsreport

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Use fixed keys and approved fields only. Attempt cohorts use their creation
// time and show the outcome known at the report snapshot, if any.
const stageCounts = `
SELECT
  (SELECT jsonb_build_object(
    'completed_runs', count(*) FILTER (WHERE status='completed'),
    'failed_runs', count(*) FILTER (WHERE status='failed'),
    'fetched_candidates', COALESCE(sum(fetched),0),
    'rejected_candidates', COALESCE(sum(rejected),0))
   FROM collection_runs WHERE started_at >= $1 AND started_at < $2),
  (SELECT jsonb_build_object(
    'captured', count(*),
    'eligible', count(*) FILTER (WHERE r.policy_outcome='eligible'),
    'withheld', count(*) FILTER (WHERE r.policy_outcome='withheld'),
    'failed', count(*) FILTER (WHERE r.policy_outcome='failed'),
    'budget_denied', count(*) FILTER (WHERE r.reason='budget_exhausted'),
    'out_of_scope', count(*) FILTER (WHERE r.reason='out_of_scope'),
    'incomplete', count(*) FILTER (WHERE r.attempt_id IS NULL))
   FROM verification_attempts a LEFT JOIN verification_results r ON r.attempt_id=a.id
   WHERE a.captured_at >= $1 AND a.captured_at < $2),
  (SELECT jsonb_build_object(
    'published', count(*) FILTER (WHERE kind='assessment_applied' AND to_status='published'),
    'withheld', count(*) FILTER (WHERE kind='assessment_applied' AND to_status='withheld'),
    'withdrawn', count(*) FILTER (WHERE kind IN ('withdrawn','assessment_applied') AND to_status='withdrawn'),
    'ignored', count(*) FILTER (WHERE kind IN ('ignored_stale','ignored_superseded')),
    'content_changed', count(*) FILTER (WHERE kind='content_changed'),
    'other_state_changes', count(*) FILTER (WHERE kind='state_changed'))
   FROM publication_events WHERE occurred_at >= $1 AND occurred_at < $2),
  (SELECT jsonb_build_object(
    'intents_recorded', (SELECT count(*) FROM translation_jobs WHERE enqueued_at >= $1 AND enqueued_at < $2),
    'attempts', count(*),
    'ready', count(*) FILTER (WHERE r.outcome='ready'),
    'failed', count(*) FILTER (WHERE r.outcome='failed' AND r.reason<>'uncertain_execution'),
    'uncertain', count(*) FILTER (WHERE r.reason='uncertain_execution'),
    'budget_denied', count(*) FILTER (WHERE r.reason='budget_denied'),
    'canceled', count(*) FILTER (WHERE r.outcome='canceled'),
    'unavailable_or_stale', count(*) FILTER (WHERE r.outcome IN ('unavailable','stale')),
    'incomplete', count(*) FILTER (WHERE r.attempt_id IS NULL))
   FROM translation_attempts a LEFT JOIN translation_results r ON r.attempt_id=a.id
   WHERE a.created_at >= $1 AND a.created_at < $2)`

func providerTotals(ctx context.Context, tx pgx.Tx, from, to time.Time) ([]ProviderTotals, error) {
	rows, err := tx.Query(ctx, `SELECT operation, count(*),
		count(*) FILTER (WHERE state='reserved'), count(*) FILTER (WHERE state='succeeded'),
		count(*) FILTER (WHERE state='failed'), count(*) FILTER (WHERE state='canceled'),
		count(*) FILTER (WHERE state IN ('dispatched','unknown','abandoned_unknown')),
		count(total_tokens), count(*) FILTER (WHERE total_tokens IS NULL),
		count(late_usage), sum(total_tokens)::text, COALESCE(sum(charged_nanos),0)::text
		FROM provider_attempts WHERE created_at >= $1 AND created_at < $2
		GROUP BY operation ORDER BY operation`, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ProviderTotals, error) {
		var value ProviderTotals
		err := row.Scan(&value.Operation, &value.Attempts, &value.Reserved, &value.Succeeded,
			&value.Failed, &value.Canceled, &value.PossiblySent, &value.WithReportedUsage,
			&value.WithoutReportedUsage, &value.WithLateReportedUsage, &value.ReportedTokens, &value.EstimatedUSDNanos)
		return value, err
	})
}
