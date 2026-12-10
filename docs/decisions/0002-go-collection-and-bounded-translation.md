# 0002 — Go collection with optional bounded translation

- Status: Accepted for Go RSS/Atom collection; AI proposals remain open
- Date: 2026-12-09

## Context and constraints

Bryan asked about Go versus a DeepSeek agent and mentioned existing API credit.
Optional translation is required; provider, timing, and permitted input remain
open. Credit does not authorize paid calls or autonomous collection.

## Options

1. Go collection plus bounded AI translation: repeatable collection, independent
   translation retries and spending controls.
2. Autonomous AI discovery/collection: flexible, with more variable cost,
   execution, provenance, and permission evaluation.
3. Go collection first without AI: simplest verification path; original-language
   reading works while translation is developed later.

Collection-time translation favors immediate availability. On-demand translation
avoids spending on unread content but adds first-read latency.

## Decision

Bryan accepted Go with RSS/Atom for collection on 2026-12-09. This is an accepted
direction. A bounded InfoQ command, persistence and read API are now implemented
locally; no refresh schedule is enabled. Technical validation is implemented,
while evidence checking, automatic publication and frontend integration are pending. His subsequent question reopens the tradeoff for complementary
DeepSeek discovery; it does not authorize paid calls or replace RSS/Atom.

On 2026-12-10 Bryan accepted RSS/Atom polling every 15 minutes and DeepSeek
analysis rounds every hour. Neither schedule is implemented or enabled yet.
Provider execution still requires separate spend approval and persistent controls;
see ADR 0008 for the proposed limits.

Recommend a manual Go collection command, then scheduling the same behavior.
Prioritize permitted RSS/Atom and official APIs. Evaluate HTML extraction per
source. Bound timeouts/retries and record failures. Use source-scoped identifiers
and carefully defined URL rules for idempotent persistence.

### Proposed AI enrichment — not accepted

Recommend on-demand translation reused by source-content version and target
language. Evaluate DeepSeek for this bounded task without tools or agent access.
Keep originals available. Title/excerpt versus full-text translation requires
separate content-permission evaluation.

Before enabling: agree on input scope, languages, provider/model, quality checks,
input/output bounds, daily budget, anonymous-request limits, and concurrency/retry
limits. Keep keys server-side. Record provider/model, source version, and time;
label machine translation.

### Verified DeepSeek discovery alternative

The earlier conversation overstated the need to build web tools ourselves.
Current [Web Tools](https://api-docs.deepseek.com/guides/web_tools/) support
server-executed search and URL reading with `deepseek-flash` (V4.1 Flash).
The provider recommends [Search & Fetch](https://api-docs.deepseek.com/guides/search/)
for programmatic agent/retrieval workflows; conversational web tools are another
integration option. The same documentation notes that tool execution is selected
by the model, not guaranteed by every prompt.

As reviewed on 2026-12-09, [pricing](https://api-docs.deepseek.com/quick_start/pricing/)
says integrated server search/fetch calls have no separate tool charge from
2026-11-18; returned context still consumes billable model tokens. Standalone
Search and Fetch APIs are each USD 0.75 per 1,000 successful requests. This is not
an estimate of our operating costs; no paid benchmark was performed.

A hybrid is proposed: Go polls known approved feeds; bounded DeepSeek searches
suggest additional URLs/sources for validation. Model output does not authorize
publication, content reuse, source approval, or database writes. Search ranking
is useful for discovery but is not an exhaustive publication stream. Decide the
integration route, output schema, validation, and spend limits with Bryan before
implementing. No AI provider/model has been adopted by the project.

## Consequences

Collection works independently of AI. Translation costs/quality can be evaluated
separately. Credit can support an approved experiment but does not replace limits.

## Revisit when

Bryan accepts/changes this proposal, sources lack structured data, or measured
demand justifies a different translation strategy.
