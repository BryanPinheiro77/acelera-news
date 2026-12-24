# Acelera News API

## Admin panel — issue #138

`internal/admin` and migration 030 implement the single-operator panel of
[ADR 0060](../../docs/decisions/0060-admin-panel.md): a PBKDF2 password hash
from `ADMIN_PASSWORD_HASH` (generate it with `go run ./cmd/admin-hash`, which
reads standard input), opaque sessions stored as SHA-256 digests, PostgreSQL
login throttling and a read-only `GET /v1/admin/overview`. An empty hash
returns 404 for every `/v1/admin/` route.

## Offline newsletter delivery — issue #117

Migration 024 and `internal/newsletterdelivery` implement explicit consent,
confirmation, immediate address erasure on cancellation, seven-day pending and
90-day technical retention, Portuguese edition composition and single-attempt
delivery reservations. `internal/platform/resend` is dormant; all public
constructors keep real sending disabled. No automatic timer is installed.
`cmd/newsletter-cleanup` requires explicit apply and targets only the authorized
database. See [delivery contract and operation limits](../../docs/NEWSLETTER-DELIVERY.md).

## Offline CISA KEV collection — issue #46

Migration 016 and `internal/kev` prepare bounded complete-catalog JSON parsing,
conditional HTTP and atomic CVE-based persistence through `articles.Store`.
Advisories share the genuine CISA catalog link, with a URL-uniqueness exception
restricted to KEV. Changes/removals invalidate approval; absence is not a safety
or CVE rejection verdict. Original fields and last-present catalog provenance are
retained without inventing publication dates, severity or version ranges.
Source admission, live collection/scheduling, translation and publication remain
disabled. See [collector boundaries](../../docs/CISA-KEV.md) and
[ADR 0032](../../docs/decisions/0032-cisa-kev-catalog.md). The existing articles
PostgreSQL suite includes synthetic KEV behavior checks.

## Offline arXiv integration — issue #10

Migration 012 and `internal/arxiv` prepare seven-category Atom collection,
versioned paper metadata and complete original abstracts. Discovery keeps the
short excerpt; research storage is bound to the current article version/hash.
Original reading requires separate abstract admission and never invokes a model.
The source registry and collector remain disabled: no live command, environment
switch or schedule enables arXiv. See [source boundaries](../../docs/ARXIV-SOURCE.md)
and [ADR 0019](../../docs/decisions/0019-arxiv-metadata-and-abstract.md).

## Discovery integration — issue #11

After migration 011, `GET /v1/articles?area=news&topic=ai&topic=security` uses
Go-owned area/type mapping and OR topics. `area=papers` selects research, including
non-AI papers. Omit area to filter all public types by topic. Invalid IDs, scalar
duplicates, empty values, oversized selections and malformed queries return 400.

Discovery responses add `content_type`, optional `topics`, per-item `cursor_after`
and page `next_cursor` (with `next_before: null`). Send `cursor` with the same
selection to continue; changed filters require a fresh query. Order is descending
ID and is not a source-date/relevance sort or a historical snapshot. Cursors are
bounded/versioned, filter-bound public continuation data, not authorization.

Unfiltered `limit`/numeric `before` and `next_before` remain for legacy clients;
mixing `before` with discovery fields is invalid. See ADR 0018 for compatibility.
`Store.SetClassification` validates a bounded topic array and the advisory/Security
invariant against an exact article version/hash under lock. No command/endpoint
classifies actual source text. Stale/missing metadata projects as unknown, never
implicitly news/paper; classification does not change evidence or visibility.
The new migration has been exercised only on isolated synthetic schemas at this
stage, not applied to the dedicated development database.

## Feed translation projection — issue #52

Add `language=pt-BR|en|es` to either feed query to receive `reading_language`
and an item-level `reading` projection. Existing fields and cursors keep their
meaning. A ready translation includes its title, summary and kind. Otherwise,
the projection identifies the status and original language for the admitted
original. Go applies current source rights and exact translation identity in
a read-only snapshot. GET never starts translation work. See
[ADR 0024](../../docs/decisions/0024-translated-feed-projection.md) for details.

Go modular monolith. Requires Go 1.26+ and the dedicated PostgreSQL database.
Business behavior lives in sources, collection and articles; command packages
compose those modules. No scheduler, AI calls, translation or login is enabled.

