# Versioned translation storage — issue #16

## Accepted scope

Bryan selected a reusable translation per exact article snapshot and language,
with separate attempt history. ADR 0013 records the decision. Migration 007 adds
the schema. Migration 008 and internal/translationstorage now provide a Go
repository with completion replay identity and isolated PostgreSQL behavior tests.
cmd/api now instantiates the repository for read-only reader lookup. There is no
generation command, worker, provider or public mutation endpoint; Begin/Complete
remain unused by runtime commands.

This increment neither admits source translation rights nor changes publication.
InfoQ remains original metadata/summary only. No provider credentials are needed,
no external API is called, and no synthetic content enters the real feed.

## Data model

| Object | Responsibility |
| --- | --- |
| translations | Stable reuse key and pointer to the current attempt |
| translation_attempts | Append-only attempt identity and caller request ID |
| translation_results | Single-assignment terminal outcome, optional ready body and provenance |
| translation_current | Internal view of the selected attempt/result; not serving eligibility |
| translation_reading_current | Feed and reader view of the result and queue state; callers check current publication, identity and permissions |

The unique reuse key includes article ID, positive content version, nonzero
32-byte hash, original-language metadata, scope and target locale. Only
title_summary and research_abstract with pt-BR/en/es are stored. Migration 017
adds the abstract scope and a separate result column; a scope-checking trigger
rejects title/summary bodies for abstract attempts and the reverse. The planner's broader
scope enum does not admit title-only or full-text storage here. PostgreSQL checks
basic string/enum bounds; Go validates key tags through the existing planner, preserves the exact stored
original-language tag, restricts content versions to the SQL integer range and
validates UTF-8/body bounds before writes.

Keys and creation timestamps cannot be edited. Creating a translation row does
not create an attempt. A current attempt is nullable, references this translation
through a composite foreign key, and cannot be cleared or moved to a lower attempt
ID after being set. Attempt IDs are database-generated; the ordering protects the
pointer from an older worker, not a guarantee about wall-clock start/completion.

request_id uniquely identifies one attempt. The schema prevents duplicate IDs;
the Go repository distinguishes an idempotent replay from a conflicting request.
New explicit attempts are allowed only after definitive terminal outcomes. The schema alone does not
claim a job, prevent concurrent remote execution or implement uncertainty recovery.

Results require exactly one terminal row per attempt. A ready result contains
bounded title/summary text and machine/human attribution. Machine results require
provider/model/prompt identifiers; human-ready results omit those machine fields.
These fields record provenance, never proof of translation quality. Synthetic tests
explicitly use synthetic identifiers, not claims of a real provider invocation.

Failed, unavailable, stale and canceled outcomes cannot carry a reading body or
translation attribution. Controlled reasons distinguish provider/invalid-output/
budget/uncertainty failures, permission refusal, changed snapshots and cancellation.
Provider metadata, if recorded on a non-ready result, is an all-or-none tuple.
No raw provider responses, secrets, exception dumps or invoice claims are stored.

Attempt/result rows reject UPDATE, DELETE and TRUNCATE. Translation identities
also reject deletion/truncation. This follows the existing offline history pattern,
not a chosen production retention policy. A database owner can alter/drop the
schema or disable triggers; these checks are not protection against that owner.
Rights-driven removal and retention need agreement before storing real translations.

## Current projection and stale data

The internal view reports unavailable when no current attempt exists, pending
when that attempt has no result, and ready/failed/unavailable from its result.
Stale/canceled terminal outcomes project unavailable, while their exact reason
remains in history. Completing an older attempt does not change the selected
attempt or overwrite the current body. A retry uses a new attempt identity.

The view is deliberately NOT a public read interface: it does not check publication,
current article contents or Go source admission. A historical ready result stays
ready in that internal history even after the original changes. The Go lookup
matches every key field against the current article snapshot and rechecks
publication and fresh scope-specific permissions. Tests demonstrate an exact
snapshot join stops matching changed content while preserving historical data;
the internal view alone does not implement lookup eligibility. The repository
now performs that eligibility check; cmd/api connects this read-only lookup
to the existing reader without enabling generation.

Likewise, the schema can store an old attempt's late result for history. It cannot
know whether Go has admitted translation rights. The Go completion method now
locks/rechecks source version and admission in a short transaction and records a
stale/non-serving result as appropriate. No public reader input may supply rights.

## Verification

Run from the repository root with TEST_DATABASE_URL pointing at the dedicated
local database or a disposable PostgreSQL 18 service:

```sh
make check-api-db
```

The target now includes internal/translationstorage, so the existing hosted
PostgreSQL CI job will execute the new suite after a future approved push/PR.
Tests create/drop random isolated schemas, migrate twice to verify unchanged
reapplication, and insert only synthetic sources/articles/translations.

The original eight translation schema tests cover missing/pending/failed/ready state,
retry history, old completion isolation, cross-key pointer rejection, identity and
history immutability, single-assignment results, transaction rollback, exact keys
and source changes, concurrent duplicate creation/completion, invalid identities,
size/Unicode bounds, provenance and canceled/stale/budget/uncertainty outcomes.
They test actual PostgreSQL constraints and the view using SQL, not a production
repository, scheduler or real provider. Passing fixtures do not measure model quality.

Local Go formatting, vet, race tests and build passed. The full make check-api-db
target passed for articles, provider budgets, verification history, publication
and the eight translation-schema cases. Hosted CI has not run for this unpushed
increment. A read-only check of the ordinary development database found migrations
001–006, 15 withheld articles and zero provider attempts, unchanged by these tests.

