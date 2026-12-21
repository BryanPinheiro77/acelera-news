# 0050 — Weekly newsletter consent and delivery

- Status: Accepted contract; offline implementation reviewed at ee5e89b, live activation disabled
- Date: 2026-12-21
- Tracking: [#117](https://github.com/BryanPinheiro77/acelera-news/issues/117), shared preferences [#18](https://github.com/BryanPinheiro77/acelera-news/issues/18)

## Context and constraints

The ranking increment was merged in PR #120. Bryan accepted continuing the
newsletter without requiring an account, with explicit consent, email
confirmation, an unsubscribe link in every edition, Resend as transport, and
Monday 09:00 America/Sao_Paulo. This supplements ADR 0049; its original pending
weekday/provider statements describe the earlier increment.

Implementation and verification must remain simulated. No paid assessment,
real email, deployed database mutation, automatic timer or deployment is
authorized. An uncertain remote outcome must stay pending reconciliation,
without an automatic resend.

## Options

1. Send directly from an HTTP request: small, but loses restart/consent history
   and can duplicate editions after an uncertain response.
2. Retry an outbox automatically: eventual progress, but unsafe if the provider
   accepted a request and the local completion was lost.
3. Durable edition and single-attempt reservations: some uncertain attempts may
   never arrive, but restart and reconciliation cannot automatically duplicate
   them. This follows the uncertainty contract Bryan accepted.

## Decision

Go owns consent, retention, selection freshness, delivery identity and budgets.
Next.js presents the form and fixed-path proxy only. Use the existing ranking
and read-only Portuguese title/summary lookup; no separate translation generation
or model execution is added. Freeze one common edition per Monday cutoff. A
missing Portuguese translation holds the entire edition; never silently replace
it with English or a lower-scored story. Recheck all ranking inputs and rendered
content immediately before dispatch, plus current subscription generation.

Preserve reservations by edition and a server-keyed recipient HMAC. HMAC keys
are pseudonymous personal data, not anonymous records. Store only token hashes;
raw confirmation and cancellation credentials exist in transient messages and
mounted browser memory. Email links use fragments, not query parameters. GET
never consumes them: the recipient must confirm an explicit POST action.

Bryan accepted these local retention rules:

- Delete unconfirmed subscriptions after seven days; confirmation links last
  at most 24 hours and cannot outlive that retention deadline.
- On unsubscribe, erase the mailbox and confirmation credential in the same
  transaction. A stale link cannot cancel a subsequent consent generation.
- Delete technical delivery records, including recipient HMACs and cancellation
  hashes, after 90 days. Cancellation links therefore expire after 90 days;
  the interface directs an expired link to a recent edition or privacy contact.
- Keep confirmed addresses only while the subscription remains active. Remove
  canceled subscription tombstones after 90 days as well.

The initial offline capacity is 100 non-canceled subscriptions, 100 attempts per
UTC day shared by confirmations/editions, and 100 recipient attempts per pass.
Confirmation requests are limited to one per address per 15 minutes and three
per rolling day, plus a process-wide public-action limit. These are conservative
application caps, not a claim about a free provider plan or production capacity.
Changing them requires reviewing the matching SQL bounds and deployment volume.

## Consequences

The provider's idempotency key is a secondary guard, not the local delivery
identity: Resend currently retains keys for only 24 hours. A committed `unknown`
reservation is never resent by another pass. A process can crash after reserving
but before calling the provider; this deliberate availability tradeoff also
leaves an uncertain record. Provider acceptance does not prove inbox delivery.
An operator may record separately established acceptance; that operation never
requeues mail. Rejection is terminal too.

No network call occurs inside a database transaction. Withdrawal or cancellation
already visible before the final checks prevents the send; a change racing the
actual external request cannot recall an in-flight message. The UI explains this
cancellation limit. Old editions cannot be replayed after dedup history expires.

The bounded retention command and scheduling pass are implemented but no timer
is started. Activation requires a deployed cleanup cadence that actually meets
the accepted deadlines, provider-side retention verification, sender-domain
setup, suppression/bounce handling and a concrete bounded sending approval.
This increment does not claim marketing deliverability, legal compliance,
production performance, model quality or enabled newsletter operation.

## Revisit when

Production volume justifies changing caps; real Resend/DNS qualification and
privacy terms have been examined; ranking quality and Portuguese generation
are qualified; or a concrete activation request authorizes a bounded experiment.
Account-based topic notifications remain separate consent under #18.
