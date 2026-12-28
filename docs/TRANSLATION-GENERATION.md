# Translation generation contract — issue #16

## Current increment

Bryan accepted background generation after permitted publication (ADR 0014),
without API spending now. internal/translation implements a provider-neutral
contract and offline single-item executor. internal/translationstorage adapts
transactional capture/completion; isolated tests inject a local fake generator.
No runtime command or HTTP handler calls the executor. The existing GET reader
continues to use only read-only lookup.

A dormant DeepSeek Generator now implements the provider boundary with a
versioned baseline prompt and local TLS tests. Every public constructor remains
disabled; no real provider call, scheduler, queue or locale-target selection is enabled. Source translation rights remain unchanged. Post-publication
timing does not authorize those mechanisms or spending.

## Input and response identity

Request carries the existing exact TranslationKey and original title/summary.
The key binds article ID, content version/hash, original language, title_summary
scope and target locale. The contract validates supported targets, parsed source
tags, SQL-compatible content versions, nonzero identity and Unicode text bounds.
Same-language families are rejected as unnecessary generation, consistent with
the reader's use of original regional tags. Unknown source language is not guessed.

InputID fingerprints the contract version, every key field and both source text
fields. Payload exposes only this opaque input ID, source/target language and
title/summary as data. It does not carry model selection, source permissions,
publication authority or instructions to run tools. A hash binds supplied data;
it does not prove that the text matches the stored source, grant reuse rights,
authenticate a caller or establish factual truth.

The executor obtains originals only through the repository: Begin locks the
article/source, checks visibility, exact snapshot and fresh permissions, then
returns text only for newly created work. Model text must not provide authority.
Do not construct generation inputs directly from arbitrary browser text or mix up the request fingerprint with the provider-spend
ledger's attempt identity or a remote idempotency guarantee.

Response JSON requires exactly contract_version, input_id, target_language, title
and summary. The portable response.schema.json describes the shape. Go also checks
complete/unique fields, exact version/input/target, UTF-8 and surrogate validity,
character counts and absence of generated summaries for empty original summaries.
Nulls, nested values, unknown control fields, trailing data and oversized responses
fail closed. Decoder reads at most 32 KiB plus a one-byte overflow sentinel.

Title and summary remain limited to 500/1,000 Unicode characters, matching current
storage. A faithful translation that expands beyond those bounds is rejected,
never silently truncated. Revisit these bounds with storage/prompt decisions
before live translation. Original text and original links remain unchanged.

Result is validated text, not a ready write. Machine attribution and genuine
provider/model/prompt provenance belong to the backend adapter, never model output.
Completion should only be recorded after the repository's current-version/rights
checks. No model output may set source admission, evidence status or publication.

## Evaluation baseline and limits

Twelve explicitly synthetic, authored reference cases cover initial locale pairs,
empty summaries, code/version/numeric text, qualified preliminary claims, hostile
source text, markup as plain text and regional original language. They are contract
fixtures, not real news or measured model outputs. The hostile fixture confirms
that preparation preserves source data; it does not demonstrate a model resisting
prompt injection. No production prompt has been added or optimized.

Four unit tests (with fixture/negative subcases) cover identity changes, required/
duplicate/unknown fields, invalid/stale output, authority-field injection, reader
failure, Unicode and byte/character bounds. A fuzz target exercises the decoder.
Local Go formatting/vet/race/build passed, and a three-second two-worker fuzz run
completed 153,088 executions without a failing input. This is parser robustness
evidence, not an AI accuracy, grounding or translation-quality percentage.

The contract does not detect mistranslation, omitted nuance, changed numbers,
invented facts or the actual language of syntactically valid text. Before live use,
agree on semantic evaluation and rejection criteria for identifiers, numbers,
negation, qualification and source meaning. Passing authored references must not
be advertised as certification of a real model's quality.

## Offline execution and persistence

Execute accepts an explicit backend key and request ID; it does not discover work.
PrepareGeneration captures permitted original text or reports replay/ready reuse.
Replays and ready variants never call the generator again. Pending keys and
uncertain outcomes block new attempts through the existing repository.

