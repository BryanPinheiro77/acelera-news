# 0016 — Persistent translation job planning

- Status: Accepted for PostgreSQL intent storage and pt-BR/en/es targets; offline planner/storage/enqueue, no runtime caller
- Date: 2026-12-11

## Context and constraints

ADR 0014 selects background translation after permitted publication. Versioned
translation storage, an offline executor and a dormant budgeted adapter exist.
They do not discover or schedule work. Bryan approved a PostgreSQL queue and
preparing the three initial locales, starting with contracts, schema and synthetic
tests without active scheduling or API spending.

## Options

1. PostgreSQL-backed work intents: reuse the existing database and exact translation
   identity, retaining requests across client restarts. Worker claiming/recovery
   must still be designed and tested.
2. In-memory queue: less storage work, but queued requests disappear on restart and
   cannot coordinate separate processes durably.
3. External queue service: independent scaling, with an additional operational
   dependency that is unnecessary for this initial modular monolith.

Preparing only Portuguese would reduce calls but leave English/Spanish readers
waiting. Preparing all initial locales improves availability at the cost of work
for potentially unread variants.

## Decision

Use PostgreSQL for durable work intents. Plan pt-BR, en and es, skipping the
original language family as the reader already does (pt-PT needs no pt-BR job).
A known original outside these three families needs all three targets; unknown
original language fails closed instead of being inferred. Special codes for
undetermined, uncoded, multiple or nonlinguistic content (und/mis/mul/zxx) are
rejected. Only published,
evidence-passed, freshly admitted title/summary content is eligible.

Each intent references the existing immutable translation identity, which includes
article, content version/hash, original language, scope and target. One intent per
key survives duplicate requests. Corrections get distinct keys and preserve prior
intent/history. Intent is separate from domain attempts and provider reservations;
it does not authorize dispatch, retry, refund or grant source rights.

## Implementation boundary

`translation.PlanJobs` selects locale keys from a supplied snapshot only. It does
not load the database, evaluate admission or persist results. The local enqueue
repository reloads publication/version and fresh source permissions inside its
transaction, uses the existing `Store.admitted` predicate, then selects keys.
Keeping admission in the repository avoids a second status/permission policy in
the locale selector. An old plan or browser fields cannot grant permission.

Migration 010 stores only immutable intent identity and enqueue time. The database
deduplicates references and retains them; it does not enforce Go source admission.
Direct-SQL tests exercise that storage contract. Separate repository tests now
exercise admission-rechecking enqueue; no runtime enqueue API is exposed.
An intent alone leaves reader state unavailable, not an executing translation.

This increment does not select claim leases, automatic retries, backlog order,
translation cadence or recovery of uncertain dispatch. Those processing mechanics
need a later bounded design. No worker, enqueue endpoint, publication hook, provider
activation or real content migration is introduced. The migration is tested only
in isolated synthetic schemas; InfoQ translation rights remain false.

## Consequences

Queue intent has no copied article text or duplicate snapshot columns. Existing
foreign-key/unique identity and immutable history protect deduplication and version
separation. Processing state will be added separately before the queue can run;
immutable intent is not itself a claimable operational queue or a pending read.

An original in an initial language requires two translation targets; another known
language requires three. These are potential work counts, not current calls or a
capacity guarantee: all operations still share the accepted count/dollar budgets.
Queued work must be revalidated before execution and completion. GET reading
remains read-only. Quality evaluation and live authorization remain prerequisites.

## Revisit when

Measured backlog, reader demand or shared-budget pressure justifies prioritizing
locales, changing retention or considering another queue. Define worker recovery
before enabling any consumer; never retry uncertain provider work merely because
an intent or process is old.
