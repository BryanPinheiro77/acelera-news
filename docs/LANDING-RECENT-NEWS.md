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
cover remains fully opaque and settles 12px horizontally with the existing
600ms landing token and ease-out. Its static tilt and hover belong to the inner
element. The entrance never erases the already-painted mint surface or applies
rotation/scale; text keeps its separate upward reveal. Scroll reveals
target individual content blocks rather than tall sections: section introduction,
News/Papers entry points, shared coverage heading/topic rows, News heading and individual cards, reading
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

## Presentation refinement and verification (2026-12-15)

The format headings themselves link to News and Papers. Short descriptions explain
what each offers; one shared heading connects both to AI, development, security
and tech business. The introduction and reading lead omit repeated format/source
explanations. The closing invitation now names starting open reading, without a
community-contribution claim. On-site reading remains limited to admitted summaries
and abstracts; original links and future-feature disclosures remain explicit.

The author reproduced the independent hidden-tab P2 on the original be61752
production build in Chromium and WebKit: busy/visible animation shorthand
specificity (0,4,0) beat the hidden pause (0,3,0). Including the landing-recent
ancestor makes pause equally specific and later in the cascade. The new test
failed against the original build in both engines, then verifies computed pause,
actual animation play state and unchanged elapsed time, followed by resumed time,
offscreen removal and empty-response removal. Existing reduced-motion coverage
remains. A separate rendered-cover regression failed against the original build
and checks full opacity, a stable vertical anchor and restrained lateral travel.

Frontend lint, installed Next16.5.1 type generation/TypeScript, 32 Node tests and
production build passed. Final browser results are recorded in the author audit.
The first API-dependent attempt was interrupted because the bounded synthetic
fixture expired; the coordinator restored only the authorized fixture before
the clean rerun. This environment failure did not change production failure logic.

Actual production render evidence includes desktop/mobile, light/dark full-page
captures, delayed pending/error/empty/retry, all locales, long/missing text, source
escaping, main-region Axe, keyboard, no-JavaScript and motion guards. The cover
was inspected as rendered start/intermediate/end frames, rather than relying
only on animate-call spying. Captures stay ignored under .impeccable/review;
see the audit for filenames and visual-inspection limits.

This is an author implementation pass, not independent PR review. The coordinator
must obtain the existing PR Reviewer's cumulative assessment before declaring the
increment complete. No Firefox runtime, assistive-technology session, production
INP, production data, paid provider use, public deployment or hosted CI is claimed.
