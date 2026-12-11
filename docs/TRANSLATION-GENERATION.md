# Translation generation contract — issue #16

## Current increment

Bryan accepted background generation after permitted publication (ADR 0014),
without API spending now. internal/translation implements a provider-neutral
contract and offline single-item executor. internal/translationstorage adapts
transactional capture/completion; isolated tests inject a local fake generator.
No runtime command or HTTP handler calls the executor. The existing GET reader
continues to use only read-only lookup.

No real provider, model, prompt, scheduler, queue, locale-target selection or paid
call is enabled. Source translation rights remain unchanged. Post-publication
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
new migration or frontend change; hosted CI has not run for this unpushed batch.

## Remaining integration

Select a translation adapter/model and connect shared budget reservation/dispatch
and accounting before live use. Existing provider pricing accepts specific
operations; do not disguise translation as assessment to bypass operation controls.
Review current model/tokenizer/pricing bounds before a separately approved live
experiment. Reuse the existing attempt/dollar controls rather than a second ledger.
Define eligible targets, backlog ordering, durable dispatch and reconciliation of
pending/uncertain work separately. No accepted RSS/analysis cadence implicitly
sets a translation schedule.

Domain attempts, provider reservations and remote uncertainty need explicit linkage:
begin replay cannot dispatch twice, a missing output is not proof of zero cost,
and a canceled read cannot silently refund or retry a possibly dispatched call.
The reader GET remains read-only regardless of the eventual trigger. InfoQ
translation rights remain false. #6/#16 stay open; the contextual assistant is #34.
