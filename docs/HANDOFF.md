# Project Handoff

## Current continuation state

The kickoff is complete. Conversation/interface are Portuguese; code, comments,
and documentation are English. Go + PostgreSQL + Next.js/TypeScript are accepted.
The backend is a modular monolith; Next.js is a separate presentation process.

The landing at / and product at /feed have distinct navigation. Bryan requested
the original mint TECH EM PAUTA cover, refined with rounded corners; the 3D
publication artwork stays in Open Graph only. Public interface copy omits study-project
and independent-initiative descriptions; the mentoring context remains unchanged. The hero has no
feed button; selected CTAs later on the landing enter the product. Theme controls
are custom, follow device preference by default, and preserve manual choice.
Archivo/Inter match observed reference typography. /brand is an unindexed, isolated
logo/type study: Bryan selected electric-N concept 3, now reconstructed in SVG and used by the
header, Open Graph, and SVG/ICO favicons. Tektur 600 is accepted for the wordmark
and share signature. Archivo/Inter stay in display/body roles; Jersey 10 is a comparison.

Bryan explicitly authorized public source publication under BryanPinheiro77 and
selected MIT. The public repository is github.com/BryanPinheiro77/acelera-news,
About/topics are configured, and private vulnerability reporting is enabled.
CI verifies Go/frontend. Community files are present. Publication of source does
not authorize hosting, deployment, paid API calls, or enabling external integrations.

The foundation has liveness/readiness probes and local PostgreSQL configuration.
No article schema/API, ingestion, scheduler, translation, accounts, or notifications
exist. DeepSeek credit does not authorize spending. Go RSS/Atom collection is accepted. Complementary DeepSeek web discovery, bounded
translation, and optional-account details remain proposals. No provider/model is selected.

Bryan selected InfoQ RSS for the first collection increment and a later bounded
DeepSeek-discovery experiment in principle, without paid-call authorization.
Article/source validation and automatic publication without a manual editorial
queue are required; ADR 0007 proposes the detailed checks and failure policy.
Portuguese, English and Spanish are selected. Platform language controls both UI
and default news translation; individual articles can override that reading language
without changing the platform. Preserve originals, translation labels and source links.

See docs/SOURCES.md for validated feed candidates and docs/ROADMAP.md for Bryan's
loading, live-update, release-continuity, and authentication requirements. Distinguish
accepted requirements from mechanisms still to discuss.

See README.md for setup, DESIGN.md for working tokens, docs/UI-AUDIT.md for scoped
verification, docs/FLUID-UI.md for the evaluated but uninstalled library, and
docs/decisions for accepted choices versus proposals. Keep Radar Freelas untouched.

The first database smoke test used isolated PostgreSQL 17.11 (ready/failure/liveness).
That database and API were stopped. Docker was not running, so its PostgreSQL 18
container was not exercised. Local web review uses the production build at
http://127.0.0.1:3000. Logo exports regenerate with scripts/generate-brand-assets.py.

The next proposed content increment is one permitted source collected manually,
persisted, exposed through Go, and presented in the feed. Tektur is selected for the wordmark. Do not restart the kickoff questionnaire or
assume Fluid adoption.

## Historical kickoff brief

## What Bryan asked for

Create Acelera News as a separate project and open it in Orca with a Codex session
that already understands the context. The product should centralize daily news,
AI developments, research papers, cybersecurity, and technology market coverage
from both Brazil and international sources, with filters by interest.

Bryan wants to learn system design and understand why one choice is better or
worse for a particular constraint. Architecture decisions should be made together.
Codex must explain as well as execute. English is required for the codebase and
documentation; conversations can begin in accessible English.

The earlier Acelera Freela idea evolved into this news product. Do not implement
the freelance product or assume Radar Freelas's stack must be copied.

## Repository state at original handoff

Documentation-only starter. No chosen stack, working application, imported data,
provider credentials, active scheduled tasks, or public deployment.
README.md and PRODUCT.md distinguish confirmed requirements from proposals.

## Original first-turn instructions (completed)

1. Read AGENTS.md, README.md, PRODUCT.md, and this document.
2. Introduce yourself briefly in clear English as Bryan's build partner and mentor.
3. Confirm the product understanding without presenting proposed features as agreed.
4. Ask one compact set of kickoff questions covering Bryan's current programming
   experience, learning priorities, and preferred interface/content languages.
5. Propose a small first milestone and explain why its scope supports learning.
6. Wait for Bryan's answers before selecting a stack or writing application code.

Do not front-load a long questionnaire or choose infrastructure before understanding
the constraints. Subsequent design conversations should compare realistic options,
explain tradeoffs, and record accepted choices as ADRs.

## Example collaboration pattern

Problem → constraints → two or three options → recommendation with tradeoffs →
Bryan's decision → small implementation → meaningful verification → explanation.

Use simple English, short explanations, and concrete examples. Portuguese questions
are welcome. Avoid unsolicited grammar correction; support learning naturally.

## Important boundaries

Keep Radar Freelas untouched. Do not publish, deploy, enable paid services, or
register integrations during kickoff. The new session owns the project after this
handoff; the previous session is not supervising its execution.
