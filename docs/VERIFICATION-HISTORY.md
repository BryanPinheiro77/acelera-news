# Immutable offline verification history

Migration 005 and `apps/api/internal/verificationhistory` implement the first
history slice of issue #4. They do not publish articles, fetch evidence, invoke
models, or change the existing article API. No runtime command calls this store.

## Capture and completion

`Begin(attemptID, articleID, versions)` captures the current article under a row
lock before any future analysis. `verification_attempts` retains its exact content
version/hash, permitted title/summary, original source ID/URL/language/publication
date, extraction input snapshot, contract/policy versions, declared prompt/model
identifiers and database timestamp. Unknown publication dates remain NULL.

`RecordAssessment` accepts the typed request and assessment, checks the original
capture, and recomputes the offline decision in Go. The caller cannot supply an
eligible flag. It appends a `verification_results` record with the request snapshot,
completion fingerprint, controlled policy reason/outcome and reference manifest.
`RecordFailure` records a closed failure code when extraction/retrieval/assessment
did not complete; it does not invent claims or a complete request snapshot.

```mermaid
flowchart LR
    A[Current article] --> B[Immutable input capture]
    B --> C[Offline assessment or failure]
    C --> D{Compare current article under lock}
    D --> E[Append current-at-completion history]
    D --> F[Append stale history]
```

The completion transaction locks the article and compares its current version,
hash and displayed text with the capture. A stale result preserves the original
offline decision and records the observed newer/different content separately.
It cannot modify article visibility. Even `eligible` plus `current` is not
publication authorization. `current` describes the instant of recording only:
a later content update does not rewrite that historical observation.

## Idempotency and immutability

Transactions for the same attempt ID share an advisory lock; unrelated articles
do not share a global history lock. A repeated Begin returns its original capture,
including after an article update. A different article or prompt/model configuration
under the same ID conflicts. Replaying the identical completion returns the stored
outcome/timestamp; different request/response content or a different failure conflicts.
The completion fingerprint covers the assessment, including prose that is not
archived. No provider-side idempotency guarantee is implied.

The attempt and result tables reject UPDATE, DELETE and TRUNCATE through triggers;
foreign keys prevent deleting an article/source that still has history. One attempt
can have at most one result. Captures without results remain explicit unfinished
work, not fabricated failures. There is no history-expiry or deletion mechanism.
Retention/privacy handling needs discussion before storing future account data.
Database administrators can still change schema or disable triggers: append-only
is an application/database-operation rule, not a tamper-proof storage claim.

Transactions use a five-second context propagated into every query, with separate
bounded rollback cleanup. Remote work never belongs inside these transactions.

## Evidence and rights boundary

The reference manifest stores supplied claim spans, evidence IDs/URLs/retrieval
times, text hashes and supplied provenance flags. Valid assessments also retain
verdicts, rationale hashes and citation evidence IDs/relations/quote hashes.
It does not archive document text, quotes, rationale text or raw provider bodies.
Invalid assessments retain a fingerprint/reason without archiving invalid references.
Evidence URLs are limited to 4,096 bytes and the encoded manifest is bounded.

Provenance flags describe the supplied backend request; they are not new proof of
source admission. Hashes preserve identity but cannot reconstruct documents or
reproduce semantic analysis after the source changes. Permitted evidence excerpts,
retrieval/admission history and production semantic checks remain separate work.
Prompt/model identifiers are declared by the internal caller; live returned-model
provenance must be wired from a real adapter in a later approved increment.

`RecordObservedAssessment` adds a versioned reference format for #51. It
requires one trusted #50 snapshot for each evidence ID in the assessment request,
from the same run. It checks the final URL, observation time and exact excerpt
digest against the supplied evidence. The immutable manifest adds the requested
URL, source project and document kind, registry and retrieval policy versions,
expiry and any observed source dates. The same completion is idempotent.
Changing the bound provenance conflicts, even if the assessment is identical.
The original recording method and its replay identity remain available to
legacy callers. There is no migration or change to existing rows.

Recording does not determine current rights or semantic support. A snapshot
may expire after the assessment. `ApplyObserved` checks the stored references
against the original in-memory observations and excerpts under the article lock.
See [publication transitions](PUBLICATION-TRANSITIONS.md).

## Verification and remaining scope

Run `make check-api-db` with TEST_DATABASE_URL configured for this project's local
PostgreSQL. Tests create/drop random isolated schemas with clearly synthetic
article/evidence data. Coverage includes immutable rows, exact snapshot/source
preservation, idempotency/conflicts, stale results, negative and failed checks,
concurrent completion/content updates, blocked mutation, cancellation, insertion
rollback and a slow-query deadline. Existing article and provider-budget tests
also run through this target. Issue #7 adds a PostgreSQL CI service; its first
hosted validation is pending an approved push of that workflow increment.

Migration 006 and the separate dormant publication module implement atomic
transition/correction/withdrawal mechanics; see [publication transitions](PUBLICATION-TRANSITIONS.md).
This history store still never changes visibility. Production evidence permissions,
semantic-policy acceptance, live activation and orchestration remain pending.
Real collected articles remain withheld; do not bypass the pending policy to
populate a feed or demonstrate these offline mechanisms.
