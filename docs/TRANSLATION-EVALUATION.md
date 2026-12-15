# Translation evaluation — issue #16

## Accepted method and status

**Pilot result (2026-12-15, ADR 0044).** Prompt `translate-baseline-v3` on
`deepseek-flash`:
- **Frozen corpus:** 24/24 captured with 0 mechanical failures. Bryan accepted
  meaning 24/24 and naturalness 4 or 5 on every case.
- **Fresh pt-BR challenge:** the 20 real InfoQ qualification items translated
  with 0 structural failures and meaning preserved.

Two earlier prompt versions are on record:
- v1 failed one protected check: it wrote "5 %" for "5%".
- v2 over-constrained decimal separators.

One accepted note: "execução remota" became "remote code execution".

Bryan accepted automated checks plus a one-off bilingual review of 24 synthetic
examples and the rubric below (ADR 0015). This calibrates a model/prompt candidate;
it does not add manual review to the production publication flow.

PR #39 merged the dormant provider/budget slice as fb57c4e after Go, frontend and
PostgreSQL CI and author-side review. This increment prepares local evaluation
artifacts only. No provider call, new activation switch, paid judge, scheduling,
source admission or production rejection rule is enabled. No real model output or
real quality score exists yet. The current translation prompt remains unchanged.

## Acceptance rubric

All conditions apply to the complete fixed sample; missing or invalid responses
stay in the denominator. Do not discard failed cases, select the best response or
average a serious mistake away.

| Dimension | Required result | Blocking examples |
| --- | --- | --- |
| Contract | 24/24 satisfy strict Go decoding and exact input/target/version | Unknown/control fields, stale input, truncated/blank/oversized output, invented summary for empty original |
| Protected text | 24/24 preserve explicitly annotated identifiers and occurrence counts in their original fields | Changed command, product version, canonical unit/threshold or currency amount |
| Meaning | 24/24 faithful, with no material omission, invention or reversal | Negation lost; association becomes causation; attributed vendor claim becomes fact; beta becomes general availability; preprint becomes peer reviewed |
| Language | 24/24 use the requested locale for prose | Original prose left untranslated, wrong target, unsuitable regional terminology |
| Naturalness | At least 23/24 score 4 or 5 | Widespread literal phrasing, broken grammar or hard-to-follow prose |

Naturalness: 1 = unreadable; 2 = substantial grammar/phrasing problems; 3 =
understandable but noticeably awkward; 4 = natural and clear with minor style
adjustments; 5 = fluent and technically precise. A fluent wrong claim still fails
meaning. Code, names and conventional technical terms need not be translated.
Review title and summary together, recording short reasons rather than hidden
reasoning or a generic confidence percentage.

A bilingual reviewer compares the source, observed output and per-case expectations.
The authored reference is an example, not an exact-match answer. Meaning or language
marked uncertain blocks acceptance until resolved; disagreement is recorded rather
than silently averaged. If necessary, seek a second bilingual assessment later;
no additional agent or judge has been invoked here. Reviewer names are self-declared
artifact metadata, not authenticated independent sign-off.

Automated protected-text checks cover only explicitly annotated canonical spans.
They cannot establish meaning, language, qualification or factual truth. Formatting
localization can be legitimate outside those spans. If a case invariant is wrong,
version and rerun the evaluation; do not quietly waive it after seeing results.
A regression test removes a negation while retaining every protected identifier:
mechanical checks pass and the result still requires semantic review.

## Corpus and reproducibility

internal/translationeval/fixtures/cases.json contains 24 authored fictional source/
reference pairs, four per direction: en→pt-BR, en→es, pt→en, pt→es, es→en, es→pt-BR.
Each has explicit expectations. Coverage includes attribution, numbers/units,
commands and versions, percentages, dates, empty summaries, regional variants,
preliminary research, availability, ambiguous evidence, markup and hostile input.
Fictional identifiers such as CVE-2099-0001 are test data, never real advisories.
No source feed, copyrighted full article or stored real candidate is used.

