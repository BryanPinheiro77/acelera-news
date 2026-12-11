# 0014 — Translation generation timing

- Status: Proposed; awaiting Bryan's choice
- Date: 2026-12-10

## Context and constraints

PR #37 merged read-only access to stored translations. No source translation
rights, generation trigger or translation provider has been adopted. Bryan asked
to implement generation and tests without API spending. A provider-neutral input/
response contract and authored synthetic baseline can proceed independently;
that does not select when or how real work starts.

The platform locale controls the default reading target and article overrides
remain separate. Source permissions, publication/version checks, persisted reuse
and the existing shared provider limits apply to any future trigger. InfoQ still
does not grant translation scope. GET reading must remain free of generation side
effects; the current 15 real candidates remain withheld.

## Options

1. Background after permitted publication. Prepare initial locale variants before
   most reads. This supports immediate reading but spends on some unread articles
   and requires target selection, prioritization and backlog control.
2. Explicit reader request. Create an idempotent generation request separately
   from GET; reuse ready variants. Saves work on unread targets, but adds first-read
   latency and guest abuse/concurrency/rate-limit decisions.
3. Hybrid. Prepare Portuguese first and generate other targets on explicit request.
   Favors a Portuguese audience and reduces some work, with asymmetric availability
   and two trigger paths to operate and test.

## Recommendation — not accepted yet

Recommend option 1 for availability in the chosen platform language, after admitted
publication rather than raw collection. Do not spend on withheld candidates.
Generation must fit the shared limits alongside evidence work; throughput and
whether every non-original locale is prepared still need an explicit bounded design.
No scheduler, provider, queue or target list is selected by this recommendation.

## Current independent increment

internal/translation defines exact input identity, a portable response schema and
strict local decoding with 12 synthetic reference cases. It has no prompt, provider,
database writes or trigger. This is an offline contract step, not operational
generation. See TRANSLATION-GENERATION.md for limits and required follow-ups.

## Consequences

A selected trigger will shape backlog, first-read latency, quota allocation and
abuse controls. It will not authorize paid calls, grant source rights, raise budgets
or let models change publication state. Translation quality and failure/uncertainty
recovery need their own tested policy before live activation.

## Revisit when

Bryan accepts a timing option, measured reader demand/cost changes the tradeoff,
or source rights and bounded provider evaluation make a live experiment possible.
