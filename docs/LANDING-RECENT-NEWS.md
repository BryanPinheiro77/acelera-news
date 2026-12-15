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
- States: loading skeletons for slow pending work, explicit failure/retry,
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

After the local preview, Bryan requested stronger scroll entrances, cover hover,
news-themed cards and animated loading. The stage owns the cover entrance; its
inner poster owns the hover tilt/lift, preventing transform ownership conflicts.
An IntersectionObserver registers the main sections and reveals each once. A
MutationObserver watches only main's direct child list for optional News mounting
and unobserves removed sections. No scroll handler or per-frame JavaScript is used.
Default/server static content stays visible without scripts; only the optional
news sample requires hydration. Whole sections animate together.

A single pending skeleton-group pulse runs only for an actually pending, visible
News section when reduced motion is not requested; it pauses in hidden tabs and
ends on offscreen/removal or response. Ready News has a short opacity handoff.
There is no artificial minimum wait or production network delay. Media/visibility
changes cancel WAAPI motion, and unmount removes all observers/listeners/state.

Landing cards use editorial rules, source mastheads, headline weight and restrained
corners in the established palette, retaining all data and accessible links.
Hover/focus/press feedback does not alter document layout. Existing feed cards and
theme motion keep their behavior. No dependency, font or source policy changes.

## Initial local verification (before preview feedback)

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


## Preview-feedback revision

The initial review below applies to 359289c/bbab1a5, before this feedback revision.
The updated application passed frontend lint/types, the same 32 Node tests and
production build. Its 16 Chromium/WebKit executions now additionally check section
scroll entrances, the cover hover matrix and pending skeleton pulse/reduced-motion
suppression. The previous state/locale/geometry/reading checks remain in place.
Fresh desktop/mobile dark/light captures were inspected for the revised editorial
cards. A follow-up independent review is pending before any publication approval.

For Bryan's local demonstration only, a disposable loopback proxy adds 2.5 seconds
to the synthetic News read so the pending animation can be seen. That proxy lives
outside the repository and is not shipped, deployed or used by application tests.
All preview articles are fictional. Production reads remain unchanged.
