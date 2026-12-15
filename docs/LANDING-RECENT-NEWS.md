# Landing recent news — issue #58

## Accepted surface brief

- Audience/job: a first-time visitor deciding whether to enter the open reading
  product. Mode: Persuade, within the established Acelera News identity.
- Placement: after the full project presentation and before the reading section.
  Up to three News entries; no Papers block, pagination or landing filters.
- Outcome: View all opens `/feed`; titles open `/articles/{id}` in the same tab;
  a separate original-source link opens a new tab. The hero remains unchanged.
- Content: only the current public Go API, with source, supplied dates, language
  and honest translation states. No fictional production fallback.
- States: static loading skeletons for slow pending work, explicit failure/retry,
  no section on an empty successful read. Three/two desktop columns and a mobile
  editorial list. Titles and summaries have a four-line visual preview limit;
  original text is preserved, and the full title remains accessible.

[ADR 0039](decisions/0039-landing-recent-news-and-motion.md) records Bryan's
placement/state choice and subsequent request for animations and hover feedback.

## Data and lifecycle

`LandingRecentNews` issues one `/api/articles?area=news&limit=3` read per mount or
platform-locale change, with `cache: no-store` and an eight-second browser bound.
The existing proxy applies its five-second bound, bounded JSON handling and
server-controlled locale; Go remains responsible for publication, News
membership and feed order. It includes security advisories under existing policy.
No new source/provider/translation execution or database mutation is introduced.

The helper validates the current localized discovery contract and rejects an
unexpected page larger than three. It never follows the continuation cursor,
reorders entries or silently treats malformed/unavailable data as empty. A ready
translation reuses the existing card labels; other states retain the original.
No date is invented when the publication date is missing.

A skeleton starts only if the real request is still pending after 300 ms; it is
static and does not impose an artificial minimum wait. Explicit retry keeps a
loading state and restores keyboard focus to the result heading, or the following
reading heading if the successful result is empty. Unmount and locale changes
abort stale requests. A persisted `pageshow` rereads a restored page. There is no
interval, visibility-based refresh or automatic retry. Displayed cards are a
request-time sample; withdrawal is applied on the next read, and the internal
reader always enforces current visibility.

## Motion and interaction

`LandingMotion` uses the existing CSS timing/easing source of truth through the
Web Animations API, adding no dependency. The existing poster settles into its
angle once when in view. The four coverage rows have one bounded group sequence.
The static hero and project content remain visible in server markup without
scripts. The optional news sample loads after hydration.
News text is never animated. Reduced-motion changes and hidden tabs cancel active
animations; observers/listeners/animations are removed on unmount. There are no
continuous effects or scroll handlers.

Landing cards expose subtle hover surfaces and keyboard focus outlines; titles,
links and CTAs retain the established mint/teal feedback. The primary CTA has
small press feedback only when reduced motion is not requested. Hover and focus
use outlines/colors rather than changing layout. Existing theme motion is intact.

## Local verification

Frontend ESLint, installed Next 16.5.1 type generation/TypeScript, 32 Node tests
and production build passed. Sixteen Chromium/WebKit E2E runs passed, using only
the opt-in synthetic Go fixture and a dedicated disposable PostgreSQL 18 instance.
Existing feed/reader journeys remain covered. No Go or migration file changed;
the full backend suite was not repeated for this frontend increment.

New cases cover the three-item public read, withheld-candidate exclusion, no
polling across 61 simulated seconds, delayed static skeletons, failed versus
empty states, keyboard retry, stale-locale/oversized/malformed rejection, request
cancellation, simulated persisted-page restoration, translation attribution,
unknown dates/empty summaries and escaped instruction-like markup. All locales,
390/1000/1440 widths, both palettes, four-line limits, keyboard/focus/hover and
reduced-motion paths were exercised. Axe checks for the new section passed;
this is not a full assistive-technology or production accessibility audit.

A baseline was inspected before editing. Two batched screenshot inspections
(desktop/mobile, dark/light) were completed; the first led to bounded mobile
previews, the second confirmed the fix. Ignored local captures in
`.impeccable/review/landing-{390,1440}-{dark,light}.png` and corresponding
`news-...png` crops use explicitly fictional test data. No fixtures enter the
application bundle. Impeccable detection and scoped motion-lint found no issues.

Two local headless Chromium motion samples (normal/reduced, one same-page anchor
interaction each) recorded no long-animation-frame entries or reduced-motion
leaks. INP was intentionally not measured (`--no-inp`, no external script).
These small local samples are not production p75 metrics, device performance
certification, or a broad stress test. Firefox was not rerun locally because its
profile launch failed on this host in the previous increment; hosted exact-head
CI must validate all configured browsers. The [independent review](reviews/0058-landing-recent-news.md) accepted the full
local diff at 359289c with no material findings and no specialists. Its 14 selected
Chromium/WebKit executions are distinct from the author's 16 runs above. Push
approval and hosted exact-head CI remain pending.