A new attempt calls the injected Generator with a 30-second context deadline.
Any future adapter must honor cancellation/deadlines during dispatch and body reads;
the interface cannot forcibly interrupt an implementation that ignores its context.
Responses are byte-bounded and closed; strict decoding precedes completion. Genuine
provider/model/prompt identifiers must come from the trusted adapter, not its JSON.
Complete rechecks source version and permission before retaining a ready body;
changed originals or lost rights discard that body. Callers must inspect Saved.Status:
a successfully recorded stale/unavailable result is not a ready translation.

Cancellation before calling the generator records canceled work. After that call,
unknown transport errors, canceled calls and broken streams record uncertain_execution.
Only trusted typed failures can identify budget refusal or definitive provider failure.
Malformed completed responses record invalid_output. No raw errors or response dumps
are persisted. Outcome recording uses an independent five-second cleanup context.
If recording fails, ErrPersistence leaves pending work blocked; the executor does
not regenerate, refund, reconcile or recover it automatically.

Local fake-based tests cover capture-to-reader persistence, machine labeling,
unchanged originals, duplicate/reused work, admission refusal, source corrections,
permission revocation, malformed responses, cancellation, uncertain execution and
completion rollback without redispatch. Go formatting/vet/race/build and the full
make check-api-db target passed against isolated PostgreSQL schemas. These checks
make no provider calls and do not measure real translation quality. There is no
frontend change. Migration 009 is exercised only in isolated schemas for this
increment; hosted CI has not run for this new unpushed batch. PR #38 merged the
preceding contract/executor after all three hosted jobs and author-side review.

## Remaining integration

The new adapter uses the existing candidate model/configuration solely as an
offline baseline. Translation has its own translate operation in the shared ledger,
with the same count/dollar limits and pricing expiry. Model choice, current rates,
tokenizer bounds and semantic quality still require review before live use.
Review current model/tokenizer/pricing bounds before a separately approved live
experiment. Reuse the existing attempt/dollar controls rather than a second ledger.
ADR 0016 now selects PostgreSQL intent storage and all three initial locales,
skipping the original language family. Backlog ordering, durable dispatch and
reconciliation of pending/uncertain work remain separate. No accepted RSS/analysis
cadence implicitly sets a translation schedule.

Domain attempts, provider reservations and remote uncertainty need explicit linkage:
begin replay cannot dispatch twice, a missing output is not proof of zero cost,
and a canceled read cannot silently refund or retry a possibly dispatched call.
The reader GET remains read-only regardless of the eventual trigger. InfoQ
translation rights remain false. #6/#16 stay open; the contextual assistant is #34.

## Dormant provider and budget integration

The executor stamps RequestID from the admitted domain attempt, separately from
InputID. It never takes that identity from model JSON. RequestID is excluded from
the reusable content fingerprint and model payload. DeepSeek derives the stable
provider ledger ID as `translation-` plus the SHA-256 hex of the request ID;
TranslationOperationID exposes this mapping for audit lookup. This identifies a
local reservation, not remote idempotency. The same identity cannot authorize a
second dispatch even if called directly outside the executor. New domain attempts
continue to require repository permission and uncertainty checks.

Generate uses the existing tool-free, non-streaming JSON completion mapping and
translate-baseline-v3 prompt (ADR 0044). Source values stay serialized as user data, separate
from system instructions/schema. This is a new baseline, not an optimized/evaluated
prompt. Returned model must match the quoted candidate. Genuine adapter provenance
is attached only after completed exchange/accounting; the domain still strictly
decodes the returned title/summary before saving ready text.

