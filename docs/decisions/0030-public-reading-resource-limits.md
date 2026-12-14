# 0030 — Public reading API resource limits

- Status: Proposed
- Date: 2026-12-13
- Tracking: [#56](https://github.com/BryanPinheiro77/acelera-news/issues/56)

## Context and constraints

Open reading uses two Go route families: `GET /v1/articles` for list,
discovery and localized pages, and `GET /v1/articles/{id}/reading` for the
individual reader. The corresponding Next.js routes forward validated query
parameters without forwarding reader cookies or client identity headers.
Browser traffic reaches Next.js before Go in the intended public flow.
The production edge and trusted proxy chain remain undecided in #20.

Go limits page size to 50 and applies a two-second reader/query deadline.
The list route checks a 2 KiB query length after parsing. Next.js uses a
five-second upstream bound and bounded responses. A visible tab polls on the
accepted 60-second cadence. Loaded-window refresh can make a sequence of up
to 50 page reads. Header/read/write deadlines limit an individual HTTP
connection, and request deadlines do not cap simultaneous work.

The resource at risk is shared Go/PostgreSQL capacity, including capacity
needed by readiness and backend work. The first policy must preserve guest
reading, pagination and ordinary refresh. It does not change provider
budgets, publication or account policy.

## Threat boundaries

| Scenario | Proposed control | Verification |
| --- | --- | --- |
| Many simultaneous valid reads consume the same database pool | Cap admitted in-flight public reads before storage work, with no application wait queue | Hold a small number of synthetic reads, verify refusals do not call the repository, then release them |
| Claimed identity could be spoofed, or every reader could appear under the Next.js proxy's address | Use no forwarded or claimed identity for this first control | Different forwarding headers and cookies use the same bounded admission path |
| An abandoned request keeps a slot or the client receives an incorrect success | Release after the handler returns and propagate cancellation to bounded storage calls | Cancel an in-flight request and verify next valid reads recover without restarting |
| Increased filtering and refresh fan out into repeated expensive queries | Keep request/page bounds, check raw query length before parsing, and verify regular polling and loaded-window refresh | Exercise both route families and sequential browser paging against synthetic data |
| Refusal discloses network details or burdens health checks | Emit a fixed response and bounded diagnostics; keep probes outside reading admission | Check no-store response, released capacity, and readiness during saturation |

## Options

1. **Process-local concurrent-read cap.** One shared limit across the public
   reading routes, zero queue and no per-reader state. It protects a single Go
   process without assumptions about forwarded identities. The effective cap
   grows with replicas and does not provide cross-process or per-reader quotas.
2. **Trusted-edge per-reader request limits.** More useful for fair sharing and
   early rejection at the public boundary, after #20 defines the trusted path,
   private Go origin and policies for NAT, managed proxies and direct access.
   Retain a Go capacity cap so direct connections and internal load are bounded.
3. **Shared counters now.** A distributed limit could span replicas, at the
   cost of a shared identity contract and state allocation, expiry, consistency
   and failure handling. Persisting a counter for every read also adds load
   to the resource the first increment is meant to protect.

## Recommended first increment

Use option 1 to bound the database-backed work inside each Go process. Apply
one shared, nonblocking admission boundary across the two public reading
routes after cheap input validation and before invoking storage. Keep
`/healthz` and `/readyz` outside this boundary. Move the raw list-query size
check before decoding it. An over-capacity request returns a fixed
`503 Service Unavailable` JSON status with `Cache-Control: no-store` and
a short `Retry-After` delay. HTTP 429 is reserved for a future explicit rate
quota. Propagate a validated delay through Next.js where applicable and keep
the current readable feed/reader error behavior. A failed tab refresh should
preserve the current reading window and continue on the normal poll interval,
without a burst of additional retries.

Set the cap below the configured database connection ceiling with space
for readiness and future background work. Use a small explicit cap in
synthetic tests, then measure local response behavior across normal
pagination, loaded-window refresh and overlapping requests before choosing the
runtime default. Keep the cap configurable and bounded. Document which
operations consume a slot and when it is released. No remote address,
forwarded header, cookie, article ID or URL is used as a quota key or log
label in this first increment.

## Consequences and verification

A shared cap provides constant-size application admission state. One process
can still be occupied by a busy caller, and a deployment with multiple Go
processes must calculate the aggregate DB connection budget. This change
does not select a public rate, WAF, CDN, cache or distributed limiter.
Review #20 before exposing an origin or trusting a forwarded reader identity.
Authentication/recovery and assistant controls remain separate in #17 and
#34.

Using local requests and synthetic or disposable PostgreSQL data, test
rejection before store calls, release on cancellation and error, held
connection pressure, protected health checks, spoofed identity headers,
realistic polling/pagination and Next.js response preservation. Measure any
claimed overhead locally and describe the fixture. Do not use tests as
evidence of a production traffic capacity or a cross-replica guarantee.

## Revisit when

Revisit per-reader limits and shared state after the public ingress and
replica budget are selected and initial legitimate traffic is observed.
