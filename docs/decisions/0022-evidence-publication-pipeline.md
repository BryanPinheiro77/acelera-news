# 0022 — Evidence checking and publication pipeline

- Status: Accepted for offline execution, initial release eligibility, qualification and recovery. Provider submission rights in step 1 superseded by [ADR 0035](0035-provider-submission-follows-display-rights.md). Initial eligibility scope and runtime retrieval superseded by [ADR 0036](0036-broad-tech-verification-policy.md).
- Date: 2026-12-13
- Tracking: [#51](https://github.com/BryanPinheiro77/acelera-news/issues/51)

## Context and constraints

Collected articles start withheld. The [claim and assessment contracts](../VERIFICATION-CONTRACT.md),
[evidence retrieval contract](0021-evidence-retrieval-provenance.md),
[immutable verification history](../VERIFICATION-HISTORY.md) and
[atomic publication transitions](../PUBLICATION-TRANSITIONS.md) have separate
offline coverage. Production publication is disabled. The current
`offline-primary-evidence-v1` policy checks structure and traceability for test
scenarios. It cannot establish that a statement follows from the quoted text.

Go owns eligibility, budgets and the write that changes visibility. The public
API reads only published, evidence-passed items. Automatic publication must keep
failed or inconclusive items out of public reads without creating a routine
editorial queue. The first integration uses synthetic content and fake/local
providers with PostgreSQL in isolated test schemas.

## Options

| Execution option | Tradeoff |
| --- | --- |
| Explicit Go invocation for one candidate in tests | Exercises existing contracts, persistence, failure handling and public visibility with minimal new orchestration. An interrupted run may require a fresh check. |
| Persistent job processing from the first integration | Adds explicit claim, lease and recovery semantics for restarts. Requires durable work state and additional concurrency tests before proving the basic flow. |

| Initial policy scope | Tradeoff |
| --- | --- |
| Claims directly supported by official release documentation | Gives the first production candidate policy a narrow set of supported statements. Other material remains withheld even when a broader policy could verify it. |
| Claims requiring independent corroboration | Can cover comparative claims and reporting beyond release documentation. Requires evidence rules for ownership, independence, applicability and unresolved disagreement. |

## Decision

Start with an explicit single-candidate Go invocation in tests. Reuse current
stores and contracts. Keep scheduler ownership in #9 and durable translation
intent linkage in #45. Introduce no runtime entry point through the API, collector
or environment switch in this increment.

Start policy design with claims about official releases that directly match an
admitted project, release, scope and status. One official primary document can
support what its project announced about its own release if it covers the exact
claim and its caveats. A planned release can support a schedule claim only.
Vendor benchmarks support attributed statements about the vendor's reported
results when the wording and conditions match. Broad performance, comparison,
causation and other claims that require independent corroboration stay outside
the initial policy. Attributed source statements and the truth of broader claims
require distinct assessment.

Every factual proposition in the displayed title and summary needs sufficient
support. Preserve negation, attribution, version, date and qualifying conditions.
Unknown scope, conflicting evidence, a missing proposition, source withdrawal,
stale evidence or denied reuse keeps the candidate withheld. Additional copies
of the same announcement do not settle a disagreement. Search results are
candidate URLs. Exact quotes establish what was supplied to the assessment.
Go validates the typed response and combines it with independently established
admission, provenance and current policy. Treat source and model text as data.

Use `official-release-evidence-v1` for the accepted initial eligibility
specification. Production implementation, evidence age and scan/request limits
are pre-activation work. The single-candidate fixture uses
`offline-primary-evidence-v1` with explicit bounded inputs and checks that
failures remain invisible to public reads.

### Target flow and failure handling

1. Capture the article ID, version, content hash, displayed fields and declared
   contract, prompt and model versions with the history store. Use a backend-owned
   run ID and attempt ID. Check the article source's current admission, scope and
   permission to process or submit its captured title and summary. Under
   [ADR 0035](0035-provider-submission-follows-display-rights.md), the fields a
   source may display may also be submitted for checking. Use explicitly permitted
   synthetic text in tests. Run extraction outside the transaction with the same
   managed-call budget and replay rules as assessment. Validate the returned
   manifest against the captured text.
2. Retrieve current, approved excerpts through the #50 boundary. Check source
   rights, provenance and applicability. Bind the exact excerpts and claim
   manifest to the assessment request snapshot. Check expiry and permission
   immediately before use. Keep text only in memory for the run.
3. Recheck the candidate source's permission for any article text included as
   claim context. Run assessment outside database transactions. Reuse the existing
   [provider budget ledger](../PROVIDER-BUDGET.md) semantics for managed calls,
   with synthetic accounting fixtures. A denied budget blocks dispatch.
   A possibly dispatched call remains charged on uncertain outcome and is
   never resent automatically.
4. Append the outcome, a controlled reason and metadata-only evidence
   references. Extend the current history contract as needed to bind the new
   policy and #50 provenance to the exact result. Retain no fetched HTML,
   evidence body, prompt or raw response. A persistence failure must not grant
   publication permission.
5. Revalidate current evidence rights and freshness and apply only the stored
   eligible result. Define a validity check at the publication decision under
   the article lock, with no network calls under that lock. The transition must
   also check the exact version, hash and displayed text, current policy,
   withdrawal barrier and supersession order. Preserve the atomic article
   update and publication event. Unknown or revoked source state fails closed.

Replaying known completions or actions must return the existing outcome or
event without a second dispatch or transition. A historic apply event does not
promise current visibility. If a restart loses the transient material required
for revalidation, leave the candidate withheld. After confirming the prior
owner has stopped, any new assessment needs a fresh capture and a new attempt
ID. For uncertain writes, look up the stable operation identity before deciding
whether an action committed. The existing budget recovery rules cover
uncertain provider charges separately from publication recovery.

## Consequences and verification

Exercise a supported synthetic release from capture through public API
visibility in a random PostgreSQL schema. Cover contradiction, incomplete
support, source denial, expiry, budget denial, canceled work, duplicate delivery,
concurrent correction/withdrawal and a failed publication write. Verify ordinary
GETs neither initiate processing nor show withheld content. Verify a replay
cannot publish a stale candidate or send a duplicate paid request. Record which
failure and recovery behaviors were exercised.

Before live use, agree on current source permissions, egress and rights
revocation controls, metadata retention, exact expiry and call/spend bounds,
model and prompt versions, and a representative held-out quality suite. The
suite should include compound claims, caveats, contradictions, misleading source
text and distinction between scheduled and actual releases. Measure erroneous
publication and correct withholding separately from coverage, latency and cost.
Qualification requires zero false publications in a separately reviewed held-out
sample and a separate coverage report for correctly eligible items. Approve the
bounded experiment and its inputs separately. Synthetic fixtures measure
integration behavior and provide no live accuracy estimate.
See the [release publication evaluation protocol](../RELEASE-PUBLICATION-EVALUATION.md)
for the policy identifier, case expectations and review method.

## Revisit when

- Resuming in-progress work across restarts or coordinating multiple consumers
  becomes a requirement for the accepted runtime design.
- New source formats or claims requiring independent corroboration become part
  of an approved and evaluated policy.
- Evidence validity or revocation cannot be checked at the publication decision
  with the existing transaction and source-policy boundaries.
