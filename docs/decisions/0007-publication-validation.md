# 0007 — Automated publication validation and evidence

- Status: Go-controlled evidence workflow accepted; offline contract implemented; production check policy pending
- Date: 2026-12-09

## Context and constraints

Bryan selected InfoQ RSS for the first implementation and requires source and
content validation. He explicitly rejected a manual editorial queue because of
its operating burden. No human approval step or review dashboard is to be built.
Complementary DeepSeek discovery is a future experiment; paid calls remain
unauthorized. The collector and technical metadata checks now exist; candidates
remain withheld with evidence_policy_pending. A provider-neutral offline contract and deterministic eligibility evaluator now
exist, without provider calls or database publication writes. No live factual
checker, retriever or production publication policy is implemented.

Publisher reputation, content permissions, metadata validity and factual evidence
are different dimensions. Multiple sites may repeat one unsupported claim. A
model's confidence does not establish factual accuracy.

## Options

1. Automatically publish everything from admitted feeds: low operating burden,
   but publisher admission alone cannot satisfy content-verification expectations.
2. Automatically apply deterministic checks and bounded evidence checks, publishing
   only items that satisfy an agreed policy: lower manual burden with explicit
   exclusions and additional implementation, latency and possible AI cost.
3. Use an AI true/false verdict as the sole gate: easy to consume, but insufficient
   to establish factual truth, independent corroboration or reuse rights.

The former manual-review option was rejected by Bryan and is superseded here.

## Decision

Automatic processing/publication without a manual editorial queue is accepted.
Bryan selected Go-controlled Search & Fetch plus DeepSeek evidence analysis,
and authorized contract/policy tests without API spending on 2026-12-10. This
accepts the workflow for option 2. Exact source/evidence admission and production
publication policy remain open; no paid AI request is authorized.

Implemented: versioned response schema, exact request snapshot, complete claim-ID
assessment, bounded decoding, backend-owned evidence references and exact quotation
checks. The offline baseline requires admitted primary support per claim and no
contradictory results; this is a testable conservative starting point, not an
activated production policy. It returns eligibility only. See
[contract details](../VERIFICATION-CONTRACT.md) for semantic limitations and tests.

Proposed flow: admitted source -> collection -> provenance/metadata checks ->
automated evidence checks where required -> policy decision -> public feed.
Rejected, failed or inconclusive items remain outside the public feed rather
than becoming manual approval tasks. Record machine-readable reasons; retry
transient failures with bounds. Do not equate a successful fetch with verification.

Proposed checks:

- Source configuration records the canonical publisher/domain, exact feed,
  ownership/editorial evidence, permitted fields and permission evidence date.
  Initial source admission is deliberate configuration, not manual review of
  every future article. A working feed or TLS alone is not a credibility signal.
- Validate original URLs and redirects against admitted domains, attribution and
  supplied dates. Retain identifiers and collection/publication times separately.
  Missing metadata stays unknown; define which missing fields block publication.
- Treat feed HTML as untrusted data and sanitize permitted display content.
  External content cannot authorize tools, source admission or publication.
- Suppress exact duplicates while retaining related-coverage relationships.
- Distinguish reporting, vendor claims, opinion and research. When checking claims,
  record primary evidence and independent corroboration. Copies of one report do
  not count as independent evidence. A model-generated summary is not evidence.
- Research review status requires explicit evidence. arXiv presence or a DOI alone
  establishes neither peer review nor correctness of the claim.
- Record actual check results, evidence URLs, rule/model versions and timestamps.
  Avoid universal true/verified badges or invented trust percentages. Provide
  automatic withdrawal/correction handling and preserve audit history.

Translation does not verify content. Keep it separate from evidence checks and
only translate content permitted for the intended use. The initial InfoQ scope
is metadata/permitted summary plus original link; its
[copyright statement](https://www.infoq.com/guidelines/) rejects full reposting.

## Consequences

The product has no routine manual editorial workload. Conservative gates may
exclude valid stories; permissive gates can miss false ones. Automated checks
reduce risk but cannot guarantee truth. Measure exclusions, errors, corrections,
latency and useful coverage before loosening gates. Source discovery and source
admission remain different responsibilities.

## Initial evidence scope accepted on 2026-12-10

Bryan selected official Go, PostgreSQL and Kubernetes release/feature documents.
The registry admits exact host/path formats and identifies the related project.
It is enforced by the dormant Fetch adapter; no paid execution, automatic primary
flag or publication write is enabled. See docs/EVIDENCE-SOURCES.md. Kubernetes is
an evidence subject, not an infrastructure choice for Acelera News.

## Revisit when

Bryan selects the actual check/evidence policy, a bounded experiment establishes
AI utility/cost, source terms change, or observed errors justify new rules.
