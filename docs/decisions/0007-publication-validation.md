# 0007 — Publication validation and evidence

- Status: Proposed; content-integrity requirement accepted
- Date: 2026-12-09

## Context and constraints

Bryan selected InfoQ RSS for the first implementation and requires source and
content validation before publication. Complementary DeepSeek discovery is a
future experiment, without authorization for paid calls. None is implemented.

Publisher reputation, content permissions, correct metadata and factual evidence
are different dimensions. A reputable publisher can make mistakes. Multiple
articles can repeat the same unsupported claim or syndicated report. A model's
confidence is not a factual verification result.

## Options

1. Automatically publish every item from approved feeds: simple and fresh, but
   does not satisfy article-level review expectations.
2. Automate provenance/metadata checks and queue candidates for editorial review:
   more work and publication delay, with explicit evidence and review history.
3. Use an AI verdict as the publication gate: convenient but not sufficient to
   establish truth, independence of corroboration, or content rights.

## Decision

Recommend option 2 for the first functioning increment. Bryan has not yet selected
the publication workflow. Discuss before implementing its state machine or UI.

Proposed flow: approved source -> collection -> deterministic checks -> review
queue -> editorial approval -> public feed. Unreviewed or blocked items stay out
of the public query. No administrative web panel is required for the first slice;
compare a manual backend command with a review interface before adding one.

Proposed checks:

- Source admission records the canonical publisher/domain, exact feed endpoint,
  editorial/ownership evidence, permitted content scope and review time. A valid
  TLS certificate or a working feed alone does not establish credibility.
- Validate original URLs and redirects against approved source rules, retain
  supplied identifiers, publication and collection times separately, and preserve
  attribution. Reject invalid URLs and content outside the approved scope.
- Treat feed HTML as untrusted data. Store/render only the agreed fields, with
  appropriate sanitization; external text cannot grant tools or publication rights.
- Suppress exact duplicates while retaining relationships between related reports.
  Missing dates/authors/languages remain unknown or explicitly inferred, never
  silently invented.
- Editorial review identifies central claims and linked evidence, distinguishing
  original reporting, vendor announcements, opinion and research submissions.
  Check primary documents where available. Additional coverage only corroborates
  when it is independent; two copies of one report are not two confirmations.
- Research review status requires evidence. arXiv presence, a DOI or publication
  in a feed does not establish peer review or the correctness of a research claim.
- Record the actual checks, evidence links, reviewer, timestamp and outcome.
  Do not display a universal "verified true" badge or an invented trust percentage.
  Define a correction/withdrawal path that preserves audit history and removes
  withdrawn items from normal reading queries.

AI may help propose sources, identify claims and locate evidence later. Suggestions
must be validated independently; the model does not approve its own output. A
translation is an interpretation of source content, not another corroborating source.

## Consequences

This provides traceability and reduces publication risk without promising that
every false statement can be detected. Editorial review requires a named owner
and acceptable delay. Scheduling and automated publication should follow observed
failure cases, not precede a working review process.

For InfoQ, scope the first reader experience to permitted metadata/summary and an
original link. Its [copyright statement](https://www.infoq.com/guidelines/) does not
allow complete reposting. Translation rights and precise excerpt scope remain
separate checks; a language selector does not authorize full-article republication.

## Revisit when

Bryan selects the initial review workflow, review throughput becomes measurable,
sources change their terms, corrections expose missing checks, or a bounded AI
experiment demonstrates useful discovery beyond the existing feeds.
