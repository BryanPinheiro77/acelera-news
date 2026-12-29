# 0061 — 4,000 provider calls and USD 3 per day

- Status: Accepted and implemented; daily dollar limit superseded by [ADR 0066](0066-daily-usd-6-news-bodies-first.md).
- Date: 2026-12-23
- Amends: the daily limits of [ADR 0056](0056-daily-attempt-limit.md) and [ADR 0037](0037-provider-terms-budget-and-cadence.md).

## Context and constraints

On 2026-12-23, the first day with the official lab feeds and a large
translation and checking backlog, production used 1,976 of 2,000 calls (about
USD 1.32 of USD 2). Translation took 1,034 calls and evidence search 843. AI
article bodies (ADR 0058) yield above 60% of the daily limits, so they stopped
early in the day after 43 calls (23 bodies for about 11 stories), and 31
checks were withheld for an exhausted budget.

Bryan expects the inflow to fall once the initial backlog is cleared, and
wants recent stories translated, checked and with bodies in the meantime.

## Options

| Option | Tradeoff |
| --- | --- |
| Wait for the backlog to drain | No extra spending; bodies stay scarce for days. |
| Reserve a fixed share for bodies | Same spending; translation and checking slow down. |
| Raise the daily limits | Queues and bodies advance now; daily spending can reach USD 3. |

## Decision

Bryan chose to raise the daily limits on 2026-12-23: 4,000 calls
(`providerbudget.PerDay`, migration 031 widens the stored check) and USD 3
(`DayUSDNanos`) per UTC day. Article bodies keep yielding at 60%, now 2,400
calls or USD 1.80. Everything else is unchanged: 32 calls and USD 0.25 per
run, USD 30 per calendar month, one unresolved call at a time, and the price
review expiry.

## Consequences

- At the observed rate (about USD 0.67 per 1,000 calls), a full day costs
  about USD 2.70. The monthly USD 30 limit then stops paid work after about
  11 such days; that ceiling is deliberately unchanged.
- Dollar values remain ledger estimates, not provider invoices.

## Revisit when

- Daily use stays well below 2,000 calls for a week: lower the limits back.
- The monthly limit is reached before the month ends.
