<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="apps/web/public/brand/acelera-news-dark.svg">
    <img src="apps/web/public/brand/acelera-news-light.svg" alt="Acelera News" width="420">
  </picture>
</p>

<h1 align="center">Acelera News</h1>

<p align="center">
  Technology news and research from Brazil and around the world,<br>
  with original sources always within reach.
</p>

<p align="center">
  <a href="https://github.com/BryanPinheiro77/acelera-news/actions/workflows/ci.yml"><img src="https://github.com/BryanPinheiro77/acelera-news/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI on main"></a>
  <a href="apps/api/go.mod"><img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white" alt="Go 1.26"></a>
  <a href="apps/web/package.json"><img src="https://img.shields.io/badge/Next.js-16-111111?logo=nextdotjs&logoColor=white" alt="Next.js 16"></a>
  <a href="compose.yaml"><img src="https://img.shields.io/badge/PostgreSQL-18-4169E1?logo=postgresql&logoColor=white" alt="PostgreSQL 18"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-65d8c6" alt="MIT license"></a>
</p>

<p align="center">
  <a href="#run-locally">Run locally</a> ·
  <a href="#current-capabilities">Current capabilities</a> ·
  <a href="ROADMAP.md">Roadmap</a> ·
  <a href="#documentation">Documentation</a> ·
  <a href="CONTRIBUTING.md">Contribute</a>
</p>

---

Acelera News brings news and papers into one reading experience for the AceleraDev community. Browse by topic, read permitted content inside the site, and follow the original source for context. Papers can cover any supported topic; a research paper is not automatically an AI paper or peer-reviewed work.

