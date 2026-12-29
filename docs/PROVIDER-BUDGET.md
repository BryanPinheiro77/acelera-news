# Persistent provider attempt budget

The PostgreSQL ledger in `internal/providerbudget` implements the accepted limits:
32 attempts per backend-owned run and 4,000 attempts per application-wide UTC day ([ADR 0061](decisions/0061-daily-limit-4000.md))
([ADR 0056](decisions/0056-daily-attempt-limit.md); 512 before).
Migration 002 adds the gate, run/day counters and attempt history; 003 adds recovery
and ownership; 004 adds currency accounting. Apply these additive migrations through
the existing explicit migration command. Previously applied files remain immutable.

The database clock determines the charged day. The run limit spans day boundaries.
Search, Fetch, Extract, Assess and Translate share one allowance; RSS is outside
this budget. Migration 009 adds translate to the operation constraint without
resetting historical attempts or counters. Translation uses the same offline
model/token-bound pricing contract; no separate allowance or paid activation is added.
Migration 029 adds write (AI-written article bodies, ADR 0058) the same way. Its
worker stage yields once the day has used 60% of its attempts or dollars.
An hourly cadence does not guarantee capacity for 32 attempts every hour.

## Reservation protocol

1. `Reserve` locks the shared gate in a short read-committed transaction. It checks
   the unique operation ID, pricing, unresolved work and all limits before committing
   the reservation. Rejected transactions leave no partial counter increments.
   Only one attempt may be unresolved at a time. Verification, translation and
   article writing share a five-minute tick in separate phases (0, 2 and 3.5
   minutes; ADR 0058), and a long round can still overlap the next phase, so
   the DeepSeek adapter retries a
   reservation refused only for unresolved work every 500 ms for up to 20
   seconds before reporting `budget_unresolved`. It stops earlier when the
   caller's deadline would no longer cover the 15-second transport timeout plus
   a 5-second persistence margin (translation's 30-second call leaves about 10
   seconds), so a late valid response is never cut off into an unknown attempt.
   The bound applies between attempts; a running `Reserve` keeps its own store
   deadline, so a reservation that succeeds after waiting is checked again and,
   if the time left no longer covers transport plus margin, cancelled unsent.
   Every other refusal returns immediately.
2. `Dispatch` commits a single-use transition before a network attempt. A duplicate
   operation ID or repeated dispatch never authorizes another send. No network
   operation belongs inside the database transaction.
3. `Finish` records `succeeded`, `failed` or `unknown` and optional provider token
   usage. All dispatched attempts remain charged, including failed calls. An
   identical finish replay is idempotent; changing a recorded outcome is refused.
4. `Cancel` refunds only a still-reserved attempt, once, against its original run
   and day. Cancellation after dispatch cannot refund a possibly billed request.

Migration 003 replaces indefinite blocking with five-minute recovery. Reservations
return an ownership token; Dispatch/Cancel/Finish require it. Expired reservations
are refunded only if still unsent; expired dispatched/unknown attempts become
`abandoned_unknown` without refunds. Recover and Dispatch serialize on the same
gate. Reserve and Finish invoke recovery, so a separate timer is unnecessary.
Late results append usage only, return a state error and cannot authorize success.
A failed database commit never grants permission to send. Every ledger transaction has a five-second
deadline and a separate bounded rollback cleanup.

Recovery never retries a request or proves that remote processing stopped. Locally
active attempts are serialized; abandoned remote work may overlap new work.
There is no scheduler, live activation or manual news-review queue. Application
run IDs must remain stable for a processing round; operation IDs identify individual
attempts and must not be recreated to retry a reservation. IDs are never supplied
by readers. Budget tables are application-owned and are not a defense against an
administrator modifying counters directly.

## Accounting limits

The dormant DeepSeek adapter uses the ledger before all five operation types.
`NewBudgeted` supplies the store and stable run ID without enabling execution.
It can receive an explicit versioned PriceBook; omitting it blocks any future send.
A missing/unavailable/exhausted ledger prevents HTTP. Completion recording uses an
independent bounded context and failure prevents returning a successful result.
`succeeded` records a completed HTTP/JSON exchange, not factual verification or
even acceptance by the later semantic-contract decoder. Valid reported usage can
be retained for a rejected model result. No article is published by this protocol.

Missing token usage is SQL NULL, not zero. Reported prompt/completion/total counts
must be nonnegative and consistent. The ledger stores no article text, provider
credentials or response bodies. Search/Fetch may
not supply token usage, and failures can consume provider resources without usable
accounting metadata.

