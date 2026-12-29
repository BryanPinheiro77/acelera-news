# 0008 — Persistent provider limits

- Status: PostgreSQL, cadence, attempt/dollar limits and recovery accepted; implemented offline; paid activation pending
- Date: 2026-12-10

## Context and constraints

Issue #14 is merged. Retrieval and model adapters remain disabled. Before this
increment, their eight-attempt local counter reset with each client and could not
coordinate multiple processes. Issue #3 requires persistent accounting before
activation. This record authorizes neither paid calls nor a publication path.

## Options

1. Keep in-memory counters: simple, but resets and concurrent processes can bypass
   the intended limit. Useful as an additional local guard only.
2. Reserve attempts in PostgreSQL transactions: reuse the existing database and
   retain reservations across restarts, at the cost of a database operation per attempt.
3. Add Redis counters: useful for high-volume coordination, but introduces another
   service and still requires a durable accounting/reconciliation strategy.

## Decision

Bryan accepted Go RSS/Atom collection every 15 minutes and a DeepSeek analysis
round every hour on 2026-12-10. This defines the intended cadence, not provider
activation. Scheduling remains unimplemented; see issue #9.

Bryan accepted PostgreSQL reservations, 32 attempts per run and 512 per day on
2026-12-10. Migration 002 and internal/providerbudget implement durable reservations,
single-use dispatch, cancellation and outcome/usage records. See
[implementation and verification boundaries](../PROVIDER-BUDGET.md).

Accepted limits and conservative offline defaults; paid activation remains separate:

- At most 32 provider attempts per run and 512 across the application per UTC day
  (raised to 2,000 by [ADR 0056](0056-daily-attempt-limit.md)).
- At most 1 unresolved provider attempt across the application at a time.
- Accepted dollar limits: USD 0.25/run, USD 2/day, USD 20/month and USD 5 for the
  first experiment cumulatively. Attempt and currency limits apply together.
- A 15-second request timeout; no automatic retries in the first increment.
- Missing/invalid configuration or unavailable budget storage blocks new attempts.
- These limits cover Search, Fetch, Extract and Assess together, not 32 articles.
- Hourly rounds must respect the remaining shared daily allowance. Twenty-four
  rounds of 32 attempts would require 768 attempts, so the accepted daily limit
  cannot fund every round at its maximum. A round may use fewer calls or stop
  when capacity is exhausted. RSS requests do not consume this provider allowance.

Implemented offline accounting behavior:

- Reserve run/day capacity atomically before dispatch. Each actual retry would
  require a new reservation; no network call occurs inside the database transaction.
- Record an operation ID and the run/day charged at reservation time. Reusing an
  operation ID must not authorize a second dispatch.
- Cancellation before dispatch can release a reservation only when dispatch is
  known not to have started. Once dispatch may have started, failures, timeouts
  and cancellations consume the attempt; missing usage stays unknown.
- Record provider token usage when valid. Keep reservations/outcomes durable
  across restarts. After five minutes, atomically refund only proven-unsent work;
  retire uncertain sends without refund or replay, allowing other jobs to continue.
  Ownership fencing prevents stale reservation dispatch; late results cannot
  authorize success. Remote execution may still overlap after local abandonment.
- Separate provider-reported usage from any future price-based estimate. Attempt
  limits alone cannot guarantee a currency ceiling. Migration 004 implements
  versioned cost reservations and settlement. Tokenizer/price validation is still
  required before a live experiment. See the [accepted policy](../PROVIDER-RECOVERY-PROPOSAL.md).

The implementation uses isolated PostgreSQL
tests for exhaustion, concurrent reservations, idempotency, cancellation and restart
behavior. Semantic model evaluation (#2), verified publication history (#4), and
production orchestration remain separate work.

## Consequences

Reservations prevent concurrent jobs from independently spending the same local
allowance. Conservative handling keeps uncertain costs charged after a crash;
five-minute recovery restores local processing without replaying the same send.
There is no routine manual editorial queue. Operational reconciliation is distinct
from reviewing news. Cost discrepancy halts require operational investigation;
there is no automatic override or budget reset.

## Revisit when

A live experiment is proposed,
provider cost/usage contracts are validated, or concurrency needs increase.
