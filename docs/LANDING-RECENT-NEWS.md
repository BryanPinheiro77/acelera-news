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

[ADR 0041](decisions/0041-landing-recent-news-and-motion.md) records Bryan's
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

## Current presentation and motion

The reference-led project story remains: proposition, two formats with shared
topics, a three-step interface tour, actual News sample, reading controls,
available/planned capabilities, practical questions and open-reading CTA.
Formats/topics occupy one tonal chapter; a major separator introduces the tour.
The mint demo, paper News cards and green-wash reading chapter have distinct
roles without random card colors or a topic-color mapping.

LandingWalkthrough remains a server component with native radio controls and
explicitly illustrative text. A small client enhancement observes chapter
visibility, measures the panel and schedules at most one bounded read of three
labels per actual scroll frame. It never writes scroll position, moves focus,
adds data reads or re-renders React on scroll. On wide/fit screens the frame is
centered; symmetric first/last runway allows label centers to cross the actual
frame center while it remains sticky. A numbered cue and distinct selection,
paper-reading and source-context compositions identify the state. CSS grid
reserves the largest intrinsic panel height; only its content animates 300ms.

Manual selection holds across small scrolls; automatic following resumes only
after at least max(160px, 35% viewport) of further scrolling. Keyboard-visible
focus prevents automatic changes. Hidden/theme transitions suspend effects.
When the frame cannot fit (including short/narrow screens), selection is native
and manual, so reaching the panel cannot undo a choice. No-JS retains the same
native controls. Reduced motion changes the state without a spatial animation.

The cover now clips .cover-paper in its own local coordinates, inside the outer
element that owns static tilt and hover. Positive insets replace the negative
stage mask. Its existing finite sheet/masthead/whole-line/footer sequence still
ends by 960ms. No entrance rotation/scale, blur or perpetual float. The author's
updated rendered matrix covers both engines/themes and actual hover, with no
detached strip/seam observed; see the audit for reproduction limits.

Headings lift 18px over 600ms, supporting text remains anchored with opacity,
editorial entries lift 20px with a bounded sibling stagger, and the demo changes
through its separate 300ms panel transition. Re-entry is armed only after a full
exit beyond 80px and uses symmetric adaptive entrance insets (128px at normal heights). Previously read content
is not hidden offscreen; tiny reversals, theme changes and focused descendants
do not cause replay. Hidden/reduced/removal/unmount release pending text and
cancel owner effects. The ordinary feed does not opt into these entrances.

The shared theme circle remains 650ms from the selected button. UA root group/
image-pair geometry animation is disabled; snapshots use object-fit:none.
Resize, hidden tabs, reduction and unmount cancel/skip safely without losing the
preference. Same-resolved-theme, system/media and storage behavior is preserved.
Chromium/WebKit stable baselines had identity geometry; exact physical Safari
zoom and detached-strip symptoms were not reproduced and are not claimed proven.

## Very short viewport correction

A symmetric fixed 128px inset collapsed the observer root at 1195x220, leaving
.project-premise pending/opacity0 although its box was on screen. Both new
regressions failed on bd2f5ef in Chromium/WebKit: initial 220px height, and
shrinking pending content before restoring normal height.

The inset is now min(128, max(0, (height -256)/2)). Heights >=512 retain 128px;
intermediate heights keep 256px usable, and heights<=256 use the full viewport.
The same inset governs initial deferral and intersection observation. Only an
inset change rebuilds the observer on resize. Active effects are canceled;
on-screen pending elements are released/marked already seen, so restoring normal
height never re-hides or replays them. Existing80px exit hysteresis, focus,
reduction/hidden cleanup and tour short-screen fallback remain. No new scroll
listener or permanent loop.

Rendered1195x220 captures in both engines show pending:false, opacity:1 and
approximately 61.6px-tall text at the viewport top (subpixel scroll rounding under
one pixel). New tests also restore800px height and verify the existing80px-pending/
200px-enter behavior. Captures: .impeccable/review/tiny-220-{chromium,webkit}.png.

## Verification and evidence

Lint, installed Next 16.5.1 type generation/TypeScript,32 Node tests and production
builds passed. A full 38-case Chromium/WebKit run passed before the final top-inset
line changed from 0 to 128px. The exact changed source has a separate 30-case
landing/theme run, covering up/down center crossings, every chapter's full-exit
re-entry, tiny reversals, focus, reduction, hidden tabs, native short/no-JS
fallback, states/layout/locales and theme geometry/interruption.
That 30-case run passed, followed by 6 passing final theme cases with stronger device/navigation assertions; reader results from the earlier
full run are historical for this line.

Slow normal-speed crossings measured about13–15px between active label and panel
centers, with the sticky panel centered within a fraction of a pixel and unchanged
height. Normal full-page down/up recordings and role captures inspect project,
premise, formats/topics, tour, News and reading; automated replay additionally
covers direction, FAQ and closing. The latter need a genuine exit, not reversal
while they remain on screen.

Ignored artifacts under .impeccable/review include landing-{390,1440}-{light,dark}.png,
center-*-{down,up}-*-{start,mid}.png, center-scroll-video/, final-normal-*.png,
final-motion-video/, cover-final-*.png, cover-final-connectivity.json,
symmetric-role-*.png/json and symmetric-role-video/. At an early blank-paper
frame, all 8 engine/theme/hover combinations had one connected mint region.
Later title/masthead frames were inspected separately; this pixel check does
not alone establish absence of every possible compositor artifact.

The bounded localized 3-News API, pending 300ms delay, empty omission, failure/
retry, source/date/language/original/internal links, no polling/pagination and
Go policy remain unchanged. The hidden-pulse specificity fix and frozen-time/
resume regression remain required and passed author checks. Independent P2
revalidation passed independently in both Chromium and WebKit at c5077f9.

The verification above is the author implementation/general pass. A separate
[independent review](reviews/0058-landing-recent-news.md) accepted all 22 cumulative
files at c5077f9, with 48 browser executions and Node/lint/types/build; its scope,
attribution and limits remain distinct. Push approval and hosted CI are pending.
No actual
Safari/physical-device/Firefox session, human screen reader, production INP,
hosted CI, paid/live provider use or public deployment is claimed. Preview delay
and fictional fixture remain external to production code under coordinator
ownership.

The adaptive-inset correction passed 28 landing cases (14 each in Chromium/
WebKit), separate from the prior 38/30/6 results above. This clean run followed
coordinator renewal of an expired synthetic fixture; see the author audit for
scope and interrupted-run limitations.
