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
pagination and reader-applied visible-tab polling. Collection scheduling, checking,
publication and translation exist offline in the gated worker, but every stage
starts disabled. No live fact-checking, automated publication, runtime
translation, accounts, notifications or hosted website is running.
Kubernetes is a news/evidence subject, not a selected hosting dependency.

## Beta 1 — activation and deployment

Milestone: [Beta 1](https://github.com/BryanPinheiro77/acelera-news/milestone/1). The offline foundation is largely
complete, but nothing runs live yet: the public feed stays empty until a runtime
process and a qualified verification run exist. The path to a public beta is
activation and deployment, not more features.

- [x] [#81 — Gated runtime worker](https://github.com/BryanPinheiro77/acelera-news/issues/81) — [separate `cmd/worker`, off-by-default gates and per-stage advisory locks](docs/decisions/0031-gated-runtime-worker.md) with collection, 15-minute checking rounds of at most 3 articles ([trusted web evidence](docs/TRUSTED-EVIDENCE.md)) and translation rounds (durable reconciliation cursor, expired-attempt recovery, gated consumption). Provider and publication activation is #82; discovery stays outside the worker.
- [ ] [#82 — Bounded live qualification experiment](https://github.com/BryanPinheiro77/acelera-news/issues/82) — [terms, spending limits and 15-minute checking cadence accepted](docs/decisions/0037-provider-terms-budget-and-cadence.md); [ADR 0035](docs/decisions/0035-provider-submission-follows-display-rights.md) lifts the earlier InfoQ submission blocker. Next: the held-out qualification sample (authored cases plus real InfoQ articles labeled by Bryan). Any paid call still requires Bryan's explicit approval of the concrete experiment.
- [ ] [#20 — Hosting and safe releases](https://github.com/BryanPinheiro77/acelera-news/issues/20) — [Hostinger VPS with Compose](docs/decisions/0038-single-vps-hosting.md) and [approved deploys after CI](docs/decisions/0051-automatic-deploy-with-approval.md); images, stack and [deploy runbook](docs/DEPLOY.md) ready, VPS and domain pending
- [x] [#21 — Backup and restore](https://github.com/BryanPinheiro77/acelera-news/issues/21) — daily `pg_dump` kept 7 days plus Hostinger snapshots; restore check run on the VPS 2026-12-30 ([ADR 0068](docs/decisions/0068-backup-retention-and-restore-checks.md)); erasure replay after a restore in [#229](https://github.com/BryanPinheiro77/acelera-news/issues/229)
- [ ] [#56 — Hosting-level request limits](https://github.com/BryanPinheiro77/acelera-news/issues/56) — process-local cap done; the edge limit follows #20
- [ ] [#23 — Reading accessibility and responsiveness](https://github.com/BryanPinheiro77/acelera-news/issues/23) — the [2026-12-10 audit corrections](docs/audits/ux-ui-fixes-2026-12-10.md) (light contrast, feed position on return) merged in PR #36; real-content, assistive-technology and production-performance validation remain

Beta content: InfoQ plus bounded DeepSeek discovery, with verification on and a
small budget. [ADR 0035](docs/decisions/0035-provider-submission-follows-display-rights.md)
lets displayable fields be sent to the provider, so no per-publisher permission
is needed. [ADR 0036](docs/decisions/0036-broad-tech-verification-policy.md)
widens verification to all technology topics (general, AI, security, research)
with model-led search and Go validation against a trusted domain registry;
[#85](https://github.com/BryanPinheiro77/acelera-news/issues/85) adds official
release announcements as news sources off the critical path. Hosting
([ADR 0038](docs/decisions/0038-single-vps-hosting.md)) and the experiment budget
([ADR 0037](docs/decisions/0037-provider-terms-budget-and-cadence.md)) are decided;
provisioning the VPS/domain and approving the concrete paid experiment remain.
Publishing without verification is out of scope.
The beta can ship with originals and a "translation unavailable" label while
runtime translation (#6) stays off. Accounts and notifications (#17, #18, #54,
#55) follow the beta. The milestone does not authorize spending, source
activation or deployment.

## 1. Evidence and automatic publication — in progress

Goal: publish only the checked version of permitted content, with traceable
evidence and no routine manual editorial queue.

- [x] [#2 — Claim extraction and synthetic assessment cases](https://github.com/BryanPinheiro77/acelera-news/issues/2) — contract and reviewed 22-case synthetic baseline merged in PR #30 after all three CI jobs passed; summary/compound regression anchors implemented, no model-accuracy claim
- [x] [#14 — Offline model adapters with strict contract validation](https://github.com/BryanPinheiro77/acelera-news/issues/14) — merged in PR #24 after CI and review; live execution remains disabled
- [x] [#3 — Persistent spending controls](https://github.com/BryanPinheiro77/acelera-news/issues/3) — offline ledger, five-minute recovery and dollar limits merged in PR #25 after CI/review; paid execution disabled
- [x] [#4 — Verification history and version-safe publication](https://github.com/BryanPinheiro77/acelera-news/issues/4) — history and atomic transition/correction/withdrawal mechanics merged in PRs #27/#28 after CI/review; live policy/activation remains separate
- [x] [#50 — Evidence retrieval provenance and security](https://github.com/BryanPinheiro77/acelera-news/issues/50) — final-origin, redirect, freshness and retrieval boundaries enforced with local fixtures; merged in PR #64
- [x] [#51 — Automated checking/publication pipeline](https://github.com/BryanPinheiro77/acelera-news/issues/51) — official-release eligibility and synthetic end-to-end flow merged in PR #65; no live activation. Runtime composition is #81 and live qualification is #82.

Open decisions: evidence permissions/provenance, production semantic acceptance,
pipeline recovery and a bounded live quality experiment. Existing extraction,
publication and persistent-budget foundations remain accepted. A source URL
or matching quote alone does not prove a claim. Paid experiments need separate
approval; development can use synthetic fixtures and local transports.

## 2. Open reading and languages — in progress

Goal: a useful public feed with honest loading/error states, original attribution
and the reader's chosen language.

- [x] [#5 — Connect the feed, skeletons and non-disruptive refresh](https://github.com/BryanPinheiro77/acelera-news/issues/5) — merged in PR #31 after Go, PostgreSQL and frontend CI passed and author-side review; live publication remains disabled
- [x] [#13 — Article reading and evidence/correction context](https://github.com/BryanPinheiro77/acelera-news/issues/13) — merged in PR #33 after Go, frontend and PostgreSQL CI and author-side review; dedicated internal summary reader with source/context UI
- [x] [#11 — Topic pages, content types and composable filters](https://github.com/BryanPinheiro77/acelera-news/issues/11) — merged in PR #47 as d404f8c after exact-head CI and independent review. Go/PostgreSQL classification, topic filters, bound cursors, News/Papers routes and topic pages have synthetic API/browser checks; real classification/publication execution stays disabled.
- [ ] [#6 — Platform locales and article overrides](https://github.com/BryanPinheiro77/acelera-news/issues/6) — cookie-backed pt-BR/en/es interface and Go-backed tab-memory overrides are merged; versioned storage/read-only lookup is part of the closed #16 foundation. Feed projection is tracked separately below; runtime generation/rights remain pending.
- [x] [#52 — Translated feed projection](https://github.com/BryanPinheiro77/acelera-news/issues/52) — merged in PR #66, reusing exact stored title/summary translations and showing availability states
- [x] [#53 — Separate research-abstract translation scope](https://github.com/BryanPinheiro77/acelera-news/issues/53) — [separate research_abstract contract](docs/decisions/0034-research-abstract-translations.md) merged in PR #88: explicit rights, identified language, complete-input bounds, shared jobs/history and labeled reading; runtime/provider disabled
- [x] [#16 — Versioned translation foundation](https://github.com/BryanPinheiro77/acelera-news/issues/16) — written offline acceptance criteria complete through PR #43, with exact-head CI/bot review and acceptance audit. Storage, reader states/overrides, executor, dormant budgeted adapter, evaluation preparation, intents and enqueue are implemented. Runtime translation is not active; consumer/recovery is #44 and durable publication linkage is #45. Real quality, source rights and activation remain separate.
- [x] [#44 — Translation consumer, claiming and recovery](https://github.com/BryanPinheiro77/acelera-news/issues/44) — offline scope accepted through PR #72. PostgreSQL leases, bounded oldest-first consumption, read states, dispatch fencing and recovery are implemented. Runtime activation and explicit replacement requests remain separate.
- [x] [#45 — Durable publication-to-enqueue linkage](https://github.com/BryanPinheiro77/acelera-news/issues/45) — [atomic publication/enqueue and bounded historical reconciliation implemented offline](docs/decisions/0026-atomic-publication-translation-intents.md); merged in PR #73, runtime remains disabled
- [ ] [#34 — Contextual reading assistant](https://github.com/BryanPinheiro77/acelera-news/issues/34) — attach a selected quote and ask within the reading page, separately from translation; initial discovery is the published internal catalog. Interaction, privacy, provider and spending design remain pending.
- [ ] [#23 — Reading accessibility, responsive and performance validation](https://github.com/BryanPinheiro77/acelera-news/issues/23) — audit corrections and feed continuity merged in PR #36; real-content, assistive-technology and production-performance validation remain (Beta 1)

Accepted: Portuguese, English and Spanish. Platform language controls both UI and
default news language; a single article can use another language without changing
the platform. Preserve original links and identify translations. Open decisions:
translation rights/provider and reader ordering. ADR 0011 accepts unchanged URLs,
a preference cookie and temporary tab-scoped article overrides.
Accepted in ADR 0010: 60-second visible-tab polling with reader-applied updates,
compact three-column desktop cards (two at intermediate widths) and mobile lists for feed and future topic pages. Initial loading, empty results and backend failure must remain distinct.

## 3. Broader and reliable collection — in progress

- [x] [#46 — Official vulnerability advisory collection](https://github.com/BryanPinheiro77/acelera-news/issues/46) — [bounded offline CISA KEV collector and persistence](docs/CISA-KEV.md) under [ADR 0032](docs/decisions/0032-cisa-kev-catalog.md) merged in PR #86; no runtime source or publication activation
- [ ] [#85 — Official Go, PostgreSQL and Kubernetes release announcements as news sources](https://github.com/BryanPinheiro77/acelera-news/issues/85) — admission design pending; off the Beta 1 critical path since ADR 0035
- [ ] [#1 — Brazilian publisher permission research](https://github.com/BryanPinheiro77/acelera-news/issues/1)
- [x] [#10 — arXiv Atom and research provenance](https://github.com/BryanPinheiro77/acelera-news/issues/10) — merged in PR #49 as 4a7f3a2 after independent review and three passing CI jobs on 5385356. Seven categories, versioned metadata and complete original abstracts are implemented offline; runtime source/abstract admission and provider gates remain disabled.
- [x] [#9 — Scheduling, retries and source health](https://github.com/BryanPinheiro77/acelera-news/issues/9) — [bounded RSS/Atom scheduling and recovery implemented offline](docs/decisions/0029-bounded-collection-scheduling.md); merged in PR #79, runtime schedule disabled
- [x] [#15 — Bounded discovery beyond RSS](https://github.com/BryanPinheiro77/acelera-news/issues/15) — six-query offline Go batch merged in [PR #76](https://github.com/BryanPinheiro77/acelera-news/pull/76); no live provider activation. See [ADR 0027](docs/decisions/0027-bounded-external-discovery.md).
- [x] [#12 — Related coverage without losing distinct reports](https://github.com/BryanPinheiro77/acelera-news/issues/12) — [proposal and 24 synthetic cases](docs/RELATED-COVERAGE.md) delivered in PR #87; explicit relations with all cards retained selected. [ADR 0033](docs/decisions/0033-related-coverage.md) remains Proposed pending detailed agreement; no grouping engine is implemented

Permission research can start in parallel. New sources and their permitted fields
require admission before activation. Papers retain identifiers/versions and an
evidence-based review status; arXiv presence does not establish peer review.
Accepted cadence: RSS/Atom collection every 15 minutes and checking rounds every
15 minutes with at most 3 articles ([ADR 0037](docs/decisions/0037-provider-terms-budget-and-cadence.md)).
The gated worker (#81) implements both, but its stages start disabled and paid
checking waits for #82. Source expansion and grouping still need discussion;
analysis must respect shared provider limits.

## 4. Contribution safeguards and operations — in progress

- [x] [#22 — Issue forms and pull request guidance](https://github.com/BryanPinheiro77/acelera-news/issues/22) — implemented; YAML/basic structure checked, GitHub form rendering not browser-tested
- [x] [#7 — PostgreSQL CI and main-branch protection plan](https://github.com/BryanPinheiro77/acelera-news/issues/7) — merged in PR #29 with all three hosted jobs passing; main-protection settings remain a proposal awaiting separate agreement
- [x] [#57 — Effective main protection](https://github.com/BryanPinheiro77/acelera-news/issues/57) — follow-up to #7; agreed settings applied and documented (PR #78)
- [ ] [#56 — Public API abuse/resource protection](https://github.com/BryanPinheiro77/acelera-news/issues/56) — [process-local reading cap implemented and measured locally](docs/decisions/0030-public-reading-resource-limits.md); hosting-level limits remain separate
- [x] [#19 — Pipeline observability and cost reporting](https://github.com/BryanPinheiro77/acelera-news/issues/19) — [structured logs and local report](docs/decisions/0028-pipeline-observability.md) merged in PR #77; Prometheus and Grafana deferred
- [x] [#21 — Backup, restore and migration recovery](https://github.com/BryanPinheiro77/acelera-news/issues/21) — see Beta 1 above and [deploy runbook](docs/DEPLOY.md)
- [ ] [#20 — Hosting and safe releases for open tabs](https://github.com/BryanPinheiro77/acelera-news/issues/20) — [ADR 0038](docs/decisions/0038-single-vps-hosting.md); see Beta 1 above

Main protection is applied (#57) and hosting is decided in ADR 0038. Remaining:
VPS/domain provisioning, restore on the VPS, edge request limits and operational
targets. Live news refresh and application release continuity are separate
problems. No deployment is authorized until Bryan approves the concrete action.

## 5. Optional accounts and delivery — planned, design pending

- [ ] [#17 — Accounts and secure cookie sessions](https://github.com/BryanPinheiro77/acelera-news/issues/17) — [ADR 0023](docs/decisions/0023-accounts-and-cookie-sessions.md) records the accepted design. [PR #69](https://github.com/BryanPinheiro77/acelera-news/pull/69) tracks registration, sign-in, sign-out and the password reset/change slice. Email verification and recovery use test-only delivery, and public registration stays disabled. Permanent account deletion is the next slice.
- [ ] [#18 — Opt-in notifications and saved preferences](https://github.com/BryanPinheiro77/acelera-news/issues/18)
- [ ] [#117 — Weekly newsletter highlights](https://github.com/BryanPinheiro77/acelera-news/issues/117) — [AI-assessed ranking](docs/NEWSLETTER-RANKING.md) merged in #120; [offline consent/delivery continuation](docs/NEWSLETTER-DELIVERY.md) implemented locally for Monday 09:00 São Paulo, with Resend dormant and 7/90-day retention; independent review/CI, real quality evaluation and operational activation remain pending
- [ ] [#54 — Topic interest persistence and controls](https://github.com/BryanPinheiro77/acelera-news/issues/54) — implementation follow-up of #18, coordinated with #17; interests never implicitly enable notifications
- [ ] [#55 — Personalized feed from explicit interests](https://github.com/BryanPinheiro77/acelera-news/issues/55) — follow-up of #18; agree selection/empty states/cursor behavior, without implied tracking or an AI recommender

Order: #17 comes first. #54 interests need an owner identity for server-side
ownership and cross-device persistence, #55 selects from those saved interests,
and #18 delivery needs a verified destination and revocable consent. Design,
contracts and synthetic tests for #54/#55/#18 can proceed in parallel. Bryan
decided that following topics requires an account: guests keep the existing
public topic filters, with no device-only interests or guest-to-account merge.

Reading remains open. Final Argon2id parameters, retention for deleted accounts,
and the notification delivery channel/provider still need discussion. Store
salted password hashes in the database, never plaintext. Application secrets belong in server environment
variables. Notification consent is separate from creating an account.

Accepted reader requirements: topic interests, a "Para você" feed based on those
interests, separately enabled topic notifications, and far-right account access
after login. #11 covers topic surfaces, #17 account/session access and #18 saved
interests/personalization/notification preferences. Their backend and authenticated
UI remain unimplemented. "Seguir tópico" is the recommended wording; interaction
semantics, ranking and delivery channels still need agreement.

## 6. Product proposals — confirmation required

- [ ] [#58 — Recent publications on the landing](https://github.com/BryanPinheiro77/acelera-news/issues/58) — [accepted three News entries after the project](docs/decisions/0041-landing-recent-news-and-motion.md), hidden on empty success, bounded public reads and accessible motion/hover; fuller presentation, native/scroll walkthrough and adaptive entrances independently reviewed at c5077f9; push approval and exact-head CI pending
- [ ] [#59 — Read-only administration and product metrics](https://github.com/BryanPinheiro77/acelera-news/issues/59) — evaluate scope/privacy/access and simpler alternatives; separate from #19 operational observability, without an editorial approval queue

Recording these proposals does not accept their implementation or select tools,
providers, analytics, roles or tracking mechanisms.

## Start contributing

Issues carry area labels for backend, frontend, sources, verification, i18n, auth,
notifications, operations and community. Start with an unclaimed task whose
decisions are settled. A status:needs-design issue starts with discussion; a
status:in-progress issue requires coordination with its current work. Large design
tasks should produce smaller implementation issues after the decision is accepted.

Open issues now identify current state, expected delivery, accepted/pending
decisions, code/ADR references, dependencies, first contribution and verification.
Follow-up issues own bounded delivery; parent #6/#18 retain cross-cutting design
and integration context. Comment before implementation to avoid duplicate work.

Read [CONTRIBUTING.md](CONTRIBUTING.md). Permission research in
[#1](https://github.com/BryanPinheiro77/acelera-news/issues/1) is a bounded first-contribution opportunity. The templates from
[#22](https://github.com/BryanPinheiro77/acelera-news/issues/22) are implemented;
check issue status before picking a task. Comment before substantial work to
avoid duplication. Report security concerns through [SECURITY.md](SECURITY.md).

[Detailed requirements](docs/ROADMAP.md) and [architecture decisions](docs/decisions/README.md)
retain the accepted constraints and unresolved tradeoffs. The optional
[GitHub tracking index #8](https://github.com/BryanPinheiro77/acelera-news/issues/8)
links back here; this Markdown file remains the roadmap's source of truth.
