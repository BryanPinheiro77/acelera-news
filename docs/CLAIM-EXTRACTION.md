# Offline claim-extraction contract

Issue: [#2](https://github.com/BryanPinheiro77/acelera-news/issues/2).
Implemented in `internal/verification/extraction.go`, reusing the accepted
assessment contract's exact UTF-8 byte spans. No model prompt, provider activation,
database write or network request is introduced.

## Input and output

`ExtractionInput` includes article ID, content version and exactly the displayed
title/summary. Its snapshot hashes these fields with extraction-v2. This snapshot
is separate from the later assessment snapshot, which also includes the resulting
claim manifest and retrieved evidence.

The embedded `extraction.schema.json` describes the response:

- contract_version: extraction-v2.
- content_snapshot: the input snapshot supplied by Go, echoed unchanged.
- claims: 1–12 items with unique id, field (title or summary), start, end,
  kind and subject. Kind is one of `subject_fact`, `security`, `research`,
  `general_fact` or `attributed` ([ADR 0036](decisions/0036-broad-tech-verification-policy.md)).
  Subject names the company, project or party the claim is about or attributed
  to; it is required for `subject_fact` and `attributed` and may be empty
  otherwise. extraction-v1 manifests had no kind or subject.

Offsets are zero-based UTF-8 **byte** indexes, with an exclusive end. They are not
JavaScript UTF-16 indexes or Unicode character counts. DecodeExtraction requires
all fields explicitly (including start=0), rejects nulls, unknown/case-mismatched
keys, duplicate keys, oversized/deep/trailing JSON and stale snapshots. It reuses
Request.Validate for field/span/Unicode and complete non-whitespace text coverage.
The response cannot set evidence trust, publication flags, tool actions or rewrite
displayed text. Reconstructed claims must still be assessed against evidence.

## Semantic limits and future evaluation

The manifest must cover all displayed text, including uncertainty and attribution.
Overlapping spans are allowed where one passage contains multiple propositions.
Complete byte coverage does not prove complete semantic extraction: a compound
sentence can contain several claims even if one broad span covers it. A model
could omit a negation or condition when reasoning about a structurally valid span.
Representative semantic cases must test this separately before a live pipeline.

The Go decoder checks supplied output; it does not extract claims by itself. No
claim-extraction accuracy is measured by unit tests or fuzzing. The dormant adapter
has static baseline prompts, but they are not optimized or live-model evaluated;
the byte-offset format has not been evaluated against DeepSeek. If model outputs struggle with offsets, compare exact excerpts
resolved to spans by Go as a separate versioned contract change.

Tests cover valid Portuguese UTF-8 spans, missing/null offsets, unsupported fields,
injected privilege fields, duplicate claims, uncovered text, changed article/text
versions and malformed response bodies. The fuzz target uses malformed and valid
synthetic seeds. All run without credentials or external requests.

## Synthetic evaluation baseline

`internal/verification/testdata/synthetic_cases.json` contains 22 authored cases
with expected spans, evidence documents, assessments, outcome/reason and semantic
explanation. The companion README explains limitations and future held-out cases.
`TestSyntheticEvaluationFixtures` exercises extraction -> assessment -> policy with
these supplied outputs and checks the exact outcome and reason. It does not invoke
or score DeepSeek. Review semantic expectations before a live model experiment.

The [author-side expectation review](SEMANTIC-FIXTURE-REVIEW.md) records each case's
semantic distinction, the added summary/compound cases and remaining limitations.
Regression anchors retain summary and compound coverage. A deliberately passing
control, `TestBroadCoverageDoesNotProveSemanticCompleteness`, shows that a single
whole-title span still satisfies structural coverage for a two-proposition case.
That acceptance is a known limitation, not a correct semantic extraction. No
production policy or prompt behavior changes in this increment.