## Local operation

From the repository root, load the ignored local environment and start PostgreSQL:

```sh
set -a
source .env
set +a
make db-up
make db-migrate
make collect
make dev-api
```

Start Colima first when it supplies your Docker daemon: `colima start`.
Database migrations are explicit, transactional and checksum-checked. Rerunning
an unchanged migration is safe; changing an applied migration is rejected.
The API does not migrate implicitly on startup. Add new numbered migrations for
later schema changes. Do not use another project's database or credentials.

For a fetch without database writes or DATABASE_URL:

```sh
make collect-dry-run
```

The first and only admitted publisher is InfoQ, using https://feed.infoq.com/.
Collection is invoked explicitly for this increment; this is not manual editorial
review. The runtime worker below can run the scheduled pass instead.

## Runtime worker

`cmd/worker` runs gated passes on their cadences, each under a PostgreSQL
advisory lock so a second replica idles. Every stage is off by default; with no
gates set it only serves `/healthz` and `/readyz` on `WORKER_ADDR`
(default `127.0.0.1:8081`).

```sh
make dev-worker                    # all stages off
WORKER_COLLECTION_ENABLED=true WORKER_COLLECTION_SOURCES=infoq make dev-worker
```

Collection checks admitted sources every minute and each source keeps its
15-minute due time. Collected candidates stay withheld.

Story grouping (`story_groups`, [ADR 0067](../../docs/decisions/0067-story-groups-title-similarity.md))
runs every 5 minutes without a gate: it reads published news, calls no provider
and groups near-identical reports from other sources so the feed shows one card.

`WORKER_VERIFICATION_ENABLED=true` (with `DEEPSEEK_API_KEY`) adds checking
rounds every 15 minutes: up to 3 withheld candidates collected in the last 7 days,
newest first, at most 3 attempts per content version, with web evidence from the
[trusted registry](../../docs/TRUSTED-EVIDENCE.md). Publication and provider calls
remain disabled in code until #82, so each round currently stops at the
publication gate without capturing or calling anything. Setting
`WORKER_DISCOVERY_ENABLED` to `true` fails at
startup until that stage is composed.

