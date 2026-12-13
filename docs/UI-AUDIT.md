# UI Audit — Acelera News

For the expanded review of the implemented feed, internal reader, multilingual
preferences and development previews, see the [2026-12-10 UX/UI audit](audits/killer-ux-ui-2026-12-10.md).
The foundation findings and scores below are historical, not current release approval.

**Tier:** T2 routes · **Provisional score:** 80/100 · **Scope:** local foundation only.
**Verdict:** suitable for source review with the limitations below; this is not a
populated-feed, accessibility-compliance, or production-performance approval.

The score is deliberately limited: gate 20/20, judgment 32/40, interrogation 28/40.
Eight judgment points and twelve verification/interrogation points are withheld
for absent real article cases, unmeasured production experience, and the unresolved
runtime candidate below. No conversion or readership metrics were invented.

## Pending decisions

- Electric-N concept 3 was selected by Bryan and reconstructed in SVG.
- Wordmark typography follow-up: Bryan selected Tektur, recorded in ADR 0006.
- Fluid UI was evaluated for the entire product; package adoption remains proposed.
- Sitemap/indexing policy awaits a real deployment origin. No deployment is authorized.

## Surfaces

| File | Surface (A/B/C) | Business variable it moves | Notes |
|---|---|---|---|
| src/app/page.tsx | A | Understanding the project and choosing to start reading | Institutional landing; selected CTAs outside the hero |
| src/app/feed/page.tsx | B | Time to reach content and reading clarity | Product interior; compact title and honest empty state |
| src/app/brand/page.tsx | B | Time to compare identity treatments | Unindexed study, one treatment at a time |
| src/app/layout.tsx | B | Reading comfort and consistent rendering | Shared fonts, language, and preference initialization |

## Screen seen

| Route | Width | Data state | What happened |
|---|---|---|---|
| / | 1440 and 390 | Static project introduction | Opened in Orca, both themes inspected during the build; final mobile DOM hydrated, zero document overflow |
| /feed | 1440 and 390 | Collection not implemented | Opened in Orca; product navigation, no marketing hero or fake publications; final mobile DOM hydrated, zero overflow |
| /brand | 1200 and 390 | Logo/type study | Opened in production build; original proposals and then selected symbol/type comparison; final mobile DOM hydrated, zero overflow |

Screens were warmed up, fonts awaited, and React event-prop attachment verified on
the actual theme buttons. Final mobile measurements contained 156, 95, and 80 DOM
nodes respectively, rather than an empty skeleton. Local verification used
next start, with the development server stopped before builds.

Dark/light selection, reload persistence, route navigation persistence, device
default, and accessible control names were inspected during implementation.
Final real-news best/worst-record cases cannot be verified because collection and
the article UI do not exist. The backend was stopped during static-page inspection;
no article request is made, so backend-failure rendering remains unimplemented.

## Gate

| Detector/check | Before | After |
|---|---|---|
| Impeccable | Initially unavailable to the wrapper; separately installed launcher available | Wrapper ran, zero findings |
| Token fallback | Three renderer color findings | Zero; narrowly documented ImageResponse exception |
| Copy lint | Renderer em dash and later study punctuation findings | Zero |
| Chrome noise | Two hand-drawn interface icon findings | Zero; Radix Icons reused |
| Motion lint | Zero | Zero; durations/easing centralized in CSS |
| ESLint / TypeScript / build | Internal link convention failure in initial scaffold | Passed after Link correction |
| Go vet / race tests / build | Foundation introduced | Passed |
| Document overflow at 390px | Zero | Zero on all three routes |
| Runtime spacing scan | Not run initially | Zero candidates on all three routes |
| Distribution | Missing share image, sitemap, robots | Share image exists; sitemap/robots deferred with no deployment origin |

All four killer-scan detectors ran in the final gate, using the repository-aware
token fallback. Local skill scanners are external tools, not GitHub CI steps.

## Confirmed fixes

