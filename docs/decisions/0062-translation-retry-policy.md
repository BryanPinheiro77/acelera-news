# 0062 — Retrying failed translations

- Status: Accepted and implemented.
- Date: 2026-12-23
- Amends: "no automatic generation retries" in [ADR 0025](0025-translation-job-consumption.md), which left retryable cases to a later policy.

## Context and constraints

Queued translations ran once. On 2026-12-23 production held 70 failed
title/summary translations: 67 `budget_denied` (the daily limit refused the
call before anything was sent, mostly on 2026-12-22 under the former
2,000-call limit) and 3 `invalid_output`. Readers saw those stories only in
their original language, for example Meta announcements in English in the
Portuguese feed. Translation history is append-only, and a call that may have
been sent (`uncertain_execution`) must never be repeated automatically.

## Options

| Option | Tradeoff |
| --- | --- |
| Retry only budget denials | Free and safe; outputs the model rejected stay failed. |
| Budget denials plus a bounded number of charged failures | Recovers almost everything; each extra charged try can cost a call. |
| One-off reset of today's failures | Fixes today only; the next exhausted day repeats the problem. |

## Decision

Bryan chose the second option on 2026-12-23. The queue claims a translation
again, under a new attempt, when its current attempt failed and at least
`RetryAfter` (one hour) has passed since that result:

- `budget_denied`: retried, at most `MaxBudgetRetries` (48) times.
- `invalid_output` and `provider_failure`: at most `MaxChargedFailures` (3)
  such attempts in total.
- `uncertain_execution`, an attempt still without a result, `unavailable`,
  `stale` and `canceled` never retry.

The rule lives in `translationstorage/retry.go` and is enforced in the queue
selection, the lease claim and attempt creation under a lease. History stays
append-only: every retry is a new attempt, and the current pointer moves to
it. Provider budget limits, leases and ledger checks are unchanged.

## Consequences

- The 67 budget denials and 3 invalid outputs in production are retried after
  deployment, within the daily limits.
- While the daily budget is exhausted, each retryable translation is denied
  again at most once an hour, at no provider cost; a denial still stops the
  consumption pass, as before.
- A charged failure can cost up to two more calls per translation.
- Retries join the queue in their original enqueue order, so older failures
  are tried before newer jobs once their hour has passed.
