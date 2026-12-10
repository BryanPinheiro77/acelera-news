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
    Web -. Planned article queries .-> API[Go API]
    API --> DB[(PostgreSQL)]
    Sources[Approved sources] -. Proposed collection .-> Collector[Go command]
    Collector -. Proposed persistence .-> DB
```

Solid paths represent the current foundation. Dashed paths are not implemented.
Only the readiness probe currently accesses PostgreSQL.

## Structure and boundaries

```text
apps/api/
  cmd/api/                     # Application composition and server lifecycle
  internal/
    articles/                  # Boundary only; persistence/queries pending
    collection/                # Boundary only; fetching/normalization pending
    sources/                   # Boundary only; approvals/permissions pending
    platform/config/           # Environment configuration
    platform/httpapi/          # Operational probes
apps/web/src/app/              # Landing, feed, brand study, and share metadata
docs/decisions/                # Accepted decisions and explicit proposals
compose.yaml                   # Local PostgreSQL
```

Sources will own approved source definitions and permission evidence. Collection
will fetch and normalize approved inputs. Articles will own persistence and reading
queries. HTTP handlers delegate business behavior to modules.

Start with concrete functions and types. Add interfaces at real external boundaries
or where meaningful tests need substitution. Routing uses Go's standard library;
PostgreSQL connectivity uses pgx. These are reversible foundation details.
There is no generic repository framework, message broker, or distributed queue.

The browser must not access PostgreSQL or AI credentials. Next.js will consume the
Go API for content rather than duplicate business rules. Current routes are static
with isolated client controls; they do not claim a working content integration.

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

InfoQ RSS is selected for the first implementation; no source is enabled.
No refresh interval, AI provider/model, authentication mechanism,
notification channel, hosting provider, or production budget is selected.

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
local volume and loopback port. No domain schema or migrations exist yet.

There are no enabled sources, jobs, AI calls, accounts, or notifications.
Automatic publication without manual editorial review is required; ADR 0007
proposes the validation policy. Platform language controls default news translation,
with per-article language overrides; see docs/ROADMAP.md.
Secrets belong in ignored local environment files; no AI key is needed now.
Radar Freelas is independent and untouched.
