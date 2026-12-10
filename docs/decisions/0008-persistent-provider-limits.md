# 0008 — Persistent provider limits

- Status: Proposed; requires agreement with Bryan before implementation
- Date: 2026-12-10

## Context and constraints

Issue #14 is merged. Retrieval and model adapters remain disabled. Their local
eight-attempt counter resets when a client is recreated and cannot coordinate
multiple processes. Issue #3 requires persistent accounting before activation.
This proposal authorizes neither paid calls nor a production publication path.

## Options

1. Keep in-memory counters: simple, but resets and concurrent processes can bypass
   the intended limit. Useful as an additional local guard only.
2. Reserve attempts in PostgreSQL transactions: reuse the existing database and
   retain reservations across restarts, at the cost of a database operation per attempt.
3. Add Redis counters: useful for high-volume coordination, but introduces another
   service and still requires a durable accounting/reconciliation strategy.

## Decision

Pending. Recommend PostgreSQL reservations inside the modular Go backend.
No application code or migration implements this proposal yet.

Proposed initial defaults for a future explicitly approved experiment:

- At most 8 provider attempts per run and 32 across the application per UTC day.
- At most 1 unresolved provider attempt across the application at a time.
- A 15-second request timeout; no automatic retries in the first increment.
- Missing/invalid configuration or unavailable budget storage blocks new attempts.
- These limits cover Search, Fetch, Extract and Assess together, not 32 articles.

Proposed accounting behavior:

- Reserve run/day capacity atomically before dispatch. Each actual retry would
  require a new reservation; no network call occurs inside the database transaction.
- Record an operation ID and the run/day charged at reservation time. Reusing an
  operation ID must not authorize a second dispatch.
- Cancellation before dispatch can release a reservation only when dispatch is
  known not to have started. Once dispatch may have started, failures, timeouts
  and cancellations consume the attempt; missing usage stays unknown.
- Record provider token usage when valid. Keep reservations/outcomes durable
  across restarts. An unresolved attempt blocks further dispatch until reconciled;
  do not automatically release it merely because its worker disappeared.
- Separate provider-reported usage from any future price-based estimate. Attempt
  limits alone cannot guarantee a currency ceiling; pricing and per-operation
  token/response caps need agreement before a live experiment.

The first implementation would use synthetic transports and isolated PostgreSQL
tests for exhaustion, concurrent reservations, idempotency, cancellation and restart
behavior. Semantic model evaluation (#2), verified publication history (#4), and
production orchestration remain separate work.

## Consequences

Reservations prevent concurrent jobs from independently spending the same local
allowance. Conservative handling of uncertain dispatch can halt processing after
a crash; this trades availability for controlled execution during an experiment.
There is no routine manual editorial queue. Operational reconciliation is distinct
from reviewing news and needs a concrete recovery protocol before activation.

## Revisit when

Bryan agrees on the limits and failure policy, a live experiment is proposed,
provider cost/usage contracts are validated, or concurrency needs increase.
