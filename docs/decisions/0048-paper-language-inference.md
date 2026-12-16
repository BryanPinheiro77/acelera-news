# 0048 — Local language inference for paper translation

- Status: Accepted and implemented ([#114](https://github.com/BryanPinheiro77/acelera-news/pull/114)); translated summaries up to 1,300 characters in [#116](https://github.com/BryanPinheiro77/acelera-news/pull/116)
- Date: 2026-12-15
- Tracking: Follow-up to ADR 0047 and issue #53

## Context and constraints

arXiv announcements do not identify their language. Collected papers have `und`,
so the existing translation planner correctly refuses them. ADR 0044 already
admits translated titles and displayed summary excerpts for admitted sources;
it does not admit complete abstracts or PDFs. Provider limits and runtime gates
remain separate from eligibility.

## Options

1. Assume all arXiv papers are English. This mislabels exceptions.
2. Infer a supported language locally, abstaining when evidence is weak.
3. Ask a provider to identify language, adding calls and a new paid boundary.

## Decision

Bryan requested continuing the local detector begun by Claude and explicitly
included recovery of already stored papers, implemented and tested offline.

- Infer en/pt/es from the validated title and complete stored abstract. Require
  eight distinct function words and twice the runner-up's count. Repetition adds
  no confidence. Anything below those thresholds remains `und`.
- Record `arxiv_function_words_v1` as inferred language evidence; unknown text
  uses `unknown`. This is a deterministic heuristic, not source metadata or a
  calibrated language detector. Unsupported or mixed languages can be ambiguous
  or misclassified; synthetic tests are not real-world accuracy qualification.
- New papers use the existing title/summary publication and translation flow.
  Originals remain unchanged. No full-abstract translation permission changes.
- Prepare a bounded, explicit recovery command for existing published arXiv
  records, using only their stored text. Preview is the default. Application
  must preserve versioned history, publication visibility and exact translation
  identity atomically; withdrawals and known-language records are excluded.
- Existing worker/provider configuration and shared spending controls remain
  unchanged. This increment makes no paid call and does not run recovery on a
  deployed database. Deployment, an actual batch and provider execution require
  their own concrete authorization.

## Consequences

Known-language papers can enter the existing translation queue; short or
ambiguous papers remain readable in the original. Language correction revises
the article snapshot, preserving prior events and translation history. A changed
language cannot reuse an earlier translation key. No provider or new dependency
is required to identify language locally.

## Revisit when

Review a labeled multilingual corpus before claiming detection accuracy. Expand
supported languages or replace the heuristic when measured errors justify it.
Complete-abstract translation remains a separate rights and quality decision.
See [operation and verification limits](../PAPER-LANGUAGE.md).
