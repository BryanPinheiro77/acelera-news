# 0010 — Open feed API integration and reader-controlled refresh

- Status: Accepted for visible-tab polling and explicit application of updates
- Date: 2026-12-10

## Context and constraints

The open feed previously rendered only a static placeholder. Go already exposes
publication-filtered article pages. Bryan requires real loading skeletons, distinct
empty/error states and in-page updates that preserve reading. Live publication
and provider execution remain disabled. Release continuity is separate work.

## Options

1. Visible-tab polling: ordinary bounded HTTP requests, simple local operation,
   up to roughly one minute of discovery delay and repeated read traffic.
2. Server-sent events (SSE): a persistent server-to-browser connection for faster
   notices, requiring event delivery, reconnect behavior and hosting support.
3. Immediate replacement on refresh: fewer reader controls, but can move content
   while somebody is reading or selecting text.

## Decision

Bryan accepted polling every 60 seconds while the tab is visible, with a notice
that lets the reader apply the update. Do not automatically insert publications.
When returning to a visible tab, check if a minute has elapsed. Serialize feed
requests, abort on unmount, and stop background work when the tab is hidden.

The implementation uses a client reading component and a presentation-only
Next.js GET route at /api/articles. That route forwards only limit/before to the
fixed Go /v1/articles path. API_ORIGIN is server-only, defaults to local loopback
and contains no credentials. Cookies and arbitrary upstream headers are not
forwarded. Go retains all query, admission and publication business rules.

Bryan first accepted two-column desktop cards, then refined the choice to three
columns on wide desktop (1150px+), two at intermediate widths (900px+) and an
editorial list below 900px, for this feed and future dedicated topic pages. Images are optional;
no placeholder imagery is needed. Topic taxonomy/routes/query semantics remain #11.

Initial loading shows skeletons; successful emptiness and communication failures
have distinct messages. Pagination appends records without discarding existing
content. Failed background or pagination requests retain the last loaded view.
Only original permitted metadata is displayed, as escaped text, with source links
and original language. Translations are not implemented by this increment.

Refresh re-reads pages through the previously loaded lowest article ID instead of
blindly retaining removed/withdrawn rows. It stages the resulting view until the
reader applies it. Preserve the first retained visible row's viewport offset;
if that row was removed, use the next retained row, or the previous scroll offset
if none survive. Transfer focus from the dismissed action to a retained article
link, or the feed heading when no article survives. A fixed notice avoids shifting
the list when background results arrive.

## Consequences

No SSE infrastructure or new client data library is needed for the first single
feed consumer. Browser requests use the same origin; the Next.js runtime must be
able to reach Go. Initial content loads after hydration, so a no-JavaScript
message is included; server-rendered article content is a future improvement.

Go applies a two-second query timeout. The presentation forwarder uses a five-
second timeout, rejects redirects, bounds each response to 1 MiB and exposes only
controlled errors. Browser operations have an eight-second total deadline. A
background window is additionally limited to 50 pages; larger/slow windows fail
without replacing content. These read requests do not invoke collection or AI.

Pages have no shared snapshot token. This is a best-effort refresh, not an atomic
database snapshot or instantaneous withdrawal guarantee. Changes during traversal
can wait for the next refresh. Backend downtime retains previously loaded content;
the interface states that the refresh failed. No freshness certification is made.
There are no selected filters yet; later filters must join the request/state key
and survive refresh. Real publication is a prerequisite for populated real views.

## Revisit when

Measured polling load, reader freshness needs, frequently changing long reading
windows, no-JavaScript requirements, or hosting constraints justify SSE, snapshot
tokens, caching or server-rendered initial data. Safe application deployments
remain part of issue #20, not a property of this data refresh.
