# Architecture Decisions

| Record | Status |
| --- | --- |
| [0001 — Go, PostgreSQL, Next.js](0001-modular-backend-and-web-stack.md) | Accepted |
| [0002 — Collection and translation](0002-go-collection-and-bounded-translation.md) | Accepted for Go RSS/Atom collection; AI proposals open |
| [0003 — Optional accounts](0003-open-feed-and-optional-accounts.md) | Proposed; open reading accepted in 0004 |
| [0004 — Separate landing and reading](0004-separate-landing-and-reading-experience.md) | Accepted; final logo pending |
| [0005 — MIT, public repository, CI](0005-mit-public-repository-and-ci.md) | Accepted |
| [0006 — Tektur wordmark](0006-tektur-wordmark.md) | Accepted |
| [0007 — Publication validation](0007-publication-validation.md) | Go-controlled evidence workflow accepted; offline contract implemented; production policy pending |
| [0008 — Persistent provider limits](0008-persistent-provider-limits.md) | PostgreSQL, cadence, attempt/dollar limits and recovery accepted; implemented offline |
| [0009 — Verification history and publication](0009-verification-history-and-publication.md) | History, atomic transition/audit and correction/withdrawal mechanics implemented offline; production policy/activation pending |
| [0010 — Open feed API and refresh](0010-open-feed-api-and-refresh.md) | Visible-tab polling, reader-applied updates and responsive cards/list accepted; merged in PR #31 |
| [0011 — Platform language preferences](0011-platform-language-preferences.md) | Cookie, unchanged URLs and tab-scoped article overrides accepted; interface and internal reading implemented locally; translation execution pending |

| [0012 — Dedicated internal summary reading](0012-internal-summary-reading.md) | Accepted route and summary-first scope; implemented locally without translation activation |


| [0013 — Versioned translation storage](0013-versioned-translation-storage.md) | Accepted PostgreSQL projection plus attempt history; schema/repository merged in PR #35; read-only reader hookup merged in PR #37; generation disabled |

| [0014 — Translation generation timing](0014-translation-generation-timing.md) | Background after permitted publication accepted; offline contract/executor/tests local, runtime generation disabled |

| [0015 — Translation quality evaluation](0015-translation-quality-evaluation.md) | Accepted 24-case bilingual pilot rubric; offline preparation only, no paid authorization |

| [0016 — Persistent translation job planning](0016-persistent-translation-job-planning.md) | PostgreSQL intents and pt-BR/en/es planner merged in #42; admission-rechecking enqueue local, no runtime caller/consumer |

| [0017 — Topics and content-type filters](0017-topic-and-content-type-filters.md) | Reading areas and OR/AND semantics accepted; local API/schema/UI integration follows ADR 0018; full review/publication pending |

| [0018 — Discovery routes and continuation](0018-discovery-routes-and-continuation.md) | Routes, ID order and filter-bound cursor accepted; integration in progress |

| [0019 — arXiv metadata and abstracts](0019-arxiv-metadata-and-abstract.md) | Seven-category original metadata/abstract scope accepted; source disabled |

| [0020 — Reading navigation and preferences](0020-reading-navigation-preferences.md) | Accepted; person-icon account/preferences menu, inactive account entries and discovery-compatible continuity |

| [0021 — Evidence retrieval provenance](0021-evidence-retrieval-provenance.md) | Accepted direction. Go contract and direct transport exercised with local fixtures. Source permissions and runtime integration remain pending. |
| [0022 — Evidence checking and publication pipeline](0022-evidence-publication-pipeline.md) | Accepted explicit offline checks, official-release eligibility, qualification and conservative recovery. Production implementation and activation remain pending. |
| [0023 — Account authentication and cookie sessions](0023-accounts-and-cookie-sessions.md) | Accepted for email/password sign-in, PostgreSQL sessions, email verification and recovery through Resend, deletion and CSRF boundary; registration, sessions and password lifecycle implemented with test delivery |
| [0024 — Translated titles and summaries in the feed](0024-translated-feed-projection.md) | Accepted locale and response contract for reading already stored translations |
| [0025 — Bounded translation job consumption](0025-translation-job-consumption.md) | Offline lease, queue selection, dispatch fencing and recovery accepted and implemented; runtime remains disabled |
| [0026 — Atomic publication and translation intents](0026-atomic-publication-translation-intents.md) | Offline atomic transaction and bounded historical reconciliation implemented |

