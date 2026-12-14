# 0029 — Bounded collection scheduling and source health

- Status: Proposed. Existing collection cadence remains accepted.
- Date: 2026-12-13
- Tracking: [#9](https://github.com/BryanPinheiro77/acelera-news/issues/9)

## Context and constraints

Go already has an explicit RSS/Atom collection command with a bounded HTTPS
request, feed parser, and idempotent PostgreSQL candidate storage. The collection
advisory lock serializes persistence by source; it does not protect the earlier
HTTP fetch. There is no scheduled runtime caller, per-source scheduling
state, or conditional-request path. The existing collection run history and
[diagnostics](../PIPELINE-OBSERVABILITY.md) help explain outcomes but do not
authorize the next request.

[ADR 0008](0008-persistent-provider-limits.md) accepts general RSS/Atom collection
every 15 minutes and a separate hourly DeepSeek analysis round. A stricter source
policy takes precedence. The first increment tests collection with synthetic
sources and PostgreSQL only. DeepSeek activation, translation scheduling,
hosting and admission of additional sources remain separate.

## Options

1. **Explicit Go pass with PostgreSQL reservations.** Maintain a due time and
   short reservation per admitted source. An explicit pass considers a bounded
   set of due sources and coordinates independent processes. This adds durable
   state and requires a guarded completion write, but uses the existing stack.
2. **A process-local timer or external cron alone.** This is straightforward
   when there is one dependable scheduler, but its own timer cannot resolve
   overlap across processes, restart, or an unrecorded outcome. An external
   scheduler could invoke the same Go pass after hosting is selected.
3. **A separate queue service.** A queue can manage delivery and retries,
   but source-specific ownership, feed state and guarded database persistence
   still need coordination. This introduces an extra service for the current
   small source catalog.

## Proposed first increment

Use option 1. Drive one explicit pass in tests. Consider only registered and
currently admitted source identities with their configured feed URL. Bound each
pass and process its selected sources sequentially. The regular due interval
uses the existing 15-minute cadence or a stricter per-source interval.

### Reservation and persistence

Store the next due timestamp, reservation owner and expiry separately from
the collected article history. Use the PostgreSQL clock for scheduling
authority and reserve a due source in a short transaction before requesting
its feed. A repeated tick or competing process cannot acquire a currently
owned source. Choose a lease longer than the bounded fetch and completion
budget, with time for cleanup. The existing fetch limit is 20 seconds.
The HTTP operation uses its own deadline and stays outside the transaction.

Check owner, source identity and expiry again when recording the outcome. Take
the schedule-row lock before the existing source-specific collection lock.
A successful response must commit its candidate writes, run result and new
schedule state together. Check lease validity with the database clock at the
final state write, after any storage lock waits. If the transaction fails or the
lease expires, candidate writes roll back and the prior success timestamp and
validators stay intact. If a reservation expires without a recorded outcome,
a later pass records the interruption once. It applies the failure delay
before a fresh owner can fetch again. A committed
outcome stays authoritative even if the original process did not receive the
commit confirmation.

A lease prevents simultaneous admitted ownership and fences late writes.
It cannot guarantee that an old HTTP request stopped at the remote server after
process loss or a pause past expiry. Avoid claiming exactly-once HTTP. Before
any runtime activation, scheduled and manual requests for the same source
must share the reservation boundary. Existing manual collection stays separate
while the new pass is exercised only in isolated tests.

### Failures and source health

Make at most one HTTP attempt for a source in each pass. Schedule a transient
failure for a later eligible pass, using the regular 15-minute interval for
the first retry and increasing to 30 and 60 minutes on consecutive failures.
The source-specific minimum and any valid later server retry date take
precedence. A success resets backoff. An unsupported redirect or invalid feed is a
controlled failure and waits for the next scheduled check. Source denial blocks
dispatch until admission returns. Repeated ticks do not replay every missed
interval.

Record last attempt, last successful check, last changed response, next due
time and a bounded failure reason. A conditional `304` is a successful check
with zero candidate writes; it advances check freshness, not the last changed
response. Track changes and refusals without recording response bodies,
untrusted headers in diagnostics, or raw errors. Source health should report
observed timestamps and outcomes. Service-level freshness targets can be agreed
after a real operating baseline exists.

### Conditional requests

Retain bounded HTTP validators for the exact admitted configured feed URL
after successful persistence. Send them only on later requests for that same
URL, using ETag and Last-Modified when supplied. A successful direct response
replaces old validators; a valid conditional `304` may refresh applicable
validators. Keep prior validators on HTTP, parse or persistence failures.
A changed feed URL starts without validators. Preserve current redirect and
HTTPS checks, dropping conditional headers on redirects and avoiding validator
reuse from redirected responses in this increment. An unsolicited `304` is
not proof that an earlier snapshot was stored.

## Consequences and verification

Test two competing passes, repeated ticks, timeout and shutdown, expiry
followed by takeover, stale-owner writes, conditional refresh, invalid
validators and source-specific backoff. Use synthetic HTTPS responses or
transport fakes and isolated PostgreSQL. Demonstrate rollback of both
candidate writes and schedule state, repeated recovery from durable rows,
and what happens when the old owner finishes after takeover. Distinguish
a refused commit from a lost confirmation after a successful commit.

The first pass keeps generation, live source scheduling and provider calls
disabled. It does not apply arXiv or CVE-specific scheduling policies or start
the accepted hourly analysis round. Those producers can adopt the shared
coordination once their rules and activation are approved.

## Revisit when

Revisit queue size, ownership duration and retry policy when measurements
show source backlogs, rate limiting or terminations. Choose a runtime trigger
after hosting and operational ownership are agreed.
