# 0017 — Topics, content types and discovery filters

- Status: Accepted; original pure Go contract extended locally by ADR 0018
- Date: 2026-12-11

## Context and constraints

Bryan selected issue #11 after closing the offline foundation in #16. News,
papers and vulnerability coverage must support discovery without conflating
research with AI. Topic pages are required; live taxonomy persistence and filters
do not exist yet. The current feed orders by article ID descending, using an ID
boundary for pagination (ADR 0010). No collector or provider is activated here.

## Options

1. One mutually exclusive category per publication: simple to query, but cannot
   express a security paper or a paper about AI and security simultaneously.
2. Independent content type and multiple topics: slightly more storage/query work,
   with filters shared across reading areas and a consistent model for papers.
3. Separate unrelated news/research products: allows different experiences, but
   duplicates discovery logic and makes cross-topic navigation harder.

For multiple selected topics, requiring every topic narrows coverage; matching any
topic is broader discovery. A separate CVE top-level area was considered alongside
keeping advisories under the Security topic.

## Decision

Bryan accepted independent types and topics, with News and Papers as reading areas
and vulnerability advisories under Security, not a separate CVE area. Papers span
security, databases, systems and other technology research; AI is one topic.

Selected topics match any topic (OR). Selected content types match any selected
type (OR); both dimensions must match (AND). Thus AI + Security with Papers means
papers about AI or Security, not every paper and not only AI papers. News selects
news and security-advisory types; Papers selects paper. An unfiltered feed may
still include all types and unknown classification. An unknown item is not assumed
to be a news item or a paper.

Canonical topic IDs start with the existing preview's concepts: ai, security,
development, science, open-source and web. Initial type IDs are news, paper and
security-advisory, plus unknown for absent classification. IDs stay independent
of Portuguese/English/Spanish labels. Topic labels, actual routes and presentation
remain frontend work; papers' peer-review status is separate metadata, not implied
by the paper type. An article mentioning a CVE is not automatically an advisory.

## Implementation boundary

This section describes the original contract increment. ADR 0018 now specifies
the accepted storage/API/routes integration, implemented locally in the same PR.
Statements below about pending integration are historical, not current status.

`articles.NewFilter` validates, bounds, sorts and deduplicates selections into an
immutable value. `Filter.Matches` evaluates supplied classification only. It neither
classifies source text nor admits sources, publishes content or validates scientific
or vulnerability claims. Missing topics do not match an explicit topic selection;
missing type is unknown, and an invalid type fails closed. Empty dimensions impose
no restriction; explicit unknown-type selection is supported.

This increment changes no API, database, existing response, page, cursor or active
feed behavior. Before the API/schema increment, retain the existing ID-descending
order and restart pagination when filters change; cursor/filter binding and HTTP
syntax must be specified with the integration. A topic/type contract does not
establish a snapshot-consistent feed or stable pagination across reclassification.

## Consequences

Papers and advisories can share topics without sharing content types or pretending
all research is AI. Classification ingestion/persistence, topic pages, source
filters, date/language filters and HTTP cursor handling remain unimplemented.
The existing three-column desktop/mobile-list reader design still applies.

CVE collection has its own source/permissions/structured-metadata work in #46.
Official source candidates are researched separately; no catalog admission follows
from a topic or type ID. No paid calls, full-text rights or deployment are granted.

## Revisit when

Real reader behavior justifies an all-selected-topics option, initial topic coverage
needs expansion, reclassification affects paging, or source metadata requires new
types. Discuss the public taxonomy before changing its IDs or filter meaning.
