# Issue #11 — complete discovery integration plan

Status: proposed implementation plan. Topic/type semantics are accepted in
[ADR 0017](decisions/0017-topic-and-content-type-filters.md). Routes and cursor
binding below await Bryan's answer; no API/schema/application implementation is
claimed by this document.

## Delivery boundary

Finish the remaining cohesive issue in existing PR #47, rather than opening a PR
for each technical layer. Keep buildable logical commits and review the complete
diff end to end before asking to push. PR #48 is already merged; reuse its visual
direction instead of another navbar experiment.

The completed flow must carry one selection from URL/navigation through the
Next.js proxy to validated Go filters and PostgreSQL, returning classified public
articles to cards/topic pages. Pagination and visible-tab refresh must use that
same selection. Opening a paper must still use the existing admitted summary
reader and source link; paper type never implies peer review.

## Acceptance coverage

| #11 criterion | Existing evidence | Remaining integration |
| --- | --- | --- |
| Separate types and multiple topics | Pure Go filter contract/tests, ADR 0017 | Persist bounded classification and expose it in public reading projections |
| Agree query/order/cursor behavior | OR within dimensions, AND between them; current descending IDs | Agree routes and cursor binding, document exact parsing and compatibility |
| Intersections, missing metadata, empty results and attribution | Pure contract and fictional UI cases | PostgreSQL + HTTP + proxy + browser regression coverage of the complete flow |

Topic pages are also a standing product requirement. Include them and real
navigation/filter wiring in this PR. Do not close #11 merely for persisting tags.

## Proposed route and API contract

Recommended routes, pending agreement: `/feed` for News, `/papers` for Papers,
and `/topics/{canonical-id}` for a topic page with both areas available. Preserve
unchanged locale URLs and the existing preference cookie. An alternative is one
`/feed` route with query parameters for all navigation, which is smaller but
provides no dedicated topic destinations. Do not implement both URL systems.

Propose bounded repeated `topic` query values and an `area` selector in the public
article API. Go owns the accepted News = news + security-advisory and Papers =
paper mapping. Localized labels never become API IDs. Omitted selection can
retain the legacy unfiltered query; the News UI must request its area explicitly.
Invalid/oversized selections return a validation error, not a successful empty
feed. Decide duplicate scalar handling and mixed old/new cursor syntax explicitly.

Keep descending article IDs, not a new relevance/date sort. Two paging choices:

1. Keep a numeric `before` ID and reset only in the UI: less contract work, but
   the API cannot detect a cursor reused with unrelated filters.
2. Recommend a versioned continuation cursor carrying the ID boundary and a
   canonical filter binding. Reject a mismatched selection and reset pagination
   when filters change. It adds validation/compatibility work but makes the
   selection contract explicit across API consumers.

A bound cursor is not a historical snapshot, source admission or authorization.
Do not promise stable membership across corrections, withdrawals or later
reclassification. Existing public visibility/evidence rules always apply. Preserve
legacy unfiltered pagination until its consumers have been migrated deliberately.

## Proposed implementation outline

- Add a new numbered migration after 010; never rewrite applied migrations.
  Store content type independently of multiple canonical topic assignments.
  Unknown stays unknown; do not classify real articles from guessed keywords.
- Keep classification validation/writes in the articles module. Bound and
  deduplicate topic metadata; enforce advisory implies Security at that write
  boundary and cover stale/invalid writes. Classification cannot grant evidence
  approval or publication. No source/AI classification mechanism is activated.
- Add public classification fields and database filtering before pagination,
  maintaining source/date/language provenance and publication visibility. Avoid
  per-item database requests and duplicated records from topic joins.
- Implement the agreed query/cursor contract and consistent Next.js forwarding.
  The frontend validates transport shape/presents results; Go owns filter policy.
- Integrate navigation, dedicated topic pages and three/two-column/mobile-list
  cards with canonical IDs and localized labels. Keep hover exploration separate
  from applying filters, preserve reader-language choices and signed-out controls.
- Reset pagination and cancel stale requests on selection changes. Reuse the
  reader-applied 60-second visible-tab refresh for the selected result window;
  never merge an old selection's response into the new one.

## Verification before publication

Use synthetic isolated PostgreSQL data to cover OR/intersection, overlapping
topics without duplicate rows, unknown/missing metadata, advisory constraints,
invalid writes, visibility, stable ID boundaries and empty results. Cover query
bounds, cursor mismatch/compatibility, attribution and cancellation at HTTP/proxy
boundaries. Browser cases must exercise routes/URL state, keyboard/touch/hover,
history navigation, filter changes during loading/refresh, themes and PT/EN/ES.

Run Go formatting/vet/race/build, isolated PostgreSQL checks and frontend
lint/tests/types/build. Use the existing PR Reviewer bot for the full combined
diff and re-review corrections; then request approval for the concrete push batch
and inspect CI on the exact head. Do not merge #47 without authorization.

## Outside this issue

CVE/arXiv collection, source permissions, factual checking, live translation,
assistant execution, source/date/language search filters, accounts, interests,
notifications, admin/analytics and deployment retain their own scope/design.
Completing discovery does not activate those features or authorize paid calls.
