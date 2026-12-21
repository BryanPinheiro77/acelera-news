# Weekly newsletter ranking — author verification and review status

## Scope

Issue #117 ranking increment on `feat/117-weekly-newsletter`, base
`0e7723fe857becbf5e723bfce3f44d3b0dcfdc93`. Bryan explicitly chose AI importance
assessment with an explicit rubric and offline tests, after rejecting newest-five
selection. This is not the complete newsletter: subscription consent and email
verification, unsubscribe, Portuguese edition content, durable delivery/retry
deduplication, email provider and Monday/Friday scheduling remain pending.

No deployment, source/provider activation, real-data import or actual email is
included. The DeepSeek assessment adapter is private-gated in every public
constructor. CLI execution uses only the configured database and local JSON
artifacts. No key or credentials are written into artifacts or documentation.

## Author checks

- Go formatting, vet, full race-enabled tests without TEST_DATABASE_URL and
  build passed. Database tests skip in the no-database invocation; that is not
  database verification.
- `make check-api-db`, including the new newsletter package, passed with
  disposable PostgreSQL 18 on loopback 55461, synthetic credentials, tmpfs and
  random isolated schemas. A final affected-source race run for newsletter,
  cmd/newsletter-rank and the DeepSeek adapter passed after the final test/gate
  additions. No unrelated database, preview or worker was used.
- Synthetic policy tests cover older-important versus newer-minor stories,
  thresholds/no filler, exact-text and same-event suppression, cross-batch
  evaluation/deduplication, equal-score variety/recency, deterministic input
  ordering, every-batch completion, no partial fallback/retry and cancellation.
- Strict decoder tests cover identity changes, missing/duplicate/unknown/aliased
  fields, missing/extra IDs, invalid scores, invented quotes, malformed/trailing/
  oversized JSON and Unicode surrogate behavior. Offline artifacts are tied to
  every batch. CLI rejects invalid cutoffs before accessing a database.
- PostgreSQL tests cover the full weekly window, stale classification, current
  source admission, original displayed summaries, source-date boundaries,
  withdrawal, publication provenance, re-publication, overflow and post-ranking
  changes. Freshness revalidation rejects forged highlight text. Ranking does
  not add publication events, translation jobs or provider attempts.
- Local TLS adapter tests cover tool-free JSON requests, system/data separation,
  ledger accounting/refusal, output/model rejection and independent private
  gating across all public constructors. These are synthetic transport tests.

An initial database attempt was interrupted because the disposable test container
was stopped; it was restarted and readiness confirmed before the passing run.
An early full race run also caught the existing static constructor boundary test
rejecting the new test that explicitly exercises disabled newsletter gates. A
narrow exception for that one synthetic constructor-gate test was added; runtime
constructor restrictions remain unchanged. Earlier failing attempts are not
included as successful verification.

## Limits and independent review

No real AI call, importance/event-quality corpus, provider price requalification,
production benchmark, browser or email-client test is certified. Weights and
thresholds are a versioned editorial starting point; model score comparability,
semantic event mistakes and prompt injection remain quality risks. Quote checks
and fake responses do not prove judgment quality. The 128-candidate cap rejects
overflow without a newest-first subset. No runtime consumer or delivery attempt
lifecycle exists for ranking yet; shared budget accounting is reused but grants
no activation or replay authority.

Existing Orca PR Reviewer assessment is pending. Author checks and loading a skill
must not be presented as independent review. Hosted CI and concrete push approval
remain pending. This increment must reference #117 without closing it.

## URL identity correction during independent review

Existing PR Reviewer request `msg_ed7eb1d86706`, session
`6dea1831-720c-4dbd-a461-006150f131a7`, reported a confirmed P2 while
consolidating the full assessment at ee91cf6 (interim reply
`msg_93eaadece6e9`). Exact-URL suppression erased distinct KEV records, because
all CVEs share the catalog URL. This was a ranking/revalidation bug, not a source
identity defect. The correction removes URL-only suppression for every source,
retaining event and exact-text suppression. Two regression tests failed before
the correction: distinct synthetic CVEs at the real catalog URL must both rank,
and a canonical two-highlight selection must pass database freshness revalidation.
That revalidation test also confirms repeated events are still rejected. No
source identity, catalog relation, publication, provider or email authority changes.
Independent confirmation of the corrected head remains pending.

## Final-callback cancellation correction

The same initial review's P3 probe showed that the final assessor could cancel
the context but return a valid response, allowing pure Rank to return success.
The database wrappers mitigated that case by performing a later fresh read, but
the pure ranking boundary must preserve cancellation itself. New tests cancel
inside the last callback and separately wait for its parent deadline; both
failed before the correction. Rank now checks the context immediately after
the assessor and before/after deterministic selection, returning no partial
highlights on cancellation or timeout. No retry or new provider authority is
introduced.

After both fixes, author vet/full race tests without a database/build and the
newsletter/cmd integration race suites on the authorized PostgreSQL 18 instance
passed. Earlier broad database checks remain attributed to the initial source;
they are not a new complete corrected-head database run.

The initial full independent report at ee91cf6 was delivered as
`msg_adc7396095c1` for request `msg_ed7eb1d86706` (same PR Reviewer session, no
specialists). It found the URL P2 and final-callback P3, so it is not an approval.
It independently passed vet/build/full race without DB (integration skips),
newsletter/deepseek/cmdnewsletter-rank/cmdqualify with the authorized database,
and eleven existing packages in the broad DB target. That target included its
intentionally failing P2 probe, so no complete green make target is attributed
to the reviewer. It also exercised the CLI artifact flow, 128-candidate/16-batch
selection and overflow rejection. No real provider, email, source, browser,
production performance or hosted CI was certified. Independent revalidation of
the corrected commits remains pending.