Reserve/Dispatch precede local test HTTP. Finish records exchange outcome/usage
before text returns to the executor. Completed malformed domain output remains
charged; missing usage retains the maximum reservation. Transport/read or dispatch/
accounting uncertainty becomes uncertain_execution, preventing new domain attempts.
Known pre-send budget refusals, and provider account refusals (DeepSeek 401/402,
issue #224), become budget_denied. No automatic retry, refund,
manual editorial queue or uncertainty reconciliation was introduced then;
[ADR 0062](decisions/0062-translation-retry-policy.md) later retries
budget_denied and a bounded number of charged failures, never uncertain sends.

Provider tests use synthetic credentials/responses and a private local TLS endpoint.
Twelve authored reference cases traverse that adapter without executing a model.
PostgreSQL integration combines the real shared ledger, local TLS and executor
with a synthetic work repository; translationstorage separately tests the actual
admission/completion/reader path. This is not a fully activated publication pipeline.
The expanded make check-api-db target includes the DeepSeek package, so missing
TEST_DATABASE_URL must not be reported as verified database integration.

## Offline quality evaluation

ADR 0015 records Bryan's accepted one-off bilingual pilot rubric: 24 synthetic
cases across six locale directions, no meaning/language errors, and at least
23 of 24 with naturalness 4/5 or higher. internal/translationeval and
cmd/translation-eval prepare local manifests and score supplied artifacts; they
have no provider client or database access. The report never authorizes runtime
activation. See [protocol, commands and limits](TRANSLATION-EVALUATION.md).

## Job planning and durable intent foundation

Bryan accepted PostgreSQL and pt-BR/en/es after permitted publication in
[ADR 0016](decisions/0016-persistent-translation-job-planning.md).
`translation.PlanJobs` returns exact locale keys for a supplied snapshot. It skips
same-language families and rejects unknown/malformed source language and invalid
identity. Admission stays in the existing repository predicate `Store.admitted`;
the local enqueue repository reloads publication/evidence and source rights and
calls that predicate before selecting or saving work. Two targets apply to an original
in an initial language; another known original language needs all three. This is
not a scheduling order, admission API or provider authorization.

Migration 010 adds immutable `translation_jobs` intents keyed by the existing
`translations.id`. Exact version/hash/scope/language identity stays in that parent;
the job contains only its reference and enqueue time. Duplicate insertion cannot
create another intent. A new source version uses a separate key and retains old
intent/history. Intents contain no article text and do not create attempts, charge
budgets or make the read-only reader report pending generation. Precreating the
parent translation identity changes the reader reason from `translation_missing`
to `translation_unavailable`; both retain unavailable status. Neither reason alone
can tell a future UI whether work was queued or is permanently unavailable.

PR #42 merged the planning contract and storage foundation with all three CI jobs
passing and independent Orca bot review. The next local increment adds the enqueue
repository below. No claim/lease protocol, worker, publication hook, retries or
runtime scheduling is implemented.
Work must be revalidated again at execution/completion; SQL identity constraints
alone cannot enforce Go admission. Existing pending/uncertain attempts remain
blocked, not automatically recovered by the new intent table.

Pure tests cover locale families/identity and the existing repository admission
predicate independently. These do not implement an enqueue service. Isolated PostgreSQL
tests cover concurrent duplicate insertion, foreign keys/immutable requests,
visibility to a new connection, locale/version separation, rollback and
read/accounting isolation. No client/server restart or crash recovery was tested.
Direct SQL in these tests is not a production enqueue implementation. Migration
010 is exercised only in random synthetic schemas; PR #42 also passed hosted
PostgreSQL checks. No source right, live quality claim or paid activation changes.

## Admission-rechecking enqueue repository

`translationstorage.Store.Enqueue(ctx, expectedSnapshot)` accepts only a backend
snapshot expectation, not caller-supplied text, locales or permission flags. Its
five-second transaction locks the current article and source, rejects a changed
snapshot, and uses the existing source/publication admission predicate. Only then
does it select locales, validate the captured original against the generation
contract and atomically create missing identities/intents. No text is copied to
the job table. Pre-commit statement failures roll back every locale. Errors report
zero counts, not proof that no write occurred: if a commit response is lost, intents
may already be persisted. Retrying the same method is idempotent (and rechecks
admission/version); an accepted replay reports existing intents. These per-call
counts must not be used as a definitive audit of an ambiguous commit.

The result counts newly created intents, existing intents and skipped keys with a
domain attempt but no intent. Existing intents are reported as existing even if
an attempt later completed. Any existing attempt blocks a new intent for that key:
ready, pending, failed, canceled and uncertain histories are not retried by enqueue.
This conservative boundary does not define future retry/recovery policy. That
design must explicitly cover attempts created before any intent, including known
failures/cancellations, rather than only scanning jobs and forgetting those keys. Repeated
and concurrent requests share the same immutable key; changing the original needs
a new snapshot and renewed publication/admission. Old intents remain history.

Enqueue has no runtime command, endpoint or publication caller. Its transaction
is not integrated with the publication transition: crash-safe discovery of work
between publication and enqueue remains future work, not an implemented outbox.
No attempt/provider reservation, network call, schedule or reader write is added.
The future consumer must recheck admission and versions; enqueue success neither
authorizes spending nor guarantees eventual dispatch or translation quality.

Tests use isolated synthetic schemas and private admission overrides only. They
cover concurrent locale batches/replays, exact snapshots, withheld/failed evidence,
fresh rights and production-policy refusal, invalid source input, existing-attempt
reuse barriers, and unchanged read/accounting history. The same make check-api-db
target includes these tests. No development database migration is required.

Additional PostgreSQL regressions fail the second locale insert to verify full
batch rollback, then retry safely after that synthetic failure. Corrections retain
old jobs but reject both stale events and a fresh version that has not passed
publication again. Lock-wait tests observe `pg_blocking_pids` before committing
correction/withholding/rights changes or canceling the caller; they do not assume
SQL has started after an arbitrary sleep. The tested pre-commit cancellation and
injected statement failures leave no partial identities/intents and report zero
counts. A lost commit response was not fault-injected. These are transaction tests, not
crash recovery or runtime throughput measurements. No frontend change is involved.

## Complete research abstract scope (#53)

[ADR 0034](decisions/0034-research-abstract-translations.md) accepts a separate
`research_abstract` key and `research-abstract-v1` contract. Its payload and result
contain `abstract`, never title/summary. The input fingerprint binds the whole
original (including text beyond the card excerpt), exact key and contract version.
Unknown/multiple/non-linguistic source languages are rejected, without detection.

The full original has a 32,000-rune cap and its serialized identity/input has a
32 KiB cap. Responses retain the existing 32 KiB wire bound, strict UTF-8/Unicode,
unique-field, target, fingerprint and complete JSON checks. Oversized input or
output fails, never truncates. These bounds do not certify semantic completeness.
The existing executor, jobs, leases, dispatch transaction and shared provider
ledger remain authoritative. No extra budget, token allowance or automatic retry
is added. Current DeepSeek generation explicitly refuses this scope; abstract
fixtures inject local generators only. A later provider adoption must check its
prompt/schema and complete payload against the existing 32,768 input / 4,096
output token ceilings, rather than assuming every stored abstract fits.

Migration 017 adds a separate abstract result column and scope enforcement.
Preparation captures the matching research row under the article lock; dispatch
rechecks the full captured abstract. Completion and lookup recheck publication,
exact snapshot and fresh scope permissions. Missing/mismatched metadata fails
closed. Original title/abstract records are never overwritten by translation.
Reader GET only looks up; it creates no intent, attempt or provider reservation.

Abstract jobs are enqueued only through an explicit trusted backend/offline call.
The existing publication trigger and historical reconciliation continue to select
`title_summary`; this increment does not activate automatic abstract generation.

A local Apple M5 microbenchmark with a 24,800-character synthetic ASCII abstract
measured input fingerprinting at 67.7 microseconds, 28.9 kB and 19 allocations per
operation; strict response decoding at 384 microseconds, 210 kB and 101 allocations.
These are local contract costs, not database throughput, model latency or
production capacity measurements. Run `go test ./internal/translation -run '^$'
-bench BenchmarkAbstractContract -benchmem` from `apps/api` to repeat.
