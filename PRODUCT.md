# Acelera News — Product Brief

## Confirmed direction

- Standalone project, separate from the private Radar Freelas application.
- Centralize technology information every day from Brazil and abroad.
- Cover AI, AI models, research papers, cybersecurity, software development,
  technology business, and other technology subjects.
- Let readers filter by the subjects they want to follow.
- Build as a study project with shared architecture decisions and explanations
  from Codex during implementation.
- Use English for code, README, and all project documentation. English conversation
  is welcomed as part of learning, with Portuguese available for clarification.

## Proposed reader experience — not yet approved

- A public feed that can be read without an account.
- Combine topic, content type, language, source, and date filters.
- Each item shows source attribution, the original link, publication date, and
  clearly labeled AI enrichment when present.
- Separate topic taxonomy from content type: a research paper about AI security
  can match AI, cybersecurity, and paper filters.
- Exact duplicates are suppressed; related coverage may later be grouped.
- Optional accounts eventually support bookmarks and saved preferences.
- A daily digest may follow after the basic reading experience works.

## Initial milestone proposal

Collect a small agreed set of permitted sources on a schedule and present real
items in a usable public feed with basic filters and source links.

No particular source, provider, update interval, stack, or hosting platform has
been approved. Start narrow enough to verify ingestion and reading end to end.

## Quality expectations

- Source traceability and honest dates and provenance.
- Relevant filtering without forcing each item into one exclusive topic.
- Reliable retries and visibility into collection failures.
- Explicit distinctions among source excerpts, AI summaries, and translations.
- For research, preserve authors, paper identifiers, and review status where known.
- A usable reading experience on desktop and mobile.
- Measurable operating costs and bounded AI usage if AI is introduced.

## Open decisions

1. Reader audience, interface language, and translation policy.
2. Bryan's existing experience and desired learning priorities.
3. First milestone and what will deliberately wait.
4. Initial sources and their ingestion/redistribution permissions.
5. Architecture and stack, evaluated against learning and operating constraints.
6. Hosting budget, daily volume, refresh cadence, and freshness expectations.
7. When AI enrichment adds value and how to evaluate its factual accuracy.
8. Identity, colors, logo, and permission to use the Acelera community branding.
9. Public repository license and deployment timing.

## Non-goals for kickoff

No implementation of freelance workflows, payments, commercial outreach, or
imports of private Radar Freelas data. No assumption that a running autonomous
agent is needed: evaluate deterministic collection and bounded AI tasks first.
