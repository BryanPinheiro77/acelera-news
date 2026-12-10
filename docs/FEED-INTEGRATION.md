# Open feed integration

## Scope

Issue #5 connects /feed to the Go publication-filtered API. ADR 0010 records
accepted refresh and responsive layout decisions. All business/publication rules
remain in Go. Topic pages are required under #11; no topic taxonomy or filter API
is implemented here. Platform localization and translations remain separate work.

The static page mounts ArticleFeed, which loads /api/articles after hydration.
The GET route forwards to API_ORIGIN/v1/articles with only limit/before. The
server-only origin defaults to http://127.0.0.1:8080. For another local origin,
copy apps/web/.env.example to apps/web/.env.local; never include credentials or
use a NEXT_PUBLIC variable. Root .env is not automatically loaded by Next.js
running in apps/web. No browser cookies or arbitrary upstream headers are forwarded.

## Reader behavior

- Initial pending requests show static skeletons and an accessible loading message.
- Empty success explains that nothing is published; failure offers a retry.
- Rows/cards show original title, source summary, source name, original language,
  supplied dates and the original link. Missing dates stay unknown. Text is escaped;
  no source HTML is inserted. Desktop summaries have a four-line visual limit.
- Load more appends pages, preserving already loaded entries if the request fails.
- Every 60 seconds in visible tabs, re-read through the loaded lowest article ID.
  Return-to-visible can trigger a check if a minute has elapsed. Requests are
  serialized; user pagination/application cancels an in-flight background read.
- Stage refreshed content, including removed/corrected entries, behind a fixed
  update notice. Applying it restores a retained visible row's offset and moves
  keyboard focus to its link, or the heading if no row survives.
- Background failure keeps content and states that verification of updates failed;
  it never replaces a loaded view with skeletons. The next interval retries.

## Local verification — 2026-12-10

Passed npm run lint, npm test (six Node behavior tests), npm run typecheck and
npm run build. The new tests are included in make check and the existing frontend
CI job; their hosted run remains pending push/PR approval.

Node tests use isolated .invalid fixtures and a loopback HTTP server. They cover
unsafe links, unsafe integer identities, missing dates, duplicate IDs, malformed
payloads, projection of display fields, query/header isolation, controlled errors,
response size bounds, cancellation, refresh traversal, removals/corrections,
ordering/progress rejection, trimming unread older rows without skipping them
in pagination, and the 50-page ceiling. No real publisher or paid
provider is called by these tests.

Orca browser checks used a separate temporary loopback fixture service and a web
process on port 3015, never the development database. Verified initial failure,
keyboard retry, delayed initial skeleton with no animation/transition, populated
content, pagination failure/retry, escaped HTML-looking text, and original links.
Simulated elapsed time and visibility showed zero requests while hidden and a
visible-tab failure retaining all loaded rows without skeletons. Reader-applied
insertion was exercised; removal retained the visible row within one CSS pixel and restored link
focus. This was a focused behavior check, not an endurance test of the timer.

Inspected desktop 1280px and mobile 390px layouts and both palettes, with no
horizontal overflow observed. Desktop computed two columns, mobile a flat list.
Reduced-motion preference was simulated to verify immediate keyboard theme choice;
normal view-transition animation was not re-certified in this increment.
The mechanical design detector reported no findings before the final accepted
desktop-card adaptation. No full accessibility/performance certification is claimed.

The real API/Next.js route returned {"items":[],"next_before":null}; its browser
view showed the successful empty state. All real records remain withheld. No
provider calls, publication activation, scheduling or database changes were made.

## Limits

Browser operations have an eight-second deadline; upstream forwarding has a five-
second deadline and 1 MiB response bound. A background window stops at 50 pages.
Failures preserve content rather than pretending the source became empty. Pages
have no shared snapshot token, so refresh is best-effort and not an instantaneous
withdrawal guarantee. No filter state exists yet; future filters must participate
in the request/state identity. JavaScript is required to load article content;
a noscript message is provided. Application release continuity remains issue #20.

## Development-only visual preview

Bryan requested populated examples for visual review. Run make dev-web and open
http://127.0.0.1:3000/feed/preview. It reuses the same article row/card renderer
with six explicitly fictional display examples. No records are inserted, no
publication gate is bypassed, and /feed still queries the real API. The preview
uses reserved .invalid links, explains that the content/dates are fictitious and
sets noindex/nofollow. It returns 404 outside NODE_ENV=development; that production
response was checked locally after a successful lint/typecheck/build.

Bryan subsequently requested three cards per row on wide desktop (1150px+), with
two at intermediate widths and a list below 900px. The preview now includes
fictional many-to-many topic assignments and working local topic filters. These
do not change the Go article contract or select production taxonomy/query rules.
The shared feed header shows disabled account actions marked Em breve; no login,
registration or account session mechanism is implemented.

Visual follow-up verification: lint, TypeScript, six existing transport/refresh
tests and production build passed. Browser checks confirmed three columns at
1280px and a list at 390px with no horizontal overflow. Keyboard selection of IA
showed two matching fictional examples, including multi-topic labels. Account
actions are disabled and explicitly marked Em breve. The design detector reported
no findings. This does not validate production topic filtering or authentication.

Navbar follow-up: the preview now composes its topic navigation inside the shared
reading header, rather than a second bar. The logo, topics, disabled account actions
and theme control occupy one rounded enclosure. Desktop/mobile browser checks
confirmed one header, nested topic navigation, preserved keyboard filtering and
no page overflow. Small-screen topic overflow stays inside the navigation scroller.

Navbar surface/motion follow-up: removed nested topic/theme backgrounds and account
outlines. Papers is a separate fictional content-type filter, not a topic. Keyboard
selection returns one paper retaining IA and Ciência labels. Visant Killer ran all
four static detectors successfully on the two navbar components, with the built-in
token fallback. Browser corta/ritmo checks on the 390px header returned no candidates.
A normal filter change invoked one 220ms token-based animation; a simulated reduced-
motion filter change invoked none. Backgrounds inside the header are transparent.
These checks cover a fictional development preview, not live content or a complete
route/accessibility/performance audit. See [focused review](audits/navbar-2026-12-10.md).
