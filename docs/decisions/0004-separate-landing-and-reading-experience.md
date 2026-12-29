# 0004 — Separate landing and reading experiences with shared themes

- Status: Accepted
- Date: 2026-12-09

## Context and constraints

Bryan confirmed an independent project for the AceleraDev community, separate routes
on one domain, and system-following light/dark themes. He asked to keep the landing
institutional and the feed the main product, with distinct navigation and no feed
button in the landing hero. He requested AceleraDev's observed typography, a related
but distinct palette, a custom theme control, and a lightning/pixel logo study.

## Options

1. One mixed homepage: less navigation, but mixes promotion with repeated reading.
2. Separate routes with shared components and surface-specific navigation: clear
   purpose, one app/toolchain, a coherent identity.
3. Separate sites/applications: independent delivery, more routing and operating work
   than this milestone needs.

## Decision

Use / for the landing and /feed for open reading in the same Next.js application.
The product header points to /feed; the landing uses internal anchors and selected
CTAs outside its hero. Keep About secondary in the product footer.

Offer system/light/dark themes on both routes, with persisted manual choice.
Self-host Archivo for display and Inter for body text. Use an original, related
mint/teal palette and softly rounded controls/panels.

Implement Open Graph and favicon assets and a GitHub link on the landing.
Bryan subsequently selected electric-N concept 3. Its first clean SVG reconstruction
is used consistently in the header, Open Graph, and SVG/ICO favicons. Jersey 10 at
/brand remains a typography comparison. ADR 0006 selects Tektur for the wordmark
while Archivo stays in the display role. Fluid UI adoption remains under evaluation.

## Consequences

Readers can enter the product directly without revisiting institutional content.
Shared components need explicit surface differences. Theme initialization and
hydration must be verified. Static pages do not yet demonstrate a populated feed.

## Amendment — feed button in the hero (2026-12-22)

Bryan reversed the "no feed button in the landing hero" request: the hero's
only action is now "Ver as notícias de hoje", a primary button to `/feed`,
replacing the "Conhecer o projeto" anchor. The header still links the
project and reading sections, and the other landing CTAs stay outside the
hero.

## Revisit when

Brand review selects a final logo, real articles expose density/readability issues,
or measured usage makes the route structure unsuitable.
