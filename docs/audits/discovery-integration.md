# Discovery integration audit — local author evidence

## Surfaces

| File | Surface (A/B/C) | Business variable it moves | Notes |
|---|---|---|---|
| src/app/feed/page.tsx | B | Find relevant published news | T2; existing editorial design, real Go API |
| src/app/papers/page.tsx | B | Find research independently of AI | T2; same component/identity |
| src/app/topics/[topic]/page.tsx | B | Reach a shareable topic destination | T2; News/Papers share topic selection |
| src/components/discovery-nav.tsx | B | Apply area/topic selection without losing input access | Reuse approved hover/touch/keyboard pilot |

## Screen seen

The actual Go handler and PostgreSQL query served explicitly synthetic records in
a random isolated schema, through Next.js at loopback 3002. No development data
was published. Browser suites are opt-in, not hosted CI.

- Five discovery browser cases passed on the restored fixture: descending pagination without duplicates,
  hover without selection followed by a canonical paper/topic destination and
  browser Back, empty versus invalid filters, late responses after filter changes,
  and reader-applied refresh preserving the loaded boundary/visible anchor.
- The two existing keyboard-focus and synthetic hybrid-touch regressions passed
  against the shared disclosure in the development preview. The hybrid case is
  simulated input, not physical hardware evidence.
- Security/Papers rendered in PT/EN/ES at 1440, 950 and 390 CSS pixels, in light
  and dark themes, with results, topic/source links and URL selection retained.
  documentElement.scrollWidth never exceeded innerWidth. Theme rendering was
  selected through the DOM; this does not certify theme reveal animation. An
  initial background-tab theme-control attempt timed out awaiting dark mode;
  that pre-existing transition path was not changed or certified by this audit.
- Inspected the 390px dark screenshot: editorial rows, readable heading/prose,
  visible attribution/original-language/unknown-review labels and topic link.
  The inspected tab's console had no entries. No broad accessibility claim.

The shared approved navbar keeps its existing surface and motion implementation.
Topic chips now navigate rather than being fictional labels; paper type has no
implied peer-review status. Interface locale does not translate source text.

## Checks and limitations

Go vet, race tests/build and the full isolated PostgreSQL target passed. Frontend
lint, 19 Node tests and typecheck passed. Ordinary Go runs skip database behavior
without TEST_DATABASE_URL; only the separate database target is database evidence.
Production build and final independent review results are recorded in HANDOFF.md.

On resumption, the five discovery browser tests, two disclosure regressions,
19 Node tests, lint/types/build, Go vet/race/build and full isolated database
target passed again. The browser helper now serializes evaluated values in-page,
so string results such as `/feed` retain their type; an unavailable fixture also
fails with an explicit setup message before opening a tab.

Scoped visual scans: token fallback and chrome noise reported zero; Refine zero;
the installed standalone Impeccable launcher returned `[]`. The Killer wrapper
first could not locate Impeccable, then its subprocess failed on the dynamic
`[topic]` filename although direct invocation succeeded. Copy flagged metadata
title separators; those follow the existing browser-title convention and have
documented scoped exceptions. Do not report the wrapper as an unqualified pass.

A subsequent fixture repetition encountered unavailable PostgreSQL while the
Docker daemon disappeared; it failed and could not drop its test schema. That
database was disposable tmpfs storage. The earlier successful database run is
separate evidence; recovery/repetition must not be represented as uninterrupted
success. After the disposable database became ready again, the full PostgreSQL
target passed again and all five discovery cases passed against the tagged
fixture. No real database migration or source/provider activation occurred.

No Lighthouse, screen-reader certification, physical hybrid device, production
volume/query-plan benchmark or new bundle/INP/CPU measurement was performed.
Historical pilot chunk sizes do not measure these production routes. Real content
remains withheld; this verifies synthetic contracts/interaction, not truth,
classification quality, scientific review status or source rights.

## Review correction

PR Reviewer independently reproduced an empty-window bug at 46a7b4e: all loaded
items removed/reclassified caused older unread rows to fill the update. The new
Node regression failed before correction. The fixed caller retains its loaded
ID/Go cursor in a ref across empty applied updates; the helper returns no older
rows and preserves that continuation. Legacy numeric paging has parallel coverage.
The sixth discovery browser scenario uses actual server-issued older records as
an intercepted refresh response, then verifies empty apply, repeated refresh and
explicit Load more. This simulates reclassification at the response boundary;
database invalidation/withdrawal is verified separately by PostgreSQL tests.
Corrected-diff review pending. The initial full review ran Go/PG, 19 Node tests,
lint/types and the seven prior browser cases independently, not the frontend build.