The new corpus is separate from the preceding 12 parser/adapter fixtures, which
remain unchanged. Both are public authored development data. Neither is a hidden
holdout. Do not train/optimize on a set and present the same set as independent
quality evidence. A fresh challenge set must be prepared before later activation.

The plan hashes exact dataset bytes, the frozen prompt and response schema. Each
case also uses the existing Go InputID bound to the synthetic source/key/target.
Only source payloads enter the model input; references, rubrics and reviewer data
stay outside it. Reordering or changing cases, prompt or schema invalidates the
associated artifact identity. A hash proves matching supplied bytes, not that a
provider generated the response or that an assessor is independent.

## Future bounded pilot — proposed, not authorized

After separately reviewing the candidate model, tokenizer bounds, current prices,
permissions for synthetic evaluation and execution code:

1. Freeze the corpus, prompt/schema hashes, candidate model and prompt version.
2. Request explicit authorization for up to 24 generation calls in one stable run,
   one response per case, no retries, under the existing USD 0.25/run ceiling and
   all shared daily/monthly/experiment limits. This is a proposed call/spend scope,
   not a cost forecast, an invoice guarantee or present authorization.
3. Use the shared PostgreSQL ledger and stable per-case attempt identities. Stop
   new dispatch on budget/pricing/accounting/transport uncertainty, structural
   failure or protected-text failure. An incomplete run cannot pass the rubric.
4. Capture model content and controlled provider/usage metadata locally; keep
   credentials/headers/raw exception dumps out of artifacts and Git. Store future
   captures under ignored .local/translation-eval and never publish automatically.
5. Review the observed responses bilingually. Semantic/style findings may only
   become known after capture; do not claim immediate semantic stopping without
   an implemented evaluator. Record each assessment against the response hash.
6. Report every case and language direction, failed/missing cases, token usage,
   latency and estimated ledger charges. Unknown usage remains unknown. Any
   meaning error or insufficient style score blocks candidate acceptance.

Only the offline artifact tooling is in scope now; there is no live pilot runner.
A future run must still pass source admission/budget checks rather than bypassing
them with an evaluation flag. Synthetic evaluation does not expand InfoQ rights.

Passing 24 examples is a smoke test of a candidate, not evidence that all future
news will be correct. Repeatability, a fresh challenge set, unattended quality/
withholding policy, durable scheduling/recovery and explicit activation approval
remain separate work. The accepted news pipeline still has no routine manual queue.

## Offline commands and artifact format

From apps/api, prepare an input manifest without reading credentials or making
network/database calls:

```sh
go run ./cmd/translation-eval > /tmp/acelera-translation-plan.json
```

The manifest contains 24 source payloads, synthetic=true and
provider_calls_enabled=false. References/expectations remain in the corpus, never
in the generated source payload. The prompt file is hashed, not modified or sent.
A different frozen local prompt can be supplied explicitly with -prompt.

Score a locally captured response artifact and optional review file:

```sh
go run ./cmd/translation-eval \
  -responses /path/to/responses.json \
  -reviews /path/to/reviews.json > /tmp/acelera-translation-report.json
```

Responses use this shape (placeholders are intentionally not runnable responses):

```json
{
  "version": "translation-eval-v1",
  "dataset_sha256": "<from-plan>",
  "prompt_sha256": "<from-plan>",
  "schema_sha256": "<from-plan>",
  "origin": "synthetic_replay",
  "model": "synthetic-model",
  "prompt_version": "synthetic-fixture",
  "items": [{"case_id": "en-pt-attribution", "body": "<exact model content as a JSON string>"}]
}
```

body is a string containing the exact model content, including invalid JSON or
blank text. This lets failed generations count as failures instead of being
excluded by capture parsing. Exact inner UTF-8 content bytes determine the response
hash; outer JSON indentation does not. Preserve partial output after failures.
The eventual approved runner must separately retain ledger IDs, token usage and
latency; these are not invented by this offline quality report.

Reviews use this shape:

