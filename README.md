# Acelera News

[GitHub](https://github.com/BryanPinheiro77/acelera-news) ·
[Contributing](CONTRIBUTING.md) · [Code of Conduct](CODE_OF_CONDUCT.md) ·
[Security](SECURITY.md) · [MIT license](LICENSE)

An independent technology news hub for the AceleraDev community, covering Brazil
and international sources with traceable original links.

## Current status

The public source repository is available under BryanPinheiro77. No website is
deployed. Implemented locally:

- Go modular backend foundation with process/database probes.
- Dedicated PostgreSQL development configuration.
- Next.js/TypeScript landing at / and main reading product at /feed.
- Custom system/light/dark theme control, persisted manual choice, and device
  preference by default.
- Self-hosted Tektur wordmark and Archivo/Inter reading fonts, Open Graph image, and SVG/ICO favicons.
- An unindexed /brand typography study for the selected electric-N symbol.
- Verification CI and community policies.

Not implemented: article schema/API, collection, scheduling, translation, accounts,
or notifications. The frontend does not fetch articles yet. No real or synthetic
news, AI integration, or paid calls are enabled.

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

Conversation and the current interface are Portuguese. Planned locales are
Portuguese, English and Spanish. Platform language will also set default news
translation, with per-article overrides; this behavior is not implemented. Code, comments, and documentation are
English. Originals and source links will be retained alongside labeled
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
make dev-api
```

Start the frontend in another terminal:

```sh
make dev-web
```

- Landing: <http://127.0.0.1:3000>
- Feed: <http://127.0.0.1:3000/feed>
- Brand study: <http://127.0.0.1:3000/brand>
- Liveness: <http://127.0.0.1:8080/healthz>
- Database readiness: <http://127.0.0.1:8080/readyz>
- PostgreSQL: 127.0.0.1:5433, bound to loopback.

GET /healthz returns 200 with {"status":"ok"}, independently of PostgreSQL.
GET /readyz checks PostgreSQL with a two-second timeout: 200 with
{"status":"ready"}, or 503 with {"status":"unavailable"}. Connection details are
not exposed. These are operational probes, not an article API.

Stop applications with Ctrl+C. `make db-down` stops PostgreSQL but retains its
dedicated volume. No domain migrations exist yet.

## Verification and CI

```sh
make check
```

Stop `next dev` before a production build: both write to .next. After a build,
`cd apps/web && npm start` serves the production application locally.

Checks: Go vet, race-enabled behavior tests/build, ESLint, TypeScript, and Next.js
production build. Tests cover required configuration, liveness independence,
readiness failure/success, deadlines, and request cancellation. Live PostgreSQL
verification is separate.

GitHub Actions runs Go formatting/vet/race tests/build and frontend install/lint/
types/build on main pushes and pull requests. Deployment/CD is not configured.

Dependencies are recorded in Go and npm lockfiles. The Docker image follows the
PostgreSQL 18 patch line for local use; it is not a production image pin.

Next.js lint plugins currently declare compatibility through ESLint 9. The installed
ESLint 9.39.5 emits an end-of-support warning. Revisit when the plugins support
ESLint 10 instead of bypassing peer requirements.

Initial database validation used isolated PostgreSQL 17.11: readiness returned 200,
then 503 after shutdown, while liveness stayed healthy. Compose configuration
validated, but its PostgreSQL 18 container was not exercised because Docker was not
running. See the UI audit for browser checks and their limits; no full accessibility
or production performance certification is claimed.

## Brand assets and sharing

Provisional wordmarks/symbols are in apps/web/public/brand. To regenerate from the
canonical path data after installing dependencies:

```sh
python3 scripts/generate-brand-assets.py
node scripts/generate-favicon.mjs
```

Exports embed Tektur and include its OFL license. Jersey 10 is a trial only on
/brand; its resemblance does not identify the font in the supplied Discord image.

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

One permitted source → manual Go collection → PostgreSQL records → article API →
open reading. Scheduling, bounded translation, and optional accounts follow after
agreement.
