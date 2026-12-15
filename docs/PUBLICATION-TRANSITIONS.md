# Version-safe publication and correction events

## Execution boundary

`internal/publication.New(pool)` always returns a disabled store: Apply,
ApplyObserved and Withdraw return ErrDisabled before touching the database.
`NewProduction(pool)` returns an enabled store, and only two commands use it
([ADR 0043](decisions/0043-production-verification.md)):

- the worker's verification stage, behind its three activation keys;
- `cmd/withdraw`, the operator's command for taking an article down.

No API endpoint enables transitions.

The offline evaluator's eligibility is not production publication authority. This
increment completes the transaction/audit mechanics of #4 using offline fixtures;
production evidence admission, semantic quality and a live policy are still needed
before enabling real publication. No provider call is part of these transitions.

## Atomic state and audit

Migration 006 adds immutable publication_events and article pointers/barriers. An
article update that changes content or visibility writes its event through a database
trigger in the same transaction. Failure to write the event aborts the article update.
Events retain from/to versions and hashes, status/evidence changes, controlled reasons,
an optional immutable verification-result reference and a database timestamp.
UPDATE/DELETE/TRUNCATE of events is blocked; privileged schema changes remain possible.

Content changes advance the version even if an out-of-band writer forgot to do so.
They force withheld/not_checked, remove the current verification pointer, and append
content_changed with the prior verification reference. This covers corrections from
the existing collector without teaching it to publish. An unchanged collection
heartbeat writes no transition event. Old publication and verification history stays.

Raw SQL with database credentials is not constrained by the Go activation gate.
Existing isolated fixtures still use raw status setup; that produces a state_changed
audit event, not a claim that verification occurred. Production application code
must use the typed transition methods and may not set visibility flags directly.

## Applying stored checks

Apply accepts only an immutable completed attempt ID. It loads its stored offline
outcome and checks the article under FOR UPDATE. Eligibility must still match the
captured version, content hash and displayed title/summary at application time.
Stale results append ignored_stale without changing visibility.

The private test path maps eligible to published/passed; contradictions to
failed evidence; other negative/failure outcomes to inconclusive evidence. Negative
outcomes stay withheld, or withdraw an already published article. No editorial
approval task is created. This mapping is an offline test policy, not an approved
live factual gate. Missing/incomplete history or unsupported policies are refused.

A monotonic capture_order prevents an older completed job from overwriting a newer
applied result of the same version. The order is assigned while Begin holds the
article lock. Migration 006 conservatively barriers all pre-migration captures
instead of assuming historical row order proves chronology. A fresh check is required.

### Observed evidence

`Apply` takes legacy history only. `ApplyObserved` takes the versioned
observed manifest and the original in-memory excerpt and retrieval snapshot
for every evidence ID. Go compares them with the immutable stored references.
It uses the PostgreSQL wall clock after acquiring the article lock and checks
current registry admission, expiry and an explicit local permission callback.
The update also checks the earliest deadline from the observations and the
current policy. Missing, changed, expired or refused evidence returns a
controlled error and leaves the article and its event history unchanged.

The permission callback must use current local rules without I/O. The
transaction orders article changes and publication decisions. A durable
source-rights policy and its revocation coordination remain separate work.
Only isolated synthetic tests can enable this path. A committed event replay
returns the historical event without performing a new publication decision.

### Translation intents

A new published outcome records eligible title/summary translation intents in
the same transaction as the article change and audit event, as specified in
[ADR 0026](decisions/0026-atomic-publication-translation-intents.md). Translation
denial or ineligible input leaves a valid original publication with zero intents.
A write failure rolls back the transition. Observed evidence expiry is checked
again after enqueue waits and writes, before commit. No provider, schedule or
historical backfill runs inside the publication transition. The separate bounded
reconciliation pass is invoked explicitly in isolated tests.

## Withdrawal and recovery from corrections

Withdraw accepts a backend-owned operation ID, article/version and one controlled
reason: source_withdrawn, correction_pending or source_not_admitted. It locks the
article, updates visibility and atomically barriers all already-captured checks.
Late positive results from those checks append ignored_superseded and cannot
resurrect the article. A new capture/evaluation after the signal may be considered
by the offline test policy. A real source withdrawal/readmission policy must also
be satisfied before any future live republication.

Retries return the original action event without repeating a transition. The
returned status is historical at that event, not a promise of current visibility;
inspect Kind and read the article API for current state. Replaying an earlier
publish after a correction, or a withdrawal after a later successful check, cannot
overwrite newer state. Reusing a withdrawal ID for a different target/reason conflicts.

All transition SQL uses a propagated five-second context and separate bounded
rollback cleanup. No model/network work runs inside a transaction.

## Verification

### Explicit offline check

`RunObservedCheck` composes capture, claim extraction, admitted observed
evidence, assessment history and the publication transition for one candidate.
The caller supplies trusted Go collaborators. Managed calls must use the
existing budget ledger. The caller's evidence source determines applicability
and primary status. Go checks the candidate's scope and rights before extraction
and assessment, verifies the extraction snapshot, and revalidates evidence
before sending it to assessment. After the permission checks it samples the
database clock again and bounds the assessment context by the earliest expiry.
The final transition rechecks candidate and evidence rights under the article
lock. Only the production store runs it.

Only the invocation that committed the first history capture for an attempt ID
may call the collaborators. A repeated invocation returns an already committed
action event, or `ErrCheckStarted` if none exists. It performs no redispatch or
automatic resume. Cancellation can record a controlled failure with a bounded
cleanup context. Procedures for recovering incomplete attempts and
coordinating a durable rights authority still require separate design.

With TEST_DATABASE_URL set, make check-api-db exercises isolated schemas for
publication, history, articles and budgets. Cases cover positive/negative/failure
outcomes, fresh/current snapshots, stale responses, concurrent applies and collector
updates, monotonic check ordering, explicit withdrawals and late in-flight results,
idempotency, immutable events, event-insert failure rollback, canceled operations
and slow-query deadlines. No real article is published by these tests.

The PostgreSQL CI job is configured in #7; check its hosted PR run before claiming
successful CI database coverage. Live provenance/model validation, provider activation,
source-signal discovery, scheduling and production policy are distinct from this
transaction implementation; they are not silently enabled by completing it.
