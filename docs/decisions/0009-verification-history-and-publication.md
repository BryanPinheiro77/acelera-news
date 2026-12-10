# 0009 — Verification history and version-safe publication

- Status: Immutable history and transaction/audit mechanics implemented offline; production policy and activation pending
- Date: 2026-12-10

## Context and constraints

Issue #4 follows the offline contracts/adapters and PostgreSQL spending controls.
Article collection already advances content_version and withholds changed content.
The evaluator returns eligibility without publishing. A result may arrive after
the article changed; old approval must not publish a newer version. Corrections,
withdrawals and unsuccessful checks need durable history.

No paid execution or real-content publication is authorized. The production
evidence-admission and semantic policy remain open, including #2's expectation
review. Traceable quotes and synthetic tests do not establish factual accuracy.

## Options

1. Keep only the latest result on articles: fewer tables, but prior decisions,
   failures and reasons for a withdrawal disappear when overwritten.
2. Append immutable verification records and publication events, retaining the
   existing article status for reading queries: explicit audit history and short
   transactions, with additional tables and consistency rules.
3. Rebuild article state entirely from an event stream: flexible historical
   reconstruction, but introduces replay/projection complexity beyond this increment.

## Decision

Bryan accepted immutable history, schema and synthetic tests on 2026-12-10, without
API spending. Implement the history portion of option 2 in the existing Go/PostgreSQL
modular monolith. Migration 005 and internal/verificationhistory capture immutable
input metadata and completed offline outcomes. The store never updates article
visibility. Bryan then requested completing #4's remaining transaction and
correction/withdrawal mechanics. Migration 006 adds atomic audit/invalidation;
internal/publication provides disabled typed Apply/Withdraw operations tested
only with isolated synthetic data. No production policy or activation is implied.
See [history implementation and limits](../VERIFICATION-HISTORY.md).
See [publication transitions and limits](../PUBLICATION-TRANSITIONS.md).

Accepted history boundaries and planned publication requirements:

- Append completed verification records with a unique attempt ID, article ID,
  checked content version/hash, request snapshot, contract/policy/prompt/model
  versions, outcome, controlled reason and timestamps. A repeated attempt ID
  cannot create a different historical result or repeat a publication transition.
- Retain evidence IDs, URLs, retrieval/provenance references and hashes. Store
  excerpts/quotes only under an explicit permitted-use policy. Do not assume
  arbitrary fetched full text can be archived. Credential/provider-body dumps
  and unbounded model output do not belong in the audit log.
- Perform remote work outside database transactions. When recording a result,
  lock the article row and compare its current version/hash with the checked
  input. Persist a stale outcome as history without changing the current article's
  visibility. Use short transactions with propagated context deadlines.
- An authorized publication transition must persist its event and change
  the reading status in the same transaction, only for the exact approved current
  version and accepted policy. Errors roll back the entire transition.
- Failed/inconclusive checks remain withheld automatically. Content changes and
  withdrawals retain previous records and append their reason/event; routine
  manual editorial approval is not part of this design.
- Prefer typed Go methods and constrained transitions. No public endpoint, reader
  flag or model response may directly set publication_status/evidence_status.

The history increment implements immutable history/schema plus local
PostgreSQL tests for retries, stale results, concurrent content changes and
rollback. The follow-up implements/test-drives publication, automatic negative-result
withholding/withdrawal and source correction/withdrawal events using an offline
policy behind a private, default-disabled gate. The real collector records
correction audit events but never invokes the publisher. No provider is wired in.

Applying a stored check requires current version/hash/text, the expected policy,
and a newer capture order than the last applied result/withdrawal barrier. Newer
failed/inconclusive results retain withdrawal state. A withdrawal invalidates
already-captured checks; late positives cannot resurrect content. Fresh checks may
be exercised in tests, but real source readmission/semantic policy still needs
approval before live republication. Idempotency returns historical events without
repeating a transition. Same-transaction event insertion failure rolls back state.

Store evidence references and hashes only while excerpt-storage permissions remain
open. Offline eligibility is distinct from production approval. The remaining live
policy must not be silently inferred from the current offline evaluator.

## Consequences

Reading can use the existing article query while retaining decision provenance.
Additional history requires retention and correction semantics; record absence
must remain explicit. Immutability applies to application operations and database
constraints, not a claim that a privileged administrator cannot alter the database.

## Revisit when

Evidence excerpt storage, source readmission or the production publication policy is accepted,
or history retention/read requirements justify a different projection strategy.
