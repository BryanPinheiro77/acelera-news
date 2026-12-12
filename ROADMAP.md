# Acelera News roadmap

This file is the project's roadmap. GitHub issues track individual work items;
they do not replace the plan here. There are no committed release dates.

Discuss meaningful product and architecture decisions with Bryan before choosing
mechanisms. An issue is not authorization for paid calls, deployment, source
activation, repository-rule changes or a push. Keep related code/tests/docs in
small buildable commits and request approval before each push.

## Status conventions

- **Implemented:** working in this checkout with the stated verification limits.
- **In progress:** some supporting work exists; the capability is incomplete.
- **Planned:** required or proposed work with open decisions called out below.

Implemented does not mean deployed, factually certified, or pushed to GitHub.
Check Git history and the corresponding issue before starting work; local changes
may await push approval. Production AI execution is disabled.

## Implemented foundation

- [x] Go modular backend and PostgreSQL local setup through Compose/Colima.
- [x] Process/database health probes and explicit checksum-checked migrations.
- [x] Bounded InfoQ RSS collection, technical metadata checks and duplicate-safe storage.
- [x] Publication-filtered paginated article API; current real candidates remain withheld.
- [x] Offline verification response contract, snapshot binding and policy tests.
- [x] Dormant DeepSeek Search & Fetch adapter tested against local TLS fixtures.
- [x] Exact Go/PostgreSQL/Kubernetes evidence-location rules, distinct from news sources.
- [x] Separate landing and feed shell, light/dark/system themes, identity and sharing assets.
- [x] MIT/community policies and baseline Go/frontend verification CI.

The feed now queries the API locally, with initial skeletons, empty/error states,
pagination and reader-applied visible-tab polling. No live fact-checking, automated publication,
translation, scheduler, accounts, notifications or hosted website is implemented.
Kubernetes is a news/evidence subject, not a selected hosting dependency.

## 1. Evidence and automatic publication — in progress

Goal: publish only the checked version of permitted content, with traceable
evidence and no routine manual editorial queue.

