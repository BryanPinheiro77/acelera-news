# 0031 — Gated runtime worker

- Status: Accepted and implemented: collection, checking (ADR 0036) and translation stages are composed. Discovery remains outside the worker until it has a persisted design.
- Date: 2026-12-14
- Tracking: [#81](https://github.com/BryanPinheiro77/acelera-news/issues/81)

## Context and constraints

Scheduling (ADR 0029), checking/publication (ADR 0022), translation consumption
(ADR 0025) and publication-to-enqueue reconciliation (ADR 0026) exist as
offline Go passes, but nothing outside tests calls them. The public feed stays
empty until a runtime process runs them on the accepted cadences.

What already exists:

- Collection claims one-minute PostgreSQL leases per source and records
  canceled or interrupted attempts for recovery.
- Translation consumption selects with `SKIP LOCKED` and one-minute job leases.
- The provider budget serializes every paid call across processes through one
  gate row.
- Publication and the DeepSeek client are disabled in code. Enabling them
  requires a reviewed code change.

What does not exist yet: checking candidate selection, a sweep for expired
translation attempts, a durable reconciliation cursor, worker configuration,
JSON logging in commands and a health endpoint outside the API.

## Options

1. **Separate long-running `cmd/worker`.** Own pool and probes, isolated from
   public reads; hosting-neutral; one place for shutdown and logging. One more
   process to deploy.
2. **A mode of `cmd/api`.** One image and release, but shares the pool that
   the ADR 0030 read cap budgets for public reads and couples worker and API
   releases.
3. **One-shot commands per pass behind an external scheduler.** Cheapest on a
   platform with cron, but ties the design to #20 before hosting is chosen, and
   ADR 0028 notes short-lived commands lose in-process metrics.

For replicas: rely only on the existing leases, or run a single replica and add
a per-stage exclusive lock so an accidental second replica idles.

## Decision

Bryan chose option 1 with a single replica and per-stage PostgreSQL advisory
locks, delivered first as the process skeleton plus scheduled collection.

- `cmd/worker` runs one loop per enabled stage: a pass immediately, then on
  the stage interval. A failed pass is logged and retried on the next tick; it
  never stops the process. `-once` runs one pass of each enabled stage and exits.
- Each pass runs while holding a session-level `pg_try_advisory_lock` on a
  dedicated pooled connection. A replica that cannot take the lock logs
  `skipped_locked` and does no work. The lock is released after the pass, or by
  closing the session if the unlock fails. Collection uses key `7192046201`;
  migrations use `7192046101`.
- Gates are server environment variables that accept only unset, `false` or
  `true`. Everything is off by default:
  - `WORKER_COLLECTION_ENABLED=true` also requires `WORKER_COLLECTION_SOURCES`,
    a comma-separated list of admitted source IDs (at most 32, no repeats).
  - `WORKER_VERIFICATION_ENABLED=true` also requires `DEEPSEEK_API_KEY` and
    adds checking rounds every 15 minutes (ADR 0036, ADR 0037, lock key `7192046202`).
  - `WORKER_TRANSLATION_ENABLED=true` also requires `DEEPSEEK_API_KEY` and adds
    a five-minute round (lock key `7192046203`): one publication-to-enqueue
    reconciliation batch from a durable cursor (`worker_cursors`, migration 019),
    recovery of expired translation attempts, then queue consumption only when
    the provider gate is open.
  - `WORKER_DISCOVERY_ENABLED=true` fails at startup: discovery (ADR 0027) has
    no persistence yet, and checking already searches through the provider.
- Paid execution keeps two keys: an environment gate turns a stage on, but a
  provider call still needs the reviewed code activation tracked in #82. A
  misconfigured deploy cannot spend.
- The collection tick is one minute. Sources keep their own 15-minute due
  times, so the tick only bounds how soon a due source is noticed.
- `WORKER_ADDR` (default `127.0.0.1:8081`) serves `/healthz` and `/readyz` in
  the API's JSON shape. Commands log JSON through `slog`; errors are logged as
  controlled messages and stage events carry fixed labels only.
- On SIGINT/SIGTERM the worker cancels in-flight passes, which record
  cancellation through their existing recovery paths, then stops the health
  server.

## Consequences

- With all gates off the worker starts, reports health and does no collection,
  provider or publication work.
- Scheduled collection can run against admitted sources without the manual
  `cmd/collect` command. Collected candidates stay withheld until checking runs.
- Hosting (#20) deploys two processes from the same Go module. The sum of the
  API and worker pools must fit the database connection limit.
- The reconciliation cursor extends a finished sweep only over newly created
  articles, because new publications enqueue atomically (ADR 0026). Rights or
  admission changes can make an older published article eligible, so a full
  sweep restarts once the last one began 24 hours ago. A lost cursor only
  repeats idempotent work. Each round settles pending budget reservations
  (database only) before recovering expired attempts, and a failing step does
  not stop the others. Discovery needs a
  persisted design before it becomes a stage.
- Running more than one replica is safe but wasteful; only one does work per
  stage at a time.
- Session-level advisory locks need a direct connection or session-mode
  pooling. Behind a transaction-mode pooler the lock and unlock can reach
  different backends. If the locking connection drops mid-pass, the lock is
  released and another replica may start; the stage's own leases still prevent
  duplicate work, so the lock is an efficiency guard, not the correctness one.
- `-once` exits non-zero when any pass or lock fails, so it can back a
  scheduled job; a stage held by another replica is not a failure.

## Revisit when

- Throughput needs more than one active replica per stage.
- The chosen host provides a scheduler that removes the need for an
  always-on process, or charges idle processes heavily.
- A stage needs a cadence or isolation that one process cannot provide.