| Finding | Where | Fix |
|---|---|---|
| Product interior used a marketing-sized heading | src/app/feed/page.tsx:15 | Replaced the acquisition heading with a compact publication title |
| Native theme menu did not match the product | src/components/theme-control.tsx:53 | Custom shared preference group with labels, pressed state, and 44px targets |
| Hand-drawn interface icons duplicated library assets | src/components/arrow.tsx:1 and theme-control.tsx:4 | Reused Radix icons; the original brand mark remains a distinct asset |
| Feed and landing shared institutional navigation | src/components/site-header.tsx:9 | Product logo/header return to /feed, with About secondary in the footer |
| Feed CTA appeared in the landing hero | src/app/page.tsx:25 | Removed from hero; selected CTAs remain later in the landing |
| Brand study wording obscured prototype status | src/components/brand-study.tsx | Shortened, factual copy and explicit typography comparison |
| Share preview had no asset | src/app/opengraph-image.tsx | Locally rendered 1200x630 image, real font, and shared symbol |

## Historical runtime candidate — retired with the cover refinement

corta-scan reports two pixels of vertical ink beyond the cover-title line box at
390px. It also reports that no ancestor clips the text. The complete letters were
visible in the screenshots. This is recorded as an unconfirmed geometry candidate,
not silently counted as either a defect or a clean scan. The subsequent landing
refinement removed this typography poster and its line boxes entirely. No global
detector rule was modified and no blanket audit-ignore was added.

## Interrogation — twelve T2 questions

| Question | Evidence and consequence |
|---|---|
| Q1: Who needs this surface? | page.tsx:18 introduces the project; feed/page.tsx:19 is the future reading space. Prioritize collection next so the product earns a repeat visit. |
| Q2: Is data shown merely because available? | feed/page.tsx:20 has no zero counters, badges, invented articles, or vanity metrics. Keep absent data absent. |
| Q3: Could a sentence replace the screen? | page.tsx:37 adds scope and source expectations beyond the hero sentence; the feed's empty state is temporary. Validate again once articles exist. |
| Q5: What decision does it support? | page.tsx:65 and :71 lead to reading. The hero has no product button per Bryan's request. |
| Q6: Is the deciding datum emphasized? | feed/page.tsx:16 emphasizes publications, not promotional claims or metrics. Article emphasis cannot yet be assessed. |
| Q7: Answer or raw material? | feed/page.tsx:22 honestly says collection is not available. It does not pretend to summarize unavailable sources. |
| Q8: Is the default defensible? | theme-control.tsx:13 and layout.tsx theme initialization preserve the accepted system preference and validate stored values. |
| Q11: Where could a number lie? | No article counts or performance claims are rendered. Future result counts must distinguish dependency failure from empty results. |
| Q12: Backend failure or zero? | There is no content fetch yet, verified with the backend stopped. Failure/error behavior is a required next-increment check, not a current success claim. |
| Q13: What promise lacks backing? | page.tsx:64 labels translation as planned. No inert account, translation, or notification controls are rendered. |
| Q16: How much chrome precedes reading? | Product header and title were compacted. The empty-state region began at approximately 323px in the measured mobile layout; no real article baseline exists yet. |
| Q17: What breaks with worst-case data? | Unknown until a permitted source and article layout exist. Do not infer long-title, date, or multilingual correctness from an empty feed. |

### Fixed block

- **F1 Reuse:** shared header, footer, preference control, and library icons. Custom
  drawing is limited to the explicitly requested original identity.
- **F2 Consistency:** token gate passed; CSS holds the paired theme values, shape,
  duration, and easing vocabulary. DESIGN.md and its sidecar record the implementation.
- **F3 Responsive/performance:** zero document overflow at actual 390px widths with
  hydrated controls. No Core Web Vitals, Lighthouse floor, or low-end-device score
  has been measured; do not report one.
- **F4 Progressive flow:** landing explanation, selected CTA, direct product reading.
  There is no account gate. Real content is still the missing activation step.
- **F5 Compact/hide/iconize:** removed the feed marketing headline; theme options
  use recognizable labeled icons. Article/source metadata must remain visible when built.
- **F6 Highest leverage next:** one permitted source and real reading data (medium),
  separate empty/loading/error states for content requests (medium), and a measured
  keyboard/accessibility/performance pass after the article UI exists (small to medium).

