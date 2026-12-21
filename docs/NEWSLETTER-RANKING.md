# Weekly newsletter ranking — issue #117

This describes the ranking increment merged in PR #120, not an enabled newsletter.
It added no subscription, email transport, live model call, automatic schedule or deployment.
[ADR 0049](decisions/0049-newsletter-weekly-ranking.md) records the accepted AI
direction and initial versioned rubric. The subsequent accepted Monday/Resend
delivery contract and offline continuation are in [NEWSLETTER-DELIVERY.md](NEWSLETTER-DELIVERY.md)
and [ADR 0050](decisions/0050-newsletter-consent-and-delivery.md).

## What ranks

Use an explicit frozen cutoff and the half-open UTC interval `[cutoff-7d,cutoff)`.
Candidates must currently be published/passed news or security advisories, with
matching discovery version/hash and current Go source-reading permission.
Papers, withheld/withdrawn items, revoked sources, blank summaries and stale
classifications stay out. The displayed summary is used, including any verified partial reduction;
unused source text and full abstracts are never sent for ranking.

First public appearance is the earliest publication transition from a non-public
state in immutable publication history. An unknown source date remains unknown;
if supplied, it must also be inside the interval. An old backfilled story with a
known old date is excluded. A correction/republication cannot make an earlier
first appearance new again. Rows lacking historical publication provenance are
excluded rather than substituting collection time. This deliberately conservative
window can omit a newly published correction to an earlier story.

One bounded database query loads the whole eligible pool in stable ID order.
At most 128 raw candidates are inspected; 129 causes an error with no partial
selection, including when code admission would discard some rows. This bounds
work while avoiding a hidden newest-first preselection. The query and each fresh
eligibility read have a five-second context; PrepareRanking has a three-minute
outer deadline. No production throughput/latency guarantee is claimed.

## How importance works

The frozen prompt `newsletter-rank-v1` grades each original title/summary:

| Criterion | Range | Weight | Meaning |
| --- | --- | --- | --- |
| Impact | 0–4 | 5 | Substance of the change, from routine/minor to exceptional consequences supported by the text |
| Reach | 0–4 | 3 | Stated audience breadth; brand recognition is not evidence of reach |
| Practical consequence | 0–4 | 2 | Concrete implications for technical/product decisions, including supported urgent action |

Go requires impact >=2 and total >=20/40, then selects at most five. This score
is a versioned editorial heuristic, not a probability, popularity metric or fact
check. Do not call five newest stories the five best. Empty/short results are
valid; low scores are not replaced by unassessed stories. Topic novelty only
breaks equal-score ties, then recency, then article ID. It cannot displace a
higher-score story simply to fill a topic quota.

The provider gets batches of at most eight, with the same anchored rubric in
every batch; all candidates must be assessed exactly once. It may propose a
specific event with subject/action/object and a supporting quote. Equal
normalized event keys occupy only one slot. Identical normalized title+summary
also occupies only one slot. A shared URL alone never proves duplication: distinct
CISA KEV CVEs use the same catalog URL and may both appear. If event identity is uncertain,
the model must use null and that candidate is excluded. Release version/phase,
planned versus actual changes, and corrections remain distinct in the prompt.
There is no transitive grouping, topic-only grouping or change to public cards.

Cross-batch canonicalization and semantic accuracy remain model limitations:
different keys for the same event can evade grouping; equal wrong keys can
exclude separate stories. Quote presence validates provenance of the quoted
characters, not the judgment or grouping. Actual quality must be measured on a
fresh labeled multilingual pool before this method is enabled for delivery.

## Failure and freshness boundaries

Input IDs bind the exact batch, contract, cutoff and every candidate field,
including displayed text, source language, dates and version/hash. The decoder
rejects missing/duplicate/unknown/case-aliased fields, duplicate/extra/missing
article IDs, non-integer/out-of-range notes, invented quotes, malformed UTF-8 or
unpaired UTF-16 escapes, trailing JSON and oversized bodies. Valid surrogate
pairs, literal replacement characters and escaped-backslash text remain valid.

One rejected batch invalidates the whole ranking. No retry, freshness fallback
or unsafely reused earlier result is automatic. PrepareRanking re-reads the
entire pool after evaluation; any input/eligibility change fails with ErrStale.
Revalidate checks the pool fingerprint, highlight source text and basic score/
dedup invariants again. It rechecks freshness, not model provenance or quality.
A future sender must call it immediately before delivery and still coordinate
the time-of-check/send race; a preview is not a frozen delivery authorization.

Rankings and assessed reasons are returned to the caller, not persisted in this
increment. The future edition/attempt lifecycle must address durable reuse,
uncertain dispatch, restart and recipient idempotence before a worker is enabled.
The dormant adapter uses the existing assess attempt/dollar ledger and transport
bounds, tools disabled, separate system/data messages and a pinned requested
model. Its private ranking gate is false in every public constructor, including
NewProduction. Tests alone enable it against local TLS. Existing verification
and translation authority cannot silently activate editorial ranking.

## Offline operator preview

From `apps/api`, with an explicitly selected DATABASE_URL already configured:

```sh
# Print batches for the frozen window. Reads only; makes no model/email call.
go run ./cmd/newsletter-rank -cutoff 2026-12-21T12:00:00Z

# Validate an operator-supplied local JSON array of response objects, one per
# printed batch in the same order, then compute and revalidate the highlights.
go run ./cmd/newsletter-rank -cutoff 2026-12-21T12:00:00Z \
  -responses /tmp/newsletter-assessments.json
```

Artifacts can contain permitted article text and untrusted AI explanations.
Keep local evaluation captures outside Git, never include credentials, and do
not present a supplied artifact as an authenticated provider response. No file
is uploaded automatically. Output is JSON with the policy version, pool ID,
cutoff, evaluated count and highlights with scores/reasons and original links.
It does not generate new summaries, translate email content or send mail.

## Verification

Synthetic tests check importance over recency, threshold/no filler, equal-score
variety, stable ordering, duplicates/events, all-batch failure, identity changes,
strict JSON/Unicode, expired windows, exclusion/withdrawal and read-only behavior.
PostgreSQL tests create/drop random isolated schemas; never point them at a
production or unrelated database. `make check-api-db` includes the new package.
TLS tests cover private gating, data/instruction separation, ledger refusal,
bounded JSON transport, invalid model/output and absence of retries. None of
these tests establishes real model-quality, best-of-week relevance or production
performance. Independent review and hosted CI are separate required steps.
