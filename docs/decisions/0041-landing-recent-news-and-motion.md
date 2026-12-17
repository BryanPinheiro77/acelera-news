# 0041 — Recent news on the landing and bounded motion

- Status: Accepted; implementation independently reviewed, push and exact-head CI pending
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

## Reference-led presentation and interaction refinement (2026-12-15)

Bryan requested a fuller landing informed by Octo, Pulso, LockIn and NUX, then
explicitly selected scroll-following walkthrough steps and requested clearer
chapters, distinguishable surfaces, perceptible state changes and bidirectional
entrances. This supersedes sparse presentation, tiny cover settling, once-only
reveals and identical fade/up behavior while retaining all public-data boundaries.

The project introduces its proposition, combines both format links with shared
topics, then demonstrates selection, internal admitted reading and context. The
demo stays visibly illustrative and never supplies actual news/source/date/count
or an API fallback. Native radio selection is the no-JS and short/narrow fallback.
A small client enhancement centers the panel only when its measured size fits,
follows actual step-center crossings without scroll-jacking, and respects manual/
keyboard choices. A state cue and distinct constant-height compositions make
state changes clear. Only content animates; no timer carousel or perpetual loop.

Surface roles are mint illustration, neutral editorial News and green-wash
reading explanation. Semantic chapter separation and spacing are accepted;
decorative rules above each format heading and random topic/card colors remain
rejected. Full-exit re-entry uses 80px hysteresis and symmetric 128px arrival
insets at heights>=512px, with smaller adaptive insets preserving usable space
in short viewports (zero at 256px or below). Resize must release on-screen
pending content and never re-hide it. It preserves focused/readable content
and varies by heading, anchored body,
editorial stagger and walkthrough state.

Cover masking belongs to the local paper inside the outer tilt/hover wrapper,
with positive insets and finite whole-title-line composition. Shared theme
behavior remains a circular color reveal without geometry interpolation or
snapshot resampling, with interruption fallback. Hidden/reduced/removal/unmount
cleanup and the hidden-pulse specificity/frozen-time regression remain required.

The reported physical Safari artifacts are a material validation limit; this
host's Chromium/WebKit frames/geometry do not establish exact Safari equivalence.
The existing PR Reviewer accepted the complete cumulative application head
c5077f9 and independently revalidated the P2 fix in Chromium and WebKit. See the
[review record](../reviews/0058-landing-recent-news.md) for attribution and limits.
Prior intermediate targets were superseded, not finally certified.
This presentation work authorizes no backend/provider activation, deployment,
repository-control change or push.

## Newspaper walkthrough and directional entrances (2026-12-16)

Bryan continued the local Claude presentation work and requested committing the
current landing together with the approved sharing artwork. The newspaper
supersedes the radio-panel walkthrough above. It starts folded on an introductory
front page, opens through three story/screenshot spreads and uses a damped spring
with sliced bending copies while its scroll track passes a pinned stage.

The story DOM keeps the reading order; bending copies are inert, aria-hidden
and stripped of IDs. Screenshots come from the labeled fictional development
preview and never replace real news. Desktop and phone crops are selected with
`picture`. The screenshots themselves remain Portuguese in every interface
locale, a known presentation limit. Oswald/Libre Caslon apply only to the newspaper;
Tektur/Archivo/Inter retain their established brand/product roles.

Flat pages remain available without JavaScript, with reduced motion, at widths
up to 700px, heights below 620px or whenever the measured stage cannot fit.
Bryan additionally requested a compact mobile treatment: one small masthead,
step headings and readable body text followed by complete phone screenshots,
without repeated mastheads, decorative quotes, briefs or columns. Narrow screens
also stack the reading-update explanation and example into one column.
Lenis adds landing-only inertial wheel scrolling from 768px when reduced motion
is off. Touch keeps native scrolling; the preference menu is exempt. In-page
links finish by handing keyboard focus to their destination. There is no
scroll controller in the feed or internal reader.

Entrances play going down, remain shown after passing above the viewport and
rewind only when scrolling upward until the block falls below the fold.
Small reversals do not replay them. Hidden/reduced/focused content keeps the
readability and cleanup boundaries described above. Shared footer/legal routes
are documented separately in [LEGAL-PAGES.md](../LEGAL-PAGES.md).

The sharing artwork is a separate approved static PNG: centered newspaper stack,
community logo in its picture, unchanged electric-N signature for Acelera News.
See [OPEN-GRAPH.md](../OPEN-GRAPH.md). This acceptance authorizes the local
presentation batch, not deployment, paid calls or automatic future pushes.

### Touch curvature and deferred copies (2026-12-16)

Bryan explicitly chose to retain curved paper on touch devices. Eligible touch
tablets use six bending strips per sheet; fine pointers use ten. Narrow/short
viewports and reduced motion retain the flat semantic pages described above.
The primary pointer is sampled when the effect mounts; switching input devices
does not rebuild a mounted book solely to change strip density.

Decorative copies are prepared one sheet per idle callback once the track is
about a viewport away, with on-demand creation for an earlier turn. Locale
changes rebuild the copies; cleanup and flat-mode transitions cancel preparation.
Coarse-pointer entrances substitute transform/opacity variants for section
clip-path wipes. This bounds some decorative work but makes no measured FPS,
INP or physical-device performance claim.
