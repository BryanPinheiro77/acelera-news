# Landing recent news — issue #58

## Accepted surface brief

- Audience/job: a first-time visitor deciding whether to enter the open reading
  product. Mode: Persuade, within the established Acelera News identity.
- Placement: after the full project presentation and before the reading section.
  Up to three News entries; no Papers block, pagination or landing filters.
- Outcome: View all opens `/feed`; titles open `/articles/{id}` in the same tab;
  a separate original-source link opens a new tab. The hero headline and composition retain the established identity.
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

A skeleton starts only if the real request is still pending after 300 ms; its visible-only pulse
does not impose an artificial minimum wait. Explicit retry keeps a
loading state and restores keyboard focus to the result heading, or the following
reading heading if the successful result is empty. Unmount and locale changes
abort stale requests. A persisted `pageshow` rereads a restored page. There is no
interval, visibility-based refresh or automatic retry. Displayed cards are a
request-time sample; withdrawal is applied on the next read, and the internal
reader always enforces current visibility.

## Motion and product presentation

The hero copy enters as six readable blocks: three headline lines, description,
introduction link and availability note, with a shared stagger token. The mint
cover keeps its static pose and hover with a straight upward/fade entrance. Scroll reveals
target individual content blocks rather than tall sections: section introduction,
News/Papers entry points, coverage note/topic rows, News heading and individual cards, reading
overview/principles and FAQ rows. A zero-threshold observer with a 128px bottom
inset reveals each block once when its edge enters the usable viewport.

Default/server content stays visible. The controller only marks below-fold blocks
pending after feature detection, and CSS only applies that pending state when the
controller is ready and motion is allowed. No-JavaScript reading and native FAQ
disclosures still work. Keyboard focus, reduction changes and hidden tabs release
pending content and cancel active animations. Removal cancels attached effects;
unmount disconnects both observers/listeners and clears attributes. Mutation work
visits only added/removed reveal subtrees; there is no scroll handler or React
state update for scroll position.

The pending skeleton is a parameter of the existing FeedSkeleton, with the same
container border/radius/padding as landing cards and source/date, headline,
summary, topic/language/link placeholders. A single group pulse runs only while
busy, visible and allowed; it pauses in hidden tabs and ends offscreen or on
response/removal. Actual content varies in height, so this is not zero layout shift.

New server-rendered copy distinguishes News/Papers, source rights, topic filters,
language labels, open reading and planned account/publication/translation features.
Portuguese, English and Spanish have matching dictionaries. No inactive capability
is described as a running service.

## Initial local verification (before preview feedback)

Frontend ESLint, installed Next 16.5.1 type generation/TypeScript, 32 Node tests
and production build passed. Sixteen Chromium/WebKit E2E runs passed, using only
the opt-in synthetic Go fixture and a dedicated disposable PostgreSQL 18 instance.
Existing feed/reader journeys remain covered. No Go or migration file changed;
the full backend suite was not repeated for this frontend increment.

New cases cover the three-item public read, withheld-candidate exclusion, no
polling across 61 simulated seconds, delayed animated skeletons, failed versus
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
outside the repository and is not shipped or deployed.
All preview articles are fictional. Production reads remain unchanged.

## Second preview revision: layout-matched loading and stronger entrances

Bryan rejected the mismatch between rounded loading cards and editorial results,
the cover entrance, and the nearly imperceptible whole-section reveals. He
explicitly requested the Visant Killer audit and a more developed product story.
This revision implements those requests; the author audit is recorded in
[a separate report](audits/killer-landing-2026-12-14.md). Earlier independent
assessments do not certify this revision; the new cumulative review is pending.

The previous paragraph saying the demonstration proxy was not used by application
tests applies to the first revision only. This revision's browser run uses the
same production preview with synthetic API fixtures through that loopback proxy.
The proxy is external to the repository, fixed to loopback, and never shipped.

Author checks for the second revision: lint/types, 32 Node tests and production build passed. The final application build completed 17 of 18 Chromium/WebKit journeys; the remaining Chromium motion assertion read the preference before its asynchronous change event. The corrected test now checks an actual cancellation call before the zero-active assertion, and both browser motion cases passed on rerun. All other cases retain their passing result. Main-region Axe and no-JavaScript reading are included. No Firefox run is claimed. Ten final ready/loading captures were preserved under `.impeccable/review/killer-*.png`. Two tiny local normal/reduced Chromium anchor samples had no LoAF entries or reduction leaks; INP was disabled. These are not production performance measurements.

Bryan subsequently selected rounded desktop News cards. Ready cards and loading
skeletons now share the existing panel-radius token; mobile retains the editorial
list. Headline/source hierarchy and the matching geometry remain unchanged.

The subsequent radius-only change passed a fresh production build and four selected
Chromium/WebKit loading/locale/layout cases. Its ten current review captures use
`rounded-*.png`; `killer-*.png` captures predate the radius choice. No TypeScript,
request behavior or backend rule changed in this last adjustment.

Latest timing feedback: remove the intermediate headline period in all locales,
restore a straight fade/upward cover entrance without rotation or scaling, and
start scroll reveals 128px inside the viewport rather than 64px. A browser
regression checks that a block remains pending at 80px inside and enters at 200px.

News cards and editorial skeleton rows now register individually. This avoids
an offscreen second/third mobile card finishing its entrance with the first one.
The default feed renderer does not opt into landing motion. The timing browser
case also checks that the third mobile card remains pending after the first
appears, then reveals when scrolled into view.

Timing revision validation: frontend lint, installed types, 32 Node tests and
production build passed. All 20 Chromium/WebKit browser journeys passed in one
full run, including the new viewport/mobile timing regression, active reduction,
no-JS reading, main-region Axe and existing reader journeys. Scoped Impeccable
and motion lint reported no findings. Current ignored captures use timing-*.png.
Independent cumulative review remains pending; no push or live activation.

## Product-presentation feedback (2026-12-15)

Bryan clarified that both News and Papers cover the supported topics and that
internal reading must be presented as the main path. The landing now explicitly
connects both formats to the same topics, with dedicated entry links and one
full-width topic grid. It removes decorative rules above the format headings and
the vacant left coverage column. Reading principles form a row below their
introduction, and practical questions follow their heading across the available
width, avoiding another vacant title column. Mobile stacks the same groups.

Copy now leads with reading inside Acelera News. Source links remain available,
and summaries/abstracts and source reproduction permissions are stated honestly.
This does not enable full-text mirroring, collection, publication or translation
execution. Existing motion, rounded ready/loading cards, empty/error behavior and
bounded public reads retain their contracts. The earlier sparse two-column
presentation is superseded. Full cumulative independent review must use the new
head; the prior timing review was suspended after this feedback.

Presentation revision checks: lint, installed types, 32 Node tests, production build
and all 20 Chromium/WebKit journeys passed. Existing main-region Axe, timing,
no-JS, locale/layout and reader checks remain. Current ignored visual captures
use presentation-*.png. Scoped Impeccable and dictionary copy lint found no
issues. Independent review of this new cumulative head remains pending.