Migrations 007/008 are tested in isolated schemas only in these increments. Applying
them to the ordinary development database remains an explicit make db-migrate step.
They contain no seed rows or updates to existing articles. Frontend behavior is
unchanged; no frontend build is required for this schema/test increment.

## Transactional Go repository

New(pool) uses sources.ReadingPermissions through a private admission function;
there is no exported permission override or activation switch. Synthetic tests
replace it inside the package only. InfoQ translation rights remain false and
cmd/api now connects only Lookup to reading.Service. The domain history does not
replace or mutate provider budget records.

Begin(ctx, requestID, key) validates the exact key, serializes matching request IDs
with a transaction advisory lock, and locks the current article and source scope.
It requires published/passed visibility and fresh original/translation permissions.
It rejects changed snapshots, conflicting request IDs and a ready translation.
A newly created attempt returns Original title/summary captured under those same
locks. The generation contract validates the text and rejects unnecessary
same-language generation before creating work. Capture does not grant spending
authority. Replays return no original text.
The same request/key can replay with Created=false; it must never cause another
provider dispatch. A new request for a pending key returns ErrPending. A terminal
uncertain_execution failure returns ErrUncertain for new attempts: no automatic
recovery, timeout-based replay or refund policy is invented. An explicit new
request after a definitive failure/cancellation can create a new attempt.

Complete(ctx, requestID, input) validates/fingerprints the submitted body and
provenance, then records a single terminal outcome. Matching fingerprints replay
the stored outcome; changed submissions conflict. For proposed ready bodies,
source version/hash/language changes produce stale/snapshot_changed. Lost
publication or scope rights produce unavailable/permission_denied. Terminal
execution failures/cancellations retain their original outcome and reason, so a
temporary rights loss cannot erase uncertain_execution and later permit a retry.
Stale/unavailable ready submissions retain no proposed reading body/kind;
controlled machine provenance and the input fingerprint remain. A superseded,
uncompleted attempt cannot finish or move the current pointer. Already recorded
terminal replays return only historical outcome metadata, never text or permission
to serve it. A future recovery protocol must explicitly define supersession.

Lookup(ctx, key) rechecks publication, the exact current snapshot and trusted
admission before reading the internal view. Missing/ineligible keys return nil;
recorded pending/failed/unavailable states return descriptors without text; ready
results return the matching text/kind. Corrupt shapes fail closed. The method fits
the reader's lookup signature and is now connected by cmd/api. This integration
never starts domain attempts or remote work.

All operations run remote-work-free transactions with a five-second upper bound,
shorter caller cancellation/deadlines preserved, and separate two-second rollback
cleanup. Article-row and shared source-row locks serialize source correction,
publication and scope changes with repository operations. SQL is parameterized;
errors use controlled domain values without connection/provider detail. These are
request-time guarantees, not continuous browser revocation or a distributed job
lease. Generation timing, budget linkage and uncertainty recovery still need
joint design before paid execution.

Verification now includes nine schema cases, eleven repository integration cases
(with additional subcases) and two unit tests: replay/conflict behavior, explicit
retry and ready reuse, source changes, rights/visibility revocation, same/different
concurrent submissions, correction races, canceled contexts, lock deadlines,
trigger-induced rollback, superseded workers, legacy fingerprint-less records
and uncertainty preservation across temporary permission loss.
The full PostgreSQL target and Go formatting/vet/race/build passed locally. No
frontend changes require UI checks. Hosted CI remains pending an approved push.
The ordinary database still has migrations 001–006, 15 withheld articles and zero
provider attempts. No migration was implicitly applied to it.

The bounded read-only hookup is now implemented. Keep #6/#16 open; source rights, provider/timing, paid activation and translated feed projection
remain unfinished. The contextual assistant is separately tracked in #34.

## Completion submission identity

Migration 008 adds an optional 32-byte submission_hash to immutable terminal
results. The Go Completion input validates controlled outcomes/reasons, UTF-8 text,
character bounds and attribution. A SHA-256 fingerprint covers the exact submitted
outcome, text and provenance before source/policy checks can transform the result
into stale or unavailable. This makes a repeated submission distinguishable from
different text under the same attempt, including after a source change.

The new column is nullable for existing schema-only history; that history cannot
be backfilled through ordinary UPDATE because results are immutable. The
repository rejects completion replays lacking a fingerprint instead of
guessing that two submissions were identical. Fingerprints are not provider
idempotency tokens, spending reservations, quality checks or encryption.

## Reader hookup and local database update

The reader is now connected to Lookup. Six new PostgreSQL-backed HTTP integration
tests exercise state/provenance, source policy, visibility/invalidation, interleaved
correction and failures/cancellation through the actual reading path. They verify
reads create no translations, attempts, outcomes or provider reservations. Production
InfoQ policy still denies translation even if an exact ready fixture exists.

The earlier isolated-only migration notes describe the schema/repository increments.
During this hookup, make db-migrate explicitly applied 007/008 to the dedicated
ordinary development database. It still has 15 withheld articles and no translation
or provider rows. The runtime lookup is wired; generation, paid calls and real
publication are not activated. See INTERNAL-READING.md for the latest verification.

## Offline generation adapter

PrepareGeneration/FinishGeneration connect the provider-neutral executor to
Begin/Complete, including machine provenance. Local fake-based tests call
this path; a dormant DeepSeek generator is separately exercised with the real
provider ledger and local TLS (see TRANSLATION-GENERATION.md). Runtime GET still
uses Lookup alone. Background timing is accepted in
ADR 0014 without scheduler/provider activation. Unknown execution and persistence
failures cannot cause automatic regeneration; see
[execution boundaries](TRANSLATION-GENERATION.md#offline-execution-and-persistence).
