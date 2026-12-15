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
- Keep the cover as the focal moment: its entrance and hover use different
  elements so each remains responsive. Reveal each main section once as it enters
  the viewport, including asynchronously mounted News. Content is visible in the
  default/server state; no script or animation is required to read static content.
  Whole sections move together; no character-by-character article animation.
  Reduced motion, tab visibility, removal and unmount stop or suppress effects.
  Reuse timing/easing tokens and no new motion dependency. Loading loops stop
  offscreen, hidden, after success/failure or under reduced motion; a short opacity
  handoff marks ready content. No artificial production loading delay is added.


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
