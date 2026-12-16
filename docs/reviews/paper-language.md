# Paper language and translation recovery review

## Scope and provenance

Branch `feat/paper-language`, base/merge-base
`bf225f94ece88d41e3f4af0fab433d3bc1526f8d`. Bryan requested continuing Claude's
interrupted local paper-language implementation and explicitly included offline
recovery of existing `und` records. No deployed correction, paid execution or
push is authorized by that implementation request.

## Independent initial assessment

Existing Orca PR Reviewer, session
`6dea1831-720c-4dbd-a461-006150f131a7`, reviewed all 19 cumulative files at
`3653767891d6cea64d39e1322870c5e80e2c047d` under request
`msg_0886be50cf2c`, assessment `msg_e362aae9956b`. No specialists or replacement
reviewers were used. No blockers were found in the offline scope.

Independent checks in a disposable archive passed vet/build, full race tests
without PostgreSQL (database skips acknowledged), nine affected PostgreSQL 18
race suites, formatting, diff checks and 90 local links. The assessment covered
new detection/queue/reading and the atomic correction, history, bindings,
concurrency/replay, rollback, exclusions and separate abstract boundary.

One P3 was independently reproduced: cancellation while waiting for the arXiv
collection lock and the internal five-second transaction timeout returned a
sanitized storage error without the standard context sentinel. Neither case
changed the record. This affected operational classification, with no automatic
retry or partial write.

## Context correction

The transaction callback now applies `database.WithContextCause` using its own
bounded context before returning a repair/publication error. New regressions
hold the collection lock, cancel only after a waiter is observed, and separately
exercise the actual internal deadline. Both failed before the fix. They also
assert no revised article or translation job survives either interruption.
Independent confirmation of the corrected head is pending; the initial
assessment does not certify this follow-up automatically.

## Author checks and limits

Original implementation: vet/build, full race tests without a database, and
explicit race tests with PostgreSQL 18 for articles, arxiv, paperlanguage,
primarysources, publication, translationstorage, translationrun, cmd/qualify and
cmd/paper-language passed. The database was the disposable synthetic container
on loopback 55459, using random test schemas. Full-database testing also exposed
an unrelated opsreport allowance assertion that was reproduced by the author
against an unchanged base archive. The independent reviewer did not reproduce
that baseline failure; it remains author evidence. The broad database run is
not an all-package pass. No report/accounting code was modified.

No real detection corpus, model quality, browser, production performance or
hosted CI is certified here. Title/summary translation permission does not admit
complete abstracts or PDFs. No real source, provider, deployed database, preview
or worker was used. Push approval, hosted CI and any operator application remain
separate steps.
