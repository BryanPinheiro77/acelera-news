# Translation evaluation — issue #16

## Accepted method and status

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
