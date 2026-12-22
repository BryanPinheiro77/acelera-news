# 0019 — arXiv metadata and original abstracts

- Status: Accepted scope; implementation in progress, source disabled
- Date: 2026-12-12

## Context and decision

After #11, Bryan chose #10 and accepted seven areas: cs.AI, cs.LG, cs.CL, cs.CR,
cs.DB, cs.DC and cs.SE. Collect descriptive metadata and preserve the original
abstract separately from the existing 1,000-character discovery excerpt. No PDF,
full-paper mirror, real translation or source activation is authorized.

Use the official combined Atom announcement feed for these categories, rather
than web scraping or an LLM. The legacy search API is a future alternative for
backfill; it is not needed for this bounded recurring discovery contract.
One identifier without the version suffix identifies the article. Replacements
advance the same article; cross-listings do not create a second article. Preserve
the explicit version and paper license separately from metadata reuse permission.
Journal references and DOI never establish peer review; status remains unknown.

The original abstract is bounded but not silently truncated in research storage;
oversized records are rejected. Feed cards retain a short plain-text excerpt.
Abstract changes beyond that excerpt must still invalidate the article snapshot.
Original abstract projection requires a separate `ReadAbstract` permission; the
existing summary permission never implies it. No runtime source grants this flag.
Existing title/summary translations remain a separate scope; no abstract may be
substituted into a previously checked short-summary translation key.

The source remains absent from `sources.Find`, with no operational command,
environment switch or active schedule enabling it. Development uses synthetic
Atom/local HTTP fixtures and isolated PostgreSQL, leaving records withheld.
Future activation requires explicit source/reading admission and scheduling
coordination, not just approving this implementation's push.

## Provenance and limits

The official Atom announcement feed's published field describes an announcement,
not necessarily first submission; updated describes feed generation. Preserve
those meanings instead of presenting them as original article dates. Missing
license, primary category, author structure or submission date stays unknown.
The Atom creator string is not a safe comma-delimited author list; preserve it
verbatim and preserve structured author names when actually supplied.

Choose bounded sequential retrieval, 2 MiB body / 2,000 entries / 20 seconds,
no automatic retry, at least three seconds between requests. This local limiter
cannot guarantee coordination across machines; keep live execution disabled
until a shared scheduling boundary exists. Combined feeds have a documented
2,000-result ceiling; no completeness/backfill guarantee follows from one fetch.

Amended 2026-12-22 (#134): the body bound is 8 MiB. A full announcement of
1,974 entries reached 4.3 MB, so 2 MiB rejected it and no paper was collected
that day. The 2,000-entry bound stays, matching arXiv's own ceiling.

## Alternatives and consequences

Storing only the current short excerpt loses research context and misses changes
beyond its length. Treating the abstract as full text would conflate separate
rights/content scopes. A dedicated research record keeps the existing article
identity/publication gates while preserving richer metadata. No new service,
vector database, AI agent or generic ingestion framework is required.

Revisit volume, author/abstract bounds, update conflicts and permissions before
activation. Add backfill/withdrawal reconciliation separately if live coverage
requires it; an announcement feed alone is not a complete withdrawal monitor.
