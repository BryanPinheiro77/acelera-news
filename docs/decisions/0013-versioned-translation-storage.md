# 0013 — Versioned translation storage

- Status: Accepted for PostgreSQL projection plus separate attempt history; schema and transactional Go repository implemented locally; read-only reader hookup implemented; generation disabled
- Date: 2026-12-10

## Context and constraints

PR #33 merged internal summary reading and interface preferences. The Go reader
originally accepted an optional trusted translation lookup. The read-only
PostgreSQL lookup is now connected; no generation/provider is enabled. Issue #16 requires reuse, state handling, concurrency and invalidation.
At proposal time no translation schema was selected. Provider, generation timing
and new source rights remain unselected.
InfoQ translation permission remains false. No API spending is authorized.

## Options

1. One mutable translation record for each exact source snapshot/scope/target.
   This is simpler, but retries overwrite previous outcomes and make diagnosing
   failures and associating provider attempts harder.
2. One current translation projection per exact key plus separate attempt history.
   This supports efficient reading and preserved retry outcomes, with additional
   transaction rules, identity constraints and stale-worker protection.
3. Derive every read from a complete translation event stream. It preserves all
   transitions but adds replay/projection complexity before live execution exists.

## Decision

Bryan accepted option 2: use the existing PostgreSQL database and Go modules. Begin with
an additive schema and offline synthetic behavior tests (migration 007). Do not implement a
provider, scheduler, public write endpoint or automatic translation trigger.

The reuse identity must retain every field of readinglanguage.TranslationKey:
article ID, source content version/hash, original language, admitted content scope
and target locale. Store translated title/summary separately from original content.
Keep attribution/provenance sufficient to distinguish machine and human versions;
real provider/model/prompt details must never be fabricated for synthetic fixtures.

An explicit backend-owned attempt identity should prevent two completions or old
workers from overwriting the current attempt. Terminal outcomes should retain
their history; a retry requires a new identity. No provider timeout policy is
chosen here: translation attempts must not silently replay uncertain paid work or
bypass the existing provider-attempt ledger and spending controls.

Go completion methods bind a usable body to the exact requested key and
recheck current source version and scope admission in the relevant transaction.
A stale completion may be recorded as a non-serving outcome, never offered as a
translation of the changed article. A ready descriptor alone is insufficient.
Missing records mean unavailable; pending requires a real recorded attempt.

Serving still requires fresh publication visibility and source/scope permission.
Stored readiness cannot grant redistribution or translation rights. Old rows can
remain for technical history without being eligible for serving; retention and
rights-driven deletion need agreement before real translated content is stored.

## First increment and remaining protocol work

- The selected projection/history model has schema, SQL behavior tests and a
  transactional Go repository. cmd/api now connects its read-only lookup to
  the reader; no command invokes Begin/Complete.
- Specify constraints and transitions with synthetic fixtures only.
- Test concurrent creation/completion, stale source changes, duplicate completion,
  rollback, pending/failed/unavailable states and missing/invalid bodies.
- Initial storage increments left the lookup unset. After PR #35 passed CI and
  review, Bryan authorized the bounded read-only integration and HTTP tests.
- Keep #16 and #6 open: storage alone does not supply source translation rights,
  generation timing, provider execution or translated feed projection.

## Consequences

Option 2 adds tables and requires clear ownership of projection updates, but avoids
mixing reader state with provider billing history. The provider budget ledger is
still the authority for spending; translation history is domain provenance rather
than a second budget system. No broker or new infrastructure is needed.

## Revisit when

Source translation rights are admitted,
generation timing/provider and a concrete bounded experiment are agreed, or
retention needs require a different representation. None of those choices is
authorized by the storage decision.

See [translation storage](../TRANSLATION-STORAGE.md) for table responsibilities,
internal-view limitations and the boundaries between the internal schema view, tested Go
repository and the read-only runtime hookup. Existing history stays internal after source changes;
the Go exact-key/admission lookup decides serving eligibility.

The repository uses same-request replay detection, blocks concurrent pending work
and new attempts after uncertain execution, and compares completion submission
fingerprints (migration 008) before applying source/policy transformations.
It rechecks publication, exact snapshot and current source admission inside bounded
transactions. No remote dispatch, timeout recovery, provider linkage or budget
refund is inferred by these domain operations. Later activation still requires
source rights and explicit agreement on timing/provider/cost boundaries.
