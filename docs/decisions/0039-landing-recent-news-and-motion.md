# 0039 — Recent news on the landing and bounded motion

- Status: Accepted; preview feedback revision implemented, follow-up review pending
- Date: 2026-12-14
- Tracking: [#58](https://github.com/BryanPinheiro77/acelera-news/issues/58)

## Context and constraints

The landing introduces the project; the feed remains the reading product.
The accepted identity, TECH EM PAUTA poster, hero and navigation remain intact.
Published news can demonstrate the product without another collection pipeline.
No currently withheld article can be used to fill a production gap.

## Options

1. Place three news items after the hero, emphasizing immediate content.
2. Place three news items after the project presentation, preserving the existing
   introduction before offering a reading sample.
3. Add independent News and Papers blocks, increasing payload and page length.

For an empty response, either omit the section or show an explicit empty message.

## Decision

Bryan selected option 2 and omission on an empty successful response. He also
requested animations on the landing. After trying the local preview, he explicitly
requested scroll entrances, hover on the TECH EM PAUTA cover, more editorial/news
card styling and an animated loading state. These supersede the initial static
skeleton and poster/coverage-only motion treatment.

- Show up to three entries from the existing News feed after `#project` and before
  `#reading`, using the existing feed order, source attribution and supplied dates.
  Missing dates remain unknown. News includes security advisories under the
  existing Go area policy; Papers is outside this first section.
- Use three columns on wide desktop, two at intermediate widths, and an editorial
  list on mobile. Landing-only editorial cards use masthead-style source metadata,
  headline weight and newspaper rules within the existing palette. Article titles open the internal reader in the same tab; a
  separate source link opens the publisher. View all opens `/feed`. The landing
  previews visually limit titles and summaries to four lines, without changing
  stored text or the accessible title/link.
- Reuse the current bounded publication-filtered localized API and card renderer.
  The platform locale selects the existing original/translation projection;
  translation labels and original-language metadata remain truthful. Go owns
  eligibility, ordering and classification. No model or provider is invoked.
- Fetch once per opening or locale change, with explicit retry on error. No polling,
  pagination, new ranking or automatic refresh is added to the landing. Opening
  the reader always applies its current publication checks; an already displayed
  sample is a request-time snapshot rather than an instant withdrawal guarantee.
- Use pending skeletons with one subtle group pulse only while visible and motion
  is allowed, an explicit recoverable
  failure, and no section on an empty success. Never substitute fictional cards.
- The latest explicit preview feedback supersedes the cover entrance and tall
  section reveals: keep cover hover, animate hero text in readable groups, and
  reveal individual content blocks as they enter the viewport. Pending content
  may be visually deferred only after controller feature detection; static/no-JS,
  reduced-motion and keyboard reading remain accessible. Hidden tabs, removal and
  unmount cancel active motion. No scroll-position React updates or dependency.
- The loading skeleton must match the editorial cards' container geometry and
  text hierarchy. A visible-only pending pulse stops on response/removal,
  offscreen, hidden tabs or reduced motion. No production loading delay.
- Expand the presentation with working News/Papers entry points, source/original
  attribution, topic filtering, language behavior and practical questions.
  State publication/translation generation and accounts as preparation/plans,
  without invented activity counts or live-provider claims.



## Consequences

The section adds one limited public read per landing opening, rather than loading
an entire feed or background refresh loop. Skeleton-to-empty removal can change
page height; no stale placeholder is retained to imply publications exist.
All fixture content stays in isolated tests and visual-review evidence.
The hero and the product's 60-second feed polling retain their existing contracts.

## Revisit when

Real publication volume, measured landing behavior or reader feedback justifies
Papers coverage, automatic updates, a different count or placement. Hosting,
source/provider activation and paid calls require separate authorization.

Bryan subsequently selected rounded desktop News cards. Ready cards and loading
skeletons now share the existing panel-radius token; mobile retains the editorial
list. Headline/source hierarchy and the matching geometry remain unchanged.

The final preview refinement uses a fully opaque 12px horizontal cover settle,
separate from the upward text reveals, and keeps the inner static tilt/hover.
This supersedes the earlier upward/fade cover entrance: the already-painted
mint surface must not disappear at hydration. Scroll triggers remain 128px
within the viewport, and only the final hero headline line has a period.
Reduced-motion/static-reading boundaries remain.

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
head; the prior timing review was suspended after this feedback. A subsequent
copy pass combines each format heading with its entry link, states shared topics
once and invites open reading with a concrete closing CTA. Hidden-tab skeleton
pause now has sufficient specificity to override the active pulse shorthand;
browser regression checks elapsed pause time, resume, offscreen and removal.
