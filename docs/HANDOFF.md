## Account screens split — #241 (2027-01-02)

- `/account` now holds only the signed-in settings; signed-out visitors go to
  `/account/sign-in`. Registration, password recovery and the two pages the
  email links open (`/account/confirm`, `/account/reset-password`) each have
  their own route, with cross links. A shared layout returns 404 while
  `ACCOUNT_WEB_ORIGIN` is unset.
- With the code in the link, only the password is asked; the code sits in a
  hidden input so a failed attempt (for example a breached password) keeps it.
- Email links changed with the API release. Links sent before it
  (`/account#verify=…`, `/account#reset=…`) still work: every account page
  forwards a code fragment to the page that uses it (`src/lib/account-link.ts`,
  unit tested).
- Checked locally with Playwright against a local API and synthetic codes: old
  verification and reset links, breached-password retry keeping the code, a
  link on the wrong page, sign-in, redirect of signed-in visitors, deletion.
  No automated browser test covers these pages yet.

## Account launch preparation — #238 (2027-01-02)

The privacy policy gains an "Optional account" section in the three languages,
shown while `ACCOUNT_WEB_ORIGIN` is set or `ACCOUNT_DATA_RETAINED=1` (page
closed, accounts still stored, with a closed note); before any launch the
policy is unchanged. Compose passes both to the web service, empty by default. DEPLOY.md section 7 has the launch and browser checks. Opening
accounts in production still needs Bryan's approval.

## Erasure replay after a restore — #229 (2027-01-02)

Bryan chose keyed pseudonyms in the API log (ADR 0070), best effort. After an
unsubscribe, newsletter erasure or account deletion commits, the API logs
`erasure recorded kind=... key=<HMAC> id=... generation=...` under
`ERASURE_SECRET`. After a dump restore, `sudo ./erasure-replay.sh <dump>`
checks journal coverage, then erases again only the rows those records name,
and fails closed so the app stays stopped (DEPLOY.md section 6). The privacy
policy says so, with its limits, in the three languages. Production needs
`ERASURE_SECRET` in `.env` at the next release.

## Account safeguards — #235 (2026-12-30)

Per-client limits now run in Go memory (`internal/platform/clientlimit`, shared
with the public API): registration and reset requests allow 3, then one every
10 minutes; sign-in, code redemption, password changes and deletion allow 10 a
minute. New passwords are checked against HIBP's range API and refused with 422
on a match; the check fails open after 2 s. The API purges expired codes,
outbox rows and sessions hourly. Argon2id moved to 64 MiB, t=2 (81 ms on the
VPS); older hashes upgrade at sign-in. ADR 0023 records the measurements and
alternatives. Still before registration opens: #229, the privacy policy for
accounts and HIBP, and a production test that Bryan approves.

## Account email outbox — #234 (2026-12-30)

Bryan chose asynchronous delivery from PostgreSQL (ADR 0069), a check against
leaked passwords through HIBP k-anonymity (next increment) and per-IP limits
in Go memory (next increment). The order after this: limits, cleanup and the
Argon2 benchmark; then #229; then a production test with accounts on, which
Bryan approves before registration opens; then #54, #55, #98 and #18.

Migration 038 adds `account_email_outbox`. The API runs the mailer, with
templates in pt-BR, en and es, and the account page fills the code from the
link fragment. Production stays off until `ACCOUNT_EMAIL_SECRET` and
`ACCOUNT_EMAIL_FROM` are set (DEPLOY.md section 7).

## Backup retention and restore check — #21 (2026-12-30)

Bryan kept the 7-day retention (ADR 0068). `deploy/restore-check.sh` restored
the production dump of 2026-12-30 00:08 UTC into a throwaway container. The
restore took 2 s, `migrate` from release `eab139f` accepted all 35 checksums,
and there were no invalid constraints or indexes. The script printed only row
counts and removed everything it created. That run used the first version of
the script; the merged one also fails on invalid constraints or indexes, and
CI tests it against synthetic dumps. Dumps are now owner-only and pruned every 10 minutes,
so none is older than 7 days. The restore runbook turns the newsletter off and
restores in one transaction. Synthetic tests cover a failing migration, a
modified applied migration and a rerun. The privacy policy now says that erased
data can remain in the daily copies for up to 7 days.

Pending:
- #229: after a restore, redo the erasures made since the dump. Until then
  the runbook keeps the worker stopped.
- Confirm the Hostinger snapshot retention in the panel.

## Domain live — #130 (2026-12-22)

