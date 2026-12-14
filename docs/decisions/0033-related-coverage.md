# 0033 — Related coverage without collapsing articles

- Status: Proposed; explicit relations and retaining every card are Bryan's selected direction
- Date: 2026-12-14
- Tracking: [#12](https://github.com/BryanPinheiro77/acelera-news/issues/12)

## Context and constraints

Collection protects article identity within a source. Different reports about an
event retain distinct article IDs, original links, dates and attribution. The
publication/evidence and discovery filter contracts already operate per article.
Related coverage is not independent corroboration, publication permission or a
reason to remove another publisher's reporting.

The issue asks for examples, a proposed grouping contract and an evaluation plan
before implementation. This increment adds documentation only: no schema,
algorithm, model, embeddings, runtime trigger or public UI.

## Options

| Option | Benefits | Costs and limits |
| --- | --- | --- |
| Explicit event relations, retaining all article cards | Explainable, reversible and compatible with existing article IDs and pagination. No provider cost for a deterministic first contract. | Misses events without explicit structured identity; extracting that identity needs a separately accepted contract. |
| One expandable card per inferred event | Reduces repeated cards. | Requires representative selection, event ordering and new cursor/refresh semantics; a false merge can hide distinct reporting. |
| Text similarity or model-proposed relations | May find differently worded or multilingual coverage with sparse metadata. | Similarity does not establish the same event. Adds thresholds, evaluation and possibly provider/storage/latency costs. No such mechanism is selected. |

## Decision and pending agreement

Bryan selected explicit conservative relations, retaining all cards and original
links, with any future "Other coverage" presentation separate from this increment.
He selected this direction over collapsed event cards and text/AI similarity on
2026-12-14. This does not accept every candidate rule below or authorize code.

Recommend starting a later implementation with release-announcement relations
only. A proposed event identity includes a canonical project, exact release
version including prerelease status and an explicit action/phase. Distinguish a
planned release, release candidate, stable release, patch release and correction
about a release. A correction to the same source article remains a new version
of that article, not another publication. An independently written correction
report is separate coverage of a correction event.

Event fields must be established from admitted, permitted source data with their
own provenance. They are absent from ordinary article metadata today. A title
pattern, topic, shared URL, date or CVE alone cannot populate a trusted event key.
The existing news/evidence-source registries do not admit those fields for every
publisher. No source, factual policy or content right expands through this ADR.

Proposed rules awaiting acceptance:

- Match complete release identities within the same content type, with distinct
  article IDs and an auditable reason. Unknown/ambiguous/project/version/action
  conflicts yield no relation. Papers and advisories are separate future scopes.
- Use a seven-day difference between supplied source publication instants as a
  conservative candidate bound, inclusive at seven days. Missing/invalid dates
  and wider gaps produce no relation in this first automatic proposal. Do not
  substitute ingestion, translation, arXiv feed generation or KEV catalog dates.
  A future explicit late-follow-up rule can broaden recall after evaluation.
- Store any future relation separately from the article's identity and bind it
  to both exact article versions/hashes and the relation policy version. Each
  pair needs its own evidence; do not compute transitive groups or invent a
  representative article, authority ranking or numeric confidence percentage.
- Corrections or changed metadata make old relations stale. Current rights,
  publication visibility, scope and both bindings must be rechecked before a
  public relation appears. Hiding or removing a relation does not delete either
  article, change its publication status or lose the former relation's reason.
  A future correction/disable operation can suppress a bad relation; this is
  operational control, not a routine manual editorial approval queue.
- Keep existing per-article descending-ID pagination, counts and filters. A later
  "Other coverage" view must expose only current permitted/published articles
  matching that view's filters, with their own titles, source dates, language and
  original links. No hidden-member count, title or existence may leak. The current
  feed gains no relation field, extra query or UI through this proposal.

The exact event vocabulary, admission/extraction method, seven-day window,
field/scan/fanout bounds, relation lifecycle/storage/API and later reader affordance
need Bryan's agreement before implementation. The examples and evaluation plan
are in [related coverage](../RELATED-COVERAGE.md).

## Consequences

Readers retain access to distinct reporting, and a wrong relation can be removed
without reconstructing articles. A deterministic first scope can avoid provider
calls and infrastructure, but intentionally leaves many relationships unknown.
No estimate of real grouping accuracy or independence follows from authored cases.
Textual identity can indicate syndication without proving an event or corroboration.

A later implementation must bound candidate lookup and relation fanout instead
of comparing the full catalog with itself. Propose limits from the accepted
workload, then measure query plans, database work, payload and allocations before
enabling it. No vector database, new service or provider spending is justified by
this documentation increment.

## Revisit when

- A separately labeled sample shows useful events are missed by the identity or
  time window, or shows false associations needing a narrower scope.
- Collapsing feed cards, cross-type links, multiple event identities per article,
  late follow-ups, semantic/model suggestions or new sources are proposed.
- A relation lifecycle/API and bounded implementation plan are accepted and ready
  for synthetic failure, visibility and continuation tests.
