# Acelera News — Product Brief

## Confirmed direction

- Standalone project, separate from the private Radar Freelas application.
- Centralize technology information every day from Brazil and abroad.
- Cover AI, AI models, research papers, cybersecurity, software development,
  technology business, and other technology subjects.
- Let readers filter by the subjects they want to follow.
- Optional accounts must support explicit topic interests, a personalized "Para
  você" feed and separately enabled topic notifications. Following a topic must
  not automatically subscribe the reader to notifications. Following requires an
  account; guests use the public topic filters. The exact interest
  action terminology (following versus liking), ranking and delivery remain open.
- Reading navigation puts a person icon at the far right, opening account access,
  platform language and custom theme controls. Sign-in/register remain disabled
  under Coming soon until authentication exists. After authentication, this entry
  provides access to the current account. Authenticated/personalized behaviors
  are requirements, not implemented.
- Provide dedicated topic pages, allowing multiple topics per article.
- Keep News and Papers as reading areas with shared topic filters. Papers are not
  restricted to AI. Vulnerability advisories appear under Security rather than a
  separate CVE area. Multiple selected topics match any topic; content type further
  restricts the result (ADR 0017). Go/PostgreSQL filters and dedicated topic routes
  are implemented locally with synthetic integration checks. Real classification
  execution and publication remain disabled. ADR 0018 accepts `/feed`, `/papers`
  and `/topics/{id}` with descending-ID cursors bound to canonical filters.
- Use compact three-column article cards on wide desktop screens, two at intermediate widths,
  and an editorial list on mobile,
  both in the feed and future topic pages; article images are not required.
- Build as a study project with shared architecture decisions and explanations
  from Codex during implementation.
- Use English for code, comments, README, and all project documentation.
- Conversation is Portuguese. Portuguese remains the implemented interface default;
  Portuguese, English and Spanish are accepted initial locales. The selected
  platform language controls the interface and default news translation. A reader
  may override the language for one article without changing the platform.
- Provide internal reading for news and papers: source summaries first, with full
  text only for admitted sources permitting that use. Translate the content
  available in that reading view and keep original attribution/links accessible.
- Prepare translations in the background after permitted publication (ADR 0014).
  PostgreSQL work intents and pt-BR/en/es targets, skipping the original language
  family, are accepted in ADR 0016. Planner, enqueue, consumer and the gated
  worker translation stage are implemented offline; runtime translation and
  provider activation remain disabled.
- Translation candidate evaluation uses automated checks plus a one-off bilingual
  24-case review: no meaning/language errors and at least 23/24 naturalness scores
  of 4/5 or higher (ADR 0015). This is not routine manual news review or paid activation.
- Research abstracts use a separate complete-abstract translation scope with
  explicit rights, known original language, exact version/hash identity and
  labeled reading. Reuse existing job/history/budget boundaries; reject oversized
  content without truncation. Offline fixtures do not qualify a real provider.
- Preserve originals and original links. Show news in the selected platform
  language by default, with a per-article language override and labeled translations.
- Start with architecture/backend learning using Go, PostgreSQL, and Next.js with
  React and TypeScript. The backend is a modular monolith; see ADR 0001.
- Independent project for the AceleraDev community, with no official endorsement.
- Landing at `/` and open reading at `/feed`, on one domain with distinct navigation.
  Selected landing CTAs stay outside the hero.
- The landing shows up to three current News entries after the project
  presentation, hides the section on an empty successful response, distinguishes
  loading/failure and links into the feed/internal reader. No polling or fictional
  production fallback. Landing animation and hover feedback respect reduced motion.
- System/light/dark themes; device preference applies until the reader chooses.
- Observed AceleraDev typography (Archivo/Inter), a distinct related palette, and
  an original electric-N symbol (concept 3 selected by Bryan). Typography review remains open.
- Go RSS/Atom collection and InfoQ as the first source are accepted. Source/content
  validation and automatic publication without manual editorial review are required;
  ADR 0007 proposes the detailed validation policy. DeepSeek search
  discovery is a proposed complement, with current API capabilities verified.
- Accepted cadence: Go RSS/Atom collection every 15 minutes and checking rounds
  every 15 minutes with at most 3 articles (ADR 0037). The gated worker implements
  them, but live provider execution remains disabled.
- PostgreSQL-backed provider limits: 32 attempts per execution and 4,000 per UTC day (ADR 0061),
  shared across search, fetch, extraction and assessment. Offline accounting is
  implemented with five-minute uncertainty recovery. Accepted dollar limits are
  USD 0.25/run, USD 6/day (ADR 0066), USD 30/month (ADR 0037) and USD 5 for the first experiment.
  These are application controls; paid execution remains disabled.
- Skeletons for actual loading, in-page news updates, release continuity without
  disrupting use, backend-owned business rules and server environment secrets.
  Cookie-based sessions and salted password hashes guide future password login.
  Visible-tab polling every 60 seconds and reader-applied updates are accepted.
  Hosting is a single VPS (ADR 0038), not yet provisioned. Account decisions are
  agreed in #17 but not yet merged or implemented; see docs/ROADMAP.md.
- Public repository under BryanPinheiro77, MIT, community policies, About/topics,
  and verification CI. Deployment and paid calls remain separate decisions.

## Proposed reader experience — not yet approved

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

The stack and first InfoQ backend slice are implemented locally: migrations,
bounded collection, idempotent persistence and a publication-filtered read API.
Collected records are withheld until automated evidence checks exist; the frontend
is connected locally with loading/error states and reader-applied refresh. InfoQ is
selected for the first slice. Go-controlled DeepSeek analysis, intended cadences
and spending limits are accepted; live evaluation/activation (#82) and VPS
provisioning (#20) remain pending. Go RSS/Atom collection is accepted in ADR 0002;
scheduled collection and article-level checks are implemented offline in the
gated worker (ADR 0031/0036) and start disabled.

## Quality expectations

- Source traceability and honest dates and provenance.
- Relevant filtering without forcing each item into one exclusive topic.
- Reliable retries and visibility into collection failures.
- Explicit distinctions among source excerpts, AI summaries, and translations.
- For research, preserve authors, paper identifiers, and review status where known.
- A usable reading experience on desktop and mobile.
- Measurable operating costs and bounded AI usage if AI is introduced.

## Open decisions

1. Reader audience and permitted translation scope/provider.
2. Bryan's existing programming experience; architecture/backend is the learning priority.
3. First milestone and what will deliberately wait.
4. Exact InfoQ metadata/summary scope, publication workflow, and later source permissions.
5. Optional AI discovery/translation and account scope; see ADRs 0002 and 0003.
6. Hosting budget, daily volume, scheduling/recovery mechanisms and freshness expectations.
7. When AI enrichment adds value and how to evaluate its factual accuracy.
8. Tektur is the accepted wordmark font. Jersey 10 remains an optional study comparison.
9. Hosting and deployment timing; MIT and public repository publication are approved.

## Non-goals for kickoff

No implementation of freelance workflows, payments, commercial outreach, or
imports of private Radar Freelas data. No assumption that a running autonomous
agent is needed: evaluate deterministic collection and bounded AI tasks first.
