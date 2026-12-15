# 0045 — Per-client limits on the public reading API

- Status: Accepted and implemented.
- Date: 2026-12-15
- Tracking: [#56](https://github.com/BryanPinheiro77/acelera-news/issues/56)

## Context and constraints

The reading API already had these bounds:
- query size of 2 KB;
- pages of at most 50 items;
- 5 to 10 second timeouts;
- a process-wide cap on concurrent reads, sized from the database pool.

Nothing stopped one client from taking every read slot. Requests flow Caddy →
Next.js → Go. The API port is not published (ADR 0038), so Go sees only the web
container unless the reader's address is passed on.

A legitimate reader:
- polls the feed once a minute while the tab is visible;
- bursts while scrolling and opening stories;
- often shares an IPv4 address with many others (mobile CGNAT, offices,
  schools).

## Decision

Bryan chose on 2026-12-15:

1. **Limit.** Each client gets 120 requests per minute (2 per second) with a
   burst of 60, shared by `GET /v1/articles` and
   `GET /v1/articles/{id}/reading`. `/healthz` and `/readyz` are exempt.
   Provider budgets stay separate.
2. **Identity.**
   - Caddy, the only published entry point, sets `X-Forwarded-For` to the TCP
     peer.
   - Next.js takes the last entry, keeps it only if it is a plain IP, and sends
     it as `X-Acelera-Client`. No other reader header or cookie reaches Go.
   - Go groups IPv4 by address and IPv6 by its /64.
   - An invalid value falls back to the TCP peer, so a forged header cannot
     create new buckets.
3. **Storage.** Token buckets live in memory, because one API replica runs on
   the VPS.
   - At most 100,000 clients are tracked.
   - Buckets that have fully refilled are dropped first. If that is not
     enough, arbitrary buckets are dropped, which can only grant extra tokens.
   - A restart resets the buckets.
4. **Response.** A limited request gets `429 {"status":"rate_limited"}` with
   `Retry-After` in whole seconds. Next.js returns `429
   {"error":"rate_limited"}` and forwards a `Retry-After` of 1 to 60 seconds.

## Consequences

- One abusive address can no longer starve other readers of read slots. The
  global concurrency cap still protects the database.
- A client with many IPv6 /64s or IPv4 addresses can spread its load. Stronger
  measures are needed if that is observed: an edge rate limiter or a WAF.
- Several API replicas would need a shared store, which this design does not
  cover.
- Authenticated (#17) and assistant (#34) limits will layer on top of this
  baseline.
