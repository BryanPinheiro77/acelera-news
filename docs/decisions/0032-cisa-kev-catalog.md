# 0032 — Bounded CISA KEV catalog collection

- Status: Accepted for offline collection and persistence; runtime admission disabled
- Date: 2026-12-13
- Tracking: [#46](https://github.com/BryanPinheiro77/acelera-news/issues/46)

## Context and constraints

Vulnerability advisories belong to News under Security, independently of papers
or news mentioning a CVE ([ADR 0017](0017-topic-and-content-type-filters.md)).
Broader discovery and RSS scheduling are implemented offline. No vulnerability
source is admitted and no production publication policy covers these advisories.

The official [CISA KEV mirror](https://github.com/cisagov/kev-data) publishes a
structured JSON catalog, schema and CC0 license. It describes vulnerabilities
CISA includes as exploited, not all CVEs. Its schema provides neither precise
affected-version ranges nor a CVSS score. The license distinguishes the catalog
from third-party linked content and grants no logo/endorsement rights.

## Options

| Initial source | Tradeoff |
| --- | --- |
| CISA KEV | A narrower official catalog with deterministic structured collection and explicit reuse terms. It does not provide comprehensive vulnerability coverage or all desired fields. |
| CVE Program records | Broader identity and record-state information, with additional schema/update and permission work. |
| NVD | Potential enrichment and scoring, with API/term/rate verification still required. |

| Identity integration | Tradeoff |
| --- | --- |
| Keep advisories as articles; permit the shared catalog URL only for KEV | Reuses article versioning, correction audit, visibility and classification. Requires a narrowly scoped exception to per-source URL uniqueness. |
| Separate vulnerability catalog with later feed integration | Preserves the old article constraint but creates a second content lifecycle and future projection work. |

## Decision

Bryan selected CISA KEV, approved the bounded full-catalog contract and then
explicitly selected the restricted article-model exception. Implement and test
offline with authored records, local HTTPS fixtures and isolated PostgreSQL.
Do not add a live source, operational command, schedule or translation grant.

Use only the JSON at the exact configured
[official mirror location](https://raw.githubusercontent.com/cisagov/kev-data/develop/known_exploited_vulnerabilities.json).
The accepted selection is the complete catalog without vendor filters, at most
8 MiB / 10,000 raw records / 20 seconds per HTTP request. Make one request per
execution, with no redirect, automatic retry or linked-page fetching. Prepare
conditional ETag/Last-Modified requests for that same resource and the already
accepted 15-minute cadence. Runtime integration must use the shared scheduling
boundary from [ADR 0029](0029-bounded-collection-scheduling.md); this producer does
not start that schedule or implement cross-process HTTP ownership by itself.

### Identity, fields and dates

Use source `cisa-kev` plus the exact CVE ID as identity. Articles link to the
genuine shared CISA catalog URL, without fabricated per-record links. Keep
`UNIQUE(source_id,source_entry_id)` for every source. Replace per-source URL
uniqueness with a partial unique index excluding only `cisa-kev`; a separate
check restricts KEV to the real catalog URL and valid CVE identity. Other
sources retain their existing identity behavior. The generic candidate save
path refuses KEV; only a full catalog transaction can write it.

Retain CVE, vendor/project, product, original name/description, required action,
dateAdded, dueDate, notes, CWE references and the supplied ransomware/forensic
triage assertions. Missing optional values stay unknown; unfamiliar assertion
strings remain raw. Never add guessed CVSS, affected versions, CVE rejection
status or independent factual approval. Preserve reference text, but retrieve
no third-party page. A CISA due date is not a deadline imposed on every reader.

`dateAdded` is catalog entry date, `dateReleased` is catalog release time and
local collection time is observation time. Original article publication and
per-CVE modification dates remain null because this source does not supply
them. Treat English as an explicit source default, not detected language. Keep
the full bounded original structured fields; cards use the existing short
description excerpt. Translation stays disabled in this increment.

### Atomic updates and absence

Require the entire snapshot to be valid, with its declared count, unique CVEs,
known exact field names and valid dates. Reject malformed, duplicate/conflicting,
oversized or unknown-schema input without applying partial results. A count of
zero is a valid complete empty catalog; missing/null records are not.

Serialize persistence with the existing per-source PostgreSQL advisory lock.
Use a bounded 30-second transaction and recheck the stored source configuration.
The catalog release time orders snapshots; older snapshots and equal-time
conflicting content are refused. A new catalog version alone does not revise
every advisory: content identity includes that CVE's fields and listed state,
not batch release time. Store the last observed catalog version/time separately.

Changed fields, including text beyond the card excerpt, revise the same article
and invalidate its evidence/publication via existing correction triggers. Bind
structured metadata and Security advisory classification to its exact current
version/hash. A complete valid snapshot can mark missing CVEs `listed=false`,
retaining original metadata, identity and last-present provenance. This change
also invalidates prior approval. Absence is not proof of safety, a patch or a
rejected CVE. Reappearance revises the existing identity; it never republishes.
News mentioning the same CVE remains a separate news item.

Commit candidate changes, classifications, provenance, collection counts and
HTTP validators with the catalog state. Roll back all on failure. A conditional
304 advances check freshness only against the exact committed hash/version and
validators used for its request; stale confirmations cannot overwrite newer
state. Failed work retains the prior snapshot and validators. A commit error
can be ambiguous: reload durable state before repeating an operation.

## Consequences and verification

Migration 016 is additive; applied migrations are unchanged. The official source
remains absent from `sources.Find`, and public collector construction returns
disabled before transport. No public API/UI, article reading permission,
provider budget, third-party content right or publication mechanism is enabled.

Local tests cover parser/transport limits, duplicate/invalid records, unknown
metadata, conditional requests, source refusal, cancellation, concurrent
idempotence, revision/removal/reappearance, stale snapshots and metadata bindings,
rollback including deferred commit refusal and unchanged URL rules for other
sources. Source data and assessments remain authored fixtures. These are not live
coverage, vulnerability truth, remediation efficacy or production performance tests.
See the [collector guide](../CISA-KEV.md) for operational bounds and limitations.

## Amendment — catalog record in the reader (2026-12-22)

Bryan asked for the advisory content, not only its summary. The stored record
is CISA's public catalog data, so the reader now shows it in full under
"Registro no catálogo da CISA":
- vendor and product, and the vulnerability name;
- catalog entry date, required action and due date (labelled as the deadline
  for US federal agencies);
- ransomware use, CWE references and the reference URLs from `notes`;
- a link to the CVE's NVD page.

The values stay in English and are labelled as catalog text; only the title
and summary are translated. Cards and the reader show "Adicionado ao catálogo
da CISA em" with `dateAdded` where an article has no publication date.
`published_at` itself stays null, as decided above.

## Revisit when

- Approving source/reading admission, publication policy or a real collection run.
- Adopting the shared scheduler, adding source enrichment or translating fields.
- Catalog schema/size changes, sustained storage growth or measured transaction
  time requires revisiting limits, queries or retention.
