# Versioned translation storage — issue #16

## Accepted scope

Bryan selected a reusable translation per exact article snapshot and language,
with separate attempt history. ADR 0013 records the decision. Migration 007 adds
the schema; internal/translationstorage contains isolated PostgreSQL behavior
tests only. There is no runtime store, generation command, worker, provider or
public mutation endpoint. The real reading service still has no translation lookup.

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

The unique reuse key includes article ID, positive content version, nonzero
32-byte hash, original-language metadata, scope and target locale. Only
title_summary and pt-BR/en/es are stored in this slice. The planner's broader
scope enum does not admit title-only or full-text storage here. PostgreSQL checks
basic string/enum bounds; future Go methods must also parse/canonicalize languages
using the existing planner and validate text as domain input.

Keys and creation timestamps cannot be edited. Creating a translation row does
not create an attempt. A current attempt is nullable, references this translation
through a composite foreign key, and cannot be cleared or moved to a lower attempt
ID after being set. Attempt IDs are database-generated; the ordering protects the
pointer from an older worker, not a guarantee about wall-clock start/completion.

request_id uniquely identifies one attempt. The schema prevents duplicate IDs;
a future Go repository must distinguish an idempotent replay from a conflicting
request and decide when a new attempt is authorized. The schema alone does not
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
ready in that internal history even after the original changes. A future lookup
must match every key field against the current article snapshot and recheck
publication and fresh scope-specific permissions. Tests demonstrate an exact
snapshot join stops matching changed content while preserving historical data;
this does not implement a production lookup or completion policy.

Likewise, the schema can store an old attempt's late result for history. It cannot
know whether Go has admitted translation rights. A future completion method must
lock/recheck source version and admission in a short transaction and record a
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

The eight translation schema tests cover missing/pending/failed/ready state,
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

Migration 007 is tested in isolated schemas only in this increment. Applying it
to the ordinary development database remains an explicit make db-migrate step.
It contains no seed rows or updates to existing articles. Frontend behavior is
unchanged; no frontend build is required for this schema/test increment.

## Next bounded increment

Implement a Go repository with transactional begin/complete semantics, replay
identity checks, exact-key lookup, cancellation/deadline behavior and current
snapshot/admission checks. Discuss generation timing, uncertain-attempt recovery
and how domain attempts attach to the existing provider budget before introducing
remote execution. Do not add a second spend counter or silently replay uncertain
paid requests. Wire the reader only after that repository's behavior is checked.
#6/#16 remain open; source rights, provider activation and translated feed
projection are separate unfinished work.

## Completion submission identity

Migration 008 adds an optional 32-byte submission_hash to immutable terminal
results. The Go Completion input validates controlled outcomes/reasons, UTF-8 text,
character bounds and attribution. A SHA-256 fingerprint covers the exact submitted
outcome, text and provenance before source/policy checks can transform the result
into stale or unavailable. This makes a repeated submission distinguishable from
different text under the same attempt, including after a source change.

The new column is nullable for existing schema-only history; that history cannot
be backfilled through ordinary UPDATE because results are immutable. A future
repository must reject completion replays lacking a fingerprint instead of
guessing that two submissions were identical. Fingerprints are not provider
idempotency tokens, spending reservations, quality checks or encryption.