```json
{
  "items": [{
    "case_id": "en-pt-attribution",
    "response_sha256": "<response hash from report>",
    "reviewer": "<bilingual assessor identifier>",
    "meaning": "faithful",
    "language": "correct",
    "naturalness": 4,
    "notes": "<brief source/output comparison tied to this case>"
  }]
}
```

meaning accepts faithful/changed/uncertain; language accepts correct/wrong/uncertain.
Naturalness must be 1–5 and notes are required. Unknown/duplicate IDs, stale review
hashes, mismatched corpus/prompt/schema, unexpected fields, duplicate JSON keys,
invalid UTF-8, excessive nesting and artifacts above 2 MiB are rejected. Artifact
field names must use lower-case ASCII snake_case; case/Unicode-folded aliases
cannot overwrite an assessment or provenance field. Missing
cases count as incomplete; duplicate or unknown cases never increase the sample.

Statuses: incomplete, blocked, needs_semantic_review, criteria_met. The last status
means the supplied artifacts meet this pilot rubric. quality_approval is always
false: the command cannot authorize deployment, provider calls, source admission or
runtime publication. Exit 0 means plan preparation or a criteria_met report;
missing semantic review, blocked or incomplete reports exit nonzero after emitting
the report. Artifact parse/identity errors emit only a controlled error.

origin is self-declared synthetic_replay or provider_capture; model/prompt identifiers
and assessor metadata are also supplied, not independently authenticated. A replay
of authored references, even with synthetic reviewer fixtures, tests the evaluator
rather than model quality. Always retain this label and never present those reports
as real provider evidence. The evaluator accepts valid alternative translations;
it does not compare output strings for equality with references.

## Verification and limits

Go formatting/vet/race tests/build cover the corpus/plan and scorer. Negative cases
exercise changed code/numbers, wrong target/input, extra fields, empty/malformed
model output, missing/duplicate cases, stale reviews, wrong/uncertain language or
meaning, and the exact 23/24 versus 22/24 style boundary. A negation mutation that
passes token checks explicitly demonstrates their semantic limit.

The compiled CLI now has automated process-level regression tests in
cmd/translation-eval/main_test.go. One bounded build serves all cases; each process
runs outside the checkout with explicit fixture paths, a deadline and no inherited
credentials. Tests assert actual exit status, stdout report/plan and stderr for
success, missing reviews, changed meaning, incomplete capture, ambiguous fields
and reviews supplied without responses. These run in ordinary Go CI without a
provider key, database or frontend.

Both these tests and earlier smoke checks use authored synthetic reference replays:
no provider output was generated or bilingually reviewed. PostgreSQL/frontend are
not rerun locally for this isolated test increment; no production code changed.
Hosted CI for the new tests awaits an approved push. They are not model-quality
evidence or authorization to spend API credits. PR #40's evaluation implementation
merged as 7c15f03 after Go/frontend/PostgreSQL CI and independent specialist review.

The [PR #40 review](reviews/0040-translation-quality-evaluation.md) records a
reproduced field-alias defect, its regression/correction and local process timing/
peak-memory measurements. These measure the offline tool, not model quality or
production performance; the review is author-side rather than independent.

## Abstract follow-up (#53)

`internal/translation/testdata/abstract_cases.json` contains six explicitly
synthetic, authored abstract pairs covering all six pt-BR/en/es directions.
They cover terminology (ablation, null hypothesis, adversarial training), citations,
sample sizes, decimal values, intervals, negation, uncertainty and plain-text
mathematical expressions. The local contract test preserves these authored outputs
through strict decoding; it does not generate a translation or judge model quality.

Before any real evaluation, propose an independent abstract corpus and rubric:
check the complete abstract for omissions/additions, scientific modality and
negation, terminology, citation identifiers, numbers/units and equations. Include
instruction-like text as untrusted content and unsupported-size cases. Record
per-case defects and bind reviews to complete input/output hashes and prompt/schema
versions. Existing title_summary pilot scores are not abstract qualification.
The corpus size, quality threshold and any provider experiment remain proposals
requiring agreement; no paid call or production approval follows from these fixtures.