## Taste proposals — require Bryan's choice

| Proposal | Reason |
|---|---|
| Resolved: Tektur selected for the wordmark | Brand signature is distinct from Archivo/Inter reading typography |
| Replace the editorial cover with an actual product preview once articles exist | Demonstrate the product with truthful data rather than a permanent decorative cover |

## Detector changes and exceptions

No skill/scanner code was modified. ImageResponse cannot use browser custom
properties, so its fixed export colors carry an explicit, local raw-color exception
matching the brand tokens. The two-pixel cover candidate remains recorded above.

## Not verified

- Real source ingestion, long/multilingual article records, and backend-error content states.
- Full keyboard/screen-reader matrix, WCAG compliance, reduced-motion emulation on all devices.
- Public deployment, real sharing crawlers, canonical production URLs, sitemap/indexing policy.
- Measured route bundle budgets, Core Web Vitals, Lighthouse, or low-end-device performance.
- Cross-browser/device matrix beyond the Orca inspection.
- Independent delegated design review: this review was performed directly in the
  current session, respecting Bryan's instruction against unrequested delegation.

Open Graph PNG and ICO/SVG favicon endpoints returned successfully locally.
The ICO contains 16px, 32px, and 48px images. These asset checks do not establish
real-world crawler or platform compatibility.

## Tektur follow-up validation

The selected Tektur 600 wordmark was verified in the production browser at 390px:
the actual font loaded, the document had zero horizontal overflow, and headings/body
still resolved to Archivo/Inter. The standalone light SVG loaded its embedded
Tektur font and its text fit within the viewBox (right edge about 212 of 240 units).
The refreshed 1200x630 Open Graph image was fetched and visually inspected.
Frontend lint, types, build, and the four local skill gates passed.

## Historical landing cover and copy refinement — superseded

The landing now reuses the original 3D publication artwork in a rounded, theme-aware
panel, with responsive Next Image sources and reserved intrinsic dimensions.
Hero, topic descriptions, project introduction, and reading copy were shortened;
collection and translation remain explicitly upcoming. No feed CTA was added to
the hero. The original poster CSS and unused cover color tokens were removed.

The production build was inspected in Orca at an actual desktop width of 1195px
and mobile width of 390px, with both light and dark themes reviewed. Images loaded
and document width equaled viewport width at both measured sizes. ESLint,
TypeScript, build, and all four static design gates passed. These checks do not
establish cross-browser coverage or measured Core Web Vitals.

## Restored editorial cover and public copy

Bryan clarified that refinement should preserve the original mint TECH EM PAUTA
poster. It is restored with 20px corners, the original slight desktop rotation,
and container-relative type sizing. The 3D artwork remains exclusive to Open Graph.
The shortened copy remains, with study-project, independent-initiative, and
mentorship-disclaimer text removed from the public landing/shared footer.
Internal mentoring and project-boundary documentation still applies.

Inspected the restored poster on desktop and at 390px in Orca: all lettering was
visible, corners resolved to 20px, mobile document width remained 390px, and the
removed descriptions were absent from rendered text. ESLint, TypeScript,
production build, and all four static design gates passed. The earlier cover ink
candidate has not been rerun through the runtime detector; no clean runtime scan
is claimed for the restored version.

## Theme reveal

Adapted the Financebot landing's circular theme reveal for the shared News control.
The implementation uses a native root snapshot because the theme is a document
attribute/external store, not a React-owned subtree. No experimental React or
framework configuration was introduced. Local motion tokens preserve the 650ms
cubic-bezier(0.22, 1, 0.36, 1) effect, with the circle originating at the button's
center and covering the farthest viewport corner. Concurrent reveal requests are
ignored; skipped snapshots preserve the theme update and cleanup on unmount.

In the production Orca browser, trusted button clicks in both directions invoked
the circular animation with a measured 650ms duration. Reload retained the selected
light preference. Browser-side reduced-motion emulation and simulated absence of
startViewTransition both changed the theme with zero animation calls. These are
simulated fallback checks, not a separate legacy-browser/device matrix. ESLint,
TypeScript, production build, and the four static design gates passed.
