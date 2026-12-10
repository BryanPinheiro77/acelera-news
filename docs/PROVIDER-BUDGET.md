# Persistent provider attempt budget

The PostgreSQL ledger in `internal/providerbudget` implements the accepted limits:
32 attempts per backend-owned run and 512 attempts per application-wide UTC day.
Migration 002 adds the gate, run/day counters and attempt history. It is additive;
apply it through the existing explicit migration command. Do not edit migration 001.

The database clock determines the charged day. The run limit spans day boundaries.
Search, Fetch, Extract and Assess share one allowance; RSS is outside this budget.
An hourly cadence does not guarantee capacity for 32 attempts every hour.

## Reservation protocol

1. `Reserve` locks the shared gate in a short read-committed transaction. It checks
   the unique operation ID, unresolved work and both limits before committing
   the reservation. Rejected transactions leave no partial counter increments.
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
A failed database
commit never grants permission to send. Every ledger transaction has a five-second
deadline and a separate bounded rollback cleanup.

Recovery never retries a request or proves that remote processing stopped. Locally
active attempts are serialized; abandoned remote work may overlap new work.
There is no scheduler, live activation or manual news-review queue. Application
run IDs must remain stable for a processing round; operation IDs identify individual
attempts and must not be recreated to retry a reservation. IDs are never supplied
by readers. Budget tables are application-owned and are not a defense against an
administrator modifying counters directly.

## Accounting limits

The dormant DeepSeek adapter uses the ledger before all four operation types.
`NewBudgeted` supplies the store and stable run ID without enabling execution.
A missing/unavailable/exhausted ledger prevents HTTP. Completion recording uses an
independent bounded context and failure prevents returning a successful result.
`succeeded` records a completed HTTP/JSON exchange, not factual verification or
even acceptance by the later semantic-contract decoder. Valid reported usage can
be retained for a rejected model result. No article is published by this protocol.

Missing token usage is SQL NULL, not zero. Reported prompt/completion/total counts
must be nonnegative and consistent. The ledger stores no article text, provider
credentials or response bodies. It makes no currency estimate. Search/Fetch may
not supply token usage, and failures can consume provider resources without usable
accounting metadata. Attempt limits are not a guaranteed dollar ceiling.

## Verification

Set `TEST_DATABASE_URL` to the project's local PostgreSQL database and run:

```sh
make check-api-db
```

Tests create/drop random isolated schemas and use no paid service. Coverage includes
the exact 32/512 boundaries, concurrent final-slot reservations, unresolved-work
exclusion, repeated dispatch/finish/cancel, cancellation while awaiting a lock,
database UTC dates, original-day refunds, nullable usage and reconnecting all
application connections to persisted state.
The regular Go test run skips PostgreSQL tests when TEST_DATABASE_URL is absent.
Database outage/restart fault injection and ambiguous commit recovery are not
certified by these tests; reconnecting pools demonstrates persisted state without
stopping PostgreSQL itself.
