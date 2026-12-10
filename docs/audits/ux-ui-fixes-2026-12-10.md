# UX/UI corrections: issue #23

**Scope:** fixes authorized after the [initial audit](killer-ux-ui-2026-12-10.md).
**Tier:** T2. **Provisional process score:** 88/100 (gate 20, judgment 36,
interrogation 32). Functional and visual checks passed within the cases below;
this is not WCAG certification or a production-performance approval.

Implemented on `fix/23-reading-ux` from main in a separate Orca worktree, preserving
the active translation branch and its working tree. All ten audit findings were
addressed locally; real-record, assistive-technology and performance validation
still belong to the remaining issue #23 scope. No push or deployment occurred.

## Surfaces

| File | Surface (A/B/C) | Business variable it moves | Notes |
|---|---|---|---|
| src/app/page.tsx | A | Understanding coverage and choosing to read | Identity and hero retained |
| src/app/feed/page.tsx | B | Time to news and return continuity | Fresh Go-filtered window on return |
| src/app/articles/[id]/page.tsx | B | Reading comprehension and source identity | C region: original title requires admission |
| src/app/feed/preview/page.tsx | B | Checking density and discovery | Authored fictional content only |
| src/app/feed/preview/[id]/page.tsx | B | Checking summary layout | Authored fictional variants only |
| src/app/brand/page.tsx | B | Comparing approved identity treatments | Existing study retained |
| src/app/not-found.tsx | B | Recovering from an unavailable address | Localized, themed, feed link |
| src/app/layout.tsx | B | Stable tab preferences and accessible navigation | Existing provider retains geometry, not article records |

## Screen seen

| Route | Width | State | Result |
|---|---|---|---|
| / | 1440, 390 | Static, light/dark | Poster and typography retained; zero document overflow |
| /feed | 1440, 390 | Actual empty API response | Empty state distinct from controlled failures |
| /feed/preview | 1440, 1024, 768, 390, 320 | Authored examples | Grid/list, visible wrapping topics, zero document overflow |
| /feed/preview | 390 | English, Spanish, Portuguese | UI actions saved locale; zero document overflow |
| /feed/preview/98 | 1440, 390 | Authored translated summary | Scope heading precedes prose; original link and attribution remain |
| /articles/1 | 390 | Actual 404, then isolated unavailable/pending/failed fixtures | Admitted original title tagged en; state messages distinct; focus restored |
| /articles/194 | Stable 1195px | Browser-memory original fixture after appended feed item | Visible return and browser Back both restored seven items and scroll |
| /feed | Stable 1195px | Return failure, retry, withdrawal fixtures | Zero stale rows on failure; retry restored seven; withdrawn item absent |
| /missing-audit-route | 390 | Three interface locales | Correct translated heading, feed recovery link, zero overflow |
| /brand | 390 | Existing study | Zero overflow; standalone return target enlarged |

Measurements awaited fonts and hydrated React controls. The geometry passes use
the development server because populated previews are development-only. Orca
resets emulation during navigation, so continuity was asserted at a stable desktop
width instead of mislabeling a reset viewport as mobile. Synthetic fixtures were
removed after the checks. No published records or translation providers were used.

## Findings resolved

| Initial finding | Change | Verification |
|---|---|---|
| F01 contrast | Light accent #076b57 on existing tokens | Accent/card 5.4822:1; accent/page 5.9873:1; dark/card 10.2969:1 |
| F02 return continuity | Tab holds minimum ID and selected-row geometry; Go revalidates all returned rows | Link and browser Back: 7 items, scrollY 347; failure: 0 cached rows; retry: 7; withdrawal: 6, missing item absent |
| F03 mobile utilities | Removed redundant Feed-only row, compacted account spacing, preserved both account placeholders after theme controls | PT live header 218.19px → 110.19px at 390px |
| F04 hidden topics | Full row at intermediate widths; wrapping topic buttons | At 1024px, all destinations visible; no clipped trailing label |
| F05 preamble/repetition | Demo mechanics and reader policy use disclosures; one preview language/provenance control; scope heading before summary | PT preview first headline y847.01 → y525.40; card 555.73px → 465.72px; preview summary y1000.86 → y854.94 |
| F06 missing identity | Go projects admitted original_title independently of translation body | Service tests across original/translated/non-ready/revoked states; browser original heading retained in three non-ready states |
| F07 default 404 | Server not-found route reuses shell and dictionary | PT/EN/ES headings, correct interface language and /feed recovery |
| F08 incorrect copy | Single-publication failure messages and accurate summary/translation availability | Dictionary tests; missing/error paths distinct; direct copy lint clean |
| F09 skeleton mismatch | Multi-line title/summary reservations; reader attribution/tool geometry | Existing loading branch and source structure inspected; CLS still unmeasured |
| F10 thin links | Existing text/footer links use 44px minimum clickable height | No standalone targets below 24px in the recorded main/header/footer cases; actual buttons retain 44px |

