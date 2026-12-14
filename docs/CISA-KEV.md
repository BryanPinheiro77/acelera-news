# CISA KEV — offline collector and persistence

[ADR 0031](decisions/0031-cisa-kev-catalog.md) records the accepted source,
full-catalog selection, field/update semantics and shared-URL exception. The source
is deliberately absent from `sources.Find`. `kev.New().Fetch` returns `ErrDisabled`
before any transport; only same-package tests enable local HTTPS. No command,
environment flag, API route or schedule enables real collection.

## Official contract and permissions

Research rechecked 2026-12-13 against the official
[mirror README](https://github.com/cisagov/kev-data),
[JSON schema](https://raw.githubusercontent.com/cisagov/kev-data/develop/known_exploited_vulnerabilities_schema.json)
and [license](https://raw.githubusercontent.com/cisagov/kev-data/develop/LICENSE).
Direct CISA website access was unavailable in the research browser. This is
documentation research, not live catalog collection or assessment of a real CVE.

The mirror declares CC0 for its catalog and distinguishes linked third-party
material. This implementation retains only the agreed original structured fields
and attribution, follows no notes/remediation links and uses no CISA/DHS branding
or endorsement. Translation execution remains disabled. The official mirror can
lag the canonical source; revalidate schema, locations and rights before activation.

## Parser and transport

`kev.Parse` validates the entire snapshot before it can be stored. The transport
uses the fixed official JSON URL, 20-second HTTP timeout, 8 MiB body bound, at most
10,000 raw records and no redirects/retries. A token pass checks key spelling,
duplicates, nesting and array lengths before allocating decoded record arrays.
Unknown fields refuse a changed schema rather than silently expanding its meaning.
Missing/null arrays are invalid; an explicit complete empty array is allowed.

Raw Unicode escapes are checked before Go's JSON decoder can repair invalid
UTF-16 pairs. Isolated high/low surrogates refuse the snapshot; valid pairs,
literal U+FFFD characters and escaped backslash text are preserved. The typed Go
boundary accumulates encoded bytes per validated record instead of serializing
an arbitrarily oversized catalog just to reject it.

String bounds are Unicode characters: vendor/product 500, vulnerability name 450,
description/action/notes 16,000 each, optional assertion labels 100, version 128.
Records also have a 90,000-byte encoded bound, at most 64 CWE labels and the source
CVE identifier format. Original fields are not silently truncated in metadata.
Article titles prepend the CVE ID, and card summaries use an original description
excerpt of at most 1,000 characters. No original full article or linked document is
imported. Original publication/modification dates remain unknown, not dateAdded
or catalog dateReleased. A release over 24 hours after observation is refused as a
technical clock bound, not a freshness promise.

Release instants must fit PostgreSQL's microsecond precision; finer timestamps
are refused rather than rounded past the equal-release conflict check. The
official schema describes millisecond release dates. A regression reproduced
acceptance of an unsupported nanosecond instant before this precision guard.

Keep raw CISA ransomware/forensic-triage assertions apart from membership, severity
and provider assessments. `Unknown`, missing and unfamiliar labels never become
known absence. Product names are not affected-version ranges. Notes/references
and instruction-like text are data, never authorization for tools or publication.

The transport accepts validators only with a previous snapshot identity. It rejects
unsolicited 304 responses and malformed validators. On 200, returned validators
replace the old ones only after successful persistence. On 304, omitted validator
headers retain the corresponding prior values. These tests establish local HTTP
behavior, not the live mirror's current headers, rate limit or availability.

## PostgreSQL contract

Migration 016 creates `kev_catalog_state` and `kev_advisories`, restricts the KEV
article identity and retains original-URL uniqueness for all other sources.
Apply migrations explicitly; tests use random isolated schemas in disposable
PostgreSQL. No development database migration or real article mutation is required.

`Store.SaveKEVCatalog` validates the direct Go input too, takes the existing
collection source lock and requires the exact configured source/scope/permission
locations. Tests create a synthetic source row; runtime admission remains denied.
The generic `Store.Save` / `SaveInTransaction` path cannot write KEV candidates.

Store each article and full original structured record with current version/hash,
listed state and last-present catalog provenance. Map only these records to
`security-advisory` and `security`. A catalog-only release refresh updates observed
provenance, without revising every content snapshot. Metadata changes and removal
revise the hash and invoke existing correction/audit triggers. All new/changed
records remain withheld, and removed records stay stored as not listed. Later
publication/reading integration must enforce the current listed state and its own
agreed policy; no fresh eligible result or publication is created here.

Old release timestamps, equal-time conflicting snapshots and older observations
are refused. CVE identity is stable across disappearance/reappearance. Every
complete snapshot is all-or-nothing, including collection counts and validators.
Canceled lock waits preserve a standard context cause without exposing SQL errors.
Transactions have a 30-second deadline and bounded independent rollback cleanup.
An unconfirmed commit is not proof of rollback: inspect the durable snapshot and
validators before deciding what to repeat.

`LoadKEVState` reads the committed identity/validators. A subsequent
`ConfirmKEVNotModified` compares that exact identity and validators under the source
lock. It updates check freshness only, never article fields or content versions.
It does not create a new collection-run row; the future scheduling integration
will own complete source-health outcomes.

Collection `updated` counts include disappearance/reappearance revisions, so they
can exceed the current snapshot's fetched count after many removals.

Input memory is bounded by the body/record limits. The store reads currently
listed records plus incoming identities, not all retired history. It refuses more
than 20,000 selected rows or 32 MiB of stored JSON to bound reconciliation memory.
Historical absent records remain retained. Initial/changed records use per-record
writes; unchanged observation/provenance refresh is batched. The current 30-second
transaction bound is not a guarantee that 10,000 records complete within it.
Measure representative database load before activating this upper bound.

## Verification

From `apps/api`:

```sh
go vet ./...
go test -race ./...
go build ./...
go test ./internal/kev -run '^$' -fuzz FuzzParse -fuzztime=3s
```

Set `TEST_DATABASE_URL` to a dedicated disposable PostgreSQL instance, then run
`make check-api-db` from the root. The existing articles suite includes the KEV
integration tests; no tests are successful database validation when they skip.

Cases cover exact/missing/unknown/duplicate keys, size/count/depth bounds,
invalid dates/IDs/CWEs, duplicate/conflicting records, missing optional metadata,
controlled HTTP refusal/redirects/cancellation and conditional headers/304.
PostgreSQL cases cover shared genuine URL, stable identity, no publication,
metadata-only corrections, removal/reappearance and complete empty catalogs,
stale snapshots, six concurrent saves, source denial, version/hash binding refusal,
second-record and deferred-commit rollback, canceled lock acquisition and retained
URL uniqueness for non-KEV sources. They use only authored synthetic data.

No live source/provider calls, real catalog import, production benchmark, schema
activation, translation, new public payload or full factual-validation claim is
included. Shared scheduling/health integration and publication eligibility remain
pre-activation work. The general 15-minute cadence is a future source interval,
not an active timer or a rate guarantee across multiple collector instances.

One local parser measurement on Apple M5/arm64 used 1,000 authored records
(roughly 476 kB), three benchmark iterations: about 12.3 ms, 6.61 MB allocated
and 187,118 allocations per iteration after the review corrections. This is a small synthetic parser sample,
not database throughput, maximum-volume performance or a production SLA.
Reproduce with `go test ./internal/kev -run '^$' -bench BenchmarkParseSynthetic1000 -benchmem -benchtime=3x`.

A separate 200-record oversized typed-catalog rejection benchmark, with each
record individually valid, averaged 41,966,162 B/op before incremental accounting
and 8,824,266 B/op after it, over three iterations with the same setup. These are
cumulative allocations per operation, not peak RSS or a process-wide memory cap.
Reproduce with `go test ./internal/articles -run '^$' -bench BenchmarkRejectOversizedTypedKEVCatalog -benchmem -benchtime=3x`.

## Independent review tracking

Orca PR Reviewer request `msg_6dc6931e32f8` and documentation follow-up
`msg_05ff85daa4af` covered base `b065126` through `749c2ef`, all 17 files,
callers/contracts, ADRs, migrations and triggers. The assessment reproduced the
unpaired-UTF-16 corruption and identified excessive typed-input allocations.
Four author regressions failed before the Unicode fix; valid supplementary
characters, genuine U+FFFD and literal escaped markers remain positive controls.
Incremental record budgeting addresses the allocation finding.

The existing bot independently ran focused race tests for KEV/articles/sources/
collection with the disposable PostgreSQL 18 instance and local TLS, vet/build,
diff checks and probes/benchmarks. It used no specialists, real catalog, provider,
other database, browser or hosted CI, and did not independently run the full
race/database targets or fuzzing. Author validation remains separate. Corrected
head confirmation is tracked through the follow-up Orca request; no push is
authorized yet.
