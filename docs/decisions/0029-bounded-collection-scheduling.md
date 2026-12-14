# 0029 — Bounded collection scheduling and source health

- Status: Accepted and implemented for the explicit offline RSS/Atom pass. Runtime scheduling is disabled.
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

## Decision

Bryan accepted option 1 and the 15/30/60-minute backoff. Use one explicit
Go pass in tests. Consider only registered and currently admitted source
identities with their configured feed URL. Process at most 32 requested
sources per pass, sequentially. The regular due interval
uses the existing 15-minute cadence or a stricter per-source interval.

### Reservation and persistence

Store the next due timestamp, reservation owner and expiry separately from
the collected article history. Use the PostgreSQL clock for scheduling
authority and reserve a due source in a short transaction before requesting
its feed. A repeated tick or competing process cannot acquire a currently
owned source. Use a one-minute lease. The fetch retains its existing 20-second HTTP
limit and a conservative local deadline based on a monotonic sample before
the scheduling clock read, with five seconds reserved for persistence.
HTTP stays outside the database transaction.

Check owner, source identity and expiry again when recording the outcome. Take
the schedule-row lock before the existing source-specific collection lock.
A successful response must commit its candidate writes, run result and new
schedule state together. Check lease validity with the database clock at the
final state write, after any storage lock waits. If the transaction fails or the
lease expires, candidate writes roll back and the prior success timestamp and
validators stay intact. If a reservation expires without a recorded outcome,
a later pass records the interruption once. It applies the failure delay
before a fresh owner can fetch again. A committed outcome remains authoritative
if the caller did not receive the commit confirmation.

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

Record last attempt, last successful check, last candidate change, next due
time and a bounded failure reason. A conditional `304` is a successful check
with zero candidate writes; it advances check freshness, not the last changed
candidate-change timestamp. A candidate insert or revision advances that timestamp.
Track changes and refusals without recording response bodies,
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

Synthetic HTTPS and PostgreSQL checks cover competing passes, repeated ticks,
cancellation, recovery from expired durable ownership, stale-owner writes,
conditional refresh and source-specific backoff. They force a storage wait
past lease expiry and a deferred commit refusal to verify rollback of
candidate writes and schedule state. They do not simulate a lost confirmation
after a successful commit or restart a production worker.

The first pass keeps generation, live source scheduling and provider calls
disabled. It does not apply arXiv or CVE-specific scheduling policies or start
the accepted hourly analysis round. Those producers can adopt the shared
coordination once their rules and activation are approved.

## Revisit when

Revisit queue size, ownership duration and retry policy when measurements
show source backlogs, rate limiting or terminations. Choose a runtime trigger
after hosting and operational ownership are agreed.