| [0027 — Bounded external discovery](0027-bounded-external-discovery.md) | Six fixed general queries, diagnostic metrics and offline batch accepted; no runtime or paid activation |
| [0028 — Pipeline observability and provider cost reporting](0028-pipeline-observability.md) | Structured Go events and local read-only report accepted; continuous metrics deferred |
| [0029 — Bounded collection scheduling and source health](0029-bounded-collection-scheduling.md) | Explicit offline Go pass, PostgreSQL ownership, source health and backoff accepted |
| [0032 — CISA KEV catalog collection](0032-cisa-kev-catalog.md) | Full-catalog bounds, CVE identity and restricted shared-URL exception accepted; offline implementation, runtime disabled |

| [0030 — Public reading API resource limits](0030-public-reading-resource-limits.md) | Process-local read cap accepted and implemented; hosting-level limits remain separate |
| [0031 — Gated runtime worker](0031-gated-runtime-worker.md) | Separate cmd/worker, off-by-default gates and per-stage advisory locks accepted; collection is the first composed stage |

| [0033 — Related coverage](0033-related-coverage.md) | Proposed; explicit relations and retaining all cards selected, event fields/window/evaluation still pending agreement; no implementation |

| [0034 — Separate research abstract translations](0034-research-abstract-translations.md) | Accepted distinct scope and explicit rights; offline storage, execution and reading, no provider activation |
| [0035 — Provider submission follows display rights](0035-provider-submission-follows-display-rights.md) | Displayable fields may be sent to the provider for checking; supersedes per-source submission permission from ADR 0022 |
| [0036 — Broad technology verification policy](0036-broad-tech-verification-policy.md) | All tech topics with claim kinds, model-led search and Go validation against a trusted domain registry; supersedes the release-only scope; not implemented |
| [0037 — Provider terms, spending limits and checking cadence](0037-provider-terms-budget-and-cadence.md) | DeepSeek terms accepted for public text (no opt-out needed); USD 5 experiment, 2/day, 30/month; checks every 15 min, 3 per round |
| [0038 — Single VPS hosting](0038-single-vps-hosting.md) | Hostinger VPS with Compose and Caddy, GHCR images from Actions, manual releases (superseded by 0051), daily dumps plus provider snapshots |
| [0039 — Registry expansion and incident evidence](0039-registry-expansion-and-incident-evidence.md) | 432 reviewed entries (190 primary subjects, BR outlets, regulators, statistics, careers); incidents may rest on two security outlets; subjects match whole words |
| [0041 — Landing recent news and motion](0041-landing-recent-news-and-motion.md) | Accepted three News entries after the project, hide empty results, explicit retry and bounded accessible landing motion/hover |
| [0042 — Partial publication](0042-partial-publication.md) | Publish the title plus only fully verified summary sentences; one fixed displayed text per content version |
| [0043 — Production verification](0043-production-verification.md) | Automatic publication of verified stories behind three keys; USD 2/day, 30/month; 30-day price review; experiment cap only for qualification runs |
| [0044 — Translated display and activation](0044-translation-display-and-activation.md) | Machine-translated title and summary for admitted sources, labelled; translation live behind the price review |
| [0045 — Public reading limits](0045-public-reading-limits.md) | 120 requests/min per client (burst 60), IPv6 by /64, address via Caddy → Next → Go, 429 with Retry-After |
| [0046 — Safe releases for open tabs](0046-safe-releases-for-open-tabs.md) | Caddy holds requests during restarts, old chunks kept 14 days, hidden tabs reload safely, additive APIs and expand/contract migrations, indexing only on the HTTPS domain |
| [0047 — Primary-source papers and advisories](0047-primary-source-papers-and-advisories.md) | arXiv and CISA KEV published as collected with labels; 150 papers/day balanced by category; KEV only last 14 days |
| [0048 — Paper language inference](0048-paper-language-inference.md) | Local en/pt/es inference with abstention; versioned recovery of stored und papers; existing title/summary translation scope |
| [0049 — Weekly newsletter ranking](0049-newsletter-weekly-ranking.md) | AI editorial rubric; Go selects up to five current weekly highlights; offline ranking only, no email/provider activation |
| [0050 — Newsletter consent and delivery](0050-newsletter-consent-and-delivery.md) | Account-free opt-in/confirmation, Monday 09:00 São Paulo, Resend, single-attempt delivery and 7/90-day retention; simulated only |
| [0051 — Automatic deploy with approval](0051-automatic-deploy-with-approval.md) | Release after CI passes on main; deployment waits for approval in `production`; stale requests skip; `AUTO_DEPLOY` switch; supersedes manual-only releases |
| [0052 — SBC OpenLib proceedings](0052-sbc-proceedings.md) | SBSeg, SBBD, SBES, BRACIS and ENIAC papers over OAI-PMH, published as peer-reviewed primary sources; last 180 days, 20/day in turn across events |
| [0053 — Newsletter activation](0053-newsletter-activation.md) | `NEWSLETTER_ENABLED` plus secret, sender, Resend key and https `SITE_URL` turn mail on; worker stage every 15 minutes for cleanup and the Monday edition; 100 subscribers and 100 sends/day |
| [0054 — Technology scope and company newsrooms](0054-technology-scope-and-company-newsrooms.md) | `extraction-v5` technology flag withholds non-technology stories as `out_of_scope` before retrieval; registry v5 adds reachable company newsrooms |
| [0057 — Unconfirmed news credited to its trusted outlet](0057-source-attributed-news.md) | Unconfirmed technology stories from registry-trusted outlets publish labeled "Reportada por"; others say "Confirmada por outras fontes"; checks every 5 minutes |
| [0058 — AI-written article bodies](0058-ai-written-article-bodies.md) | Published news gets an AI retelling in pt-BR, en and es from the story page or its confirmed pages; only the prose and URLs are stored; copy guard, 60% budget yield, per-source opt-out |
| [0059 — Official AI lab sources](0059-official-ai-lab-sources.md) | OpenAI, Google DeepMind and Meta newsroom feeds with a 14-day age bound; Anthropic and DeepSeek have no feed |
| [0061 — 4,000 provider calls and USD 3 per day](0061-daily-limit-4000.md) | Daily limits 2,000 → 4,000 calls and USD 2 → USD 3 for the initial backlog; monthly USD 30 unchanged |
| [0062 — Retrying failed translations](0062-translation-retry-policy.md) | Failed translations retry after an hour: budget denials up to 48 times, charged failures up to 3 attempts; uncertain sends never |
| [0063 — Feed order by the date cards show](0063-feed-order-by-card-date.md) | The reader opts in to ordering by the source date cards show, capped by collection time; date cursors keep the emitted position |
| [0064 — AI explanations of papers and security advisories](0064-paper-and-advisory-explanations.md) | Papers and KEV advisories get four-part AI explanations from their record and, for arXiv, the paper's HTML text, read transiently every 15 seconds at most |
| [0065 — Isolated PDF reading for paper explanations](0065-isolated-pdf-paper-reading.md) | SBC and HTML-less arXiv papers are explained from their PDF text, read by PDFium in WebAssembly inside a child process with no environment, filesystem or network beyond its stdin, and bounded time, memory and output |
| [0066 — USD 6 per day and news bodies before papers](0066-daily-usd-6-news-bodies-first.md) | Daily dollar limit USD 3 → USD 6; story and advisory bodies before papers; monthly USD 30 unchanged |
| [0067 — Group duplicate stories by text similarity (stage 1)](0067-story-groups-title-similarity.md) | Worker stage groups near-identical reports from other sources within 48 h; one card lists the others as "Também em" |
| [0068 — Backup retention and restore checks](0068-backup-retention-and-restore-checks.md) | Dumps and logs kept 7 days, dumps owner-only; restore check script run on production 2026-12-30; erasure replay in ADR 0070 |
| [0069 — Account email through a PostgreSQL outbox](0069-account-email-outbox.md) | Verification and reset codes derived from a stored nonce with a server secret; API-side mailer with SKIP LOCKED, retries and idempotency keys; off until configured |
| [0070 — Redo erasures after a restored dump](0070-erasure-replay-after-restore.md) | Keyed pseudonyms of erased addresses in the API log for 7 days; `erasure-replay` redoes them after a restore, before any email |
| [0060 — Single-operator admin panel](0060-admin-panel.md) | One admin password hashed in `ADMIN_PASSWORD_HASH`; opaque PostgreSQL sessions; read-only `/admin` with subscribers, pipeline and spend |
| [0056 — 2,000 provider calls per day](0056-daily-attempt-limit.md) | Daily attempt limit 512 → 2,000; dollar limits unchanged |
| [0055 — One trusted outlet confirms a story](0055-one-outlet-confirmation.md) | `broad-tech-evidence-v2`: one independent trusted outlet suffices; share markers dropped from URLs; BBC, Eurostar and Cloudflare changelog added; 6 checks per round |

| [0040 — News source admission](0040-news-source-admission.md) | Twelve more sources (security, business, dev, Brazil) with per-source editorial filters; summaries only |

Copy TEMPLATE.md for meaningful decisions. Use Proposed during discussion and
Accepted only after agreement with Bryan. Distinguish implemented behavior from
plans and include consequences and concrete revisit criteria.
