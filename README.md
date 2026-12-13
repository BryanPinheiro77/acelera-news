# Acelera News

[GitHub](https://github.com/BryanPinheiro77/acelera-news) ·
[Roadmap](ROADMAP.md) ·
[Contributing](CONTRIBUTING.md) · [Code of Conduct](CODE_OF_CONDUCT.md) ·
[Security](SECURITY.md) · [MIT license](LICENSE)

An independent technology news hub for the AceleraDev community, covering Brazil
and international sources with traceable original links.

## Current status

The public source repository is available under BryanPinheiro77. No website is
deployed. Implemented locally:

- Go modular backend with probes, explicit migrations, bounded InfoQ RSS collection,
  idempotent PostgreSQL storage and a publication-filtered article API.
- Dedicated PostgreSQL development configuration.
- Next.js/TypeScript landing at / and API-connected open feed at /feed, with
  initial skeletons, distinct empty/failure states, pagination and reader-applied
  updates checked every minute in visible tabs. Wide desktop uses three-column cards (two at intermediate widths);
  mobile uses an editorial list.
- Local News/Papers discovery at /feed and /papers plus /topics/{id}, with
  independent content types and multiple topics, Go/PostgreSQL filtering,
  snapshot-bound classification and filter-bound ID-descending continuation.
  Synthetic integration coverage does not enable real classification/publication.
- Custom system/light/dark theme control, persisted manual choice, and device
  preference by default.
- Self-hosted Tektur wordmark and Archivo/Inter reading fonts, Open Graph image, and SVG/ICO favicons.
- An unindexed /brand typography study for the selected electric-N symbol.
- Offline evidence-assessment contract and eligibility tests, without provider calls.
- Durable PostgreSQL provider-attempt ledger (32/run, 512/UTC day) and a disabled
  DeepSeek transport guard, five-minute recovery and application dollar limits;
  no paid activation or provider invoice guarantee.
- Immutable verification input/outcome history, stale-version checks and hashed
  evidence references, plus dormant atomic publication/correction/withdrawal
  mechanics with immutable events; no live activation or runtime orchestration.
- Go publication-language preferences and version/scope-bound translation plans,
  now used by the publication-filtered internal title/summary reading endpoint.
  The /articles/{id} reader has tab-memory language choices and honest translation
  states. The reader now uses the PostgreSQL translation lookup; provider execution
  and source translation rights remain disabled.
- Versioned PostgreSQL translation schema and synthetic behavior tests, with
  separate attempt/result history and a transactional Go repository. Read-only
  reader hookup is local; translation execution remains disabled.
- Provider-neutral translation generation contract, strict response decoder and
  12 authored synthetic cases, plus a fake-tested offline executor connected to
  transactional capture/completion. Background timing after permitted publication
  is accepted. A dormant DeepSeek adapter now connects translation to the shared
  attempt/dollar ledger in local tests; no runtime trigger or paid call is active.
- Offline translation-quality evaluation corpus and local artifact tool: 24
  synthetic cases, accepted bilingual rubric and no paid execution.
- Local job-planning contract for pt-BR/en/es and PostgreSQL intent schema,
  skipping the original language family. An offline enqueue repository rechecks
  admission and versions; no runtime caller or worker is active.
- Verification CI and community policies.

Not implemented: live factual-evidence validation/publication automation, scheduling,
translation, accounts or notifications. The frontend reads the publication-filtered
API; real content remains withheld.
Real InfoQ discovery metadata is stored locally; all candidates remain withheld
pending evidence checks. No synthetic news appears in the product, and no AI
integration or paid calls are enabled.

## Architecture and design

Go modules share one backend application/database. Next.js is a separate presentation
process in the same repository. Business rules belong in Go.

The landing introduces the project. The feed has product navigation and can be
opened directly; its logo returns to /feed. Selected landing CTAs stay outside its
hero. This is an independent initiative, not an official mentorship product.

See [architecture](docs/ARCHITECTURE.md), [decisions](docs/decisions/README.md),
[product](PRODUCT.md), [handoff](docs/HANDOFF.md), [instructions](AGENTS.md),
[design system](DESIGN.md), [visual research](docs/VISUAL-RESEARCH.md),
[UI audit](docs/UI-AUDIT.md), and [Fluid UI evaluation](docs/FLUID-UI.md).

Conversation is Portuguese. The interface now supports Portuguese (default),
English and Spanish, with an explicit preference cookie and unchanged URLs.
Platform language will also set default news translation, with tab-scoped per-article
overrides cleared on a platform-language change. The development-only preview
demonstrates this using authored fictional variants. The internal reader now sends
its target/choice to Go; actual translation creation/storage and translated feed
projection remain pending.
Code, comments and documentation are English. Originals and source links will be
retained alongside labeled
translations; implementation/provider decisions remain open.

## Local setup

Requirements: Go 1.26+, Node.js 24+ (supported LTS recommended), npm, Make, and
Docker with Compose. Docker must be running. An existing PostgreSQL installation
can be used through DATABASE_URL; never reuse another project's database.

From the repository root:

```sh
cp .env.example .env
# Edit .env: use the same local password in POSTGRES_PASSWORD and DATABASE_URL.
# Percent-encode reserved characters in the URL password.
make install
make db-up
```

Start the API in one terminal. Go does not automatically load .env:

```sh
set -a
source .env
set +a
make db-migrate
make collect
make dev-api
```

Start the frontend in another terminal. It uses the server-only API_ORIGIN setting
(default http://127.0.0.1:8080). For a different local API origin, copy
apps/web/.env.example to apps/web/.env.local and edit that origin; Next.js loads
that file from apps/web. Never put credentials in the origin.

```sh
make dev-web
```

- Landing: <http://127.0.0.1:3000>
- Feed: <http://127.0.0.1:3000/feed>
- Brand study: <http://127.0.0.1:3000/brand>
- Fictional visual feed preview (development only): <http://127.0.0.1:3000/feed/preview>
- Liveness: <http://127.0.0.1:8080/healthz>
- Database readiness: <http://127.0.0.1:8080/readyz>
- Public article API: <http://127.0.0.1:8080/v1/articles>
- PostgreSQL: 127.0.0.1:5433, bound to loopback.

GET /healthz returns 200 with {"status":"ok"}, independently of PostgreSQL.
GET /readyz checks PostgreSQL with a two-second timeout: 200 with
{"status":"ready"}, or 503 with {"status":"unavailable"}. Connection details are
not exposed. The separate /v1/articles endpoint returns only evidence-passed published entries.
It is currently empty because live evidence checks/publication are not enabled. See
[backend operation and validation](apps/api/README.md).

Stop applications with Ctrl+C. `make db-down` stops PostgreSQL but retains its
dedicated volume. Start Colima first if Docker uses it. Migrations are explicit
and safe to rerun unchanged; collection can also run without writes via
`make collect-dry-run`. Neither command runs on a schedule.

## Verification and CI

The optional navbar browser regressions require Orca and `next dev` on port 3001.
From `apps/web`, run `npm run test:preview-nav`; set `ACELERA_ORCA_CLI` to the
resolved Orca executable if it is not on PATH. The script opens/closes its own
development-preview tab and is separate from the headless Node tests/CI.

```sh
make check
```

Stop `next dev` before a production build: both write to .next. After a build,
`cd apps/web && npm start` serves the production application locally.

Checks: Go vet, race-enabled behavior tests/build, ESLint, Node transport/refresh
behavior tests, TypeScript, and Next.js
production build. Tests cover required configuration, liveness independence,
readiness failure/success, deadlines, and request cancellation. Live PostgreSQL
verification is separate: set TEST_DATABASE_URL and run make check-api-db; the
tests create and remove random isolated schemas.

The GitHub Actions workflow configures Go formatting/vet/race tests/build,
frontend install/lint/types/build and isolated PostgreSQL behavior checks on main
pushes and pull requests. All three hosted jobs passed on the reviewed heads of PRs #29 and #30. See [CI and protection plan](docs/CI-AND-BRANCH-PROTECTION.md).
Deployment/CD is not configured.

Dependencies are recorded in Go and npm lockfiles. The Docker image follows the
PostgreSQL 18 patch line for local use; it is not a production image pin.

Next.js lint plugins currently declare compatibility through ESLint 9. The installed
ESLint 9.39.5 emits an end-of-support warning. Revisit when the plugins support
ESLint 10 instead of bypassing peer requirements.

Latest database validation used PostgreSQL 18 through Colima/Compose. Migrations,
repeat/concurrent persistence, withheld-publication boundaries, rollback and
checksum checks passed. Real InfoQ collection inserted 15 items; the next run
inserted zero and found 15 unchanged. Health/readiness and the public article
endpoint were exercised locally. No evidence/translation provider is enabled.
See the UI audit for browser checks and their limits; no full accessibility or
production performance certification is claimed.

## Brand assets and sharing

Provisional wordmarks/symbols are in apps/web/public/brand. To regenerate from the
canonical path data after installing dependencies:

```sh
python3 scripts/generate-brand-assets.py
node scripts/generate-favicon.mjs
```

Exports embed Tektur and include its OFL license. Jersey 10 is a trial only on
/brand; its resemblance does not identify the font in the supplied Discord image.
The favicon uses the same vector inside a padded rounded tile; regenerate both
SVG and multi-size ICO together so small tab icons retain the complete symbol.

Set SITE_URL in the web build environment to the real website origin when
deployment is approved. The local metadata default is http://127.0.0.1:3000.
A sitemap and public indexing policy wait for the real deployment URL.

The sharing image pairs the selected signature with original 3D publication
artwork. See [Open Graph composition and provenance](docs/OPEN-GRAPH.md).

## Community and publication

Code/documentation use [MIT](LICENSE). Third-party articles, fonts, and AceleraDev
assets retain their own rights. Follow CONTRIBUTING.md and CODE_OF_CONDUCT.md;
sensitive reports follow SECURITY.md.

[Repository profile notes](docs/REPOSITORY.md) document About and topics. The
clickable About bubbles are topics; GitHub language composition is inferred
separately from source files.

Hosting, source permissions, optional accounts, AI provider, and paid
integration limits remain open. Public source publication does not authorize
website deployment or spending API credits.

## Next proposed increment

Go RSS/Atom collection and InfoQ as the first source are accepted. Publication
validation and automatic publication without manual review are required; the
check policy is under discussion in ADR 0007.
See [source research](docs/SOURCES.md) and [future experience requirements](docs/ROADMAP.md).

InfoQ collection, persistence and the public read API now work locally. Next,
agree on automated evidence checks and publication, then enable real published
content in the connected feed. Loading/error states and reader-applied polling are
implemented locally. Interface language preference is implemented locally;
internal article-language integration is implemented locally, while real translation
creation/storage and translated feed projection remain pending. Scheduling,
translation execution and optional accounts follow in their own increments.

See [language preferences](docs/LANGUAGE-PREFERENCES.md) for the first #6 increment,
accepted override behavior, tests and remaining translation/internal-reading work.

The [publication-language contract](docs/ARTICLE-LANGUAGE-CONTRACT.md) merged in
PR #32 with Go/PostgreSQL/frontend CI and author-side review. Interface and internal reading
commits remain local on this branch; the Go planner is called by the local reading
service without any provider activation. See [internal reading](docs/INTERNAL-READING.md).