A DeepSeek 401 (rejected key) or 402 (exhausted balance) wraps
`providerbudget.ErrAccount`. Like a ledger refusal, it says nothing about the
story or translation being processed (issue #224): verification records
`budget_exhausted` and stops the round without spending one of the article's
three attempts; translation records `budget_denied`; article-body writing
records a `deferred` try, except during a rewrite, which still counts as
`rewrite_refused` because the first write was charged; newsletter ranking
returns its attempt only when the refused call was its only one. Without this,
an empty balance withheld every collected story for good.

This preserves per-item attempts only. The call was dispatched, so the ledger
keeps its run/day counts and, without reported usage, the maximum dollar
reservation: repeated account refusals still consume local limits even though
the provider charges nothing. The reused reason does not mean a local limit
was reached or that nothing was sent.

## Dollar reservations

Accepted application limits ([ADR 0037](decisions/0037-provider-terms-budget-and-cadence.md)) are USD 0.25/run, USD 6/UTC day (ADR 0066), USD 30/UTC calendar
month and USD 5 cumulatively for the first experiment. All four limits and the
attempt counters are reserved atomically. The experiment row never resets when
a run, day, month, process or deployment changes. Whichever limit is hit first
blocks new dispatch. No provider execution has been authorized.

`pricing.go` uses integer billionths of a dollar. Its versioned baseline uses peak
uncached rates: input 300 and output 1,200 units per token, Search/Fetch 750,000
units per request. A PriceBook requires a review timestamp and expires in at most
24 hours. The database checks the window at reservation and dispatch; unknown
models, omitted/expired pricing and invalid input/output bounds fail closed.
These rates are locally estimated charges, not provider invoices. See the
[accepted policy and official pricing references](PROVIDER-RECOVERY-PROPOSAL.md).

Each attempt stores its price version, rates, input/output bounds, original UTC
day/month, maximum reservation and current estimated charge. Known completions
with valid token usage settle against that snapshot, without assuming cache or
off-peak discounts. Missing usage or uncertainty keeps the maximum reservation.
Late outcomes cannot release it. Cancellation/recovery of unsent work refunds
only the originally charged periods. Counts are not refunded after a send.

An overrun records usage/discrepancy and persists a global halt flag in the same
transaction. No automatic reset is provided. Extremely large reported usage is
retained as audit data; arithmetic saturates before overflow, retains the existing
charge, and halts instead of claiming a representable actual cost. Already possible
paid activity from migrations predating currency accounting also sets the halt flag.

The adapter's offline prompt estimate counts all UTF-8 message/role bytes plus
1,024 tokens of framing allowance, permits at most 32,768 input tokens and keeps
the existing 4,096 output cap. Oversized evidence fails instead of being truncated.
This is a conservative local estimate, not a certified tokenizer bound. Validate
the complete tokenizer/model billing envelope and recheck rates before live use.
Provider price changes, unrelated account usage and billing errors prevent a hard
invoice guarantee. No balance lookup, purchase or top-up was performed.

## Verification

Set `TEST_DATABASE_URL` to the project's local PostgreSQL database and run:

```sh
make check-api-db
```

Tests create/drop random isolated schemas and use no paid service. Coverage includes
the exact 32/4,000 boundaries, concurrent final-slot reservations, unresolved-work
exclusion, repeated dispatch/finish/cancel, cancellation while awaiting a lock,
database UTC dates, original-day refunds, nullable usage and reconnecting all
application connections to persisted state.
The regular Go test run skips PostgreSQL tests when TEST_DATABASE_URL is absent.
Database outage/restart fault injection and ambiguous commit recovery are not
certified by these tests; reconnecting pools demonstrates persisted state without
stopping PostgreSQL itself.

The transaction deadline regression installs a slow trigger in an isolated schema
after gate acquisition, verifying cancellation and rollback of internal SQL. The
bounded context is passed explicitly to every transaction callback; the caller's
background context cannot silently bypass the five-second database deadline.

Additional cases cover expired ownership, recovery/dispatch serialization, late
outcomes, each currency limit's concurrent final slot, integer settlement,
missing/expired pricing, missing usage, overrun halt persistence, original-month
refunds and the cumulative experiment cap. Period rollovers use isolated fixture
rows; no database or host clock is changed. Tests do not certify provider-side
idempotency, cancellation, actual billing or exactly-once delivery.
