# Newsletter consent and delivery — author record

- Date: 2026-12-21
- Branch: `feat/117-newsletter-delivery`
- Base: `c034a278518c1c38db4a2f05bbf465895eecbc80` (merged ranking PR #120)
- Scope: remaining offline consent, retention, edition/reservation, transport and
  presentation increment under #117; no live activation or publication approval.
- Independent production assessment: no remaining blockers offline at `ee5e89b`,
  confirmed by the existing PR Reviewer. The subsequent test-only CI correction
  below still requires its own exact-head confirmation. Author-side tests,
  Impeccable and this document are not independent review.

## Publication and legal-test follow-up

Bryan explicitly authorized publishing the four commits through
`ee5e89b2f05be9a278c3f8daf0c60b502d2c2d52`, opening the PR and merging after CI
passes. That exact batch was pushed as BryanPinheiro77 and opened as
[PR #121](https://github.com/BryanPinheiro77/acelera-news/pull/121). It remains open,
without a merge, because [CI run 50889457335](https://github.com/BryanPinheiro77/acelera-news/actions/runs/50889457335)
passed Go, PostgreSQL and frontend but failed Browser E2E: 120 passed and nine
legal-page cases failed. Every failure expected the old `2026-12-16` date while
the revised newsletter privacy policy correctly renders `2026-12-21`.

The existing PR Reviewer's final assessment of the full 35-file cumulative diff
at `ee5e89b` is response `msg_7ed9bc6e8329` to request `msg_eaba04daf1b8`, session
`6dea1831-720c-4dbd-a461-006150f131a7`. It independently resolved both P2s and the
P3 and found no remaining offline blockers, without specialists or a substitute
reviewer. Its final race/probe checks belong to `ee5e89b`; its 20 browser cases
and 40 Node tests belong to `f2c9c53`, with byte-identical production frontend.
The initial broader checks remain attributed to `bcf7a1c`. This assessment did
not certify hosted CI, publication, operational qualification or live activation.

The local follow-up changes only the stale literal in `e2e/legal.spec.ts` and
documents that result. All production bytes in `apps/api` and `apps/web/src`
remain identical to the reviewed head. Against the existing built preview3167,
six targeted legal journeys passed: three locales in Chromium and WebKit.
The three attempted Firefox cases failed before page execution because its
cached local browser could not find a temporary profile. One bounded attempt
using a task-local temporary directory failed in the same way; no browser was
installed or global configuration changed. These are environment failures, not
passing Firefox tests. Hosted Firefox validation on the corrected head remains
required. Frontend lint and cumulative diffcheck passed; no application rebuild
or backend/database rerun was needed for a test-expectation-only change.

Logs: `/tmp/acelera-newsletter-pr121-ci-failed.log`,
`/tmp/acelera-newsletter-pr121-legal-followup.log` and
`/tmp/acelera-newsletter-pr121-firefox-temp.log`. Review confirmation, a new
concrete push approval for this additional commit and CI on its published exact
head are pending at this snapshot. The original merge authorization remains
conditional on successful CI; no failed check has been waived.

## P2 correction follow-up

The existing PR Reviewer reported two concrete P2 findings against
`bcf7a1c0d8c2fa270fa34390e944be80da4ac629` in its ongoing full review
(request `msg_5372b6c477ee`, interim response `msg_13401f8cad28`, session
`6dea1831-720c-4dbd-a461-006150f131a7`). That response is not a final assessment.
No specialists were reported in that interim response; the final review must
state its actual scope and any specialist use. The original twelve authored
browser cases and domain tests passing did not cover either gap.

- An older confirmation/cancellation POST could complete after a second fragment
  had loaded, announce success for the wrong current link and erase its token.
  The author reproduced this in four failing Chromium/WebKit executions against
  the unchanged built `bcf7a1c` preview. The new regression deliberately lets the
  first request finish despite cancellation; abort is never proof that the remote
  effect did not occur. The form now binds results to a credential generation,
  aborts/invalidates the obsolete local operation, ignores its late success/error,
  preserves the new credential until its own explicit action and invalidates
  pending operations on unmount. A stable captured lifecycle object also avoids
  a hooks-lint warning encountered in the intermediate implementation.
- Capacity was checked only for a new subscription row. A canceled tombstone
  could become pending even when 100 non-canceled subscriptions already existed.
  The author's regression failed before the fix with a nonempty dispatch and no
  error. The same locked transaction now checks both new-row admission and
  canceled-to-pending transitions. Rejection retains no address and reserves no
  delivery/day count. Coverage also preserves active idempotence, allows an
  existing pending retry at capacity, and permits reactivation once a slot opens.

Scoped Go race tests with the same authorized synthetic PG18, full Go vet/build,
frontend lint/type generation/TypeScript and all 40 Node tests pass after the
corrections. The intermediate browser correction passed all 16 cases, then the
stable-lifecycle lint correction was rebuilt and all 16 cases passed again on
the final application source, without retries.
See `/tmp/acelera-newsletter-p2-before-browser.log`,
`/tmp/acelera-newsletter-p2-after-go.log`, `/tmp/acelera-newsletter-p2-node.log`
and `/tmp/acelera-newsletter-p2-final-browser.log`. The first log contains the
four expected failures, not passes. Original broad checks and visual evidence
below remain attributed to `bcf7a1c`; no unchanged layout screenshots or broad
database target were rerun for these scoped corrections. Independent confirmation
of both fixes and final cumulative acceptance remain pending.

## Additional P3 response normalization

The same review request's interim response `msg_1b16a3c49277` identified a
non-blocking status-code enumeration gap at `bcf7a1c`: with the daily quota full,
an active address received 202 while a new address received 429. The author's
new PostgreSQL/HTTP regression reproduced exactly 202 versus 429 before its fix.
Valid requests to an enabled subscribe endpoint now receive the same conditional
202 for address-dependent quota/storage/transport outcomes; the internal service
still returns meaningful errors and keeps uncertain reservations. Disabled or
invalid configuration remains 503. The address-independent global request limiter still
returns 429 before an address is queried. Tests additionally cover an uncertain
transport outcome and the unchanged global limit. This does not equalize response
timing or claim complete resistance to subscription enumeration. Independent
confirmation is pending; the private fake sender and synthetic PG remain the only
execution boundaries used. No frontend source changed for this correction.
The affected Go race suites, full Go vet/build, formatting and diffcheck passed;
the local run is recorded in `/tmp/acelera-newsletter-p3-go.log`. Prior browser,
Node and broad database evidence retains its earlier source attribution.

## Accepted contract and implementation

Bryan accepted Resend, account-free explicit consent plus email confirmation,
unsubscribe in every edition, Monday 09:00 São Paulo, and no automatic resend of
an uncertain outcome. He separately accepted seven-day pending subscription
deletion, immediate address erasure on cancellation and at-most-90-day technical
history without addresses. [ADR 0050](../decisions/0050-newsletter-consent-and-delivery.md)
and [the delivery contract](../NEWSLETTER-DELIVERY.md) record the boundaries.

Migration 024 and Go own the complete policy. Confirmation/cancellation use
hashed credentials and consent generations. Addresses appear only in pending or
active subscription rows and transient mail payloads. Technical rows keep a
pseudonymous HMAC, state, generation, timestamps and opaque provider identifiers.
Mailbox local-part spelling is preserved for delivery; case-folded identity
prevents another edition through casing variants. Dots/tags are not removed.

The existing ranker supplies up to five highlights. Composition requires ready
Portuguese admitted title/summary reading and labels machine translation. The
frozen edition, current ranking pool, source/reading availability and consent are
rechecked before each single-attempt send. Empty editions send no filler. A
unique edition/recipient reservation is committed as unknown before network I/O;
later passes skip it irrespective of outcome. Late acknowledged success after
cancellation is recorded under its own completion deadline while retaining the
caller's cancellation error. No network call holds a policy transaction open.

The Resend stdlib adapter is dormant and tested only on local TLS. Constructors
cannot enable live mail. The ordinary API collects no addresses while disabled;
retention and opt-out remain separate from that sending gate. Scheduling is a
callable bounded pass with a stored Monday cutoff and 24-hour catch-up, not a
running timer. The explicit cleanup command prints counts only.

## Author verification

All integration data is synthetic, in random schemas of the dedicated disposable
PostgreSQL 18 container `acelera-newsletter-delivery-test`, bound only to
`127.0.0.1:55462`. No deployed or unrelated database was used.

- Go formatting, `go vet ./...`, `go test -race ./...` without DB and
  `go build ./...` passed. DB skips in the no-DB run are not integration evidence.
- `TEST_DATABASE_URL=... make check-api-db` passed all 13 listed package suites,
  including a clean final repetition after the last application changes.
- Final scoped race tests with DB passed `newsletterdelivery` and `platform/resend`:
  consent, expiry/rotation/replay, concurrent subscriptions/claims, rollback at
  daily limits, 100-subscription capacity, cancellation/context preservation,
  erasure/retention, ranking→Portuguese composition→delivery, missing Portuguese,
  withdrawal, weekly resume and uncertain-result reconciliation without retry.
- Local TLS covered a one-recipient wire request, idempotency header, disabled
  constructor, acceptance/refusal, 5xx, redirect refusal, invalid receipt IDs and
  oversized responses. Remote error bodies never escape.
- One scoped `-race` sample processed 100 synthetic recipients with one synthetic
  story and an instantaneous fake sender in approximately 1.95 seconds. A repeat
  processed none. This is a local bounds/regression observation, not a production
  throughput measurement or a worst-case 128-candidate/five-story benchmark.
- Frontend lint, installed Next 16.5.1 type generation/TypeScript, production
  build and all 40 Node tests passed. No dependency was added.
- Twelve Playwright executions passed without retries in Chromium/WebKit:
  disabled availability, explicit consent, scanner-safe GET/explicit POST,
  fragment privacy, duplicate prevention in the UI, expired/error states and
  recovery after replacing a fragment in the same tab. A scoped Axe pass, keyboard
  focus and overflow checks cover the main form at 390/1280px in light/dark.
- Orca screenshots were opened and inspected for the disabled real page at
  390×844 and 1280×900, in light/dark. One bounded refinement widened the desktop
  composition from the shared article width; the confirming round showed no
  overflow. This is a new form in the incumbent visual identity, not a redesign.

Ignored local evidence is under `.local/newsletter-delivery/screens/`:
`desktop-dark.png`, `desktop-light.png`, `mobile-dark.png`, `mobile-light.png`.
Final command logs are `/tmp/acelera-newsletter-delivery-go-final.log`,
`/tmp/acelera-newsletter-delivery-db-final.log`,
`/tmp/acelera-newsletter-delivery-final-scoped.log`,
`/tmp/acelera-newsletter-delivery-node.log` and
`/tmp/acelera-newsletter-delivery-browser.log`. Paths are local evidence, not
committed screenshots or hosted CI artifacts.

## Encountered failures and corrections

The first browser run passed eight cases and timed out in both engines when a
second link changed only the fragment of the existing page. The client observed
only mount; a hashchange listener now loads/scrubs the new credential and resets
the action. The same journey passed in the clean subsequent suite, including
the final twelve-case run. No token is consumed automatically on GET.

A language regression initially mutated an already published article directly.
Existing database triggers correctly advanced its version, withheld it and made
discovery stale, leaving an empty eligible pool. That was a faulty fixture, not
proof that English fallback was accepted. Independent synthetic English/Portuguese
fixtures now exercise a nonempty eligible English selection: preparation refuses
it without a ready Portuguese body, and no edition is persisted. No publication
guard was weakened to make the test pass.

Initial type/compiler issues in new code were fixed before the recorded passing
checks. Earlier intermediate checks do not certify later changed source. The
final scoped/backend/frontend checks above identify the applicable evidence.

## Limits and next gate

No implementation/research subagent or substitute reviewer was used. Impeccable
helped the existing form presentation; it supplies no independent assessment.
The existing Orca PR Reviewer is the only requested independent reviewer.

Browser tests mock newsletter API responses; domain tests use a fake sender and
adapter tests use local TLS. They do not prove real email receipt, interoperability
with mail clients, physical Safari/Firefox/assistive technology behavior, provider
retention, source-specific email redistribution rights, ranking/translation
quality, production resources, pricing or deliverability. Existing in-site
reading permission is not a new certification of email rights.

An external request cannot be recalled if withdrawal/cancellation races its
actual dispatch. No automatic timer is enabled, and deployed cleanup cadence
must meet the accepted retention before collecting real addresses. Sender/domain
qualification, suppression/bounces and real provider verification remain required
before activation. Unknown outcomes can remain unresolved until retention erases
them; recording an operator-established acceptance never permits a resend.

No GitHub write, push, merge, deployment, real email, paid model call, real source
call or operational database mutation was authorized by this review record.
Concrete push permission and CI of the published head remain separate gates.
