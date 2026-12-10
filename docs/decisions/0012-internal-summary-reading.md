# 0012 — Dedicated internal summary reading

- Status: Accepted for dedicated route, internal card navigation and summary-first scope; implemented locally
- Date: 2026-12-10

## Context and constraints

Bryan wants to read news/papers inside Acelera News in the selected language,
with per-publication language choice. The existing card titles opened publishers.
The Go language planner is available, but no translation store/provider is active.
InfoQ admission covers original metadata/summary, not full text or translations.

## Options

1. Dedicated /articles/{id} page with same-tab card links, a back-to-feed link and
   a separate original-source link. Supports direct reading links, a focused
   column and later content/context features, at the cost of navigation.
2. A reading panel over the feed. Keeps feed context nearby but adds focus,
   scroll-lock, history and mobile panel behavior.
3. Continue source-only reading. Requires less UI, but does not satisfy internal
   summary reading and future translation controls.

## Decision

Bryan selected option 1 and supplied a Medium-style centered reading reference.
Retain the existing brand/fonts/themes. Start with admitted summaries; full text
requires explicit source admission. The Go service decides visibility, permissions,
language plan and whether content is available. A GET never creates AI work.

The existing cookie determines platform locale. In-memory tab choices survive
client navigation and clear on platform-locale changes or full reload. They confer
no rights. Reuse exact version/hash/scope/language translation keys from ADR 0011's
Go contract; do not select a translation schema/provider in this increment.

## Consequences

Internal reading works for published/admitted originals. A missing or unauthorized
translation has an honest state and explicit original alternative, rather than
silently labeling original text as translated. Production currently has no ready
translation repository and real candidates remain withheld. Tests may supply
synthetic states without publication or AI activation. See INTERNAL-READING.md.

## Revisit when

Translation rights/storage are agreed, permitted full-text sources are admitted,
reader SEO requires server-rendered article bodies/statuses, or persisted tab
choices across reload become necessary. The requested contextual AI assistant
requires its own scope, privacy and budget decisions before activation.
