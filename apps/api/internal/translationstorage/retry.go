package translationstorage

import (
	"fmt"
	"time"
)

// Retry policy for queued translations (Bryan, 2026-12-23; ADR 0025 left
// retryable cases to a later policy). A translation whose current attempt
// failed may be tried again under a new attempt once RetryAfter has passed:
//   - budget_denied: the budget refused the call before anything was sent,
//     so retries cost nothing; at most MaxBudgetRetries.
//   - invalid_output and provider_failure: a call may have been charged, so at
//     most MaxChargedFailures such attempts in total.
//
// uncertain_execution never retries (the send may have happened), and an
// attempt still without a result blocks retries.
const (
	RetryAfter         = time.Hour
	MaxBudgetRetries   = 48
	MaxChargedFailures = 3
)

// retryAfter is RetryAfter; append-only history cannot be backdated, so
// synthetic tests shorten the interval instead.
var retryAfter = RetryAfter

// retryableSQL returns a boolean SQL expression over the translations row
// aliased alias. The values interpolated are package constants, not input.
func retryableSQL(alias string) string {
	return fmt.Sprintf(`(%[1]s.current_attempt_id IS NOT NULL
	AND EXISTS (SELECT 1 FROM translation_results r WHERE r.attempt_id=%[1]s.current_attempt_id
		AND r.outcome='failed' AND r.reason IN ('budget_denied','invalid_output','provider_failure')
		AND r.completed_at <= clock_timestamp() - interval '%[2]d milliseconds')
	AND NOT EXISTS (SELECT 1 FROM translation_attempts x LEFT JOIN translation_results y ON y.attempt_id=x.id
		WHERE x.translation_id=%[1]s.id AND (y.attempt_id IS NULL OR y.reason='uncertain_execution'))
	AND (SELECT count(*) FILTER (WHERE y.reason='budget_denied') <= %[3]d
		AND count(*) FILTER (WHERE y.reason IN ('invalid_output','provider_failure')) < %[4]d
		FROM translation_attempts x JOIN translation_results y ON y.attempt_id=x.id WHERE x.translation_id=%[1]s.id))`,
		alias, retryAfter.Milliseconds(), MaxBudgetRetries, MaxChargedFailures)
}
