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

Cursors still carry only the boundary article's ID; the query recomputes that
article's `feed_at`, so existing cursors remain valid. The API returns
`feed_at` on each item and the frontend orders, refreshes and restores the
saved position by `(feed_at, id)` instead of by ID alone.

## Consequences

- Backfilled and late-collected stories take their place by source date.
- A story collected today with an old source date may appear below the first
  page, so the refresh shows new items only when they sort above the newest
  loaded one.
- The ordering expression is computed per row; feed queries stay bounded by
  the page limit and the published-article filter, without a new index for now.