> [!IMPORTANT]
> **Live at [aceleranews.com.br](https://aceleranews.com.br).** Collection, evidence checking, automatic publication, AI-written texts and translations run in production under persistent attempt and dollar budgets. Contradicted stories and operational or budget failures stay withheld; a qualifying outlet story without independent confirmation is published credited to its outlet. Sections below may describe earlier boundaries; see [docs/HANDOFF.md](docs/HANDOFF.md) for the current status.

## Current capabilities

| Area | Implemented | Runtime boundary |
| --- | --- | --- |
| Reading | Landing, News at `/feed`, Papers at `/papers`, topic pages at `/topics/{id}` and internal reading at `/articles/{id}`. Responsive cards, a mobile editorial list and reading-position restoration on return. | Public queries return only evidence-passed, published content. Returning to the feed checks the loaded range again, so withdrawn articles stay absent. |
| Discovery | Go/PostgreSQL topic and type filters, multiple topics per article, date-ordered pagination with cursors bound to the selected filters (the legacy API mode keeps ID order). | Story topics come from the AI extraction step of evidence checking; primary papers take topics from their metadata. |
| Reader preferences | System/light/dark themes; Portuguese, English and Spanish interface dictionaries; language cookie and per-article tab-memory overrides. | Feed titles/summaries are translated into the three locales and AI-written texts are written per language; the original stays available and labeled. |
| In-page updates | Visible-tab polling every 60 seconds, with a notice to apply new results while preserving the loaded reading window. | Safe application-release updates and reading-state preservation remain separate design work. |
| Sources and papers | Bounded RSS/Atom news collection, arXiv papers (daily cap), SBC journal papers and CISA KEV security advisories, with idempotent storage. arXiv and SBC papers are read from HTML or PDF; PDF text extraction runs in an isolated, resource-limited process. | Only admitted sources are collected. Titles, summaries, abstracts and advisory records are stored; full text fetched to write a text is processed temporarily and not stored. |
| Verification and publication | Live DeepSeek extraction, web evidence search and assessment, immutable verification history and atomic publication/correction/withdrawal. | Contradicted stories and operational or budget failures stay withheld; qualifying stories without confirmation are credited to their outlet. A passing check is not proof of truth. |
| Translation and AI | AI-written news texts and paper/advisory explanations with credited pages and a copy guard; title/summary and text translations; persistent attempt/dollar budgets. | Paid calls run only within the approved daily/monthly budgets and price review window. |
| Newsletter | AI-assessed weekly ranking; local consent/confirmation, unsubscribe, retention, Portuguese edition and single-attempt delivery continuation. | Real mail, automatic scheduling and provider execution remain disabled. The delivery continuation awaits independent review and CI; see [the contract](docs/NEWSLETTER-DELIVERY.md). |

The [public roadmap](ROADMAP.md) tracks what comes next: automatic publication, background translations, optional accounts, topic interests, a personalized feed, notifications and an assistant that starts with the published Acelera News catalog. These are planned capabilities.

## Architecture

The backend is a **Go modular monolith**. Modules communicate in process and share PostgreSQL. Next.js runs separately and handles presentation; Go owns source permissions, filtering, verification, publication, translation policy and spending controls.

```mermaid
flowchart LR
    Reader[Reader] --> Web[Next.js · React · TypeScript]
    Web -->|HTTP API| API[Go modular monolith]
    API --> DB[(PostgreSQL 18)]
    RSS[Admitted InfoQ RSS] -->|Explicit collection command| Collector[Go collector]
    Collector -->|Withheld candidates| DB
```

This shows the current local runtime paths. Dormant AI adapters and offline arXiv collection are intentionally omitted. Collection does not publish an article.

```text
apps/api/       Go commands, domain modules, HTTP API and numbered migrations
apps/web/       Next.js App Router, React/TypeScript UI and server-side API proxy
apps/web/scripts/ Canonical TypeScript brand and favicon generators
docs/           Contracts, source research, operation guides and delivery context
docs/decisions/ Architecture decision records: accepted choices and proposals
compose.yaml    Dedicated local PostgreSQL 18 service
```

The browser never receives database or provider credentials. Original source links, languages, dates and provenance are preserved. Internal reading starts with admitted summaries; research abstracts have a separate permission. External content is untrusted data, and missing evidence withholds publication. See the [architecture](docs/ARCHITECTURE.md), [verification contract](docs/VERIFICATION-CONTRACT.md) and [source boundaries](docs/SOURCES.md).

## Run locally

Use Go 1.26.12 or later, Node.js 24 LTS, npm, Make and Docker with Compose. If Docker runs through Colima on macOS, start Colima first. Use a dedicated database for this project.

### 1. Prepare the environment

From the repository root:

```sh
cp .env.example .env
make install
```

Edit `.env` before continuing: set a local password and use the same value in `POSTGRES_PASSWORD` and `DATABASE_URL`. Percent-encode reserved characters in the URL password. Keep this file private; no AI provider key is needed for local reading or offline checks.

```sh
make db-up
```

### 2. Start the API

In the first terminal, load the server environment explicitly. Go commands do not load `.env` automatically.

```sh
set -a
source .env
set +a
make db-migrate
make dev-api
```

Migrations are explicit and can be rerun unchanged. PostgreSQL is bound to `127.0.0.1:5433`; the API defaults to `127.0.0.1:8080`.

### 3. Start the web application

In another terminal:

```sh
make dev-web
```

The server-only `API_ORIGIN` defaults to `http://127.0.0.1:8080`. To change it, copy `apps/web/.env.example` to `apps/web/.env.local` and edit the origin; Next.js loads this file. Never include credentials in the URL or expose provider secrets through `NEXT_PUBLIC_*` variables.

| Open locally | Purpose |
| --- | --- |
| [Landing](http://127.0.0.1:3000) | Project introduction |
| [News](http://127.0.0.1:3000/feed) / [Papers](http://127.0.0.1:3000/papers) | Publication-filtered reading; initially empty |
| [Visual preview](http://127.0.0.1:3000/feed/preview) | Development-only fictional content for exploring the interface |
| [Liveness](http://127.0.0.1:8080/healthz) / [Readiness](http://127.0.0.1:8080/readyz) | Process health / PostgreSQL availability |

Optional InfoQ collection uses the environment loaded in the API terminal: `make collect-dry-run` fetches without database writes; `make collect` persists admitted metadata as withheld candidates. Neither starts a schedule or enables publication. See [backend operation](apps/api/README.md) before collecting.

Stop the applications with Ctrl+C. `make db-down` stops PostgreSQL and retains its dedicated volume.

## Verification

```sh
make check
```

This runs Go vet, race-enabled tests and build, followed by frontend lint, Node behavior tests, TypeScript checks and a Next.js production build. Stop `next dev` first: development and production builds both write to `.next`.

Frontend unit tests and opt-in Orca browser scripts use TypeScript and are included
in `npm run typecheck` and `npm run lint`. `npm test` uses Node's built-in test
runner. ESLint's configuration remains `eslint.config.mjs` to use its standard
loader without an extra dependency or experimental loading flag.

Database behavior needs a separate disposable PostgreSQL database:

```sh
export TEST_DATABASE_URL='postgres://TEST_USER:TEST_PASSWORD@127.0.0.1:TEST_PORT/TEST_DATABASE?sslmode=disable'
make check-api-db
```

Replace the placeholders with disposable test-database settings. The tests create and remove random isolated schemas. Without `TEST_DATABASE_URL`, database tests skip; that is not database validation. Opt-in browser regressions live in [the web tests directory](apps/web/tests); each harness documents its local server/fixture requirements and stays separate from the default Node test command.

The [CI workflow](.github/workflows/ci.yml) runs Go, PostgreSQL, frontend and browser jobs on pull requests and pushes to `main`. It includes static analysis, dependency audits and coverage reports. Playwright runs the reading flows in Chromium, Firefox and WebKit against a production Next.js build and a Go API backed by disposable PostgreSQL. The mobile reader test includes automated accessibility checks with axe. See the [CI guide](docs/CI-AND-BRANCH-PROTECTION.md) for local browser setup and proposed branch protection.

## Documentation

| Start here | Read more |
| --- | --- |
| Product and work to pick up | [Product brief](PRODUCT.md) · [Public roadmap](ROADMAP.md) · [Open issues](https://github.com/BryanPinheiro77/acelera-news/issues) |
| System design | [Architecture](docs/ARCHITECTURE.md) · [Decision records](docs/decisions/README.md) |
| Operations | [Deploy runbook](docs/DEPLOY.md) · [Incident playbook](docs/OPERATIONS.md) · [Pipeline report](docs/PIPELINE-OBSERVABILITY.md) |
| Backend and reading | [API operation](apps/api/README.md) · [Discovery](docs/DISCOVERY-INTEGRATION.md) · [Internal reading](docs/INTERNAL-READING.md) |
| Sources and research | [Source registry](docs/SOURCES.md) · [arXiv integration](docs/ARXIV-SOURCE.md) · [CVE source research](docs/CVE-SOURCES.md) |
| AI and translation | [Evidence contract](docs/VERIFICATION-CONTRACT.md) · [Translation storage](docs/TRANSLATION-STORAGE.md) · [Generation](docs/TRANSLATION-GENERATION.md) · [Quality evaluation](docs/TRANSLATION-EVALUATION.md) · [Provider budgets](docs/PROVIDER-BUDGET.md) |
| Interface and identity | [Design system](DESIGN.md) · [Language preferences](docs/LANGUAGE-PREFERENCES.md) · [Fluid UI evaluation](docs/FLUID-UI.md) · [Open Graph](docs/OPEN-GRAPH.md) |
| Continuing a contribution | [Contributing](CONTRIBUTING.md) · [Delivery handoff](docs/HANDOFF.md) · [Agent instructions](AGENTS.md) |

<details>
<summary>Brand assets and sharing metadata</summary>

The electric-N symbol and Tektur wordmark live in `apps/web/public/brand`. Archivo/Inter provide the interface and reading typography. Regenerate the wordmarks and padded SVG/multi-size ICO favicons together after installing dependencies:

```sh
cd apps/web
npm run generate:brand
```

The TypeScript generators use Node.js directly; Python is not required.

Fonts retain their bundled licenses. The mint editorial cover belongs to the landing; the 3D publication artwork is used for Open Graph. Set `SITE_URL` in the web build environment when a real deployment origin is approved; its current fallback is localhost. See [sharing composition and provenance](docs/OPEN-GRAPH.md).

</details>

## Contribute

Start with an [open issue](https://github.com/BryanPinheiro77/acelera-news/issues). Check its current state, accepted decisions, dependencies and acceptance criteria before writing code; leave a comment to coordinate with other contributors. Some tasks begin with a Proposed ADR rather than implementation.

Keep changes on an issue-scoped branch, group related code/docs/tests into coherent commits, and open a pull request. Go owns business rules; Next.js presents them. Write code and documentation in English; discussion can be in Portuguese. Follow the [contribution guide](CONTRIBUTING.md), [code of conduct](CODE_OF_CONDUCT.md) and [security reporting policy](SECURITY.md).

## License and attribution

Code and documentation use the [MIT license](LICENSE). Third-party articles, fonts and community assets retain their own rights. Acelera News is a community project with no official AceleraDev endorsement.