- [x] [#2 — Claim extraction and synthetic assessment cases](https://github.com/BryanPinheiro77/acelera-news/issues/2) — contract and reviewed 22-case synthetic baseline merged in PR #30 after all three CI jobs passed; summary/compound regression anchors implemented, no model-accuracy claim
- [x] [#14 — Offline model adapters with strict contract validation](https://github.com/BryanPinheiro77/acelera-news/issues/14) — merged in PR #24 after CI and review; live execution remains disabled
- [x] [#3 — Persistent spending controls](https://github.com/BryanPinheiro77/acelera-news/issues/3) — offline ledger, five-minute recovery and dollar limits merged in PR #25 after CI/review; paid execution disabled
- [x] [#4 — Verification history and version-safe publication](https://github.com/BryanPinheiro77/acelera-news/issues/4) — history and atomic transition/correction/withdrawal mechanics merged in PRs #27/#28 after CI/review; live policy/activation remains separate

Open decisions: evidence permissions/provenance, semantic acceptance criteria,
claim extraction, retry/budget policy and a bounded live experiment. A source URL
or matching quote alone does not prove a claim. Paid experiments need separate
approval; development can use synthetic fixtures and local transports.

## 2. Open reading and languages — planned

Goal: a useful public feed with honest loading/error states, original attribution
and the reader's chosen language.

- [x] [#5 — Connect the feed, skeletons and non-disruptive refresh](https://github.com/BryanPinheiro77/acelera-news/issues/5) — merged in PR #31 after Go, PostgreSQL and frontend CI passed and author-side review; live publication remains disabled
- [x] [#13 — Article reading and evidence/correction context](https://github.com/BryanPinheiro77/acelera-news/issues/13) — merged in PR #33 after Go, frontend and PostgreSQL CI and author-side review; dedicated internal summary reader with source/context UI
- [ ] [#11 — Topic pages, content types and composable filters](https://github.com/BryanPinheiro77/acelera-news/issues/11) — Go/PostgreSQL classification, topic filters, filter-bound cursors, News/Papers routes and dedicated topic pages implemented locally (ADRs 0017/0018), with synthetic API/browser checks. Full PR #47 review, push approval and exact-head CI remain pending; real classification/publication execution stays disabled.
- [ ] [#6 — Platform locales and article overrides](https://github.com/BryanPinheiro77/acelera-news/issues/6) — offline Go language contract merged in PR #32; cookie-backed pt-BR/en/es interface preferences merged in PR #33; authored demo variants and per-article controls work in the development preview; Go-backed internal reader and tab-memory overrides merged in PR #33; actual translation storage/execution and translated feed projection remain pending
- [x] [#16 — Versioned translation foundation](https://github.com/BryanPinheiro77/acelera-news/issues/16) — written offline acceptance criteria complete through PR #43, with exact-head CI/bot review and acceptance audit. Storage, reader states/overrides, executor, dormant budgeted adapter, evaluation preparation, intents and enqueue are implemented. Runtime translation is not active; consumer/recovery is #44 and durable publication linkage is #45. Real quality, source rights and activation remain separate.
- [ ] [#44 — Translation consumer, claiming and recovery](https://github.com/BryanPinheiro77/acelera-news/issues/44) — design pending; include attempt-only keys, honest queued states, cadence and shared budgets, without paid activation
- [ ] [#45 — Durable publication-to-enqueue linkage](https://github.com/BryanPinheiro77/acelera-news/issues/45) — choose outbox/transaction/reconciliation with Bryan; no implementation or crash-safety guarantee yet
- [ ] [#34 — Contextual reading assistant](https://github.com/BryanPinheiro77/acelera-news/issues/34) — select a passage, attach its quote and ask AI; scope, privacy, provider and spending design pending (see docs/INTERNAL-READING.md)
- [ ] [#23 — Reading accessibility, responsive and performance validation](https://github.com/BryanPinheiro77/acelera-news/issues/23)

Accepted: Portuguese, English and Spanish. Platform language controls both UI and
default news language; a single article can use another language without changing
the platform. Preserve original links and identify translations. Open decisions:
translation rights/provider and reader ordering. ADR 0011 accepts unchanged URLs,
a preference cookie and temporary tab-scoped article overrides.
Accepted in ADR 0010: 60-second visible-tab polling with reader-applied updates,
compact three-column desktop cards (two at intermediate widths) and mobile lists for feed and future topic pages. Initial loading, empty results and backend failure must remain distinct.

## 3. Broader and reliable collection — planned

- [ ] [#46 — Official vulnerability advisory collection](https://github.com/BryanPinheiro77/acelera-news/issues/46) — source research in docs/CVE-SOURCES.md; scope/admission and bounded Go collection need design, no collector active

- [ ] [#1 — Brazilian publisher permission research](https://github.com/BryanPinheiro77/acelera-news/issues/1)
- [ ] [#10 — arXiv Atom and research provenance](https://github.com/BryanPinheiro77/acelera-news/issues/10)
- [ ] [#9 — Scheduling, retries and source health](https://github.com/BryanPinheiro77/acelera-news/issues/9)
- [ ] [#15 — Bounded discovery beyond RSS](https://github.com/BryanPinheiro77/acelera-news/issues/15)
- [ ] [#12 — Related coverage without losing distinct reports](https://github.com/BryanPinheiro77/acelera-news/issues/12)

Permission research can start in parallel. New sources and their permitted fields
require admission before activation. Papers retain identifiers/versions and an
evidence-based review status; arXiv presence does not establish peer review.
Accepted cadence: RSS/Atom every 15 minutes and DeepSeek analysis every hour.
Neither schedule is implemented. Scheduling/recovery mechanisms, source expansion
and grouping still need discussion; analysis must respect shared provider limits.

## 4. Contribution safeguards and operations — planned

- [x] [#22 — Issue forms and pull request guidance](https://github.com/BryanPinheiro77/acelera-news/issues/22) — implemented; YAML/basic structure checked, GitHub form rendering not browser-tested
- [x] [#7 — PostgreSQL CI and main-branch protection plan](https://github.com/BryanPinheiro77/acelera-news/issues/7) — merged in PR #29 with all three hosted jobs passing; main-protection settings remain a proposal awaiting separate agreement
- [ ] [#19 — Pipeline observability and cost reporting](https://github.com/BryanPinheiro77/acelera-news/issues/19)
- [ ] [#21 — Backup, restore and migration recovery](https://github.com/BryanPinheiro77/acelera-news/issues/21)
- [ ] [#20 — Hosting and safe releases for open tabs](https://github.com/BryanPinheiro77/acelera-news/issues/20)

Contribution documentation can start now. Stronger CI and concrete branch rules
follow the basic content path and agreement on settings. Hosting, recovery goals,
operational targets and budgets remain open. Live news refresh and application
release continuity are separate problems. No deployment is authorized.

## 5. Optional accounts and delivery — planned, design pending

- [ ] [#17 — Accounts and secure cookie sessions](https://github.com/BryanPinheiro77/acelera-news/issues/17)
- [ ] [#18 — Opt-in notifications and saved preferences](https://github.com/BryanPinheiro77/acelera-news/issues/18)

Reading remains open. Login method, account features, retention and delivery
channel/provider need discussion. If password login is selected, store salted
password hashes in the database. Application secrets belong in server environment
variables. Notification consent is separate from creating an account.

Accepted reader requirements: topic interests, a "Para você" feed based on those
interests, separately enabled topic notifications, and far-right account access
after login. #11 covers topic surfaces, #17 account/session access and #18 saved
interests/personalization/notification preferences. Their backend and authenticated
UI remain unimplemented. "Seguir tópico" is the recommended wording; interaction
semantics, ranking and delivery channels still need agreement.

## Start contributing

Issues carry area labels for backend, frontend, sources, verification, i18n, auth,
notifications, operations and community. Start with an unclaimed task whose
decisions are settled. A status:needs-design issue starts with discussion; a
status:in-progress issue requires coordination with its current work. Large design
tasks should produce smaller implementation issues after the decision is accepted.

Read [CONTRIBUTING.md](CONTRIBUTING.md). Permission research in
[#1](https://github.com/BryanPinheiro77/acelera-news/issues/1) is a bounded first-contribution opportunity. The templates from
[#22](https://github.com/BryanPinheiro77/acelera-news/issues/22) are implemented;
check issue status before picking a task. Comment before substantial work to
avoid duplication. Report security concerns through [SECURITY.md](SECURITY.md).

[Detailed requirements](docs/ROADMAP.md) and [architecture decisions](docs/decisions/README.md)
retain the accepted constraints and unresolved tradeoffs. The optional
[GitHub tracking index #8](https://github.com/BryanPinheiro77/acelera-news/issues/8)
links back here; this Markdown file remains the roadmap's source of truth.
