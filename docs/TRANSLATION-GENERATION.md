# Translation generation contract — issue #16

## Current increment

Bryan requested generation and tests without spending API credits. The initial
provider-neutral contract is implemented in internal/translation. It has no
HTTP client, database access, provider key, worker, trigger, prompt or tool access.
It neither calls Begin/Complete nor changes the already-connected read-only lookup.
Actual generation, scheduling and provider selection remain unfinished.

The proposed timing decision is in ADR 0014. A compact question is pending with
Bryan: background after publication (recommended), explicit reader request, or
Portuguese in advance with other languages on request. No choice is inferred
from the existing RSS/analysis cadence or from API credit availability.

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

A future executor must load permitted current originals from Go, check admission
and publication, capture/bind the request and recheck before dispatch. Model text
must not provide that authority. Do not construct generation inputs directly from
arbitrary browser text or mix up the request fingerprint with the provider-spend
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

No schema, frontend or database behavior changed in this increment. PostgreSQL
integration tests skip without TEST_DATABASE_URL in the ordinary Go suite; there
is no new database code requiring a separate database check here. No external API,
runtime generation, provider reservation, translation write or push is authorized
by passing this contract. Unrelated local UI audit work is preserved.

## Next decision and implementation

After timing is agreed, define the executor and its provider-neutral generation
boundary with local fakes before any paid activation. Select a translation adapter/
model and budget mapping separately. Existing provider pricing accepts specific
operations; do not disguise translation as assessment to bypass operation controls.
Review current model/tokenizer/pricing bounds before a separately approved live
experiment. Reuse the existing attempt/dollar controls rather than a second ledger.

Domain attempts, provider reservations and remote uncertainty need explicit linkage:
begin replay cannot dispatch twice, a missing output is not proof of zero cost,
and a canceled read cannot silently refund or retry a possibly dispatched call.
The reader GET remains read-only regardless of the eventual trigger. InfoQ
translation rights remain false. #6/#16 stay open; the contextual assistant is #34.
