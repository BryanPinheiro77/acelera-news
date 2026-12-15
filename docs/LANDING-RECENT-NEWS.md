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

## Reference-led project presentation

The landing now presents the reader's job and the project idea before explaining
specific actions: choose News/Papers and topics, open admitted summaries/abstracts
on the site, inspect original/source/date/language context, and apply feed updates
when ready. Both formats span the same four supported topics; multiple topics may
apply. Interface language and theme choices remain working reader preferences.
Evidence checking, automatic publication, translation generation, accounts,
interests, notifications and the assistant remain preparation/plans.

LandingWalkthrough is a server component with native radio selection and scoped
CSS. Three illustrative screens explain selection, internal reading and context.
The always-visible caption states that it is an interface demonstration with
illustrative content. It supplies no factual headline/source/date/count, performs
no request, and is never a fallback for the real API sample. The feed-update
notice is likewise explicitly an example. Native keyboard and no-JS operation
are tested. No new client component, dependency or animation loop was added.

The four user references were inspected in Orca beyond their heroes, including
product chapters, diagrams/screens, practical next steps and animation effects.
Adapted principles: Octo's labeled mechanism demonstration, Pulso's feature-to-
screen connection, LockIn's staged user journey/limits, NUX's cohesive narrative.
No code, assets, branding, prices, activity claims or commercial mechanisms copied.

## Motion and lifecycle

The rejected 12 px settle is replaced by an editorial composition. The outer
cover stage reveals the sheet with a clip mask over 600 ms. Masthead opacity enters
at 90 ms for 220 ms. Three whole title lines enter from below their individual line
masks at180/270/360ms, each over 600 ms. Footer opacity enters at450ms for 220 ms.
All use existing CSS timing/easing tokens; the full sequence ends by 960 ms.
No entrance rotation/scale, perpetual float, heavy blur, per-letter article
effect or new dependency. The inner cover retains static tilt and hover ownership.

The controller tracks each layer under its cover-stage owner. Hidden tabs,
reduced-motion changes, focus, removal and unmount cancel the entire composition
and release pending content. Static/no-JS/reduced-motion views remain readable.
The existing hero groups and individual scroll targets keep the 128 px inset and
once-per-mount behavior. There is no scroll-position React state or scroll handler.

The pending skeleton uses matching rounded desktop card geometry and a mobile
editorial list. Its group pulse runs only while busy/visible/motion-enabled.
The independent P2 remains fixed by matching active-shorthand specificity in the
later hidden rule. The Chromium/WebKit regression checks actual frozen animation
time and resumed time, followed by offscreen and response removal.

## Current verification and evidence

- ESLint, installed Next16.5.1 type generation/TypeScript,32 Node tests and the
  production build passed, with the preview stopped/restarted by the coordinator.
- Full loopback suite:26 passes (9 landing and 4 reader cases per Chromium/WebKit).
  After strengthening cover hidden-cancellation and native-radio focus assertions,
  those two cases passed again in both engines; application code was unchanged.
- Width 390/1000/1440, all locales, light/dark, long/missing data, source escaping,
  main-region Axe, native keyboard/FAQ/no-JS, error/retry/empty and bounded requests.
- The native demonstration stays usable without scripts and separate from an
  empty real News sample; selecting steps does not add API reads.
- Normal-speed production cover rendering was sampled through requestAnimationFrame
  and screenshots at start/200/450/750/1100ms, with a local recording. Actual
  sampled title offsets progressed from approximately 100px to0, the mask cleared,
  and no cover effects remained running after completion. The test-only paused
  keyframe capture separately verifies ordering and full hidden-tab cancellation.
- Author inspected complete desktop/mobile light/dark captures plus the walkthrough
  selection/reading/context states and cover intermediate/end/hover captures.

Ignored artifacts: .impeccable/review/landing-{390,1440}-{light,dark}.png,
killer-loading-{desktop,mobile}.png, editorial-normal-{0,200,450,750,1100}.png,
editorial-hover.png and editorial-motion-video/*.webm. The author audit records
reference inspection, current findings, detector scope and remaining suggestions.

This author implementation pass does not replace independent cumulative PR review.
The coordinator owns the existing PR Reviewer request, push approval and exact-head
hosted CI. No Firefox runtime, human screen-reader session, production INP/
conversion result, real catalog evidence, paid provider use or public deployment
is claimed. The preview's optional delay and fictional Go data remain external
to production code and under coordinator ownership.
