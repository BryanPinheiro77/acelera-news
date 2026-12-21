# 0049 — AI-assessed importance for weekly highlights

- Status: Accepted ranking direction; implemented locally, independent review pending
- Date: 2026-12-21
- Tracking: [#117](https://github.com/BryanPinheiro77/acelera-news/issues/117)

## Context and constraints

Bryan requested a weekly newsletter and explicitly rejected selecting only the
five most recent stories. The first independent increment selects up to five
important published stories from the weekly window. It does not implement
subscriptions, email delivery or a live schedule. Those choices remain pending,
including Monday versus Friday. No first deployment has occurred.

## Options

1. Recency ordering: inexpensive but fails the requested importance selection.
2. Fixed text/topic weights: transparent but weak at understanding consequence.
3. AI assessment against an explicit rubric, with deterministic Go policy:
   understands context better in principle, but needs quality evaluation, budget
   controls and protection against untrusted model/source text.

## Decision

Bryan selected option 3, implemented and tested offline without paid calls.
The initial versioned rubric implements that direction as follows:

- Grade impact, supported reach and practical consequence from 0 to 4 with fixed
  anchors. Go computes `5*impact + 3*reach + 2*consequence` (maximum 40).
- Require impact at least 2 and total at least 20; never fill weak slots merely
  to reach five. These weights/thresholds are initial implementation policy,
  not empirically calibrated or separately measured reader preferences.
- Importance precedes variety and time. Only equal totals use new-topic variety,
  then descending first-site-publication instant and stable article ID.
- Evaluate every candidate, including low scores. Failure, missing assessments,
  stale inputs or overflow stop the selection; no fallback to newest.
- Retain the full original displayed title/summary, never hidden original text
  excluded by a partial publication or a full paper. The model must quote the
  supplied text and return bounded integers/reasons; Go checks exact identities,
  all fields, unique IDs, quote presence and current eligibility.
- Ask for conservative, edition-local subject/action/object event proposals.
  Go retains one representative for each equal normalized event key and also
  removes identical displayed text. URLs alone are not event identity: distinct
  CVEs share the CISA KEV catalog URL. Unknown event identity is excluded.
  This does not implement catalog-wide related coverage (#12), hide feed cards
  or certify that a semantic event assignment is correct.
- Every batch binds cutoff, version/hash, text, source, dates, URL and topics.
  Corrections cannot reuse prior scores. Recheck the pool after ranking and
  require a future delivery boundary to recheck again before any actual send.

## Consequences

An older consequential story can outrank today's routine update. The empty or
short edition is explicit. Source dates remain original; first site publication
defines the edition window, additionally excluding known source dates outside it.
Re-publication or language correction does not refresh an old story's eligibility.

Model judgments are estimates, not measured truth or a guarantee of the week's
objectively best stories. Exact quotes cannot prove significance or correct event
grouping. Across eight-item batches, score consistency and canonical event names
need a real labeled evaluation before activation; synthetic tests only check
contracts, deterministic policy and failure behavior.

There are at most 128 weekly candidates and 16 eight-item assessment batches. An
overflow refuses the whole window rather than silently ranking only a recent
subset. Inputs exceeding existing provider bounds are refused without truncation.
The dormant DeepSeek adapter uses the existing shared `assess` ledger operation,
with the separate `newsletter-rank-v1` prompt identifying editorial assessment.
All public constructors keep its new private ranking gate disabled, including
the existing enabled verification constructor. No worker composes this method.
Future runtime activation, persistence/restart behavior, invocation reservation,
model qualification and pricing need their own concrete approval. No email or
new provider budget is introduced here.

## Revisit when

A labeled multilingual weekly pool supports evaluation of ranking quality,
cross-batch consistency, event precision/recall and thresholds. Measure production
volume/resources before raising bounds. Subscription consent, verification,
unsubscribe, edition storage, duplicate/uncertain sends, Portuguese email content,
provider selection and actual scheduling remain follow-ups under #117/#18.