`WORKER_TRANSLATION_ENABLED=true` (with `DEEPSEEK_API_KEY`) adds a five-minute
round: a publication-to-enqueue reconciliation batch from a durable cursor,
recovery of expired translation attempts, and queue consumption once the
provider gate opens (#82). Add `-once` to run one pass of each enabled stage and exit. See
[ADR 0031](../../docs/decisions/0031-gated-runtime-worker.md).

Paper explanations read PDFs (SBC papers and arXiv papers without HTML)
through `cmd/pdftext`, which the worker runs as a separate process per file
from the directory of its own executable. Build it beside the worker
(`go build -o <dir>/pdftext ./cmd/pdftext`); without it, those papers are
explained from their record alone. See
[ADR 0065](../../docs/decisions/0065-isolated-pdf-paper-reading.md).

## Public read capacity

Go shares a nonblocking limit across the public feed, discovery and individual
reader, leaving health probes outside the reading gate. The default is four
concurrent reads, reduced for smaller database pools. Set
`API_READ_CONCURRENCY` to override it within the documented pool allowance.
Saturation returns a controlled `503` with `Retry-After: 1`. See
[ADR 0030](../../docs/decisions/0030-public-reading-resource-limits.md) for
the configuration bounds, local fixture and trust boundary.


## Collection and integrity

- Bounded HTTPS fetch: 20-second request timeout, 2 MiB response cap, at most
  three same-origin redirect hops and a maximum of 2,000 entries. Overall command
  timeout is 60 seconds. No user-supplied feed URL or arbitrary source is accepted.
- RSS/Atom discovery metadata only. HTML is reduced to plain text; script/style/
  iframe content is discarded. Full-content feed fields, remote images and article
  pages are not fetched or persisted. Summary is bounded to 1,000 Unicode characters.
- Original URLs require the admitted publisher's exact host and HTTPS, without
  credentials or custom ports. Fragments are removed; query strings are preserved.
- Blank/oversized titles, malformed supplied dates, and dates over 24 hours in the
  future are rejected. The future-date tolerance is a provisional technical rule,
  not a freshness promise. Missing dates stay null. English is inferred from the
  selected InfoQ edition and stored with language_evidence=source_default.
- Source ID plus publisher entry ID and original URL protect identity. Repeated
  entries update last_seen_at without duplicating records. Changed content advances
  its version and invalidates previous evidence/publication state. Conflicting
  identities are rejected instead of silently merging two records.
- Per-source transaction locks serialize concurrent persistence. Completed runs
  record counts; failed fetches get a controlled failure code. Persistence errors
  roll back the batch and exit nonzero; they currently lack a separate durable
  failed-run record when the save transaction itself fails.

Technical validation is not factual verification. All new/changed candidates are
stored with evidence_status=not_checked, publication_status=withheld and
withheld_reason=evidence_policy_pending. No manual approval queue or publication
command is provided. Evidence checks and automatic publication are the next design
increment in ADR 0007. There is no AI approval or truth badge hidden in this code.
The database also rejects published rows without passed evidence status.

InfoQ metadata/summary reuse follows the scope recorded in docs/SOURCES.md.
No full-article republication, translation or image rights are assumed.

The separate offline collection pass in `internal/collection` coordinates due
sources through PostgreSQL reservations and records controlled source health.
It shares candidate persistence with the manual collector. Isolated tests
drive the pass explicitly with local HTTPS fixtures; `cmd/worker` runs it when
collection is enabled. See
[ADR 0029](../../docs/decisions/0029-bounded-collection-scheduling.md) for lease,
backoff and conditional request behavior.


## Offline verification contract

Issue #2 adds `ExtractionInput` and `DecodeExtraction` before evidence assessment.
The versioned manifest binds exact title/summary spans to the article's current
content snapshot. It rejects omitted fields, stale content and invalid Unicode
offsets without calling a model. See [claim extraction](../../docs/CLAIM-EXTRACTION.md).

`internal/verification` defines a provider-neutral assessment JSON Schema,
bounded request/response types and strict decoding. Requests bind the exact
article/version, displayed title/summary, claim spans and backend-supplied evidence
to a SHA-256 snapshot. Responses cannot set source trust or publication fields.
All display text must be covered by the claim manifest, and the declared response
fields and bounds are checked. This does not establish semantic claim-extraction quality or truth.

Contract tests use synthetic fixtures only and require no API key, database or
network. `Evaluate` adds a conservative offline eligibility policy, validating all claim
references, exact evidence quotations and the current request snapshot. A supported
claim requires admitted primary support in this baseline; a contradiction blocks
eligibility. Eligibility is not a database publication write or a truth guarantee.
No provider integration or automatic publication is enabled. See
[contract, policy and limitations](../../docs/VERIFICATION-CONTRACT.md).

`internal/platform/deepseek` now contains a dormant Search & Fetch adapter with
local TLS tests. Its constructor always disables execution, with no exported
activation switch; no runtime command instantiates it. See
[adapter boundaries and limits](../../docs/DEEPSEEK-ADAPTER.md). Source admission,
live model execution and a spend budget remain pending.

The same disabled client also maps `Extract`/`Assess` requests to a tool-free JSON
completion contract and validates the returned manifests/assessments in Go.
Request snapshots, completion/usage bounds and negative assessments are tested
against local TLS fixtures; live model quality, orchestration and publication
remain pending. Supplying a key does not activate provider execution.

The PostgreSQL provider budget ledger supports 32 attempts per run and 4,000 per UTC
day (ADR 0056), with durable reservation/dispatch/outcome records. Apply additive migration
002 plus recovery/currency migrations 003/004 explicitly. Dollar reservations
enforce USD 0.25/run, USD 6/day (ADR 0066), USD 30/month (ADR 0037) and USD 5 for the first experiment.
Five-minute recovery refunds only unsent attempts, retires uncertainty without
replay, and fences late results. `make check-api-db` exercises this ledger and the article store in
isolated schemas. See [provider budget](../../docs/PROVIDER-BUDGET.md) for the
protocol, conservative uncertainty handling and verification limits.

Migration 005 adds immutable captured verification inputs and completed outcomes.
The `internal/verificationhistory` store records exact article versions, snapshots,
declared model/prompt versions and hashed evidence references. Stale results and
negative checks remain auditable without changing article visibility. No command
invokes this store yet. See [verification history](../../docs/VERIFICATION-HISTORY.md).

Migration 006 audits article content/visibility changes in the same transaction,
invalidates old approvals on correction and preserves immutable publication events.
`internal/publication` implements version-safe Apply/Withdraw with newer-check and
withdrawal barriers; every public constructor remains disabled. Local tests enable
only isolated synthetic fixtures. The collector can record correction events but
never calls the publisher. See [publication transitions](../../docs/PUBLICATION-TRANSITIONS.md).

## Reading API

API_ADDR defaults to 127.0.0.1:8080. DATABASE_URL is required.

- GET /healthz: liveness, independent of PostgreSQL.
- GET /readyz: database probe with a two-second deadline; 503 if unavailable.
- GET /v1/articles?limit=20&before=123: public reading query, two-second deadline,
  with limit 1–50 and optional positive integer cursor. Returns items and next_before.
  Only published entries with passed evidence are returned. Ordering/cursors follow
  descending internal IDs (ingestion order), not publication-date ranking; agree
  on reader ordering when integrating the frontend.

An available database with no published content returns HTTP 200:

```json
{"items":[],"next_before":null}
```

Database/query failures return 503, not an empty successful result. Invalid query
parameters return 400. Error bodies never include connection details. Responses
use no-store for this initial API. The frontend now reads this publication-filtered API; real published content is still empty.

## Verification

```sh
cd apps/api
go vet ./...
go test -race ./...
go build ./...
```

Tests use clearly labeled synthetic fixtures, not live publishers. PostgreSQL
behavior tests skip unless TEST_DATABASE_URL is explicitly set. From the root,
with the project environment loaded:

```sh
TEST_DATABASE_URL="$DATABASE_URL" make check-api-db
```

These tests create random isolated schemas, test actual migrations/persistence,
and drop only those schemas. They cover repeat/concurrent collection, content
updates, withheld/public boundaries, SQL constraints, rollback and migration
checksum mismatch. Unit/HTTP tests cover RSS/Atom normalization, invalid XML,
bounded bodies, redirects, unadmitted URLs, cancellation, query limits, pagination,
empty results and controlled failures. The CI workflow adds a disposable PostgreSQL
service running the same make target; actual hosted runs passed in PRs #29–#31. See [CI and protection plan](../../docs/CI-AND-BRANCH-PROTECTION.md).

Local verification on 2026-12-09 used PostgreSQL 18 through Colima/Compose: 15 real
InfoQ records inserted, then zero inserted and 15 unchanged on the next collection.
All remained withheld. Live health/readiness returned 200; the public article
query returned an empty list, and an invalid limit returned 400. No paid calls or
website deployment occurred.

## Offline reading-language contract

internal/readinglanguage defines per-tab preference changes and immutable
publication overrides, plus exact snapshot/scope/target matching for supplied
translation availability. It does not expose a runtime endpoint or change the
article API, database, provider activation or publication behavior. No jobs are
created and no API credits are spent. See the
[contract and trust boundaries](../../docs/ARTICLE-LANGUAGE-CONTRACT.md).

## Internal publication reading

GET /v1/articles/{id}/reading?language=pt-BR supports an optional per-article
choice (original, pt-BR, en or es). The query reads only published/evidence-passed
records; hidden/withdrawn/unknown IDs all return 404. The Go reading service applies
fresh source/scope permissions and the existing exact-version language planner.
Only admitted original title/summary content is enabled for InfoQ. Translation
lookup now reads persisted exact-version records from PostgreSQL. It never
creates work: no provider, full-text collection, job or paid call is introduced. Synthetic tests cover ready/pending/failed/unavailable states; they do
not create production translations. Responses are no-store, bounded by the HTTP
request deadline, and errors never include database/provider details.

See [internal reading](../../docs/INTERNAL-READING.md) and
[ADR 0012](../../docs/decisions/0012-internal-summary-reading.md).

## Translation schema foundation

Migration 007 and internal/translationstorage add versioned translation identities,
separate append-only attempts/results and an internal current-state view. The
scope is title/summary with pt-BR/en/es targets. make check-api-db includes its
synthetic isolated-schema concurrency, history, key and constraint tests.
The Go repository now provides bounded transactional Begin/Complete/Lookup, with
request replay/conflict checks, fresh source/publication admission and exact-key
lookup. Migration 008 stores completion fingerprints for repeat-safe outcomes.
cmd/api connects only Lookup to the reader; Begin/Complete remain unused by
runtime commands. There is no runtime worker or active provider. The internal view
must never be served directly: publication/current-version/source permissions
still belong in Go. InfoQ translation rights stay disabled, including for ready cached records. See [translation storage](../../docs/TRANSLATION-STORAGE.md).

The reader hookup was verified through PostgreSQL-backed HTTP integration tests.
Migrations 007/008 are now explicitly applied in the dedicated local database;
there remain 15 withheld articles, no stored translations and zero provider attempts.
Run migrations explicitly before using persisted translation reads on another checkout.

## Offline translation generation contract

internal/translation prepares title/summary payloads and strictly decodes responses
bound to the exact input and target. A portable JSON Schema, 12 authored synthetic
cases and a fuzz target cover structural/identity boundaries, not live translation
quality. An offline executor captures admitted originals via the transactional
repository, validates fake output and stores completion with fresh version/rights
checks. Synthetic PostgreSQL tests exercise capture-to-reader behavior and failures.
Background generation after permitted publication is accepted in ADR 0014, but
a dormant DeepSeek Generator now connects the shared budget/dispatch/accounting
path under the disabled gate, with a baseline prompt and local TLS fixtures.
Migration 009 adds translate without resetting allowances; tests apply it only in
isolated schemas. No runtime caller, scheduler or real provider call is enabled. See
[translation generation](../../docs/TRANSLATION-GENERATION.md).

## Offline translation-quality evaluation

From apps/api, `go run ./cmd/translation-eval` emits a frozen 24-case input plan.
It never creates a provider client or reads credentials. Optional local -responses
and -reviews files produce a per-case quality report tied to exact corpus/prompt/
response hashes. The accepted rubric requires no meaning/language errors and
at least 23/24 naturalness scores of 4/5 or higher. No real evaluation or paid
call has occurred. See [evaluation protocol](../../docs/TRANSLATION-EVALUATION.md).

Ordinary Go tests now also build and exercise the evaluation CLI as a child process,
checking its exit status, output and diagnostics with synthetic files and an empty
runtime environment. These are offline command-boundary checks, not model evaluation.

## Translation job foundation

`internal/translation.PlanJobs` selects pt-BR/en/es keys from a snapshot, skipping
the original language family. `translationstorage.Store.Enqueue` now reloads
publication/evidence/source permissions in its transaction before saving intents.
Migration 010 adds one immutable job intent per existing versioned translation
identity. Enqueue is an offline repository method, not an endpoint or running queue.
Isolated schema tests are included in `make check-api-db` through translationstorage.
No schedule, runtime caller, claim/retry mechanism or paid call is enabled. See
[job planning](../../docs/decisions/0016-persistent-translation-job-planning.md).

## Offline discovery filters

`articles.NewFilter` and `Filter.Matches` define immutable locale-independent topic
and content-type selection: OR within dimensions, AND between them. Synthetic
tests cover papers unrelated to AI, Security advisories, missing metadata and
invalid selections. The contract now drives the discovery endpoint, PostgreSQL
query and filter-bound cursors described above. No collector/classification
execution is enabled. See [discovery filters](../../docs/DISCOVERY-FILTERS.md).

## Local pipeline observability

Run `go run ./cmd/pipeline-report` from `apps/api` with the dedicated
`DATABASE_URL` exported after applying migrations. The command reads aggregates
in one read-only transaction and prints JSON to stdout. See the
[pipeline observability guide](../../docs/PIPELINE-OBSERVABILITY.md) for window,
provider allowance and structured event details.

## Offline weekly highlights

`go run ./cmd/newsletter-rank -cutoff 2026-12-21T12:00:00Z` reads a bounded weekly
pool and prints version-bound AI request batches. Add `-responses /tmp/responses.json`
to validate a local assessment artifact, select up to five important stories and
recheck current eligibility. It never constructs a model client, sends email or
changes publication state. See [ranking policy, operation and limits](../../docs/NEWSLETTER-RANKING.md).
