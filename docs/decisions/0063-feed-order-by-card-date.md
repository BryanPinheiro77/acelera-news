# 0063 — Feed order by the date cards show

- Status: Accepted and implemented.
- Date: 2026-12-23

## Context and constraints

The feed ordered stories by article ID, which follows collection order. A
backfill or a slow source therefore put old stories above newer ones, while
the cards showed their source dates: a reader could see a 2024 paper above
yesterday's news. Pagination cursors, the reader's saved position and the
60-second refresh ([ADR 0010](0010-open-feed-api-and-refresh.md)) all
relied on descending IDs.

## Options

| Option | Tradeoff |
| --- | --- |
| Order by the source date cards show | Matches what readers see; pagination needs a date-and-ID position. |
| Order by collection time (current) | Simple; old backfilled items appear as new. |
| Order by a relevance score | Needs ranking design that does not exist yet. |

## Decision

Bryan chose the first option on 2026-12-23. The feed orders by `feed_at`,
newest first, with ties broken by ID. `feed_at` is the earliest of the
collection time and the first available source date: the publisher date, a
paper's announcement date, or a KEV advisory's `dateAdded`. Collection time
caps it, so a source date set in the future cannot pin a story to the top.
It is truncated to the second, so the value the API returns matches the value
it compares.

Clients opt in with `order=date` on the discovery endpoint; the reader always
does. Without it, Go keeps the descending-ID order and omits `feed_at`, so
browser tabs and proxies from before this change keep receiving the order they
validate. The legacy `before` listing stays in ID order.

A date-order cursor (version 2) carries the boundary's ID and the `feed_at` the
API emitted for it, and the next page continues strictly after that position.
Withdrawing the boundary article or correcting its date therefore cannot skip
unread rows. Version 1 (ID) and version 2 cursors are rejected in the other
order. The API returns `feed_at` on each date-ordered item, and the frontend
orders, refreshes and restores the saved position by `(feed_at, id)`. It
refuses to compare a date position with an ID position (`Feed order changed`)
instead of guessing.

## Consequences

- Backfilled and late-collected stories take their place by source date.
- A refresh rereads down to the oldest loaded position, so a newly collected
  story dated inside the loaded window appears in the update; one dated below
  it is left to pagination.
- During a release, a new reader against an old API gets a rejected query (a
  visible, retryable load failure), never silently misordered rows.
- The ordering expression crosses tables, so no index serves it: the query
  scans and sorts the matching published rows before returning a page. The
  page limit bounds the response, not that work. In the reviewer's local
  measurement (warm cache, empty metadata tables, LIMIT 20) it took about 3.5 ms
  at 5,000 published stories and 20.5 ms at 50,000, against under 0.1 ms for
  the ID order. Production holds a few hundred published stories. If the volume
  grows, persist a normalized `feed_at` column with an `(feed_at, id)` index.