`https://aceleranews.com.br` serves production (release `36ffc99`, which also
accepts full arXiv feeds, #134/#136):
- Caddy holds a Let's Encrypt certificate for the domain and `www`;
- `www` and `http://` answer with a 308 redirect to the bare domain;
- `robots.txt` now allows indexing;
- Open Graph URLs use the domain.

The server `.env` sets
`SITE_ADDRESS="aceleranews.com.br, www.aceleranews.com.br"` (quoted for the
restore shell) and `SITE_URL=https://aceleranews.com.br`; the previous file is
kept as `.env.bak-202612221655`. The site no longer answers by IP; SSH and the
release workflow still use the IP.

On 2026-12-22 the SBC stage published 20 papers (4 per event). The arXiv daily
cap of 150 was already reached that day.

Pending:
- Bryan creates the DeepSeek key and puts it in the server `.env` to enable
  verification and translation;
- Resend sending (API key, newsletter wiring, #117) comes later.

## SBC OpenLib proceedings — #132 (2026-12-22)

Production runs `005d90f` (phone page turning, #128/#129). Bryan decided not
to use `AUTO_DEPLOY`: every release is dispatched by hand and approved in
`production`. He registered `aceleranews.com.br` at Registro.br with A records
for the apex and `www`; #130 tracks the switch from the IP (PR #131 already
sends `www` to the bare domain once `SITE_ADDRESS` lists both names). The
Resend domain `news.aceleranews.com.br` (São Paulo, tracking off) and a
`p=none` DMARC record were added; no API key exists and sending stays disabled.

Bryan chose SBC OpenLib as the first peer-reviewed paper source
([ADR 0052](decisions/0052-sbc-proceedings.md)): SBSeg, SBBD, SBES, BRACIS and
ENIAC, published as primary sources, last 180 days (90 would have skipped the
September editions), 20 papers a day in turn
across events, labelled "Revisado por pares". `internal/sbc` harvests OAI-PMH;
`primarysources.Proceedings` runs as the worker's sixth stage. A live harvest
(180-day window) returned 927 papers; a local `-once` run with an earlier
90-day window stored 545 BRACIS/ENIAC papers and published 20. ACL Anthology and
OpenReview stay in #132 for later.

## Accounts, first two slices — issue #17 / PR #69

ADR 0023 records the agreed design. Migration 036 and the private Go accounts
API implement email-first registration, verification, Argon2id credentials and
opaque PostgreSQL sessions. Migration 037 adds single-use password recovery
codes. A reset revokes all sessions, while a signed-in change requires the
current password and rotates the current session without extending its absolute
deadline. Both operations invalidate previous recovery codes. Login issuance
rechecks the verified credential under the same row lock as password updates.
Next.js owns cookie changes and the origin checks.
The PR review follow-up sets a 12-character password minimum, validates
Bearer authentication at the Go boundary and supports bounded Argon2id
parameter upgrades on successful login without weakening existing hashes.

Set the web server's `ACCOUNT_WEB_ORIGIN` to its exact origin to expose the
account entry point (for example `http://127.0.0.1:3000` with `next dev`).
Production requires HTTPS. The normal Go runtime has no email sender.
Registration and recovery are exercised with synthetic data and a test sender.
Their public launch still depends on approved delivery, retention and launch
safeguards. Permanent deletion is implemented in the API (current password, explicit
confirmation, optional newsletter cancellation) and on the account page: a
required checkbox, a keep/unsubscribe choice shown only when Go reports
`newsletterErasure`, defaulting to keep, and the cookie cleared only after Go
answers 204. The newsletter erasure runs in the deletion transaction. Server
Action logic lives in `src/lib/account-flow.ts`, tested with a fake Go API
(`tests/account-flow.test.ts`): rejected origins never call Go or touch the
cookie, login/logout/password change/deletion set or clear it correctly, and a
refresh Go rejects with 401 clears it.
See [ADR 0023](decisions/0023-accounts-and-cookie-sessions.md).

## First production deploy and worker fixes — #123 (2026-12-22)

PR #122 merged at `ff8ac10` after five PR Reviewer rounds (final assessment
with no blockers at 3fbf7b6). Bryan provisioned a Hostinger KVM 1 (1 vCPU,
4 GB, Ubuntu 26.04.1 LTS). Section 1 of the deploy runbook ran as written; SSH
password login was also disabled. Bryan approved creating the `production`
environment (himself as required reviewer, `main` only), its four secrets and
the server `.env` without the DeepSeek key. The first Release (run
50939138618) built and was approved, but the SSH connection from the runner
timed out; probes from eight countries reached the VPS and the rerun connected
and rolled out `ff8ac10` (generation 108). The site answers on
`http://187.127.49.58`; arXiv papers publish without verification, and no
provider call is configured. `AUTO_DEPLOY` stays unset.

Production showed two worker bugs (#123): with 1 vCPU pgxpool allowed four
connections, so concurrent stages holding lock connections starved the others
(collection and translation timed out at startup), and the KEV parser rejected
the live catalog's top-level `title`, so advisories never collected. The
server's `DATABASE_URL` carries `pool_max_conns=10` as a mitigation; remove it
after this fix is deployed. This branch sizes the worker pool and accepts
`title`; a local run against the live catalog collected 1861 records.
Next: PR Reviewer, push approval, the approved deploy, a restore test, then
`AUTO_DEPLOY`. A domain is still required for HTTPS links and Resend.

## Automatic deploy with approval — ADR 0051 (2026-12-21)

PR #121 merged; newsletter real sending stays disabled and #117 remains open
for activation. Bryan is provisioning the Hostinger VPS for the first deploy and
chose deployment requests after CI that wait for his approval in `production`
([ADR 0051](decisions/0051-automatic-deploy-with-approval.md)). Branch
`feat/auto-deploy-approval` (worktree `auto-deploy`) changes only
`release.yml` and documentation: `workflow_run` after CI on `main`, release-path
comparison with the newest earlier CI-passing commit, the `AUTO_DEPLOY` switch,
and a staleness skip so an older approval cannot roll the site back. GHCR images
were confirmed publicly pullable. The `production` environment, its reviewer,
secrets and the variable do not exist yet. actionlint (with shellcheck) passed
and the path comparison was exercised against real `main` history plus two
synthetic local commits; the workflow itself has not run on GitHub. PR Reviewer
(`msg_18db0a3db96d`, answer `msg_ed409573aab7`) found a P2 at d876197: the shared
`release-images` queue let an older CI rerun replace the newest pending build.
The correction removes that group, adds a current-release job before the deploy
group and moves the `main` tag only for current main; the check script was
exercised against a synthetic repository (older A/B false, C and C after a
docs-only merge true). Re-review (`msg_f4e7d905c35e`) found the precheck is not
atomic with joining the deploy group and that `main` tag promotion could still
regress. The next correction removes the deploy concurrency group and the
`main` tag; `rollout.sh` serializes with `flock`, skips releases below the live
first-parent position and installs per-release staged stack files under the
lock. `deploy/test-rollout.sh` (in CI's Go job) passed in Ubuntu 24.04 with a
stub docker, and fails when the guard or the lock is removed. Re-review
(`msg_3ab9a4e61d2d`) then found attempts of one SHA shared `incoming/<sha>`
outside the lock; staging is now per run attempt and rollout.sh installs and
removes only its own directory. The regression for two same-SHA attempts fails
against the previous rollout.sh and a remove-all mutant.
Bryan also approved an incident playbook and the report on the VPS: a separate
commit adds `docs/OPERATIONS.md` and builds `pipeline-report` into the Go image
(run through the `api` service, which receives only `DATABASE_URL`). Review
(`msg_b72da34bbd1d`) accepted the staging fix at 754db54 and found the playbook
told readers to remove a source from `WORKER_COLLECTION_SOURCES`, which selects
every admitted source once empty; it now uses an explicit remaining list or
`WORKER_COLLECTION_ENABLED=false`, and the prune note is corrected. Next: PR
Reviewer, push approval, then VPS preparation once Bryan shares the IP. A domain
is still required for HTTPS links and Resend.

## Newsletter delivery continuation — issue #117 (2026-12-21)

Publication update: Bryan authorized the four commits through `ee5e89b` and a
normal merge after passing CI. [PR #121](https://github.com/BryanPinheiro77/acelera-news/pull/121)
is open at that head. The existing PR Reviewer found no remaining offline
blockers in final response `msg_7ed9bc6e8329` to `msg_eaba04daf1b8`, with the
documented per-head checks and no specialists. CI run `50889457335` passed
Go/PostgreSQL/frontend but Browser E2E had 120 passes and nine stale legal-date
expectations (`2026-12-16` versus the revised `2026-12-21`). No merge occurred.
The additional local correction changes only that test expectation and records
the final assessment/failed CI accurately. Six targeted Chromium/WebKit cases
passed; local Firefox failed to launch its temporary profile and is not counted
as validated. Independent confirmation, specific push approval for the extra
commit and CI of its published head remain pending. Production application
bytes are unchanged, and real email/schedules/deployment remain disabled.

Worktree `feat-117-newsletter-delivery`, branch `feat/117-newsletter-delivery`,
starts at main c034a27 after ranking PR #120 merged with all four CI jobs passing.
Bryan accepted Resend, account-free explicit opt-in plus email confirmation and
unsubscribe, Monday 09:00 America/Sao_Paulo, simulated transports only and no
live sending/schedule activation. An uncertain send must not auto-resend.
Bryan also accepted removal of unconfirmed subscriptions after seven days,
immediate address deletion on unsubscribe, and technical delivery records
without the email for up to ninety days. See the accepted contract in
[ADR 0050](decisions/0050-newsletter-consent-and-delivery.md).

The local continuation implements migration 024, explicit consent and single-use
confirmation, generation-bound cancellation, bounded retention cleanup, common
edition creation from the existing ranking/Portuguese reader, durable
single-attempt recipient reservations, terminal acceptance/refusal and uncertain
outcomes without automatic retry. An internal reconciliation method records
independently established acceptance without resending. The dormant stdlib
Resend adapter is tested only against local TLS; every public mail/domain
constructor remains disabled. A bounded Monday 09:00 scheduling pass exists,
with 24-hour catch-up, but no automatic timer or worker activation.

Go mounts no-store consent/status endpoints. Next.js adds `/newsletter` and
explicit POST confirmation/cancellation pages, with private fragment credentials,
three interface languages, themed responsive forms and an availability state
that prevents address collection while disabled. The footer and draft privacy
copy describe the feature and accepted local retention without claiming it is live.

Author checks, encountered failures, exact limits and independent-review status
are recorded in [the delivery review record](reviews/0117-newsletter-delivery.md).
The original checkout, unrelated worktrees and previews remain untouched. Only
the dedicated synthetic PostgreSQL 18 container on loopback 55462 is used for
integration checks. No real email/model/source call or deployed database mutation
has occurred. Local completion, independent review, a concrete push approval,
hosted CI and any later operational activation are separate stages.

The existing PR Reviewer's ongoing `bcf7a1c` assessment (request
`msg_5372b6c477ee`, interim response `msg_13401f8cad28`) found two P2 gaps:
late POST responses overwriting a newer fragment credential, and canceled-row
reactivation bypassing subscription capacity. Both were reproduced before the
local fixes. Credential-generation guards/unmount cancellation and transactional
reactivation admission now have regressions; see the review record for checks
and exact limits. Independent revalidation and the complete final assessment
are still pending; the interim findings do not certify either head.
The later interim response `msg_1b16a3c49277` also identified status-based address
enumeration at full daily quota. A failing-before HTTP regression now checks
generic subscription responses for quota/operational outcomes while preserving
the address-independent global 429 and disabled-state 503. This additional P3
correction also awaits independent revalidation; response timing is not equalized.

## Weekly newsletter ranking — issue #117 (2026-12-21)

Bryan rejected newest-five selection and chose AI importance assessment with
explicit criteria, implemented with synthetic tests only and no paid calls.
The ranking increment uses current published news from a frozen seven-day window,
version-bound complete displayed text, impact/reach/consequence notes and
deterministic Go scoring, thresholds and edition-local event suppression.
No live provider/email/worker is activated; a private adapter gate remains off
in every public constructor. `cmd/newsletter-rank` prints requests or validates
local assessment artifacts and rechecks freshness. This is not the full #117
newsletter: subscriptions, verification/unsubscribe, Portuguese email content,
durable editions/delivery idempotence, provider choice and Monday/Friday schedule
remain pending. See [ranking contract and limits](NEWSLETTER-RANKING.md) and
[ADR 0049](decisions/0049-newsletter-weekly-ranking.md). Independent review and
concrete push approval are pending.

## Newspaper landing and sharing artwork — 2026-12-16

Current continuation: published PR #119 is at `2359cdd`. Run `49860851430`
passed Go/PostgreSQL/frontend and 92/93 browser cases; the pause correction
passed, while WebKit did not settle the returning newspaper in five seconds.
The local follow-up uses bounded elapsed-time spring substeps and a synthetic
10fps failing-before regression. Bryan explicitly chose curved paper on touch:
six strips on coarse pointers, ten on fine pointers, with deferred/on-demand
copies. Flat narrow/short/reduced-motion pages remain available. Local
lint/types/build, 38 Node tests and 20 focused Chromium/WebKit browser assertions passed;
the full run passed 70/70 at `3f793a3` with default budgets/no retries. A WebKit
automated-raster anomaly also reproduces in independent minimal flip-cards;
native capture of the actual headed WebKit window shows the accepted curve.
No geometry rewrite was applied. Final disposal guards and viewport-capture
assertions passed lint/types/build and six focused browser executions. The same
PR Reviewer confirmed no remaining blockers at `a23861b` in reply
`msg_39000892e12d`, with the documented scope and limits. See the detailed
[motion follow-up](reviews/0118-landing-motion-follow-up.md) for failed-run
history, evidence, hypotheses and limits. These local commits require a new
concrete push approval; no merge or deployment is authorized.

Earlier publication follow-up: Bryan approved pushing `f2956d9` and opening
[PR #119](https://github.com/BryanPinheiro77/acelera-news/pull/119). The existing
PR Reviewer posted its [independent assessment](https://github.com/BryanPinheiro77/acelera-news/pull/119#issuecomment-7779506441).
Hosted run `49857747167` passed Go/PostgreSQL/frontend and 92 of 93 browser
cases; one WebKit pause-time comparison failed (644ms → 573ms), consistent
with an unconfirmed clock-synchronization hypothesis not reproduced locally.
A local test-only follow-up awaits the same animation's `ready`
promise and checks its identity, paused state and absence of pending work before
the unchanged exact 120ms freeze/resume assertions. Lint/types and 16 targeted
Chromium/WebKit repetitions passed. Application files are unchanged. The new
follow-up was subsequently approved and published at `2359cdd`; its hosted
pause assertion passed as recorded above. No merge is authorized.

Issue [#118](https://github.com/BryanPinheiro77/acelera-news/issues/118), local
branch `feat/118-landing-newspaper-scroll`, continues the recovered Claude session
`714b9052-21a1-4d2f-8dfe-5bac532143ae` in the `landing-newspaper` worktree.
Bryan approved the newspaper Open Graph with the AceleraDev community logo in
its picture and requested centering the entire stack, then applying it and
committing the complete local landing batch for PR review.

The batch contains the folded newspaper walkthrough, spring/curl turns,
landing-only smooth wheel scrolling, directional reveals, desktop/phone
illustrative screenshots, shared footer, localized `/privacy` and `/terms`,
topic-menu sizing and the approved static sharing PNG plus alt text.
See [ADR 0041](decisions/0041-landing-recent-news-and-motion.md),
[sharing provenance](OPEN-GRAPH.md) and [legal-page scope](LEGAL-PAGES.md).
Main through `5da9308` was merged locally without conflicts; no backend change
is introduced by this batch.

Lint, types, build, 38 frontend unit tests and the original 54 Chromium/WebKit
E2E cases passed on application head `a8a6f53`. The existing Orca PR Reviewer
then found stale translated bending copies after a platform-language change
and loss of the semantic story at a stopped half-turn. Four failing-before
regressions confirmed both defects across the two engines. Corrections rebuild
copies on locale changes and hide original-page paint without hiding its
accessibility semantics. Further review found a mirrored WebKit rear face,
compressed mobile update controls and two copy discrepancies. Separate fixes
select painted faces explicitly, stack the controls and align paper/privacy
copy with actual translation rights, tab storage and client-entry retention.

Bryan also requested compacting the mobile newspaper: repeated mastheads and
decorative furniture are hidden, story text remains readable and phone images
are shown without a height crop. On application head `b0613cc`, lint/types/build
pass and all 62 Chromium/WebKit E2E cases pass, including live locale changes,
half-turn accessibility, painted faces, three decoded phone images at
320/390/650px and update-control containment. The existing Orca PR Reviewer
confirmed no remaining blockers on `5c8f769` in reply `msg_cdffad47f791` to
request `msg_348f75fd6ff9`. It independently ran 38 Node tests, lint/types/build,
34 selected Chromium/WebKit cases and two navigation/cleanup probes; no
specialists were used. See [the review record](reviews/0118-landing-newspaper.md).
The final follow-up records that assessment only; application code remains
`b0613cc`. No push, PR, hosted CI or merge has occurred; concrete push approval
and hosted checks remain required. This preparation snapshot predates the
publication follow-up recorded at the top of this section.

Material limits: newspaper screenshots remain Portuguese in every interface
locale, mobile uses compact flat pages, desktop decorative copy repeats other landing
sections and physical-device/assistive-technology/performance certification is
not claimed. Broader reading audit #23 stays open. The approved community mark
does not establish official endorsement. No deployment, source/provider
activation or paid call is part of this increment.

## Paper language and translation recovery — 2026-12-15

Continuing Claude's local `feat/paper-language` work in `abuse`: the arXiv parser
now infers en/pt/es from distinct function words, leaving weak evidence as und.
The existing title/summary publication and translation path is reused; complete
abstract rights and provider configuration are unchanged. Bryan explicitly
accepted offline recovery of already stored papers. The default-preview
`cmd/paper-language` command prepares bounded corrections using only stored data,
versioned history and atomic re-publication/enqueue. It has not been run against
a deployed database and made no paid request. See [operation and limits](PAPER-LANGUAGE.md)
and [ADR 0048](decisions/0048-paper-language-inference.md). The existing PR Reviewer
found no offline blockers at 3653767 and one P3 context-classification issue;
the local follow-up preserves cancellation/deadline causes and adds failing-before
regressions. See [review provenance and limits](reviews/paper-language.md).
Independent confirmation of that correction, push approval and hosted CI are pending.

## Issue #53 — separate abstract translations (local, 2026-12-14)

Accepted contract: [ADR 0034](decisions/0034-research-abstract-translations.md).
The isolated `feat-53-abstract-translations` worktree adds `research_abstract`,
explicit translation rights and identified-language admission, complete-input
fingerprinting, migration 017's separate body column, existing jobs/leases/executor
integration and read-only reading with attribution/original alternative.
The title/summary contract and feed remain separate. Oversized input fails without
truncation. Six synthetic scientific pairs exercise contract transport; no model
accuracy or live qualification is claimed. DeepSeek refuses this new scope and
all real source/provider gates remain disabled. Local verification passed: Go
formatting/vet/full race tests/build with isolated PostgreSQL 18, frontend
lint/types/30 unit tests/build, and eight Chromium/WebKit E2E runs. Firefox
could not launch its profile on this macOS host, including a TMPDIR workaround;
no Firefox runtime validation is claimed. Orca PR Reviewer accepted the full offline diff at e0d78ee without material
blockers (request msg_58b80c91b8e1, session 6dea1831-720c-4dbd-a461-006150f131a7;
no specialists). The benchmark fixture count was corrected to 24,800 characters.
See [review record](reviews/0053-research-abstract-translations.md) for independent
checks and limits. Push authorization and exact-head hosted CI remain pending.

# Project Handoff

## Current #58 presentation (local, 2026-12-15)

The fuller reference-led narrative remains, with clear proposition, combined
formats/topics and mechanism chapters. The demo has a mint canvas, numbered
state cue and distinct compositions; actual News stays on neutral paper cards
and reading explanation has a green wash. The demo remains labeled and isolated.

Wide/fit viewports use centered scroll-following steps with click/keyboard
override. Short/narrow/no-JS use native manual selection. Cover masking now runs
inside the tilted outer wrapper with positive local insets. Re-entry requires a
full 80px exit and uses adaptive symmetric insets: 128px at height>=512,
shrinking to preserve 256px of usable space (zero at height<=256). Resize releases
already-visible pending content without re-hiding/replaying it. Heading, anchored
text, editorial stagger and demo-state motion have separate roles. Shared theme
snapshots suppress UA geometry/resampling and cancel safely on interruption.
The exact detached-strip/zoom symptoms in physical Safari were not reproduced
on this host; updated Chromium/WebKit rendered frames and geometry were checked.

The adaptive-inset correction fixes a reproduced initial 1195x220 and resize
readability regression; both new tests failed before the fix in both engines.
Lint/types/32 Node tests and its production build passed. Its clean landing run
passed 28 cases (14 per Chromium/WebKit), including tiny/shrink/restore, replay,
focus/reduction/hidden and tour fallback; fixture expiration interrupted an
earlier attempt and the coordinator renewed it before this run. Historical results follow: The full 38-case Chromium/
WebKit run passed before the final one-line symmetric-top-inset change; the exact
changed source passed 30 affected landing/theme cases, then 6 strengthened theme cases.
Do not describe the earlier full run as an unchanged-head full-suite result.
Normal-speed recordings/frames, center-crossing measurements and all-chapter
re-entry checks are recorded in [author audit](audits/killer-landing-2026-12-14.md)
and [surface record](LANDING-RECENT-NEWS.md).

The existing PR Reviewer accepted all 22 cumulative files at c5077f9 without
blockers, independently revalidated the hidden-pulse P2 and passed 48 Chromium/
WebKit executions plus Node/lint/types/build. See the [review record](reviews/0058-landing-recent-news.md)
for request/session, independent scope and limits. Prior intermediate targets,
including 6d2f5d7, were superseded without final certification. The physical-Safari
reproduction limit remains. Bryan approved publishing a9b4010 and the subsequent
81f2459 integration batch; PR #101 is open at 81f2459. PR Reviewer confirmed that
integration under msg_b4213cad63b2 / assessment msg_81b2a601503e. Main then
advanced to 68ef632 (news source admission, PR #100), requiring another local
documentation merge. Source admission retains ADR 0040; the landing now uses
ADR 0041, preserving registry ADR 0039 and both handoff sections. Frontend
code/tests retain their reviewed bytes; API retains the latest main bytes.
This second integration awaits independent confirmation and separate push
approval; hosted exact-head CI remains pending. No deployment, collection or
provider activation was performed by this landing increment.
Preview3158, fixture and proxy remain coordinator-owned.

## News sources — 2026-12-15 (#1, #85)

[ADR 0040](decisions/0040-news-source-admission.md) admits twelve sources
alongside InfoQ (TechCrunch, LWN, CISA, The Record, SecurityWeek,
BleepingComputer, The New Stack, Tecnoblog, Convergência Digital, Mobile Time,
Baguete, NeoFeed). `sources.Source` gains path, category and title filters that
drop sponsored, affiliate and subscriber-only items before storage. Dry-run
collection from all thirteen live feeds succeeded (Tecnoblog: 24 news items,
26 filtered). Collection runs only for IDs listed in `WORKER_COLLECTION_SOURCES`.

## Trusted evidence registry v3 — 2026-12-15 (#82)

[ADR 0039](decisions/0039-registry-expansion-and-incident-evidence.md) expands
the registry to 432 path-reviewed entries after pre-labeling 20 real InfoQ items
(12 publish, 8 withhold, approved by Bryan) showed most correct stories cite
official sources that were missing. Security incidents may now rest on two
independent outlets; subjects match whole words. SEC EDGAR is deferred until
filer resolution. Research files and labels are kept outside the repo in
`~/orca/workspaces/acelera-news/registry-research/`. Next: admit more news
sources (only InfoQ today), then the #82 experiment.

## VPS deployment — 2026-12-14 (#20, #21)

[ADR 0038](decisions/0038-single-vps-hosting.md): Hostinger KVM 1 VPS with
Docker Compose (`deploy/`), Caddy as the only public service, GHCR images built
by the Release workflow and manual deploys over SSH. The full stack ran locally
from the production Compose file: migrations, site 200, API via Next.js, daily
dump written and a documented restore verified. Pending: provisioning the VPS,
GitHub `production` secrets, package visibility and a domain
([runbook](DEPLOY.md)).

## Experiment preparation — 2026-12-14 (#82)

[ADR 0037](decisions/0037-provider-terms-budget-and-cadence.md) records Bryan's
acceptance of DeepSeek's data terms for public text (no training opt-out:
only public text is submitted), limits of USD 5 for the experiment, 2 per day and 30 per
month, reconfirmed prices (`deepseek-flash-2026-12-14-peak-v1`) and checking
every 15 minutes with at most 3 articles. Next: build the qualification sample
(about 30 authored cases plus about 20 real InfoQ articles labeled by Bryan),
then the reviewed experiment-only activation. No paid call has been made.

## Worker translation stage — 2026-12-14 (#81 complete)

`internal/translationrun` composes one five-minute translation round:
reconciliation from a durable `worker_cursors` row (migration 019; a finished
sweep extends only over new articles and restarts in full every 24 hours), `translationstorage.RecoverExpired` for
expired attempts without results, and `RunOfflinePass` only when the provider
gate is open. `WORKER_TRANSLATION_ENABLED=true` with `DEEPSEEK_API_KEY` adds it.
A local smoke run with all three stages made no captures, translation attempts
or budget rows. Next: #82 activation, then #20/#21.

## Worker checking stage — 2026-12-14

`internal/checking` selects up to 8 withheld candidates per round (collected in
the last 7 days, newest first, at most 3 attempts per content version; terminal
outcomes wait for a content change) and runs each through
`publication.RunObservedCheck` with DeepSeek extraction/assessment and
`publication.WebEvidence`. `WORKER_VERIFICATION_ENABLED=true` plus
`DEEPSEEK_API_KEY` adds the hourly stage. A local smoke run selected 8 of 15
withheld InfoQ candidates and stopped at the closed publication gate with zero
captures and zero budget rows. Activation remains #82.

## Web evidence retrieval — 2026-12-14

`evidenceretrieval.WebRetriever` implements the ADR 0036 search step: provider
search on the displayed text, registry filtering, direct Go fetches with the
existing SSRF and redirect protections, visible-text extraction and bounded
passages bound to `web` provenance snapshots. `publication.WebEvidence` adapts it
to `CheckServices.Retrieve`. Synthetic local-TLS tests only; no provider call or
runtime caller yet. Next: candidate selection and the worker checking stage.

## Trusted evidence registry — 2026-12-14

`internal/trustedevidence` (`trusted-evidence-v2`) classifies evidence URLs into
the ADR 0036 tiers by exact host and subject-controlled path entries, with registrable-domain
counting and subject aliases. The initial list (security authorities, research
venues, outlets including Brazilian ones, and primary channels of major
projects and companies) is a proposal for Bryan's review; see
[trusted evidence](TRUSTED-EVIDENCE.md). Nothing calls it at runtime yet; the
search-based retrieval step comes next.

## Broad verification policy — 2026-12-14

[ADR 0036](decisions/0036-broad-tech-verification-policy.md) records Bryan's
decisions: cover all technology topics from the start (general, AI, security,
research) with claim kinds, DeepSeek search plus Go fetch/quote/domain
validation against a trusted registry, newest-first candidates from the last
7 days, 8 per hourly round, and at most 2 retries for transient failures.
Implementation order: policy version and migration, claim kinds, trusted
registry, search-based retrieval validation, candidate selector and worker
stage. Nothing is activated.

## Provider submission rights — 2026-12-14

No real candidate could be checked: Go, PostgreSQL and Kubernetes are only
evidence sources, and ADR 0022 required per-source permission to send InfoQ
text to a provider. Bryan rejected per-publisher requests.
[ADR 0035](decisions/0035-provider-submission-follows-display-rights.md) lets
any displayable field (title, permitted summary, attribution, link) be sent for
checking; full articles stay out. #85 moved off the Beta 1 critical path. Next:
checking candidate selection for the worker (#81). Before #82, confirm
whether DeepSeek retains or trains on API inputs.

## Runtime worker — issue #81

[ADR 0031](decisions/0031-gated-runtime-worker.md) records Bryan's choice of a
separate `cmd/worker`, a single replica with per-stage advisory locks, and a
first delivery of the skeleton plus scheduled collection. All gates are off by
default; unavailable stages fail closed at startup. A local smoke run against a
disposable PostgreSQL collected 15 real InfoQ candidates, all withheld, with no
provider path. `make check-api-db` now also runs the collection and worker
integration tests. Next: checking candidate selection, an expired translation
sweep and a durable reconciliation cursor, then #82.

## Beta 1 planning — 2026-12-14

Bryan approved the [Beta 1 milestone](https://github.com/BryanPinheiro77/acelera-news/milestone/1)
and two new design issues: #81 (gated runtime worker) and #82 (bounded live
qualification experiment). The milestone also groups #20, #21, #23 and #56;
ROADMAP.md lists the critical path and open decisions. Next steps are #81
design and the #20 hosting comparison. Nothing authorizes spending, source
activation or deployment.

## Public reading API protection — issue #56

[ADR 0030](decisions/0030-public-reading-resource-limits.md) records the accepted
process-local public-read cap, default four with a pool-dependent ceiling. The
Go handler bounds work across both reading routes and returns a controlled
busy response. Next forwards only a bounded retry delay. The local capacity
probe exercises real PostgreSQL pagination and loaded-window refresh with
synthetic records. Public ingress, reader identity and replica-wide limits
remain separate decisions.

## Collection scheduling — issue #9

[ADR 0029](decisions/0029-bounded-collection-scheduling.md) records the explicit
offline Go pass with PostgreSQL reservations, guarded persistence, source
health and conditional requests. The current owner and lease expiry are
checked in the transaction that commits candidates and schedule state. A
transient failure backs off 15, 30 or 60 minutes, with stricter source/server
limits respected. Runtime collection, hourly paid analysis and source
activation remain disabled. Regular manual collection is unchanged.

## Pipeline observability — issue #19

[PR #77](https://github.com/BryanPinheiro77/acelera-news/pull/77) merged as
`0718d84` with all four CI jobs passing and closed the local implementation.

[ADR 0028](decisions/0028-pipeline-observability.md) records Bryan's acceptance
of structured Go events and a local read-only pipeline report, with Prometheus
and Grafana deferred. The [operator guide](PIPELINE-OBSERVABILITY.md) covers
invocation, reporting windows and interpretation of durations, usage and
estimated costs. No worker or provider execution was activated.

## TypeScript tooling standardization — issue #74

Bryan approved converting auxiliary scripts and frontend tests to TypeScript.
The local `refactor/typescript-tooling` branch starts at main `0266a7d` in a
separate Orca worktree, preserving the original checkout's pending UI audits.
All seven Node unit suites, four opt-in Orca browser suites and their shared
browser helper now use `.ts`. The brand SVG and favicon generators live under
`apps/web/scripts` and run with `cd apps/web && npm run generate:brand`, without
Python or a new dependency. The existing web lint/type checks cover these files;
erasable TypeScript syntax is enforced for direct Node execution. The web package
declares ES modules explicitly. ESLint's `.mjs` configuration remains intentional
to avoid an experimental loader flag or additional dependency.

Type checking exposed a stale localization assertion against a removed key;
it now checks the actual unavailable-translation message. Generated brand SVGs,
font license and favicon match the committed files byte for byte. Runtime Go,
database migrations, CSS and the Makefile are unchanged.

Local lint, all 28 Node unit tests, coverage execution, strict type checks and
the production build passed with Node 26.13.0. The same 28 tests and both asset
generators also passed with Node 24.24.0, matching CI's Node major. Orca checks
passed for preview navigation (2), research reading across light/dark and desktop/
mobile states (2), and feed return/recovery (6). The isolated Go/PostgreSQL
discovery browser suite and the full Playwright browser matrix were not rerun;
Go/database behavior is unchanged. Playwright collected all nine cases on Node 24;
collection is not browser execution.

Independent PR Reviewer request `msg_f88101299755`, session
`orca_session_id:6dea1831-720c-4dbd-a461-006150f131a7`, reviewed the complete
`0266a7d..fff3688` diff and independently passed Node 24/26 tests, lint/types,
Node 24 build, asset byte parity and Playwright collection in a disposable export.
It found no functional blocker and one P3 stale root `scripts/` row in README,
corrected to `apps/web/scripts/` in the documentation follow-up. No specialists
were used. The assessment is retained in
[the review record](audits/typescript-tooling-review-2026-12-13.md), including
scope, evidence and limits. Bryan approved pushing the two reviewed commits,
now published in [PR #75](https://github.com/BryanPinheiro77/acelera-news/pull/75).
A local merge from main `24db976` preserves both independently added handoff
sections. That integration commit awaits separate push approval; hosted PR CI
is blocked by the conflict until the integration is pushed.

## Bounded external discovery — issue #15

Bryan approved six fixed general Portuguese/English queries, at most five results
each and diagnostic relevance, RSS URL novelty and date/language coverage without
a minimum passing score. [ADR 0027](decisions/0027-bounded-external-discovery.md)
records the exact queries and boundaries. `internal/discovery` executes an explicit
in-memory batch through a supplied search collaborator; only synthetic tests call
it. It retains original returned URLs and query/rank provenance, deduplicates
fragment-normalized URLs and stops on errors/cancellation without retries.
Source admission, evidence eligibility and article publication remain separate.

No runtime DeepSeek adapter, scheduler, Fetch/model calls, candidate persistence,
source rights or paid experiment is introduced. A future live adapter must preserve
raw URL/rank provenance, use the existing shared persistent budgets and keep absent
metadata unknown. See [workflow and limits](BOUNDED-DISCOVERY.md). Go formatting,
vet, full race-enabled tests and build passed. PostgreSQL behavior was not run
locally; those tests skip without TEST_DATABASE_URL. No database/frontend change
was introduced by #15. Independent review request msg_da44e36c8a8a covered
99e550a and found an undefined-language coverage bug. Three regressions reproduced
it before the explicit raw-base fix; a known-language/script control stays positive.
Corrected-head request msg_68b49510033c and assessment msg_6d1df2aede0f confirmed
no remaining findings at 7aacf33, without specialists. Bryan approved its push and
the reviewed e0fb155 integration push; [PR #76](https://github.com/BryanPinheiro77/acelera-news/pull/76)
is open. Go, PostgreSQL and frontend CI passed on e0fb155; browser CI was still
running when main advanced to 0718d84. A second local merge preserves #19/#74
and both ADR index entries. This section sits below the other recent records to
avoid competing prepend changes. That merge needs review and separate push
approval; CI on e0fb155 does not certify the new head. Issue #15 is open.

## CISA KEV collection — issue #46

Bryan approved CISA KEV as the first advisory source, full-catalog bounds of
8 MiB / 10,000 records / 20 seconds, original metadata without translation or
linked-page retrieval and conservative removal handling. He separately selected
the article-model exception allowing only KEV to share its genuine catalog URL.
[ADR 0032](decisions/0032-cisa-kev-catalog.md) records both choices.

The local Go parser/disabled HTTP collector and migration 016 prepare conditional
requests, stable CVE identity, complete atomic catalog persistence, version-bound
metadata/classification and removal/reappearance. Catalog-only observations do
not invalidate every article; actual field/membership changes invoke correction
and audit triggers. Other sources retain URL uniqueness. Source admission,
runtime scheduling, paid calls, translation and publication remain disabled.
See [verification and limits](CISA-KEV.md). Go checks and the full PostgreSQL
behavior target passed with a disposable PostgreSQL 18 service and synthetic
random schemas; focused checks were repeated after final allocation/precision
guards. PR Reviewer requests msg_6dc6931e32f8/msg_05ff85daa4af covered the full
diff at 749c2ef. The review's Unicode-corruption and typed-input allocation
findings are corrected, with failing-before regressions and a measured allocation
reduction. No specialists were used. Corrected-head confirmation and explicit
approval before any push remain required. No development database was migrated
and no real catalog was imported.

## Related coverage proposal — issue #12

Bryan selected explicit conservative article relations while retaining every
card and original link, rather than collapsing event cards or using similarity/
AI. [ADR 0033](decisions/0033-related-coverage.md) remains Proposed: release-event
fields/admission, a suggested seven-day source-publication window, lifecycle,
resource limits and evaluation thresholds still require agreement before code.
[The design cases](RELATED-COVERAGE.md) cover 24 authored examples, including
syndication, changed articles versus distinct correction reports, same headlines
on different events, different headlines on the same event, nontransitive pairs,
missing metadata, papers/advisories and current visibility/rights/filter checks.
It includes a separate evaluation plan without claiming real grouping accuracy.

No schema, algorithm, public response/UI, source grant, paid call or runtime work
was added. Documentation link/consistency/diff checks and independent Orca PR
Reviewer review are required; any push still needs Bryan's concrete approval.

## Publication-to-translation linkage — issue #45

[ADR 0026](decisions/0026-atomic-publication-translation-intents.md) records
Bryan's decision to commit each new publication and its eligible translation
intents in one PostgreSQL transaction. Reuse Go admission, locale planning and
intent identity in a transaction owned by publication. The offline transition
rolls back publication, the audit event and partially written intents on failure.
Observed evidence expiry is checked after enqueue. Tests cover lock wait,
duplicate publication, rights and eligibility, correction, withdrawal and GET.
An explicit historical pass scans up to 32 candidates in article-ID order with a
fixed upper ID per sweep. It rechecks each snapshot, publication and rights
through the same enqueue path and returns a cursor that can be retried after a
database failure. There is no runtime caller, scheduled pass or provider activation.

## Translation job consumption — issue #44

The offline scope closed after [PR #72](https://github.com/BryanPinheiro77/acelera-news/pull/72).
The [acceptance record](https://github.com/BryanPinheiro77/acelera-news/issues/44#issuecomment-7683136877)
maps the merged increments and records the synthetic test boundaries.


[PR #70](https://github.com/BryanPinheiro77/acelera-news/pull/70) merged the
bounded oldest-first pass and lease-aware reading projection.
[PR #71](https://github.com/BryanPinheiro77/acelera-news/pull/71) added the
single PostgreSQL dispatch transaction that rechecks the
current incomplete attempt, original, rights, job ownership and lease deadline
at the provider budget transition. The leased DeepSeek generator requires a
confirmed commit before transport. Tests use synthetic PostgreSQL and local
transport. Runtime provider execution remains open.

[ADR 0025](decisions/0025-translation-job-consumption.md) records Bryan's
choice of a PostgreSQL lease per job for a first increment tested with synthetic
data. Migration 013 and `ClaimUnstarted` reserve one explicit admitted and
unattempted key, with a new owner on pre-attempt expiry. The explicit offline
executor checks ownership and expiry at attempt preparation and completion.
Synthetic tests cover takeover, owner mismatch, same-request replay, expired
completion and failed attempts. Explicit recovery of an expired incomplete
attempt now records cancellation only when the exact provider operation is
terminally canceled. It waits for still-reserved work or records uncertainty
when durable proof is missing. The provider ledger alone releases a charge
for unsent work, and no recovery path automatically retries generation. Bryan accepted the oldest eligible work first. An explicit
synthetic pass uses the existing claim logic, skips locked or denied work and
resumes from an enqueue-time/ID position. Migration 014 projects queued work,
active attempts and expired attempts consistently in the reader and feed.
The web parsers must accept `queued` before the API can emit it. Runtime cadence and
publication-to-enqueue linkage remain separate decisions.

## Translated feed projection — issue #52

[PR #66](https://github.com/BryanPinheiro77/acelera-news/pull/66) merged this
increment and closed #52. Go, PostgreSQL, frontend and all nine Playwright
cases passed on its reviewed head.

[ADR 0024](decisions/0024-translated-feed-projection.md) records the accepted
platform language for cards and keeps per-article overrides inside the reader.
Go uses a read-only snapshot for discovery and batched exact-key translation
lookup. Next.js sends the validated cookie locale and renders the stored title
and summary with provenance, or the admitted original with its language and the
localized pending, failed or unavailable state. The original fields, links and
filter-bound cursors stay compatible; older clients omit the language parameter.
Refresh can stage a changed translation at the same article ID.

The implementation adds no queue, translation generation, paid call, migration
or source grant. InfoQ still permits original summaries only. The positive
translation cases use an isolated synthetic grant and stored results, and the
web checks use synthetic responses.

## Evidence checking and publication pipeline — issue #51

PR #64 closed the offline evidence retrieval foundation in #50.
[ADR 0022](decisions/0022-evidence-publication-pipeline.md) records Bryan's
acceptance of explicit single-candidate tests without a new queue, with an
initial scope limited to claims directly supported by official release
documentation. The accepted eligibility specification has a separate ID from
the offline policy. Production implementation and activation remain pending.

`TestSyntheticOfficialReleaseFlow` calls the explicit `RunObservedCheck`
entry point in an isolated PostgreSQL schema. It saves a synthetic candidate,
uses the extraction and assessment decoders with simulated provider replies,
binds an authored #50 observation and commits fixture budget entries. The
existing history and publication transition feed the real News HTTP handler.
Supported evidence makes the candidate visible. Incomplete or contradictory
evidence, exhausted budget, source denial and expired evidence leave it withheld.
A repeated attempt returns the committed event without calling a collaborator.

The test supplies provenance, permission and semantic applicability as fixture
facts. It uses the existing offline policy and records
[versioned observed history](VERIFICATION-HISTORY.md) with one matching #50
retrieval snapshot per evidence ID. The
[observed publication transition](PUBLICATION-TRANSITIONS.md) rechecks those
references and their original in-memory excerpts under the article lock. The
transaction refuses changed, missing, expired or unpermitted evidence, including
permission revoked while waiting for the lock. An existing capture with no
committed transition returns a controlled error; concurrent or restarted calls
do not repeat extraction. A canceled run can record its failure without applying
a new transition. The accepted recovery rule preserves interrupted history and
requires a fresh capture under a new attempt ID. Tests cover a new ID against the
corrected article and refusal to redispatch an orphaned capture. Durable
source-rights coordination and production policy enforcement remain pending.
The orchestration
entry point uses the disabled publication store gate and has only test callers.

The integration also checks that a normal feed GET creates no verification or
provider attempt, that a correction and a withdrawal during assessment retain
visibility barriers, and that failure to write the publication event leaves
the completed assessment in history without publication. See the
[release publication evaluation protocol](RELEASE-PUBLICATION-EVALUATION.md)
for the accepted production eligibility, qualification and recovery rules.

## Evidence excerpts — issue #50

Local extractors accept an approved paragraph from version-specific Go release
notes or a dated patch paragraph from the Go release history. Trusted approval
binds the canonical URL, entire HTML digest, location and rights record.
Loopback TLS fixtures cover bounded fetching, HTML extraction and excerpt
preparation. They check preservation of the caveat, version, provenance and
attribution, as well as planned versus released status for patch entries.
There is no runtime caller, collection from publishers, provider submission,
or persistence. See [excerpt policy](EVIDENCE-EXCERPT-POLICY.md) for supported
markup and pending publisher formats.

## README refresh — issue #8

Bryan requested a more organized, branded and current project README, using the
FinanceBot backend/frontend, XSwap and Sonar Vision READMEs as references. The
refresh reuses the canonical theme-aware wordmarks, adds linked stack/CI badges,
separates implemented capabilities from disabled runtime paths, updates discovery
and the merged arXiv foundation, and moves detailed history behind documentation
links. Local setup no longer requires collecting real metadata to start reading.
No application behavior, source admission, paid execution or deployment changes.
PR #61 publishes the README refresh. Its original three CI jobs passed.
PR Reviewer examined ffd22da under msg_b43e59b2dfea (existing session
6dea1831-720c-4dbd-a461-006150f131a7, no specialists), with no blockers and one
wording clarification: application-release continuity must not imply a decided
hot-replacement mechanism. The follow-up corrects that sentence; final corrected
review is tracked in the review correspondence. Author checks cover 43 local
references, heading slugs, command dry-runs and GitHub Markdown API rendering.
Local light/desktop and dark/mobile wrappers were inspected; these use approximate
styling and do not certify actual github.com/Mermaid rendering. No application
build or test suite was run for this documentation-only change.
PRs #36, #60 and #62 have merged. The README reflects reading-position
restoration, the Go 1.26.12 minimum and browser E2E in CI. The UX and contributor
checkpoints below preserve their original context.

## Current UX integration — PR #36

The existing PR Reviewer reviewed the complete old-base diff and focus correction
through `a5c1e4a`, via requests `msg_ac233099c511` and `msg_b4427cda5eee` in Home
session `6dea1831-720c-4dbd-a461-006150f131a7`. No specialists were used by the bot.
The [assessment](audits/pr-reviewer-2026-12-12.md) identified main integration
requirements; it did not approve a merge. Main `8f234b9` (including the documentation-only PR #60) is now integrated locally,
preserving discovery cursors/selection, the empty loaded-window fix and research
abstract admission/metadata alongside the admitted original title. Navigation
memory is scoped to locale and canonical area/topics, retains the Go boundary
cursor and returns to the clicked article’s origin; direct access falls back to
/feed. ADR 0020 avoids the accepted translation-planning ADR 0016. The focus
correction retains Publications as the explicit latest-page recovery destination.

Lint/typecheck, 24 Node tests, frontend build and Go vet/race/build passed on the
integrated code. No new database integration run was performed. Browser checks
cover menu widths/locales/themes and original research versus short-summary
translation. All six synthetic return/browser-Back cases also passed for News,
Papers and topics, withdrawal, retries/caps and origin isolation; see the
[integration report](audits/account-menu-integration-2026-12-12.md). The combined head still requires the same bot’s re-review and
separate push approval. Earlier specialist reviews are historical.


The [header simplification follow-up](audits/header-simplification-2026-12-11.md)
implements the recommended grouping after Bryan asked to continue. The person-icon
Account and preferences menu now groups account availability, platform language and
labeled theme choices. Entrar/Criar conta appear inside it as disabled Em breve
actions; authentication is still unimplemented. The preview now reuses main’s accepted News/Papers and OR-topic discovery
controls, with fictional assignments and empty/reset behavior. ADR 0020 records the
navigation decision. This increment is local and needs separate push approval;
PR #36 contains the previously published correction batch.

The [UX/UI correction follow-up](audits/ux-ui-fixes-2026-12-10.md) implements the
initial audit's ten findings on `fix/23-reading-ux`, in a separate Orca worktree.
It preserves admitted original titles, revalidates the loaded feed range on return,
fixes light contrast, compacts navigation and language metadata, adds localized 404
recovery and improves skeletons/touch targets. Local checks and scoped browser
fixtures passed; real-record, assistive-technology and production-performance
verification remain pending under issue #23. That initial correction batch is
published in PR #36; no deployment occurred.

Latest reader direction: the person icon at the far right opens account access
and preferences. Sign-in/register are visible but unavailable inside the menu
until authentication exists, under the updated ADR 0020.

## Current contributor planning — 2026-12-12

Bryan authorized standardizing the 17 existing open issues and recording ten
bounded follow-ups. Issues #50–#59 are published with current state, accepted and
pending decisions, code/ADR references, ownership/dependencies and acceptance
checks. Existing PR Reviewer reviewed the ten drafts in msg_ba38ede90233
(session 6dea1831-720c-4dbd-a461-006150f131a7; no specialists). Their bodies and
labels were read back exactly; no code, source, provider or setting was activated.

Parent #6 retains language/integration context; #52 owns translated-feed
projection and #53 is a separate abstract scope. Parent #18 retains preference/
notification design; #54/#55 track explicit interests and personalized reading.
#57 follows the unapplied main-protection plan from closed #7; settings still need
concrete agreement. #58/#59 are proposals for landing publications and read-only
admin/product metrics, not accepted implementation or tool choices.

#11 merged/closed through PR #47 (d404f8c). Bryan authorized PR #49 merge;
it merged as 4a7f3a2 with its logical commits preserved after exact-head review
and three passing CI jobs on 5385356. Issue #10 closed automatically and its
remote branch was deleted. arXiv runtime admission and provider gates remain
disabled; the original-only integration is not live collection or translation.
PR #36 remains open at bd3c69e, conflicting with main; current-context/cursor
integration and accessible-name corrections are required before fresh review/CI.
Lucas-M7 volunteered a Proposed ADR without code for #17; coordinate before
overlapping authentication work.

Bryan also authorized the docs push/PR for docs/8-contributor-followups. The
branch refreshes the roadmap and handoff only relative to the new main; no
application changes or PR #36 merge are included. Earlier sections below are historical
checkpoints; use current GitHub issue/PR state when they differ.

## Current work — issue #10

PR #47 merged as d404f8c after CI/review and Bryan's merge approval; #11 is closed
and its remote branch deleted. The next issue is #10, isolated on
`feat/10-arxiv-collection`. Bryan accepted seven arXiv categories (cs.AI/cs.LG/
cs.CL/cs.CR/cs.DB/cs.DC/cs.SE), descriptive metadata plus complete original abstract
stored separately from the short excerpt, no PDF/full text or real translation,
and keeping the source disabled until separately admitted. ADR 0019 and
ARXIV-SOURCE.md record current official research and design boundaries. No new
push, paid execution or live collection authorization is assumed.

The local implementation now includes announcement parsing with synthetic Atom
fixtures, disabled sequential HTTP collection, migration 012 paper metadata,
atomic article/research/topic persistence and a version/hash-bound original
reading projection. Abstract access has a separate `ReadAbstract` permission;
the runtime registry grants none. Short-summary translations are unchanged.
The reader/strict web contract support the original abstract; the development
paper preview is fictional. Go vet/race tests/build, actual disposable PostgreSQL
tests, and web lint/22 Node tests/types/build passed before final review preparation.
No development database migration was applied. Independent review is pending;
no push authorization has been requested for this batch.

PR Reviewer is reviewing baseline 52597db (request msg_6f1f356a9488). Both author
and reviewer reproduced the nil-authors Go/web mismatch; the reviewer additionally
reproduced order-dependent same-version conflicts within one feed. Corrections
and regressions are local; send the final corrected head for re-review. Colima
became unavailable during the first independent PostgreSQL attempt; that attempt
did not validate the database. The author restarted the disposable test service.

Corrected-head review msg_e11c51ba0706 at 8a2dc6e resolved both P2s and independently
passed full Go/real PostgreSQL race tests, vet/build and 22 Node tests. It found a
non-blocking counter decrement that lost one entry after rejecting an ambiguous
paper. Remove that decrement and assert total conservation, including a lower
version alongside a conflicting higher version. Final corrected-head confirmation
is pending; no push/CI is authorized or claimed. Existing PR Reviewer session
6dea1831-720c-4dbd-a461-006150f131a7 performed both reviews without specialists.

Lucas-M7 volunteered a Proposed ADR for #17 (authentication) without code. Bryan
authorized the public reply welcoming that contribution and preserving the Go/
Next boundary, optional accounts/public feed and cookie/hash direction. Coordinate
with that proposal before starting overlapping authentication work.

## Current issue-sized delivery — 2026-12-12

Bryan approved merging PR #48. It merged as 2d3f18b with its logical commits
preserved, after all three CI jobs passed on a5fe202 and PR Reviewer resolved
both input findings (msg_747bbad35fb1, session
6dea1831-720c-4dbd-a461-006150f131a7; no specialists). The remote pilot branch
was deleted. #11 and #34 remain open; the preview is not production discovery.
Historical pending review/push statements below describe earlier checkpoints.

Bryan asked to avoid excessive PR fragmentation. Complete the remaining coherent
#11 discovery flow in the existing PR #47, using separate buildable commits for
storage, API and UI/tests rather than one PR per technical layer. Split only for
an actual independent deliverable or a new meaningful decision, not every small
increment. Do not treat a complete issue as one giant commit.

Work is isolated at `complete-discovery`, branch `feat/11-complete-discovery`,
starting from #47's reviewed 26adfe5 and integrating merged main locally. The
original checkout's unrelated UX audit files and the running pilot are preserved.
No new push or #47 merge approval is assumed. Routing and cursor/filter binding
questions were answered by Bryan: `/feed`, `/papers`, `/topics/{id}` and
ID-descending cursors bound to canonical filters are accepted (ADR 0018).
The backend storage/API commit is ee6db58. Frontend integration now connects the
same selection through routes, the proxy, Go and PostgreSQL, including pagination
and reader-applied refresh. See DISCOVERY-INTEGRATION.md for the full PR scope
and reproducible isolated browser fixture. Real classification/publication remains
disabled. No new push or independent-review completion is claimed here.

Author checks after resumption: Go vet/race/build, full isolated PostgreSQL
target, frontend lint/19 Node tests/types/build, five real Go/PG browser scenarios
and two shared-disclosure regressions passed. Browser fixture was restored after
Colima stopped; its records are isolated and synthetic. Tagged fixture source is
reproducible in `discovery_browser_test.go`, excluded from ordinary tests/builds.
The browser evaluation helper was corrected to preserve returned string types.
No provider calls, development migration or actual publication activation occurred.

Full-diff PR Reviewer assessment at 46a7b4e (msg_b927d914fde4, session
6dea1831-720c-4dbd-a461-006150f131a7; no specialists) found one P2 refresh gap:
when every loaded item disappears, older unread items filled the emptied window.
The correction retains the original ID/cursor boundary independently of current
rows, returns an empty staged window plus the existing Go-issued continuation,
and keeps older content behind Load more. Node regression failed before the fix;
discovery and legacy regressions now pass. A real-Go browser scenario covers empty
apply, repeated empty refresh and explicit continuation. Two stale documentation
statuses were corrected separately. Corrected-diff review remains pending.


## Accepted discovery pilot — 2026-12-12

Bryan approved a Fluid navbar pilot before wider adoption and restricted the
initial assistant to the published Acelera News catalog. Separate branch
`feat/11-fluid-navbar-pilot` prepares News/Papers text-topic disclosures only in
the development preview, with OR topic combinations, locale/theme preservation,
empty state and reduced motion. See FLUID-UI.md and audits/fluid-navbar-pilot.md.
Real feed/API and landing are unchanged. Issue #34 records topic/type/period
catalog discovery alongside contextual questions; implementation/provider
activation remains pending. PR #47 is still open at 26adfe5 and is not a dependency
of this synthetic pilot. No merge or new push approval is assumed. No paid calls
or source admission occurred. PR Reviewer completed the full diff review at
dc7a651 with no blockers (request msg_3e559dbc3c01, session
6dea1831-720c-4dbd-a461-006150f131a7; no specialists/subagents). It independently
ran the 15 tests, lint/types and focused browser interaction checks. It inspected
the author's production artifacts, without repeating the build/404 probes, and
confirmed the limited bundle measurement. See the audit for scope and limits.

Author checks: frontend lint, all 15 Node tests, typecheck and production build
passed. Scoped Killer scan ran 4/4 detectors (token fallback), Refine passed,
and browser checks covered desktop/mobile, both themes, three locales, Escape/
Enter, OR/empty results and reduced motion. Production preview probes returned
404. No Go/DB changes or tests; no hosted CI for this unpushed branch. The original
checkout's pending UX audit files remain untouched. Pilot development URL is
http://127.0.0.1:3001/feed/preview in its own checkout, not port 3000.

PR #48 publishes the three reviewed commits through a9f1483. Hosted run
49004076629 passed Go, PostgreSQL and Frontend checks on that exact head, and
PR Reviewer confirmed the published diff in request msg_2e1527902bb0. No merge
was authorized. Bryan then requested desktop hover opening. The local follow-up
opens without changing results until selection and preserves touch/keyboard
access. Checks passed; independent review and new push approval remain pending.

Bryan also requested a cleaner favicon. The canonical vector previously touched
the icon edges. Its generator now frames it with an eight-unit inset on a 64-unit
rounded tile; SVG and 16/32/48px ICO were regenerated together. Header and Open
Graph marks remain unchanged. The served ICO matched the file byte for byte, the
three frames were checked, and generated browser metadata uses versioned icon
URLs. No Safari tab-render/cache validation is claimed. Review/push remain pending.

PR Reviewer found two P2 input regressions at 6a2eef4 (msg_e9bcdc2ef146): Escape
after keyboard News + hover Papers moved focus, and hybrid touch clicks used
device-wide hover capability. Separate local corrections preserve an already
focused trigger and record the actual activation pointer type. Opt-in Orca
browser regressions failed before each fix and passed together afterward. They
are separate from the 15 Node tests and hosted CI; hybrid input is synthetic.
Corrected-diff review and push approval are still pending.


Historical navigation checkpoint (superseded by ADR 0020): theme controls preceded signed-out account actions, which
sit at the far right. The JSX order is updated locally. After real authentication,
replace sign-in/register with account access; no signed-in preview/session is
implemented. Bryan requires topic interests, a personalized "Para você" feed and
separate opt-in topic notifications. "Seguir tópico" was recommended over a topic
like, but terminology, ranking, persistence and notification delivery still need
design. See docs/ROADMAP.md and issues #11/#17/#18. These requirements do not enable
accounts, tracking, provider calls or notifications.

## GitHub publication preference

Bryan now requires an explicit question and approval before each push. Prepare
and verify changes locally, retaining coherent separate commits. Previous push
authorization does not carry forward. After the basic content flow, discuss
stronger CI and main-branch protection/rulesets; do not configure them yet.

New work now uses an issue-scoped branch and pull request, with passing CI and
review before merge. Use Closes only for completed issue scope. After an approved
merge, confirm issue closure and delete the merged remote branch. No history
rewriting or repository-rule changes were authorized by this workflow update.
The latest completed budget increment was merged in PR #25 after CI and review;
its correction and final verification are recorded below.

## Public contribution planning

Bryan authorized issue creation. GitHub issues #1–#7 cover source-permission
research, semantic evaluation, budgets, publication history, feed integration,
languages and CI/protection planning; #8 is the roadmap tracker. CONTRIBUTING.md
and root ROADMAP.md link them. The root Markdown file is the authoritative
roadmap; docs/ROADMAP.md retains detailed requirements. Issues #9–#23 now cover
remaining collection, research, filters, reading, model integration, discovery,
translation, accounts, notifications, operations, hosting/recovery and community
work. The tracking issue is only an auxiliary index. Issues do not authorize paid execution, deployment
or branch-rule changes. Keep roadmap status honest about unpushed local work.

Issue #22 is published and closed: bug/proposal forms, security-reporting contact
link and PR template. YAML syntax/basic structure and roadmap links were checked;
GitHub form rendering has not been browser-tested. The approved batch through
ae02ecf was pushed and its CI passed. Issue areas/status labels now support
parallel contributions; issues marked status:needs-design require discussion.
This work does not activate any runtime or paid integration.

Issue #2 has a published extraction-v1 contract and strict decoder. The original
14 synthetic cases were expanded to 22 on test/2-semantic-fixture-review after an
author-side expectation review found missing summary and compound-proposition
coverage. Added cases also cover alpha, preprint review status and explicit
conflicting evidence. docs/SEMANTIC-FIXTURE-REVIEW.md records each expectation and
the baseline's limits. No independent maintainer sign-off or model accuracy is
claimed. Regression anchors protect coverage, and a passing broad-span control
explicitly demonstrates that byte coverage is not semantic completeness. The
current public cases are development data, not a sealed unseen holdout. No paid
call or publication is introduced. PR #30 merged as 4858eae after Bryan approved the push and merge. All three
hosted CI jobs passed and author-side review found no blockers for the offline
scope. Issue #2 is closed and its remote branch was deleted. No live experiment
was performed. See
docs/CLAIM-EXTRACTION.md and verification/testdata/README.md.
Local Go vet, race-enabled tests and build passed. The fixture/decoder/policy
tests require no network; adapter replay uses only local TLS fixtures and synthetic
credentials. No production code, prompts, schema or policy was changed. PostgreSQL
behavior was not rerun for this fixture-only increment; those suites remain covered
by the now-enabled CI service. Hosted Go, PostgreSQL and frontend checks passed on 8efc42e.

## Current continuation state

Discovery review request msg_49dcc3dc67d4 covered ac9e0d4 without blockers;
the existing Orca bot ran focused vet/race checks and two detected matching
mutations, and verified the official CVE/KEV README research. Follow-up derives
selection bounds from shared private catalogs, tests the complete catalog and
records advisory-tag/UI-label/metadata-bound requirements for future integration.
Full Go vet/race/build passed again; final corrected-diff review is pending.

Latest local increment: feat/11-topic-filter-contract. Bryan accepted News and
Papers as reading areas, with shared topic filters and vulnerability advisories
under Security (no separate CVE area). Papers are not limited to AI. ADR 0017 and
articles.NewFilter define immutable canonical IDs, OR within topics/types and AND
between dimensions. Synthetic tests cover non-AI/security papers, advisory/news
selection, missing metadata, empty results and invalid/immutable filters.
Go vet/race tests/build passed. No API, SQL schema/query, route, live UI, classifier
or collector changed; PostgreSQL/frontend were not rerun for this pure contract.
CVE source research is documented in docs/CVE-SOURCES.md and issue #46; CISA KEV
is only a proposed first source. No new source is admitted and no schedule, real
collection, paid call or deployment occurred. Full-diff bot review and approval
before pushing this batch are pending. Next: specify HTTP/cursor semantics before
SQL-backed classification/filtering, then reading-area/topic UI in separate steps.

PR #43 merged as db40443 after three passing CI jobs on 03d79fc and exact-head
Orca bot review; its remote branch is deleted and main is current. Issue #16 is
closed after an independent read-only acceptance audit (msg_cd21b64f4f11) found
its three written criteria met in the offline/synthetic boundary. Original and
translated storage/reuse, reading states/labels/overrides, concurrency and version
invalidation are implemented. This is not a running translation pipeline. #44 now
tracks consumer/claim/recovery (including attempt-only keys); #45 tracks durable
publication-to-enqueue linkage. Neither issue authorizes execution or spending.
Bryan selected #11 next, with topic OR and content-type AND semantics.

Enqueue review: Orca PR Reviewer request msg_1d99677e80b7 covered 3c93d96
with no blockers and four detected admission/snapshot/attempt/input mutations.
Follow-up documents ambiguous commit errors, recovery of attempt-only keys and
precise test scenarios. Full Go/PostgreSQL checks covered 3c93d96; focused enqueue
race/PostgreSQL tests passed again after the comment/docs/test-name adjustments.
The corrected full diff awaits bot confirmation; no new push is authorized.

Latest local increment: feat/16-translation-job-enqueue implements Store.Enqueue
for an exact backend snapshot expectation. It reloads and locks article/source,
rechecks publication/rights, validates stored input and saves all locale intents
atomically. Replays return existing counts; keys with attempts but no intent are
skipped for every outcome, with no automatic retry/recovery. Existing jobs never
authorize execution. No runtime caller, worker, publication hook or paid API exists.
Go vet/race tests/build and full make check-api-db passed on disposable PostgreSQL
18 with random isolated schemas. Coverage includes concurrent dedupe, snapshot/
permission refusal, attempt reuse barriers, rollback of the second locale and real
lock waits through correction/withdrawal/revocation/cancellation. No development
migration or data was touched; no frontend changes. Full-diff Orca PR Reviewer
review and explicit push approval are pending. Next is a separate claim/recovery
design before any consumer or publication hookup. PR #42 merged as 6eb82a8 after
three passing CI jobs and exact-head bot review; remote branch removed, #16 open.

Latest local increment: feat/16-translation-job-foundation. Bryan accepted a
PostgreSQL queue and pt-BR/en/es preparation after permitted publication, skipping
the original language family (ADR 0016). PlanJobs implements pure key selection;
migration 010 adds immutable intent references to existing translation identities.
There is no enqueue repository, claim/lease, publication hook, worker or retry.
Intents do not create attempts, spend budget or make the reader report pending.
Go vet/race tests/build and make check-api-db passed; PostgreSQL 18 checks used
random synthetic schemas in a disposable local container, including concurrent
deduplication, new-connection visibility, version/locale separation, rollback and
read isolation (not restart/crash recovery).
No development migration, source permission, schedule or provider activation was
changed. Full-diff review goes to the existing Orca PR Reviewer; push still needs
Bryan approval. Next is the admission-rechecking enqueue repository, then a separate
claim/recovery design. PR #41 merged as 4068bc8 after all CI jobs and bot review.

PR Reviewer request msg_2c8ce5e68599 covered head 3e72b38 without blockers.
Follow-ups keep admission solely in Store.admitted, reject mis/mul/zxx sources
(with regressions reproduced before fixing), and narrow database test claims to
visibility from another connection. Final corrected-diff bot review is pending.

Latest local follow-up: test/16-evaluation-cli-exit-contract adds compiled-process
regressions for the offline evaluator, including actual exit status and diagnostics.
Go vet/race tests/build passed without provider calls; PostgreSQL/frontend were not
rerun locally. Two logical commits separate review routing from the tests/docs.
Bryan now requires the existing Orca PR Reviewer bot instead of fresh review agents.
Its review request msg_5957b47b2ec6 covered full base 7c15f03 to head 9c18ea6, found
no blockers and reproduced exit-code/parser regressions with isolated mutations.
A follow-up tightens every failure diagnostic assertion before a final bot re-review.
Push/PR/hosted CI await explicit approval; source rights and paid gates are unchanged.

Current local increment: feat/16-translation-quality-evaluation prepares an offline
24-case corpus/plan and local artifact scorer. Bryan accepted one-off bilingual
review plus automated checks, zero meaning/language errors and at least 95% with
naturalness >=4/5 (23/24). ADR 0015 records this; it does not introduce a routine
manual news queue. Existing translation prompt/provider/runtime code is unchanged.

The evaluator freezes corpus/prompt/schema identity, reuses exact Go InputID,
checks annotated code/numeric spans and binds review notes to response hashes.
Invalid/missing cases remain failures; absent semantic review cannot pass. Reports
can meet the pilot rubric but always retain quality_approval=false and declared
synthetic/provider origin. Authored replay fixtures are not real model outputs or
independent bilingual assessments. No live runner or provider activation exists.

Go formatting/vet/race/build and CLI smoke checks passed using local synthetic
replays. No database/frontend behavior changed; PostgreSQL/frontend were not
rerun for this isolated tooling increment. PR #39 merged as fb57c4e after all three
hosted CI jobs and author-side review; #6/#16 remain open. New hosted CI awaits a
separately approved push. No push or API spending is authorized for this branch.
The proposed future pilot is at most 24 calls under existing shared limits, pending
separate model/tokenizer/price review and explicit concrete authorization. See
TRANSLATION-EVALUATION.md. Unrelated UI audit edits are preserved.

Current local increment: feat/16-budgeted-translation-provider integrates the
existing disabled DeepSeek transport with translation.Generator and the shared
attempt/dollar ledger. Migration 009 admits translate without changing limits or
resetting counters. Public constructors remain disabled; no command, schedule,
credential lookup, real API call or source-rights expansion was added.

The executor stamps backend request identity, excluded from reusable input hashes
and model payloads. A deterministic provider reservation ID prevents a second
send for the same domain attempt. The versioned baseline prompt reuses the existing
candidate model/wire settings; it is not live quality evaluation or final model
selection. Known pre-send budget refusal is distinct from uncertain dispatch,
transport/read or accounting failure. Usage is recorded before text returns;
invalid output stays charged and missing usage retains its maximum reservation.

Go formatting/vet/race/build and the expanded make check-api-db target passed.
Local TLS fixtures cover all 12 authored contract cases; PostgreSQL tests combine
the real budget with the executor and a synthetic work repository. Actual domain
admission/completion/reader behavior remains separately covered by translationstorage.
Migration 009 was applied only to isolated schemas. No paid activation or live
translation quality is claimed. PR #38 merged as 34c2d2d after all three CI jobs and
author-side review; issues #6/#16 remain open. No push is authorized for this new
increment. Unrelated UI audit edits are preserved.


Current local increment: feat/16-translation-generation-contract adds the
provider-neutral contract, strict decoder/schema and 12 synthetic cases, followed
by transactional capture of admitted original text and a fake-tested offline
executor. Bryan accepted background generation after permitted publication in
ADR 0014. No runtime caller, provider, prompt, scheduler, target selection or paid
execution is enabled. GET remains read-only; InfoQ translation rights remain false.

New attempts capture original title/summary under the admission/snapshot lock;
replays return no dispatch text. The executor validates output and records results
through Complete with fresh version/permission checks. Local fake-based tests cover
capture-to-reader persistence, replay/reuse without regeneration, stale originals,
revocation, invalid output, cancellation, uncertain errors and persistence rollback
that leaves pending work blocked. Go formatting/vet/race/build and the full
PostgreSQL behavior target passed in isolated synthetic schemas. Contract fuzzing
previously exercised 153,088 inputs; no actual model-quality claim is made.

Provider/model/prompt, shared budget/dispatch linkage, eligible targets, scheduling
and reconciliation still need separate work. See TRANSLATION-GENERATION.md.
PR #37 merged read-only hookup as 322eb76 after all three CI jobs and author-side
review passed. #6/#16 stay open. No push is authorized for this local batch;
unrelated UI audit edits are preserved.

Latest local increment: feat/16-reader-translation-lookup connects the reviewed
PostgreSQL repository to reading.Service in cmd/api using Lookup only. PR #35
merged as ab8e82a after all CI jobs passed on f6eced6 and author-side review
confirmed uncertainty preservation. #6/#16 remain open; no generation/provider
or source translation permission was enabled.

Six new PostgreSQL-backed HTTP integration tests with subcases cover stored
translation states/provenance, explicit original/target choices, production InfoQ
admission refusing even a matching ready cache, changed/hidden/withdrawn records,
revocation, interleaved correction, controlled failures and cancellation/deadlines.
GET requests create no translation/history/provider rows. The production source
registry is unchanged; synthetic admission overrides exist only in test schemas.

Go formatting/vet/race/build and the full isolated PostgreSQL target passed.
Migrations 007/008 were explicitly applied to the dedicated development database:
15 real articles remain withheld and translation/attempt/result/provider counts
are all zero. The restarted API responds readiness 200, empty feed 200 and hidden
reading 404. Frontend code is unchanged; no UI browser claim is needed here.
No push is authorized for this new increment. Unrelated UI audit work is preserved.
See INTERNAL-READING.md and TRANSLATION-STORAGE.md for current status; prior notes
below record their original increments and are superseded by this update.

PR #33 merged as e4e858ee8ce0918caf70aa0c205f418f5d5c4b63 after all three hosted
jobs passed on de53caf (Go 22s, frontend 33s, PostgreSQL 50s) and author-side
review found no blockers. Issue #13 closed; #6 remains open. Logical commits were
preserved, the remote branch was deleted and local main was synchronized.
Earlier local/unpublished status notes below are historical.

Bryan authorized creating the contextual assistant issue: #34 now records quote
selection, attachment, question input, exact snapshot/language provenance,
grounding/privacy/budget design and offline-first tests. No assistant or paid
activation is implemented.

Current increment is on feat/16-versioned-translation-storage. Bryan accepted
PostgreSQL translation projection plus separate attempt history in ADR 0013.
Migration 007 adds exact version/hash/language/scope/target identity, append-only
attempts/results, a monotonic same-key current-attempt pointer and an internal
state view. internal/translationstorage tests SQL constraints/projection with
synthetic fixtures in isolated schemas. The view is NOT permission/publication-
filtered: stale ready history remains stored, and a future Go lookup must match
the current snapshot and fresh rights. No runtime store, worker, provider or reader
lookup hookup is added. Source translation rights remain disabled. No push is
authorized; migration 007 has not been applied to the ordinary development schema.
Go formatting/vet/race/build and the full PostgreSQL isolated-schema target passed,
including eight new translation tests. The ordinary development schema still has
migrations 001–006, 15 withheld articles and zero provider attempts. Hosted CI has
not run for this new increment. See TRANSLATION-STORAGE.md for tested guarantees
and remaining protocol work.



Latest local increment is on feat/13-internal-reading, branched from the unpublished
#6 locale/preview work. Bryan approved /articles/{id}, same-tab card titles,
summary-first reading and a Medium-style centered column. Go now reads only
published/evidence-passed snapshots, checks fresh source/scope admission and resolves
language states. InfoQ original metadata/summary remains the only production scope;
translation lookup is nil. No full text, paid provider, job or real publication is
enabled. Next.js renders the reader and keeps tab-memory overrides across client
navigation, clearing them on locale change/full reload. Preview cards open isolated
/feed/preview/{id} pages with authored versions; production returns 404 for both
preview routes. See INTERNAL-READING.md and ADR 0012 for exact behavior and tests.

Go vet/race/build, PostgreSQL 18 isolated-schema suites, frontend lint/13 Node
tests/types/build passed locally. A temporary loopback Go harness verified all
translation states, original choice, client navigation, reset and errors through
the actual web proxy; it was stopped/removed and normal API_ORIGIN restored.
No push/PR/merge is authorized for this new batch; #6/#13 remain open. The branch
also includes the prior unpublished interface commits; preserve their separation.

Bryan also requested a contextual assistant: select text, click "Ask AI", attach
the quote and write a question. Recorded in root/detailed roadmaps; no popup/chat
or model calls implemented. Grounding, quote/version provenance, privacy,
provider and bounded spending require a later joint design decision.

Earlier #6/PR #32 notes below describe their original slices; current runtime
reading integration is as recorded above.

PR #32 merged the standalone offline Go contract as 2f56159 after the reviewed
head dbc9a97 passed Go, PostgreSQL and frontend CI and author-side review. Its
remote branch was deleted and #6 remains open. internal/readinglanguage now defines
immutable tab preferences, original choice, exact snapshot/scope/target keys,
fresh scope-permission checks and conservative translation-availability plans.
No runtime endpoint, body store, job, provider activation or publication was added.
See ARTICLE-LANGUAGE-CONTRACT.md. This local interface branch now merges that
reviewed main state while preserving its three unpublished locale commits.

Issue #6 starts on feat/6-platform-language-preferences. Bryan accepted unchanged URLs plus a preference cookie, with pt-BR as the initial
default. Per-article overrides last only in the current tab and clear when the
platform locale changes. ADR 0011 records these accepted boundaries.
No paid translation or live evidence/publication is enabled.

The first #6 implementation localizes landing, feed, brand study, shared controls,
metadata, dates and accessible labels in pt-BR/en/es. A custom language disclosure
submits a presentation-only Server Action that validates the locale and sets a
host-only one-year HttpOnly/SameSite=Lax cookie (Secure in production). Cookies
are not account sessions. Next.js reads the cookie for initial server rendering
and passes only the current dictionary to client context. URLs remain unchanged;
no browser-language auto-selection or new i18n dependency is introduced. Original
publication content in the real API feed is untouched and translation
unavailability is explicitly labeled. The development-only preview now has
authored fictional PT/EN/ES title/summary variants and per-card language controls.
Platform changes reset all preview overrides; topic filters retain them. State
is view-memory only (reload/navigation also clears it), never a saved account
preference. Display text is separate from original source metadata; no Go runtime
policy, provider or publication execution is enabled. The Go policy/tests are merged offline; runtime article targets and tab-override
translation storage/execution and translated feed projection remain pending (the
new internal reader now implements real-publication choices). Do not close #6 for the unpublished interface increment. Reading inside the site is a
required #13 capability; start with permitted summaries and admit full text per
source. #16 owns actual versioned translation execution. See LANGUAGE-PREFERENCES.md.

Issue #5 merged in PR #31 as 4ad1de0 after Bryan approved push/PR and merge.
The reviewed head db9f2af passed Go, PostgreSQL and frontend CI; author-side review
found no blockers for the integration scope. Issue #5 is closed and its remote
branch is deleted. Logical commits were preserved. ADR 0010 records Bryan's accepted 60-second visible-tab
polling, explicit application of updates, three-column wide desktop cards
(two at intermediate widths) and a mobile list.
The Next.js route forwards only public reading queries to Go; API_ORIGIN is server-only.
The browser preserves loaded content on failure and stages refreshed windows that
include corrections/removals. Scroll anchoring uses a retained visible article,
with a previous-offset fallback if none survives. No snapshot token exists.
Topic pages are required for #11; taxonomy, URL/query semantics and filters are
still pending. No synthetic content is used by the real feed. A development-only /feed/preview
route, requested by Bryan, contains clearly labeled fictional display fixtures;
it returns 404 in production and does not access the database or providers. The real local
API returns an empty published list. See docs/FEED-INTEGRATION.md for checks/limits.


The kickoff is complete. Conversation is Portuguese; the interface supports
pt-BR (default), English and Spanish locally. Code, comments and documentation
are English. Go + PostgreSQL + Next.js/TypeScript are accepted.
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

The backend now has liveness/readiness, explicit checksum-checked migrations,
a bounded RSS/Atom parser/fetcher, InfoQ collection command, idempotent PostgreSQL
storage and GET /v1/articles. Collection inserted 15 real InfoQ metadata records,
then a repeat inserted zero and found 15 unchanged. All remain withheld with
reason evidence_policy_pending; no live factual verification/publication pipeline
is enabled. Offline publication mechanics exist. The frontend now queries the API
with initial skeletons, empty/error states, pagination and reader-applied polling.
No scheduler, translation,
accounts, notifications or paid calls exist. DeepSeek retrieval/analysis has dormant
adapters; live model settings, translation and optional-account details remain open.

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

Colima was started and the dedicated Compose PostgreSQL 18 container is healthy,
using volume acelera-news_postgres_data and loopback port 5433. A new ignored
root .env was generated with a random local password and mode 0600; never print
its contents. PostgreSQL integration tests create/drop random isolated schemas.
The older .local/postgres-smoke PostgreSQL 17 test instance was not reused.
The API runs locally at http://127.0.0.1:8080 in Orca terminal
term_43abce02-dbab-4bfd-937a-a43c102fa000. Local web review remains at
http://127.0.0.1:3000. See apps/api/README.md for commands, bounds and limitations.

The offline verification increment adds internal/verification with a versioned JSON
Schema, strict decoder, snapshot binding, exact claim/evidence reference checks,
claim-span text coverage and deterministic eligibility rules. Go-controlled
Search & Fetch plus DeepSeek analysis is accepted; dormant adapters and spending
controls were added in later increments below, without paid activation.
Synthetic contract/policy tests and decoder fuzzing passed. The
module does not publish or change the 15 retained InfoQ records. See
docs/VERIFICATION-CONTRACT.md for limitations (semantic entailment/extraction,
source provenance, safe retrieval and production evidence policy still pending).

A dormant DeepSeek Search & Fetch adapter now exists in internal/platform/deepseek,
with local TLS protocol/failure/limit tests and no exported activation mechanism.
No runtime command creates it and no live request occurred. Issue #14 was merged
in PR #24 after CI passed and review was completed. It adds disabled Extract/Assess completion adapters, versioned
baseline prompts, bounded JSON/tool-free request mapping and local TLS tests.
All supplied synthetic cases traverse the adapters into the Go evaluator; this measures
contract behavior, not actual model reasoning. Go vet, race tests and build passed.
No exported activation or provider-key environment switch was introduced. Issue #14
is closed and its remote branch was deleted; the separate commits were preserved.
Bryan accepted PostgreSQL reservations and 32 attempts per run / 512 per UTC day
for #3. RSS collection every 15 minutes and DeepSeek analysis every hour are also
accepted; scheduling is not enabled. Migration 002 and internal/providerbudget
implement atomic reservations, a single-use dispatch transition, cancellation
refunds and outcome/nullable token usage records. Bryan subsequently accepted
five-minute recovery and USD 0.25/run, USD 2/day, USD 20/month and USD 5 cumulatively
for the first experiment. Migration 003 adds owner tokens and database deadlines:
expired unsent reservations are refunded, uncertain sends become abandoned_unknown
without refunds/replay, and late results cannot authorize success. Recovery runs
before new reservations and finish attempts; there is no background scheduler.
Migration 004 adds atomic dollar reservations, UTC month and persistent experiment
counters, versioned price snapshots, conservative missing-usage handling and a halt
flag for accounting discrepancies. Counters use integer billionths of a dollar.
NewBudgeted attaches the ledger without enabling the DeepSeek client. Its shared
transport gates Search/Fetch/Extract/Assess before HTTP and persists completion
accounting with a separate cleanup context. Transport uncertainty remains charged;
semantic rejection is distinct from transport completion. PostgreSQL tests use
isolated schemas; transport tests use ledger spies and local TLS fixtures. No live
API, scheduler, publication automation or exported activation was added. Pricing
must be explicitly supplied and reviewed, expires after at most 24 hours and is
checked by the database before reservation/dispatch. The adapter's byte-based
prompt bound is an offline estimate; tokenizer/model billing bounds and rates must
be validated again before live use. The accepted limits do not authorize spending.
PR #25 was merged as 671bf25 after Bryan approved the correction push and conditional
merge. The final reviewed head b612ad4 passed both CI jobs. It fixes the review's
transaction-deadline finding by passing the bounded context explicitly to every
callback; a slow-query PostgreSQL regression failed on the previous head and passes
with the correction. Issue #3 is closed, the remote feature branch is deleted and
the logical commits are preserved. Go vet/race tests/build and PostgreSQL behavior
tests passed. No provider activation or spending occurred.
PR #26 merged the AGENTS.md context refresh after CI and author-side review passed.
The remote documentation branch was deleted. The next increment is #4. Bryan
accepted immutable history, schema and synthetic tests without API spending.
ADR 0009 selects immutable audit records alongside the existing article reading
state. Migration 005 and internal/verificationhistory capture exact article
input/provenance and append offline results/failures. The store never changes
article visibility and no command calls it. Evidence storage is limited to
references/hashes while excerpt permissions remain open.
PR #27 merged the history slice after CI and author-side review passed. Its remote
branch was deleted and #4 remains open. GitHub briefly auto-closed #4 because a
negated closing phrase in the PR body was parsed as a closing keyword; the body was
corrected and the issue reopened. Avoid closing keywords even in negative prose.
Bryan then requested completing the remaining #4 work. PR #28 merged as fa9d010
after both CI jobs passed on 90265c0 and author-side review found no blockers for
the offline transaction scope. Issue #4 closed and the remote feature branch was
deleted. This increment adds migration 006 and immutable atomic article
transition events, automatic correction invalidation and disabled Apply/Withdraw
methods. New(pool) never enables publication; only same-package isolated synthetic
tests activate the private gate. No runtime endpoint, command or environment switch
enables it. Older capture orders and explicit withdrawal barriers prevent stale
or in-flight outcomes from overriding newer state. Event failures roll back state.
The technical transaction/audit scope of #4 is complete. Production
evidence/source readmission/semantic policy and real activation are still separate
prerequisites; do not confuse tested offline mechanics with live factual checking.
PR #29 merged the #7 pipeline/planning increment as abe07af after CI and author-side
review passed on a860121. Go checks, PostgreSQL checks and Frontend checks passed.
The PostgreSQL log confirms actual article/budget/history/publication suite execution.
Issue #7 is closed and its remote branch is deleted. The workflow adds a disposable PostgreSQL 18 CI service
running make check-api-db, with synthetic fixture credentials, a read-only token
and no persisted checkout credentials. actionlint v1.7.12, Make/action-reference
checks, local documentation links and diff whitespace checks passed. After delayed
Colima startup and an early test attempt before database readiness, a fresh
disposable PostgreSQL service was health-checked and the exact make check-api-db
target passed for articles, budgets, history and publication. The container used
loopback port 55432, synthetic credentials and temporary storage; it was removed
after testing. No development database or provider was used. Local service-equivalent
success alone did not prove the hosted job worked; its hosted run was separately
verified before merge.
The concrete main-protection/ownership recommendations
are in docs/CI-AND-BRANCH-PROTECTION.md and have not been accepted or applied.
No repository setting, deployment or paid integration was changed. Closing #7's
planning scope does not enforce its proposed main protections. Discuss and approve
those settings explicitly before applying them. New commits need push approval.
Go vet, race-enabled tests/build and isolated PostgreSQL publication/history/article/
budget suites passed for the follow-up. Tests cover atomic positive/negative state
changes, stale/superseded responses, source corrections, explicit withdrawal and
in-flight barriers, idempotency, event immutability, rollback and SQL deadlines.
Migration 006 was applied locally: zero publication events/provider attempts, zero
published real articles and the same 15 withheld real articles. No paid call occurred.
Go vet, race-enabled tests and build passed for this increment. Isolated PostgreSQL
history/article/budget tests also passed, including immutable rows, stale results,
concurrent input capture/completions/content changes, invalid/negative assessments,
rollback and a slow-query transaction deadline. Migration 005 was applied to the
dedicated local database: zero history inputs/results, zero provider attempts and
15 real articles still withheld. No runtime history/provider call was introduced.
Go vet, race-enabled tests and build passed. Real PostgreSQL tests passed for both
the ledger and existing article storage, including a pool reconnect and concurrent
final-slot reservations, recovery/dispatch races, all four dollar ceilings,
original-month refunds, missing usage, expired pricing and persistent overrun
halts. Conflicting late reports cannot reduce an uncertainty charge. Migrations
002 through 004 were explicitly applied to the dedicated local database. There are
zero provider attempts, zero experiment spend and 15 withheld articles; no real
provider request was made. PostgreSQL integration was verified locally; #7 configures the hosted job, whose execution passed in PRs #29 and #30.
See docs/DEEPSEEK-ADAPTER.md. Go/PostgreSQL/Kubernetes evidence locations are now accepted and implemented
in a versioned sources registry, enforced before dormant adapter Fetch.
See docs/EVIDENCE-SOURCES.md. This does not admit all GitHub content or grant
factual approval or content rights. Final redirect provenance,
permitted evidence usage and live model/tokenizer validation remain pending.

The next content increment is to agree on and implement live automated evidence checks,
then real publication in the connected frontend and the accepted language behavior.
There is no manual editorial review. Current technical checks must not be relabeled
as factual verification. No AI spending or deployment is authorized. Keep the
approved typography and poster cover; do not restart kickoff or assume Fluid adoption.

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

Latest visual follow-up: Bryan selected three-column wide desktop cards, two
columns at intermediate widths and mobile lists. Preview topic navigation filters
only fictional examples and labels their topics. Production topic pages, backend
classification and taxonomy/query design remain #11. Disabled account actions
marked Em breve are visual preparation only; #17 authentication is not implemented.

Bryan refined the reading navigation to one Fluid-inspired rounded navbar. The
preview passes topic controls as SiteHeader children; no separate topic bar remains.
The product header has compact controls and mobile reflow in one enclosure; the
landing keeps its original header. No topic API/authentication behavior was added.

Latest navbar refinement removes nested topic/theme surfaces and account outlines.
The user requested Visant Killer: focused navbar scan passed 4/4 detectors (token
gate used its built-in fallback), with browser geometry checks at 390px. Papers
filters a fictional paper by a separate previewContentType, preserving its IA and
Ciência topics. Filter transitions reuse CSS tokens and skip reduced-motion users.
No real paper ingestion, production taxonomy or AI processing was activated.

Bryan subsequently selected rounded desktop News cards. Ready cards and loading
skeletons now share the existing panel-radius token; mobile retains the editorial
list. Headline/source hierarchy and the matching geometry remain unchanged.

## Latest #58 timing feedback

The hero keeps only its final period. The mint cover now has a simple upward/fade
entrance without animated rotation/scale, while its hover stays independent.
Scroll triggers use a 128 px bottom inset, and News/loading cards register
individually so lower mobile cards cannot finish before arriving. Existing
reduction, keyboard, no-JS and cleanup contracts remain. Review target 592edf4
was superseded; request a fresh cumulative assessment for this new head.
