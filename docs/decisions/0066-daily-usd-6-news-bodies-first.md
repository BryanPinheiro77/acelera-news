# 0066 — USD 6 per day and news bodies before papers

- Status: Accepted and implemented.
- Date: 2026-12-24
- Amends: the daily dollar limit of [ADR 0061](0061-daily-limit-4000.md) and the body order of [ADR 0064](0064-paper-and-advisory-explanations.md).

## Context and constraints

On 2026-12-24 article bodies reached their yield point (60% of USD 3, USD
1.80) at 10:10 UTC. That day 200 papers and 86 stories received bodies; the
body queue took the newest items first, and the daily arXiv batch is newer
than most stories, so papers spent most of the share. Stories collected later
had no AI-written text in any language until the next UTC day: 101 published
stories were waiting. Title and summary translation has its own rounds and
was not stopped by the body yield. A story body costs about USD 0.006 for the three
languages. December had used about USD 4.00 of the USD 30 monthly limit.

Bryan wants recent stories to carry text and translations on the day he
starts promoting the site.

## Options

| Option | Tradeoff |
| --- | --- |
| Keep the limits; wait for 00:00 UTC | No extra spending; recent stories stay without text for hours. |
| Raise the daily limit only | Stories advance today; papers can still take the larger share first. |
| Raise to USD 6 and order stories before papers | Stories get the share first; papers use what remains. Daily spending can reach USD 6. |

## Decision

Bryan chose on 2026-12-24 to raise the daily limit to USD 6
(`providerbudget.DayUSDNanos`) and to order the body queue with stories and
advisories first, then papers, each newest first
(`articlebody.Store.Candidates`). Bodies yield at 60%, now USD 3.60. The
4,000 calls per day, USD 0.25 per run, USD 30 per calendar month, one
unresolved call at a time and the price review expiry are unchanged.

## Consequences

- The monthly USD 30 limit stays the ceiling. With about USD 4 used, roughly
  four full USD 6 days would reach it; daily spending above the earlier
  USD 1.75–1.89 is not yet measured, so December coverage is not guaranteed.
- The 2,400-call body yield can still stop bodies before USD 3.60.
- Priority is strict: papers get bodies only when no story or advisory is
  waiting, with no guaranteed minimum. A periodic paper quota is the
  alternative if papers starve. The arXiv daily cap (150 papers) is unchanged.
- Dollar values remain ledger estimates, not provider invoices. Raising a
  limit does not extend the price review, which still expires around
  2027-01-21.

## Revisit when

- The monthly limit is reached before the month ends.
- Papers stop receiving bodies for several days in a row.
