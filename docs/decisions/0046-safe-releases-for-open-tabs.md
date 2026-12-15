# 0046 — Safe releases for readers with an open tab

- Status: Accepted and implemented.
- Date: 2026-12-15
- Tracking: [#20](https://github.com/BryanPinheiro77/acelera-news/issues/20)

## Context and constraints

ADR 0038 chose the single Hostinger VPS, Caddy, GHCR images, the manual release
workflow, `rollout.sh` with a health check, and rollback by redeploying an
earlier SHA. The issue's open questions concerned a reader who has the site
open while a release goes out:

- **Restart gap.** Next.js restarts during a release, and Caddy answered 502
  for a few seconds.
- **Missing chunks.** A tab on the old release lazily requests hashed chunks
  under `/_next/static/` that the new image no longer contains.
- **API compatibility.** Old JavaScript keeps calling `/api/articles` and
  `/api/articles/{id}/reading` on the new server.
- **Rollback.** Migrations are forward-only, so an older image must run on a
  newer schema.
- **Indexing.** Search engines must index only the agreed domain.

## Decision

1. **No error pages during a restart.** Caddy holds a request for up to 10
   seconds (`lb_try_duration`) while Next.js restarts, instead of answering 502.
2. **Old chunks stay available.**
   - `rollout.sh` copies each release's `/_next/static` files into
     `/opt/acelera-news/static`. The file names are content hashes, so
     releases never collide.
   - Files not refreshed by a release for 14 days are removed.
   - Caddy serves these files as immutable and falls back to the live server
     for anything missing.
3. **Safe automatic reload.** Bryan chose an automatic reload at a safe moment:
   - Each web image carries its commit SHA (`NEXT_PUBLIC_RELEASE` at build,
     `ACELERA_RELEASE` at runtime), and `/api/release` reports the running
     one.
   - A tab checks only after it has been hidden for 5 minutes, and again
     every 15 minutes while it stays hidden. A visible tab is never reloaded.
   - It reloads only when the server's release differs and nothing would be
     lost. Older feed pages loaded with "load more", or a filled field in
     focus, block the reload. The new release then arrives with the next
     navigation.
   - The scroll position is saved and restored once, for the same URL, within
     an hour.
   - Filters live in the URL, so they survive the reload.
4. **Compatibility window.** Public responses from Next.js and Go change only
   additively within a 14-day window. Old clients already ignore unknown
   fields. A field is removed or renamed only after a release that stopped
   using it has been live for 14 days.
5. **Migrations: expand, then contract.**
   - A release may add tables, columns, constraints satisfied by the previous
     code, and functions.
   - Removing or renaming anything waits for a later release, after the
     previous code no longer uses it.
   - So redeploying the previous SHA is always a valid rollback.
6. **Indexing.** `robots.txt` allows crawling only when `SITE_URL` is an HTTPS
   domain. On an IP or plain HTTP it disallows everything, and `/api/` and the
   preview stay disallowed on the domain too.

## Consequences

- A release shows no error page and does not break an open tab's lazy loads.
  Hidden tabs come back on the new release at their reading position.
- A tab kept visible for a long time stays on its release until the reader
  navigates or reloads. The old assets on disk cover that time.
- Contributors must follow the additive-response and expand/contract rules.
  Reviewers check them.
- The static directory grows by one build's assets per release, about a few
  MB, and is bounded by the 14-day pruning.

## Verification (local, 2026-12-15)

Two real web images were built: release A from `main` and release B from this
change. They ran behind the production Caddyfile with the `rollout.sh` asset
step.

| Check | Result |
|---|---|
| A chunk that exists only in A, with B live and no retention | 404 from Next.js B |
| The same chunk through Caddy with retention | 200, `immutable` |
| `/api/release` on B | B's SHA |
| A page requested while Next.js was stopped for 3 s | 200 after 3.4 s, no 502 |

These parts were not exercised end to end in a browser:
- the hidden-tab reload and the scroll restore, which are covered by unit tests
  of their decision rules;
- an old client against a changed API shape, which the additive-only rule
  prevents.

A rollback uses the same asset mechanism, so it needs no separate path.
