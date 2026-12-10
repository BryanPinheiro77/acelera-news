# Architecture Overview

## Accepted foundation

Go backend, PostgreSQL, and Next.js with React and TypeScript.
See [ADR 0001](decisions/0001-modular-backend-and-web-stack.md).

Backend modules communicate in process and share one database. Next.js runs as a
separate presentation application in the same repository. A monorepo describes
source organization, not a single running process or deployment artifact.

```mermaid
flowchart LR
    Reader[Reader] --> Web[Next.js]
    Web -->|Article queries| API[Go API]
    API --> DB[(PostgreSQL)]
    Sources[InfoQ RSS] --> Collector[Go command]
    Collector --> DB
```

Solid paths represent the current foundation.
Readiness, collection/persistence and the article query access PostgreSQL.
All collected candidates remain withheld until the evidence stage exists.

## Structure and boundaries

```text
apps/api/
  cmd/api/                     # HTTP composition and server lifecycle
  cmd/collect/                 # Explicit InfoQ collection command
  cmd/migrate/                 # Explicit transactional schema migrations
  internal/
    articles/                  # Candidates, PostgreSQL persistence and public query
    collection/                # Bounded RSS/Atom fetching and normalization
    sources/                   # InfoQ admission and original-URL rules
    verification/              # Offline evidence contract and eligibility rules
    readinglanguage/           # Pure preferences and translation read plans
    translationstorage/        # Versioned translations; read-only lookup connected to reader
    reading/                   # Published summary reading, admission and language composition
    platform/deepseek/         # Dormant Search & Fetch adapter, local TLS tests
    platform/database/         # Embedded numbered migrations with checksums
    platform/config/           # Environment configuration
    platform/httpapi/          # Operational probes
apps/web/src/app/              # Landing, feed, brand study, and share metadata
docs/decisions/                # Accepted decisions and explicit proposals
compose.yaml                   # Local PostgreSQL
```

Sources own admitted publisher definitions and permission references. Collection
fetches and normalizes admitted inputs. Articles owns persistence and public reading
queries. HTTP handlers delegate business behavior to modules.

Start with concrete functions and types. Add interfaces at real external boundaries
or where meaningful tests need substitution. Routing uses Go's standard library;
PostgreSQL connectivity uses pgx. These are reversible foundation details.
There is no generic repository framework, message broker, or distributed queue.

The browser must not access PostgreSQL or AI credentials. Next.js consumes the
Go API for content rather than duplicating business rules. The feed shell is static,
with a client reading component that queries a same-origin
Next.js GET route forwarding to Go. API_ORIGIN stays server-only. ADR 0010 records
visible-tab polling, explicit application of updates and reading-position limits.

## Content integrity

- Preserve source, URL, language, publication date when supplied, and collection
  time separately. Missing dates remain unknown.
- Topics are many-to-many and separate from content type.
- Preserve research identifiers, authors, and review status where supported.
- Exact duplicates and related coverage are different problems.
- Store only permitted content; feeds and links do not imply full-text rights.
- Translations are separate, visibly labeled, tied to the source version, and
  optional. Translation failure must not hide the original.
- External content is untrusted data, including in AI prompts.

## Proposals and open choices

[ADR 0002](decisions/0002-go-collection-and-bounded-translation.md) accepts Go
RSS/Atom collection. Bounded translation and complementary DeepSeek web discovery
remain proposals. See docs/SOURCES.md for researched candidates.
[ADR 0003](decisions/0003-open-feed-and-optional-accounts.md) proposes open reading
and optional accounts/notifications.

InfoQ RSS is admitted for the first explicit collection command; candidates are
withheld pending factual-evidence validation. Other sources are not enabled.
InfoQ collection is explicit, not scheduled. Feed polling and dormant DeepSeek
adapters/budget controls are accepted; live AI evaluation and activation remain
pending. Authentication, notification delivery and hosting are not selected.

## Working assumptions and future measurements

These are planning assumptions, not observed metrics or accepted service promises:

- First local exercise: one developer, a handful of sources, no customer tenancy,
  public metadata, no reader personal data.
- Expected read-heavy usage; read/write ratio and one-year peak QPS are unknown.
  Measure before adding caches, replicas, or queues.
- Mobile and desktop public reading. Provisional mobile-4G p75 targets: LCP <=
  2,000 ms, INP <= 200 ms, CLS <= 0.1; initial route JS <= 150 KB gzip.
  Proposed Lighthouse floors: performance 90, accessibility 95; proposed WCAG 2.2 AA,
  with Codex checking implementation and Bryan reviewing behavior.
  None of these performance/accessibility targets have been measured yet.
- API latency p50/p95/p99, uptime SLO, error-budget ownership, recovery point (RPO),
  and recovery time (RTO) remain open until deployment/usage constraints are known.
  This local scaffold has no production reliability commitment.

## Current limitations

API timeouts and graceful shutdown are implemented. Liveness and readiness are
separate. Connection errors do not expose credentials. PostgreSQL uses a dedicated
local volume and loopback port. Explicit immutable migrations create sources,
articles and collection runs. New/changed candidates are withheld automatically;
metadata validity does not establish factual truth. See apps/api/README.md for
bounds, identity/update rules, cursor semantics and verification.

InfoQ is admitted for explicit collection. No jobs, AI calls, accounts or
notifications are enabled. No publication approval command exists. Offline verification contracts and an
eligibility evaluator are implemented without network or database writes; see
docs/VERIFICATION-CONTRACT.md. A dormant Search & Fetch adapter is tested locally but cannot be activated
through its exported API. Live retrieval and model assessment are pending.
Automatic publication without manual editorial review is required; ADR 0007
proposes the validation policy. Platform language controls default news translation,
with per-article language overrides; see docs/ROADMAP.md.
Secrets belong in ignored local environment files; no AI key is needed now.
Radar Freelas is independent and untouched.

The pure readinglanguage module plans per-publication targets and translation
availability from trusted supplied metadata. It has no network/store dependencies.
The reading service now composes it with a publication-filtered PostgreSQL snapshot
and fresh source/scope permissions for GET /v1/articles/{id}/reading. Next.js
provides /articles/{id} through its same-origin API proxy. The PostgreSQL translation
lookup is now connected in cmd/api; GET requests never create jobs or call a provider. Permission admission and
publication eligibility remain separate boundaries. See ARTICLE-LANGUAGE-CONTRACT.md.
