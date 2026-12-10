# 0002 — Go collection with optional bounded translation

- Status: Proposed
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

This is a recommendation awaiting agreement, not an implemented collector.

Recommend a manual Go collection command, then scheduling the same behavior.
Prioritize permitted RSS/Atom and official APIs. Evaluate HTML extraction per
source. Bound timeouts/retries and record failures. Use source-scoped identifiers
and carefully defined URL rules for idempotent persistence.

Recommend on-demand translation reused by source-content version and target
language. Evaluate DeepSeek for this bounded task without tools or agent access.
Keep originals available. Title/excerpt versus full-text translation requires
separate content-permission evaluation.

Before enabling: agree on input scope, languages, provider/model, quality checks,
input/output bounds, daily budget, anonymous-request limits, and concurrency/retry
limits. Keep keys server-side. Record provider/model, source version, and time;
label machine translation.

Reference: [DeepSeek Chat Completions](https://api-docs.deepseek.com/api/create-chat-completion/).
Verify current pricing/capabilities when implementing; no model is selected.

## Consequences

Collection works independently of AI. Translation costs/quality can be evaluated
separately. Credit can support an approved experiment but does not replace limits.

## Revisit when

Bryan accepts/changes this proposal, sources lack structured data, or measured
demand justifies a different translation strategy.
