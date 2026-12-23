# 0057 — Unconfirmed news credited to its trusted outlet

- Status: Accepted and implemented.
- Date: 2026-12-23
- Amends: [ADR 0055](0055-one-outlet-confirmation.md), which still publishes
  stories another trusted outlet confirms.

## Context and constraints

After ADR 0055, production published 2 of the first 38 checked news stories.
Of the others:
- 25 found no page in the trusted registry repeating the story;
- 6 were outside technology;
- 2 were contradicted;
- 2 had insufficient evidence;
- 1 had a provider failure.

The collected sources are themselves established outlets, and 11 of the 13 RSS
sources are already `trusted_outlet` (or `security_authority`) entries in the
registry. Exclusives, analysis and niche Brazilian stories are rarely repeated
elsewhere, so the confirmation rule withheld most of them.

212 stories were still unchecked, at 6 checks per 15-minute round.

## Options

| Option | Tradeoff |
| --- | --- |
| Publish unconfirmed stories from trusted outlets with a label | Most news appears; readers see which stories other sources confirmed. Drops "only publish what another source confirmed". |
| Widen the registry further | Keeps the rule; slow and uncertain gain, exclusives still withheld. |
| Keep the rule and measure longer | Almost no news appears. |

## Decision

Bryan chose the first option on 2026-12-23.

1. **Who qualifies.** A story whose own URL the registry classifies as a
   trusted outlet or security authority. Today SecurityWeek and The New Stack
   do not qualify and keep the confirmation rule.
2. **When.** The check ran the extraction, which kept the story in technology,
   and then ended without confirmation: no usable evidence
   (`retrieval_failure`) or evidence that did not support it
   (`insufficient_evidence`). The story is published as collected with reason
   `source_attributed`.
3. **What still withholds.** Contradicting evidence, stories outside
   technology, provider and budget failures (retried as before) and outlets
   outside the registry.
4. **History.** The check result is kept as recorded. Publication is a separate
   event keyed `attributed:<attempt>`, and translation is queued as for any
   publication. It requires the attempt Apply last applied, no newer check
   started since and the publication barrier. Only an empty search counts as
   no evidence; operational retrieval or assessment failures are retried.
5. **Recovery.** If a failure interrupts publication after the result was
   applied, each round's recovery pass (at most 20 stories, no provider calls)
   completes `insufficient_evidence` attributions, as does replaying the same
   attempt. Stories that cannot qualify are filtered out before the bound, so
   they never block others. The source must still be admitted, and a replay
   also respects the current article rights. Only checks under the current
   extraction contract
   (with the technology flag) and policy qualify; older results stay withheld.
   A `retrieval_failure` result is retried by the next round.
6. **Labels.** The API returns `confirmation`: `confirmed` for news published
   through verification, `reported` for `source_attributed`, and nothing for
   primary-source papers and advisories. The feed and reader say "Confirmada
   por outras fontes" or "Reportada por {outlet}". The landing copy no longer
   says unconfirmed news is never published.
7. **Cadence.** Checking runs every 5 minutes instead of 15, still at most 6
   stories per round, to check the backlog within hours. Each round stays
   within 32 calls, and the daily call and dollar limits (ADR 0056) still
   apply.

## Consequences

- Most technology stories from trusted outlets appear, credited to the
  outlet, with their original link.
- An outlet's error is published unless a trusted source contradicts it; the
  label tells readers no other source confirmed it. Corrections still withdraw
  stories as before.
- Stories withheld before this decision with `insufficient_evidence` under
  the current contracts are published by the recovery pass when their outlet
  qualifies. Stories that
  failed retrieval are retried and can now be published.
- Checking can use about three times more provider calls per hour while a
  backlog exists. This is an estimate; daily limits bound it.

## Revisit when

- Readers report wrong stories published as reported by one outlet.
- A source's quality drops; removing it from the registry stops attribution.
- The daily dollar limit is reached regularly.
