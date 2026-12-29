# 0025 — Bounded translation job consumption

- Status: Accepted for PostgreSQL leases per job, oldest eligible work first, a shared dispatch transaction, and synthetic execution scope. Remaining processing policy is proposed.
- Date: 2026-12-13
- Tracking: [#44](https://github.com/BryanPinheiro77/acelera-news/issues/44)

## Context and constraints

[ADR 0016](0016-persistent-translation-job-planning.md) stores an immutable
PostgreSQL intent per exact translation key. The executor can run an explicit
request with a fake generator. It creates an attempt through the translation
repository and deliberately skips dispatch on a replay. The
[provider ledger](../PROVIDER-BUDGET.md) separately records reservation,
single-use dispatch and outcome. A job lease cannot replace either boundary.

This increment can exercise processing in PostgreSQL with synthetic intents and
fake generators. [#45](https://github.com/BryanPinheiro77/acelera-news/issues/45)
owns the durable publication trigger. Source rights, quality qualification,
production execution and spending keep their existing authorization gates.

## Options

1. **Short claims with durable leases.** Store mutable processing state separately
   from immutable intents. Claim one eligible row in a short transaction and
   require its ownership token on later mutations. This allows bounded recovery
   and competing-worker tests. It requires explicit coordination with the
   attempt and provider ledger.
2. **One global runner lock.** Serialize an entire run using a PostgreSQL advisory
   lock. This is simpler to claim from, but retains a dedicated connection while
   processing and still needs durable per-attempt recovery if the connection or
   worker dies while dispatch may be in flight.

## Recommendation for discussion

Bryan accepted a lease per job in PostgreSQL and synthetic-only execution for
the first implementation, with no automatic retry when dispatch may have
happened. Store processing state separately from the intent and attempt history.
Bryan accepted selecting the oldest eligible intent first. Use
`FOR UPDATE SKIP LOCKED` on article rows, ordered by enqueue time and translation
ID. Skip locked articles and candidates without current admission, so ordering
is best-effort among eligible rows. Use the
database clock for expiry and a new ownership token for every claim. Serialize
the first runner within its process and exercise competing claims in tests.
Keep database transactions short and perform generation outside them.

Start with an explicitly invoked, bounded pass that only tests wire up. Process
up to the caller's synthetic item limit and stop on exhaustion or cancellation.
The existing executor has a 30-second call deadline and bounded completion
cleanup. Select a lease with room for those operations during implementation.
Use one stable budget run ID per pass and one stable operation ID per execution
attempt if the provider ledger participates. Keep the ledger's shared limits
and single-use dispatch authoritative. Leave polling cadence and live worker
count to a separate activation decision informed by backlog and budget.

Recheck publication, exact revision and source rights before execution and when
applying output. A claimed key with a ready translation reuses that result. An
expired or replaced claim cannot prepare, dispatch or publish a result. The
ownership check and the state changes it protects must serialize with takeover.
For an adapter that records provider dispatch, its committed dispatch boundary
must also reject a stale owner. A check before a separate transaction would
leave a race. A commit error grants no permission to call a provider.

### Recovery

| Durable evidence | Handling |
| --- | --- |
| Expired claim before any execution attempt was created | Reclaim under a new owner after verifying the previous owner can no longer start. |
| Attempt exists and durable records prove dispatch never happened | Close the old attempt as unsent. Cancel a reservation only if the ledger still proves it is refundable. A new attempt requires a separate request. |
| Dispatch may have happened, or the history cannot establish whether it did | Preserve or reconcile the attempt and ledger using the original identities. Do not refund, replay the send or publish an uncommitted result. |
| Known failure or cancellation | Preserve the completion. Keep automatic generation retries disabled in the first increment ([ADR 0062](0062-translation-retry-policy.md) later retries budget denials and a bounded number of charged failures). |
| Attempt exists without an intent | Reuse an exact ready result where applicable. Leave other keys out of the queue and surface them through reconciliation rather than treating absence of an intent as proof of an unsent request. |

For admitted content, expose queued work only when an eligible intent and its
processing state support it. An active claim with an active attempt can show
work in progress. An intent alone or an interrupted attempt with no owner
cannot establish active execution. Keep GET read-only and show the admitted
original with an honest state in the feed. Define reader reasons against these
conditions before changing the response schema.

## Consequences

The queue survives process loss and preserves storage and provider history.
An expired lease revokes local ownership while already dispatched remote work
may continue. Recovery and provider dispatch need a shared serialization
boundary; lease expiry cannot prove that a remote call stopped or that it was
free. Leaving generation retries disabled makes failures visible and requires
a later policy for retryable cases.

Verify competing claims, stale tokens, completion fencing, cancellation,
withdrawal/correction, exact ready reuse, orphan attempts, and errors before and
after the dispatch boundary with isolated PostgreSQL and fake generators. Test
crashes and lost commit responses only where a fixture can inject them, and
report which scenarios ran.

## Offline implementation

Migration 013 adds the lease record. `ClaimUnstarted` claims an explicit key
after checking the stored intent, snapshot, permissions and attempt history in
the same transaction. It uses a one-minute database-clock deadline for this
synthetic increment. Only an expired claim with no attempt can be replaced.
`ExecuteClaimed` connects the explicit lease to the offline executor. Attempt
preparation and completion check the owner and database-clock expiry in the
insertion statements, after acquiring the translation row lock and under the
same article lock used for takeover. An unowned call cannot change a claimed key. A
same-request replay under the valid lease does not run generation again. A
different request cannot retry an existing failed attempt under that lease.
If expiry prevents completion, the attempt remains recorded and the claim
path refuses takeover.

`RecoverExpiredAttempt` reconciles one explicit request ID in isolated tests.
It acts only on the current incomplete attempt after the job lease expires.
An exact translation operation in the provider ledger's terminal `canceled`
state proves that dispatch never committed. Recovery appends a canceled result
to the existing attempt. An exact operation still in `reserved` waits for
normal provider cancellation or expiry. Provider recovery remains responsible
for releasing the original charge once; translation recovery does not write
budget records. Missing evidence and potentially dispatched history append
a failure with reason `uncertain_execution`.

Recovery holds the same article lock as completion and guarded dispatch.
A terminal canceled reservation cannot be dispatched; if a concurrent ledger
transaction cancels a still-reserved operation after it was read, the next
recovery call sees that proof. Existing results are immutable. A commit error
does not authorize a send, and repeating recovery by request ID is safe.
The reader uses its existing unavailable state for a canceled attempt and
failed state for an uncertain outcome. Neither outcome enters the automatic
queue again. Explicit new-attempt policy and runtime activation remain open.

`RunOfflinePass` is called only from tests and examines at most 32 candidates
per invocation. The database narrows the selection to published current keys
without attempts or active leases. The existing claim logic rechecks rights,
history and the key in the claim transaction. Execution starts after commit.
An execution error stops the pass without retrying it. A returned position
allows the next bounded pass to advance past denied rows. A fresh sweep from
the start can revisit work skipped because an article was locked. This bounds
candidate handling, not the number of rows PostgreSQL examines. No backlog
throughput or production query-cost claim has been measured.

## Reading projection

Migration 014 adds a shared read-only projection for feed and reader. With
current publication and translation rights, an intent without an attempt
appears as `queued`, including a claim still preparing. An incomplete current
attempt on a leased job appears as `pending` while the lease remains valid.
After expiry, it appears as `unavailable` until explicit recovery records
`failed`. Ready and terminal results retain their existing state, and
attempts outside the job queue retain their existing reading behavior.

The feed continues to show the admitted original in each non-ready state.
The reader offers the original separately and can recheck queued work with
a read-only request. Ship the web parsers that accept `queued` before the
Go API emits it. Admission and exact snapshot checks remain mandatory.
No polling, queue scheduling or provider activation is introduced here.

## Dispatch authorization

Bryan accepted one PostgreSQL transaction to authorize a leased provider send.
The alternative, a separate dispatch outbox, adds a durable handoff and useful
independent processing, while its sender would still need an atomic ownership
and budget check.

The leased executor derives the budget operation ID from the stable translation
request ID. It acquires the budget gate and reservation lock before article,
source, translation and lease locks. It checks the exact attempt key and
captured original, current publication and rights, current attempt identity,
absence of a terminal result, and current lease owner. The reserved-to-dispatched
write checks the locked lease's expiry against PostgreSQL time and preserves
the existing budget owner, reservation deadline, pricing and halt checks.

The explicit job executor binds authorization to its lease for both a single
job and the bounded queue pass. DeepSeek requires that authorization in its
claimed generation path before transport. A confirmed
commit permits one send, and HTTP runs outside the transaction. The operation
ID provides local replay protection only. A refusal or unconfirmed commit does
not permit transport or an immediate refund. A committed dispatch is potentially
sent even when the process stops before HTTP; a reserved operation remains
eligible only for the ledger's existing pre-dispatch recovery policy.

Synthetic coverage includes ownership and identity mismatch, lease expiry
during a lock wait, corrected or withdrawn content, revoked rights, completed
attempts, a halted budget, competing dispatches, and a transaction rollback
caused by a deferred database error. This last case exercises a refused commit;
it does not simulate a lost confirmation after a successful commit. Tests use
isolated PostgreSQL and fake generation or local transport. The provider stays
disabled in runtime construction.

## Revisit when

Measured queue delay, failed-job volume, contention or available provider
budget justify different ordering, batch sizes, retries or concurrency.
