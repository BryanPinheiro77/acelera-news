# 0056 — 2,000 provider calls per day

- Status: Accepted and implemented; the daily count is now 4,000 ([ADR 0061](0061-daily-limit-4000.md)).
- Date: 2026-12-23
- Amends: the daily attempt limit of [ADR 0008](0008-persistent-provider-limits.md).

## Context and constraints

Translation and verification share one application-wide limit of provider
calls per UTC day. On 2026-12-22 production reached all 512 calls (283
translations; 229 extract, search and assess calls) while spending about
USD 0.36 of the USD 2 daily limit. Later translation rounds were denied and
446 translation jobs remained queued.

Since ADR 0055, verification checks six stories per 15-minute round, up to
about 120 calls an hour, so it alone could spend the old daily count and leave
translations idle.

Only one provider call is unresolved at a time (ADR 0008). Calls take about a
second, so that rule does not limit throughput; the daily count does.

## Options

| Option | Tradeoff |
| --- | --- |
| Raise the daily count to 2,000 | Queues drain; real daily spending rises, still under the dollar limits. |
| Reserve part of the 512 for translations | No extra spending; verification gets fewer calls. |
| Keep 512 | Translations advance only when verification leaves calls unused. |
| Allow parallel provider calls | Little gain, and it weakens uncertainty recovery. |

## Decision

Bryan chose 2,000 calls per UTC day on 2026-12-23. `providerbudget.PerDay`
enforces it, and migration 028 widens the stored day count's check. Everything else from ADR
0008 stays: 32 calls per run, one unresolved call at a time, and USD 0.25 per
run, USD 2 per day and USD 30 per month. Whichever limit is reached first
stops new calls.

## Consequences

- The translation queue may drain within a day; this is an estimate, not an
  operating guarantee. At about USD 0.0007 per translation, the 446 queued jobs
  are estimated at USD 0.31.
- Estimated daily spending can rise toward the USD 2 limit, which may become
  binding depending on the operation mix and reserved bounds. Estimates are
  not provider invoices.
- Existing day rows keep their counts; the new limit applies to new
  reservations at once.

## Revisit when

- The dollar limit is reached regularly before the queues drain.
- Translation or verification needs a guaranteed share of the day.
