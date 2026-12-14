# 0026 — Atomic publication and translation intents

- Status: Accepted and implemented offline for publication linkage and explicit historical reconciliation.
- Date: 2026-12-13
- Tracking: [#45](https://github.com/BryanPinheiro77/acelera-news/issues/45)

## Context and constraints

The publication store commits the article and its audit event together.
The translation store separately commits exact-key locale intents. A callback
after publication would leave a gap if the process stopped or the database
failed before enqueue. Both modules share PostgreSQL. ADRs
[0009](0009-verification-history-and-publication.md),
[0016](0016-persistent-translation-job-planning.md) and
[0025](0025-translation-job-consumption.md) remain authoritative for publication
versioning, job identity and consumption respectively.

## Options

1. **One publication transaction.** Append the publication event and write the
   eligible locale intents in the same commit. Reuse the existing Go planner and
   identity constraints. A required intent write failure aborts publication.
2. **Transactional outbox.** Commit publication and an outbox record together.
   A separate consumer can enqueue on its own schedule and retry independently.
   It needs durable ownership, deduplication and stale-event handling, and
   readers may see publication before its intents exist.
3. **Bounded reconciliation alone.** Revisit eligible published snapshots from
   a cursor. This can repair older gaps, but new publications depend on future
   scans and there is no atomic publication-to-intent guarantee.

## Decision

Bryan accepted option 1 for new publish decisions. Publication owns the
transaction. The translation module owns admission, locale planning and
idempotent intent writes. Share the enqueue logic with the existing explicit
enqueue entry point. The shared operation uses the supplied transaction and
does not begin or commit a separate one.

After writing a new eligible publication and its audit event, read the
resulting snapshot in that transaction and write the required intents before
commit. A publication without translation rights or eligible source text and
language creates zero jobs. An intent storage error rolls back the
article transition, audit event and any partial intent writes. Positive
publication eligibility never grants translation rights. The provider and
budget ledger remain outside the transaction, and reading stays read-only.

Use the existing article lock, then lock/read the source before translation
rows. Keep the existing eligibility checks at publication time. For observed
evidence, check its deadline again with the PostgreSQL wall clock after the
last enqueue lock or write and before committing. Expiry rolls back publication,
its audit event and any new intents. Verify the lock order against
collection, enqueue, correction, withdrawal and consumer paths. The identity
is article, version, content hash, original language, title/summary scope
and target locale. Reuse the pt-BR/en/es planner, its original-language
exclusion, the unique intent identity and its treatment of keys with attempt
history. Recheck current rights and snapshot in Go before inserting.

A corrected revision must independently pass publication before it gets new
intents. Withholding, withdrawal, superseded checks and historical event replay
create no new work. Preserve prior intents and audit history. Consumption
continues to revalidate current visibility, version and rights. A replay of an
already committed publication action returns its stored event; it does not
re-enqueue from the historical event. This is safe for new linked publications
because the event and intents share one commit.

## Consequences

The write guarantee covers new publications through the linked Go transition.
A database error or interruption before commit leaves neither that transition
nor its new intents durable. A missing commit acknowledgment leaves the caller
uncertain about success. Retrying the same action can observe the committed
event or repeat an uncommitted transition. Existing article, event and intent
identities are the replay boundaries.

Previously published rows and out-of-band writes are outside the atomic linkage
guarantee. Bryan accepted an explicit historical reconciliation pass. The
backend caller starts a sweep, keeps the returned cursor and invokes the next
batch when needed. Only isolated tests call it in this increment. There is no
background schedule or reader trigger.

The pass selects up to 32 published/evidence-passed candidates in ascending
article ID, with an upper article ID captured at the start of the sweep. Each
candidate is processed in a separate transaction using ordinary enqueue checks.
A correction, withdrawal, missing article, denied rights or ineligible text
skips the candidate and advances the cursor. Database failure stops the batch
before the failed candidate. Already confirmed work remains, and replay of an
uncertain candidate reuses exact intents instead of making duplicate work.
The batch limit bounds selected candidates, not PostgreSQL rows examined.

The cursor is caller-owned, with no durable whole-sweep snapshot. A publication
or rights change behind the cursor, or an article above the upper bound, requires
another explicit sweep if still missing work. Historical publication replay
remains a read of its immutable event and does not act as backfill.

Verify the implementation in isolated PostgreSQL with synthetic records:
publication and intents committed together, ineligible or denied sources,
rollback when a later locale write fails, concurrent or repeated publication
actions, corrected versions, withdrawal and revocation, and GET with no
writes or scheduling. The synthetic tests hold a translation row lock until
observed evidence expires and verify rollback of publication, its event and new
intents. They also exercise a deferred commit failure and retry the same action
after rollback. They do not simulate a lost acknowledgment of a successful
commit. Reconciliation tests cover the fixed upper ID, cursor resume after
a refused commit, replay, denied rights and corrections/withdrawals after
selection. Publication and provider execution remain disabled in runtime
construction.

## Revisit when

Consider an outbox if measured publication latency or enqueue write failures
justify independent retry and the project can operate an additional consumer.
