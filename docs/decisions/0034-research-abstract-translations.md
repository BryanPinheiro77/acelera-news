# 0034 — Separate research abstract translations

- Status: Accepted contract; offline implementation reviewed, publication/CI pending
- Date: 2026-12-14
- Tracking: [#53](https://github.com/BryanPinheiro77/acelera-news/issues/53)

## Context and constraints

The original research abstract is distinct from the 1,000-character card excerpt.
Existing `title_summary` translation keys cannot identify or carry the full abstract.
Original reading permission does not authorize translation. arXiv metadata currently
has unknown language and the runtime source registry does not admit arXiv.

## Options

1. Extend `title_summary` with an abstract. This would change its meaning and allow
   short-card translations to be mistaken for full abstracts.
2. Add a separate scope to the existing versioned translation lifecycle. This
   preserves attempt history, leases and the shared provider budget without a
   second ledger or queue.
3. Build a separate abstract translation subsystem, duplicating those boundaries.

## Decision

Bryan accepted option 2 and the following contract before implementation:

- `research_abstract` translates the complete abstract only. The title remains
  original; no full paper, PDF, fetching, segmentation or truncation is included.
- Fresh explicit abstract-reading and abstract-translation rights are required.
  Title/summary permission alone cannot admit either operation.
- The exact article, content version, full content hash, source language, scope
  and target identify reuse. The generation input fingerprint additionally binds
  the complete original abstract and contract version. Changes beyond the card
  excerpt invalidate reuse. Missing/mismatched research metadata fails closed.
- An identified original language is required; `und`, `mul`, `mis`, `zxx` and
  missing languages are ineligible. Targets remain pt-BR, en and es, excluding
  the original language family. No language detection is introduced.
- Originals retain the existing 32,000-character research bound. Input/output
  JSON remain bounded; the existing provider token/dollar ceilings are unchanged.
  A complete abstract that cannot fit is rejected, never shortened. Size checks
  do not establish that a model can finish within its output-token allowance.
- Reuse storage, attempt/result history, jobs, leases and executor. Reader GET
  remains read-only. Ready output is rechecked for current publication, snapshot
  and rights; stale/revoked content is withheld while immutable history remains.
- Reading exposes original, translated, queued, pending, failed and unavailable
  states, machine/human attribution and an explicit original-language alternative.
- Use synthetic fixtures and local generators only. Real source admission,
  provider activation and quality qualification require separate authorization.

The official [arXiv API terms](https://info.arxiv.org/help/api/tou.html), checked
2026-12-14, identify abstracts as descriptive metadata under CC0 and allow metadata
transformation. This does not admit the source in runtime policy or grant rights
to a full paper. Existing source gates remain disabled.

## Consequences

Abstract bodies have their own JSON field and SQL column; title/summary bodies
cannot satisfy their key. The reader selects the abstract scope for admitted
research and retains the original title with its original language annotation.
Current unknown-language arXiv records remain translation-ineligible.
Synthetic checks cover scientific terminology, citations, numbers, negation and
equations; they demonstrate contract behavior, not real translation accuracy.

## Revisit when

A bounded real experiment is authorized with source rights, identified language,
provider/pricing verification and a separately approved abstract-quality evaluation.
