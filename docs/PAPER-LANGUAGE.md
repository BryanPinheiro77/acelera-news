# Paper translation eligibility and stored-record recovery

[ADR 0048](decisions/0048-paper-language-inference.md) adds local language
inference to the arXiv parser and a bounded recovery command. It uses the
existing title/summary translation queue and reader; it does not translate a
PDF or admit complete-abstract generation. No new provider or dependency is used.

## Detection

The validated original title plus complete abstract supply distinct function-word
evidence for en/pt/es. Eight different words and a 2:1 margin over the runner-up
are required. Repeating a word adds no confidence. Short, technical-only and
ambiguous records can remain `und`, remain readable and receive no translation
jobs. This heuristic has no calibrated confidence or measured corpus accuracy;
unsupported or mixed languages can still be misclassified.

Source title, summary and abstract are preserved. `language_evidence` records
`arxiv_function_words_v1` for inferred languages or `unknown` for abstention.
Known-language new publications enqueue the existing pt-BR/en/es targets except
the original language family. The normal worker still needs valid configuration,
price review and available shared budget before executing any job. Enqueued is
not translated. Synthetic local generation tests do not qualify real model output.

## Recovering papers already stored as und

The command reads only stored arXiv papers. It excludes known-language records,
withheld/withdrawn records, non-primary publications, partial displayed summaries,
and missing or stale metadata/classification bindings. It checks the complete
stored candidate hash before any correction. A corrupted snapshot fails closed.

From `apps/api`, with `DATABASE_URL` already set by the operator:

```sh
# Read and infer up to 32 records. No content, publication or queue writes.
go run ./cmd/paper-language -limit 32

# Only after approval for the concrete environment and batch:
go run ./cmd/paper-language -apply -limit 32

# Continue after the last printed ID, including ambiguous/skipped records.
go run ./cmd/paper-language -apply -limit 32 -after-id 123
```

Default is preview; maximum batch size is 150, total deadline 60 seconds and each
article transaction is bounded to five seconds. JSON lines expose only article
ID, inferred language and whether a correction committed. An empty language means
the candidate no longer met recovery conditions. The command creates no network
request beyond its configured PostgreSQL connection, and never runs a provider.
Preview still uses row/advisory locks to inspect a consistent candidate.

Each applied correction atomically:

1. Locks the arXiv collection boundary and exact current article/metadata/discovery.
2. Reconstructs and verifies the old hash from stored original data.
3. Infers a supported language, otherwise leaves the record untouched.
4. Advances the article version/hash and rebinds metadata and discovery, retaining
   the source text, dates, paper version and original links.
5. Republishes only that formerly published primary record and creates normal
   title/summary translation intents before the same transaction commits.

The normal content-change/publication events retain old/new identities; historical
translation attempts/results are never rewritten. `paper-language:` action keys
distinguish corrections from new `primary:` publications so recovery does not
consume the daily allowance for new papers. Queue failure rolls back the entire
article transaction. Articles commit separately: a later failure does not undo
earlier completed records. Replaying after interruption or concurrent execution
does not create another revision/job for already corrected records.

Preview and apply re-read current data independently; preview is not a frozen
execution plan. A subsequent identical announcement uses the corrected hash and
does not revert it. An old und record repeated at an identical feed timestamp
would otherwise conflict with a new parser language; use recovery for those
records rather than weakening collection's same-observation conflict rule.

## Verification limits

Tests use fictional Atom records, a disposable PostgreSQL 18 database with random
schemas and a synthetic generator. They exercise inference/abstention, publication,
enqueue, translated/original reading, preview, concurrent replay, rollback,
bindings, immutable history, withdrawal exclusion and malformed snapshots.
They make no live source/model request and do not certify real language detection
or translation accuracy. No deployed records were changed by this increment.

Author checks on the local implementation: Go vet/build and `go test -race ./...`
without a database passed (database suites skip in that invocation). PostgreSQL
18 integration runs exercised the affected packages separately. An earlier
full-database run exposed an unrelated existing failure in
`opsreport.TestReportReadsOnlyBoundedOperationalAggregates`: it expects an
experiment charge even though the current ledger leaves that counter at zero.
The same failure was reproduced in a disposable export of the unchanged base
`bf225f9`; the report and accounting code were not modified here. That broad
database invocation must not be reported as an all-package pass. Independent
review of the context correction and hosted CI remain pending. The independent
initial assessment and its P3 follow-up are recorded in
[the review record](reviews/paper-language.md).

## Translation length

Paper excerpts fill the 1,000-character original limit. Portuguese and Spanish
translations run 15–30% longer, so translated title/summary results may hold
up to 1,300 characters (`translation.MaxTranslatedSummaryRunes`, migration 023).
Without that headroom every paper translation failed as invalid output. Six
real papers from the 2026-12-16 feed translated into pt-BR with summaries of
1,032 to 1,164 characters.
