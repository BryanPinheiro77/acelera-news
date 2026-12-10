# Provider recovery and currency budget proposal

Status: Accepted by Bryan on 2026-12-10; paid execution remains unauthorized.
Extends ADR 0008 and issue #3. Recovery is implemented offline in migration 003;
currency accounting is implemented in migration 004. Neither activates execution.

## Recovery choices

Keeping every uncertain attempt blocked indefinitely preserves the strict current
global unresolved-attempt rule, but a single crash can stop all future analysis.
Automatically retrying an uncertain send risks duplicate charges and processing.
Recommend retiring uncertainty conservatively without replaying the original send.

Accepted protocol:

- Give each reservation a database-clock dispatch deadline and single-use ownership
  token. Reserve/Dispatch/Cancel/recovery transitions must serialize on the same
  gate. An expired owner cannot dispatch, even if a suspended worker resumes.
- Expired reserved attempts can be canceled and refunded after five minutes only
  when the state proves dispatch never committed. Recovery and dispatch race
  atomically; only one transition can win.
- After a committed dispatch, timeout or crash, retain the attempt count and the
  entire estimated maximum dollar reservation. After five minutes, record a new
  terminal `abandoned_unknown` state and permit other work. Never mark it succeeded,
  refund it, or resend its original operation ID.
- The provider may still be processing after a local timeout. Five minutes is an
  operational waiting policy, not proof of remote cancellation. This changes the
  current indefinite unresolved-attempt rule: only one locally active attempt is
  allowed, while abandoned remote work may overlap. Budget remains reserved for it.
- Late results may append usage/audit information but cannot authorize publication,
  overwrite the terminal state, release the conservative charge automatically or
  affect another attempt's ownership. Missing usage remains unknown.
- A later scheduled evaluation of the same article requires a new explicit job
  attempt, deduplication against already processed content, and fresh capacity.
  It is not an automatic replay or a claim of provider-side exactly-once execution.

## Accepted application dollar limits

- USD 0.25 per run, USD 2.00 per UTC day, USD 20.00 per UTC calendar month.
- A separate USD 5.00 cumulative cap for the first explicitly approved experiment.
- Existing 32/run and 512/day attempt limits remain. Whichever allowance is
  exhausted first stops new dispatch; hourly cadence does not promise full runs.
- No credit purchase, auto top-up, balance read or provider activation is authorized.

Reserve a conservative maximum cost atomically alongside the attempt before send.
Use integer currency units, a versioned price table and bounded input/output tokens.
Count prompt/schema overhead, use peak uncached input rates, include all enabled
billable operations, and do not depend on cache discounts. Reject unsupported
models, unbounded inputs or stale/unconfirmed pricing instead of guessing a cost.

After a known completion, settle against valid usage priced with the reservation's
rate version. Missing/invalid usage retains the entire reservation. Unknown sends
also retain it across restarts and period boundaries. If reported usage/cost exceeds
the reserved bound, record the discrepancy and stop new paid dispatch until resolved.
Currency reconciliation must not fabricate provider invoices or actual charges.

The first experiment cap must not reset with a new process, run, day or deployment.
The application cannot cap unrelated use of the same provider account or guarantee
an invoice ceiling under price changes or incorrect provider accounting. Use an
isolated key/account or provider-side controls when available; verify those before
making any hard billing claim.

## Pricing evidence checked on 2026-12-10

The official [pricing page](https://api-docs.deepseek.com/quick_start/pricing/)
lists deepseek-flash peak uncached input at USD 0.30 per million tokens and output
at USD 1.20 per million tokens. Search and Fetch each list USD 0.75 per thousand
successful requests. These observations are not a frozen production rate contract
or a measured daily cost. Recheck before a paid experiment.

No request-level reconciliation/idempotency guarantee was established from the
reviewed [completion API](https://api-docs.deepseek.com/api/create-chat-completion/)
and [Search/Fetch guide](https://api-docs.deepseek.com/guides/search/).
Do not infer such a guarantee from a returned request ID.

## Verification scope

Migrations leave applied migration 002 unchanged. Tests cover recovery versus
dispatch races, expired owners, uncertain commits, late results, midnight/month
rollovers, concurrent dollar reservations, exact integer bounds, missing usage,
overrun detection and experiment-cap persistence using local fakes and isolated
PostgreSQL. Ambiguous database commit behavior fails closed by construction; real
network/commit fault injection has not been certified. Paid activation remains a
separate explicit authorization.