The populated preview is deliberately fictional. Its headline/prose measurements
include the preview notice and cannot stand in for real published content. At
320px, showing every topic grows the preview header from the old clipped 226px to
302px; the first headline still moves from y931 to y617 because the long mechanics
notice is collapsed. This is an explicit discoverability tradeoff. The live feed
has no production taxonomy yet and does not inherit that eight-topic demo row.

## Gate and verification

- Go: formatting, `go vet ./...`, `go test -race ./...`, `go build ./...` passed.
  No database schema/query changed; no separate PostgreSQL integration run is claimed.
- Web: lint, typecheck, 14 behavior tests and production build passed. The added
  tests cover original-title permission boundaries and fail-closed range recovery.
- Killer: four detectors ran, zero findings. Direct dictionary/consumer copy lint
  and motion lint also reported zero. No scanner code, baseline or ignore changed.
- `corta` on preview feed/reader `main` at 390px: zero candidates. `ritmo` still
  reports heterogeneous title/metadata/tool gaps; those are not equivalent siblings
  and are not counted as confirmed defects or silently suppressed.
- Actual PT/EN/ES language actions and Enter/Escape on the article disclosure worked.
- Simulated reduced-motion media response plus a trusted theme click changed to
  dark with zero root-animation calls. The first harness attempt clicked during
  the preceding accepted theme reveal; it was rerun after the reveal completed.
  This is a simulated guard check, not a native device/browser matrix.
- Actual light/dark tokens were used for contrast calculation. No contrast claim
  is inferred from screenshot pixels.
- Final production route checks: ordinary landing/feed and localized recovery,
  with development preview routes withheld. Preview data is never enabled publicly.

The initial browser harness assumed the backend would still fail as it did during
the audit. It now returned empty/404 successfully. The harness was corrected to
use controlled browser-memory responses rather than manufacturing an application
failure. No clean result is attributed to those interrupted harness attempts.

## Judgment and adversarial follow-up

The same twelve T2 questions and F1–F6 from the initial audit remain the review
framework. Their key changes are concrete: Q2/Q16 gain less repeated metadata and
earlier headlines; Q12 now includes failed return recovery; Q13 has corrected
availability copy; Q17/F4 now include return/back/withdrawal behavior. F1 retains
shared components and Radix icons without a new UI dependency; F2 corrects the
numeric light contrast rather than merely passing token lint. F5 compacts account
placeholders while honoring their requested position. F6 prioritizes the reading
loop and recovery ahead of decoration. F3 remains incomplete for production
performance and assistive technologies.

Keep the electric N, Tektur/Archivo/Inter roles, poster and accepted circular theme
reveal. Optional marketing-headline proposals remain proposals. No rebrand,
provider, authentication mechanism or notification behavior was selected.

The provisional 88 points retain four judgment deductions for loading geometry
that approximates variable content rather than a measured CLS result, and eight
interrogation/verification deductions for real records, assistive technologies and
production performance. A passing source gate is not full product validation.

## Evidence and remaining limits

- [Mobile preview after](ux-ui-2026-12-10/after-feed-preview-mobile.png)
- [1024px preview after](ux-ui-2026-12-10/after-feed-preview-1024.png)
- [Mobile reader after](ux-ui-2026-12-10/after-reader-preview-mobile.png)
- [Recorded measurements and interactions](ux-ui-2026-12-10/after-measurements.json)

Still unverified: real published/translated data, native screen-reader behavior,
forced colors, 200% zoom/text scaling, cross-browser/low-end-device coverage and
production CWV/INP/CLS/bundle targets. Existing polling/update-overlay behavior was
preserved rather than exhaustively retested. No live translation, ingestion or
publication was activated. The new web reading parser and Go original_title
projection must be delivered together; an older response without the field fails
closed rather than guessing an original heading.
