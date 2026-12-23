# 0055 — One trusted outlet confirms a story

- Status: Accepted and implemented.
- Date: 2026-12-22
- Supersedes: the "two independent outlets" rule of ADR 0036 and ADR 0039.

## Context and constraints

Production verification published no news: 0 of 238 stories. Of the first 26
checks, 20 ended in `retrieval_failure`.

A diagnostic on the VPS ran the two production search queries for 20 unchecked
stories, with 12 completed before the run's 32-call limit:
- 3 found an official page in the registry (Cloudflare, Apple, Amazon);
- 2 found one trusted outlet (AP News);
- none found two independent outlets;
- 7 found nothing in the registry.

Several AP News results were dropped because their URLs carried share markers
(`status`, `link_source`, `taid`) or a Cloudflare challenge token, which
canonicalization treated as content-selecting queries. Search also surfaced
admissible pages missing from the registry: BBC (`bbc.co.uk`), Eurostar's
press room and Cloudflare's changelog.

## Options

| Option | Tradeoff |
| --- | --- |
| Publish unconfirmed stories with a label | News appears at once, but it drops the "publish only what is confirmed" rule. |
| Accept one trusted outlet, fix URLs and widen the registry | Keeps confirmation; more stories pass, at an unmeasured rate. |
| Keep the rule | Almost nothing is published. |

## Decision

Bryan chose the second option on 2026-12-22, after the diagnostic. He may
revisit a labelled fallback with measured numbers.

1. **One outlet.** `broad-tech-evidence-v2` (migration 027) lets one trusted
   outlet other than the story's own publisher support:
   - a subject fact;
   - a general fact;
   - a security incident (still gated on a security term).

   Attributed statements still need the party's own source, research still
   needs a research venue, and pages outside the registry never count.
   Identical syndicated text counts as one report.
2. **Share markers.** Share markers and Cloudflare challenge tokens are dropped
   from candidate URLs like other tracking parameters. Content-selecting
   queries are still refused.
3. **Registry v6.** `trusted-evidence-v6` adds `bbc.co.uk/news/` (outlet),
   `press.eurostar.com`
   and `developers.cloudflare.com/changelog/` (primary).
4. **Cadence.** Checking takes 6 stories per 15-minute round instead of 3.
   Six checks of up to five calls fit the 32-call run allowance. Each check
   fetches at most six candidate pages; failed or unusable pages count toward
   that bound.

## Consequences

- More news should be published. This is a hypothesis: in the diagnostic, 5 of
  12 stories had at least one admissible search hit, but hits were never
  assessed, so they do not show how many stories a check would confirm.
  Opinion pieces and exclusives still cannot be confirmed.
- A single outlet's error can be published. The source and original link stay
  visible, and corrections withdraw the story as before.
- Rounds check twice as many stories, so the backlog drains faster and the
  variable provider cost per round can double. Per-run, daily and monthly
  dollar limits (ADR 0008) still bound it.

## Revisit when

- A week of production checks gives the real pass rate.
- Readers report wrong stories confirmed by a single outlet.
- Bryan decides on labelled publication of unconfirmed stories. He did on
  2026-12-23: [ADR 0057](0057-source-attributed-news.md).
