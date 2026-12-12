# Audit: apps/web/src/components/feed-preview-content.tsx

## Surfaces

One row per screen. **Fill this in before fixing anything.** Classifying
after changing things is justifying what was already done.

- **A acquisition**: whoever is not a customer yet. Persuade, prove, convert.
- **B work**: whoever uses it every day. Speed, density, keyboard.
- **C trust**: money, permission, destructive action. It cannot lie.

Applying A instincts to a B screen is the most expensive Visant frontend mistake.

| File | Surface (A/B/C) | Business variable it moves | Notes |
|---|---|---|---|
| src/components/feed-preview-content.tsx | B | Find relevant publications without scanning every card | T2 Read/Operate; development-only fictional fixtures, no production filtering |
| src/components/preview-discovery-nav.tsx | B | Reach a content area and combine topic interests | Text disclosures in the existing header; no extra navigation bar |

## Screen seen

One row per screen OPENED, with what was seen. Without this the gate does not
open: a frozen AnimatePresence passes tsc, ESLint, motion-lint, impeccable,
audit:design and copy-lint without lighting anything up.

Each row carries: route, width, data state, and what happened.
Before measuring anything, check that the page hydrated (see
`visant-killer/references/environment.md`): half the findings of one session
were the dev server lying, not the screen.

- Baseline `/feed/preview`, 1195px, six fictional publications, light theme: hydrated language control and topic buttons; long single-row topic list clips destinations. Screenshot opened before changes on 2026-12-12.

## Findings

Resolved: fading the whole dropdown made underlying prose show through during
opening. The final animation moves the solid panel by four pixels only. A full
reload was needed because Fast Refresh retained the removed inline opacity.

## Verification

- `/feed/preview`, 1440px/dark, five news fixtures: News opened, AI + Security
  selected, two matching cards; Escape closed and restored trigger focus.
- 390px touch, dark/light, PT/ES/EN: topics available, measured targets at least
  44px high, document overflow 0px. Papers + Security produced the empty message.
  Locale changed through the cookie action, not a DOM text replacement.
- Confirmation after reload, 390px English/light and 1440px Portuguese/light:
  opaque shared surface. Reduced-motion emulation jumped to translateY(0px).
  Enter reopened after Escape. Inspected console log contained no errors.
- Production HTTP: both preview routes returned 404; development preview 200.
- Lint, 15 Node tests, typecheck/build passed after the opacity correction.
- Initial Killer wrapper: token fallback, copy and noise zero findings; its
  Impeccable lookup was unavailable. Installed Impeccable ran separately: JSON
  `[]`, exit 0. The final wrapper rerun found it and ran all four gates with zero
  findings and a complete surface report. Refine scanner: zero findings. No repo
  design gate exists; the token check uses the labeled built-in fallback.
- Production manifest: preview-unique JS chunk 19,462 bytes / 6,533 bytes gzip,
  covering all preview functionality. This is not Fluid's isolated cost or a
  before/after comparison. Real landing/feed/article manifests do not reference
  preview components. No INP/load/latency measurement was performed.

## Design interrogation

The component replaces a clipped topic strip. Text describes the rule but cannot
select interests; buttons supply the action. Readers choose an area and topics,
then read matching titles. Titles remain the strongest element; the quiet count
appears only for selected topics, never as a fabricated result metric.

Default: News, all topics, reflected by active area/Todos. OR combinations are
already resolved into results. The fictional notice prevents a database promise;
the route has no API request, so backend failure cannot become an empty success.
Empty selections explain recovery. Production failures remain outside this pilot.

Reuse: SiteHeader, tokens, Radix icons and existing theme/language controls. The
new disclosure is scoped to the approved pilot. No second bar, topic images,
marketing copy or account implementation. Progressive flow: area → topics →
reading. Keyboard and touch reach the same controls; hidden topics leave the tab
order. The next missing capability is Go discovery integration/topic URLs.

T2 frontend/motion rules and slop catalog were used; T3/revenue rules do not
apply. Source gates passed within the limits above. Screen-reader speech, broad
device coverage, factual/model quality and production performance were not
certified. No numeric overall score is claimed here.

Independent review: PR Reviewer read the full diff at dc7a651, request
msg_3e559dbc3c01, session 6dea1831-720c-4dbd-a461-006150f131a7, without
specialists/subagents. No blockers or required functional corrections. It ran
15 Node tests, lint/types in a disposable export and focused browser checks,
including override preservation/reset, keyboard/outside dismissal and live
reduced-motion changes. It inspected existing production artifacts but did not
repeat build, HTTP production probes or source scanners. The extra EOF blank
line it noted is removed in the documentation follow-up. CI remains pending an
approved push; this review does not complete production discovery in #11.

## Hover follow-up — 2026-12-12

Bryan requested hover opening after the first push. Source defect/requirement:
`PreviewDiscoveryNav` previously opened only on click. The follow-up opens on
fine-pointer mouse entry, keeps touch tap/keyboard actions, and separates hovered
area from committed results. Header/panel share the pointer dismissal region.

Browser, 1440px: hover Papers opened without changing five News results; pointer
travel to its AI topic kept the panel open; clicking selected Papers/AI (one
result). Leaving the header closed it. Escape dismissed a hover-opened panel and
Enter/Escape worked from a focused trigger. At 390px touch, hover media was false,
tap opened the panel, and document overflow was 0px. The revised screen was
opened and inspected. Lint, 15 tests, typecheck and build passed for the code.
Independent follow-up review is pending; prior review applies only to a9f1483.

PR Reviewer found an Escape focus regression at 6a2eef4 (request
msg_e9bcdc2ef146): keyboard focus on News moved to a merely hovered Papers trigger.
The correction restores focus only when it is inside the panel being hidden.
An opt-in Orca browser regression failed at the post-Escape focus assertion before
the fix and passed afterward; lint/types passed. It creates/closes its own tab.

The same review found that touch clicks were misclassified on hover-capable
devices. Activations now record the actual pointer type at pointerdown; keyboard
activation remains identified by zero click detail. A second browser regression
uses synthetic touch pointerdown/click pairs while desktop hover/fine is true:
it timed out waiting for the second tap to close before the fix, and passed
afterward. Both regressions passed together; physical hybrid hardware remains
untested. The script defaults to `orca-ide` on Linux to avoid the unrelated GNOME
screen reader command, and accepts an explicit executable override.
