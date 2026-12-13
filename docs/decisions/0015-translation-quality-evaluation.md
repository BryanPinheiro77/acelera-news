# 0015 — Translation quality evaluation

- Status: Accepted for the rubric and one-off bilingual evaluation method; offline preparation only
- Date: 2026-12-11

## Context and constraints

PR #39 merged the dormant translation provider and shared budget integration.
Contract tests verify shape, identity and accounting, not actual translation quality.
Bryan requested evaluation preparation without API spending. News publication must
remain automatic without a routine manual editorial queue. No real translation
provider execution, scheduler or new source rights are authorized.

## Options

1. Automated structural checks plus a one-off bilingual review of 24 examples.
   Makes meaning/fluency errors inspectable with no extra judge-model bill, but
   requires a small review effort and cannot establish general production accuracy.
2. Automated checks plus another model as judge. Scales assessments but introduces
   another provider/cost/prompt decision and potentially correlated blind spots.
3. Structural checks alone. Cheap and repeatable, but cannot reliably detect
   changed negation, hallucination, wrong language or loss of qualification.

## Decision

Bryan accepted option 1 for evaluation, with 24 synthetic examples: four for each
of the six directions among Portuguese, English and Spanish. Use original regional
tags where relevant. No routine per-article human review is introduced.

Acceptance requires all 24 responses to satisfy the existing contract and case
invariants, all 24 to preserve meaning and use the requested language, and at least
95% to have naturalness 4/5 or higher. This means at least 23 of 24 for naturalness.
Uncertain meaning/language judgments are unresolved failures, never assumed passes.
Any meaning-changing error blocks acceptance regardless of the style average.

Freeze source cases, expectations, prompt and response schema before the future
experiment. Keep originals, reference translations and observed outputs distinct;
references illustrate acceptable meaning, not mandatory exact wording. Bind review
notes to the exact observed response. Do not optimize the prompt in this increment.

## Consequences

A bilingual assessment can reject fluent mistranslations that exact-token checks
miss. Public authored cases are development data, not an unseen holdout or a
statistical accuracy certificate. A later fresh challenge set and repeatability
check are required before considering automatic activation. Passing the pilot does
not prove factual truth, grant source rights or authorize spending/deployment.

The eventual pilot needs a separate concrete authorization, fresh model/tokenizer/
price validation and budgeted execution. Preparing a plan or report grants none of
these permissions. Runtime automated quality/rejection policy remains separate.
See [evaluation protocol](../TRANSLATION-EVALUATION.md).

## Revisit when

Observed errors cluster by locale/topic, reviewers disagree, costs become material,
source scope expands, or evaluation requires an independent judge or larger sample.
