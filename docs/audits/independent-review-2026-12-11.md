# Independent review of the reading UX branch

Two independent specialized agents reviewed the entire diff from merge base
`e4e858ee8ce0918caf70aa0c205f418f5d5c4b63` to original proposed head
`bdf026d8444e9788e6d900c2639a5848887eb7a4`, including relevant source, callers,
contracts, tests and documentation. The author inspected both reports and applied
the corrections below. This is a local review record, not GitHub approval, CI
confirmation, merge authorization or a merged-tree integration test against main.

## Author resolution

- Frontend F1: explicit latest-page recovery implemented in `1afffa8`, preserving
  admission revalidation and existing request/time bounds. A helper regression and
  synthetic real-component browser flow confirm recovery after exactly fifty pages.
- Frontend F2: the earlier header simplification report is marked historical;
  [current account-menu evidence](account-menu-2026-12-11.md) documents the person
  trigger, disabled account entries, three menu sections and fresh screenshots.
- Author browser check: the landing overflow at 320px was corrected in `fc16df6`.
- Backend/system-design specialist established no concrete findings. No backend
  code changed after the initial reviewed head.

The corrected complete diff will be sent back to both same specialists at its
exact committed head before this increment is declared complete. Their final
confirmation and reviewed hash are reported in the handoff to Bryan; this report
preserves the initial findings rather than implying they reviewed future commits.

## Initial frontend specialist report

### Scope

Reviewed head: `bdf026d8444e9788e6d900c2639a5848887eb7a4`.
Merge base: `e4e858ee8ce0918caf70aa0c205f418f5d5c4b63`.
Scope: complete base-to-head changes, including Go reading projection/tests, every changed frontend source/test, accepted navigation ADR 0016, internal-reading/design/handoff contracts, and historical/current audit reports and stored measurements. Surrounding reading proxy, pagination helper, root providers/layout, language action, installed Next 16.5.1 documentation and origin/main reading service were inspected. The review was read-only and performed independently of the author.

## Findings

### F1 — P2: Deep feed returns can enter a permanent Retry loop

Location: `apps/web/src/components/article-feed.tsx:34-44` (new saved-range restoration), in conjunction with unchanged `src/lib/feed-refresh.ts:11-36`.

The feed permits unlimited Load more operations, but return restoration reconstructs the saved minimum ID using a helper capped at 50 HTTP pages. Go defaults to 20 records/page. After loading beyond 1,000 records, or after enough new publications accumulate above an older saved window, reconstruction deterministically throws `Refresh window exceeded`. The saved window is cleared only on success. The error UI offers only Retry, which reads the same saved minimum again. Navigating to /feed through the header also keeps the provider's saved range. Recovery currently requires a full reload, which the UI does not explain.

Reproduction: mock the actual helper's fetch with descending 20-record pages starting at ID 2000 and call `fetchArticleWindow(900, signal)` twice. Both attempts make exactly 50 requests and reject with `Refresh window exceeded`. The component's retry changes only attempt and therefore supplies 900 again. The 8-second total deadline can produce the same persistent experience at a shallower depth on a consistently slower connection.

Consequence: a valid reading session loses access to the feed through every presented recovery action even though the latest page itself is healthy. This is a new consequence of reusing a bounded polling helper for initial navigation restoration: the original polling failure preserved the currently visible list.

Recommendation: retain the resource bound, but provide an explicit fresh-start action that clears the anchor and loads the latest first page, or a deliberate bounded fallback with a truthful continuity notice. Test recovery from the bound, without weakening fail-closed publication filtering or silently serving cached records.

### F2 — P2: The current implementation report and evidence describe the superseded preferences design

Location: `docs/audits/header-simplification-2026-12-11.md:10-24` and linked evidence.

The report calls its result implemented/final, says inactive account buttons are deferred and functional accounts will sit after Preferences, and describes a gear trigger below 360px. Current AccountMenu and accepted ADR 0016 instead implement a person icon at every width with two disabled account actions inside the same disclosure. Stored measurements describe the older panel and the associated screenshot filenames still present it as the final expanded preferences state. This is not labeled as historical, unlike the earlier audit reports.

Consequence: the reviewable result and claimed short-screen verification do not correspond to the proposed account panel, whose account group adds height. The up-to-date DESIGN/HANDOFF/ADR do not resolve the contradictory current audit/evidence.

Recommendation: update the result text and capture/label new evidence for the actual account menu, especially its short-viewport scrolling and disabled account group; alternatively mark the old report/evidence explicitly as superseded and link current verification. Preserve historical measurements without relabeling them as current.

## Checks and decisions

- Independently ran `npm test`: all 15 behavior tests passed; no skips. Existing MODULE_TYPELESS_PACKAGE_JSON warnings remain informational.
- `git diff --check` passed for the entire reviewed diff.
- Exercised the real bounded pagination helper with a synthetic in-memory fetch, reproducing F1 twice; no API/database/provider calls occurred.
- The original-title projection matches the parser and remains gated by Go admission. Missing-field older Go responses fail closed; coordinated API/web delivery is explicitly documented. Origin/main's current service still lacks the added field, so this compatibility requirement remains real rather than a speculative concern.
- The account disclosure uses native details and regular controls rather than assigning unsupported menu roles. Async language updates use the existing validated server action/cookie. Installed Next documentation confirms cookie actions can update the server UI without unmounting it, matching the provider/focus design.
- Preview subject/type intersection is local, bounded authored data and does not move taxonomy/business decisions into Next. Existing grid/list and original-source/translation attribution boundaries are preserved.
- No unnecessary dependency, invented framework API, unsafe HTML rendering, additional provider execution, or concrete speculative abstraction was found in this increment. Moving an established form/theme control into one disclosure is a simpler fit than a new menu library.

## Limits

This review did not start/stop servers, run build/typegen/lint, mutate shared browser theme/locale, or perform a new interactive browser/assistive-technology matrix. It inspected existing screenshots/measurements as evidence and did not independently certify their runtime claims. The author is running build/type/lint and fresh account-menu checks. No live published data, translation provider, production performance, screen-reader, cross-browser, native touch, zoom/forced-colors, database activation, paid call, GitHub write or deployment was performed. Backend correctness beyond the public reading boundary is covered by the separately assigned backend reviewer. No P0/P1 finding was identified.

## Initial backend/system-design specialist report

### Scope

Reviewed head: `bdf026d8444e9788e6d900c2639a5848887eb7a4`.
Merge base: `e4e858ee8ce0918caf70aa0c205f418f5d5c4b63`.
Comparison: complete merge-base-to-head change inventory, including the original-title Go service change, its tests, reading transport/parser and rendering consumers, navigation memory and feed-window recovery, header/preferences components, preview isolation, CSS and accompanying design/audit/decision documentation. Surrounding publication SQL, fresh source admission, reading-language planner, HTTP handler, bounded Next proxy, and accepted ADRs 0010–0012/0016 were inspected. Screenshot visual correctness remains with the separate frontend specialist; measurement artifacts were treated as scoped historical evidence, not backend verification.

## Verdict

No concrete blocking or non-blocking backend correctness/security finding established in this diff. This is an independent review by a backend/system-design specialist agent, not an author checklist or a claim that all product risks are eliminated.

## Evidence and challenged alternatives

- `apps/api/internal/reading/service.go:47,107`: the extra original title is projected only after `ReadPublished`, snapshot validation and fresh admission; `OriginalAvailable` gates it. Denied scopes return an empty field, and unavailable/pending/failed translations do not gain a body or display-language claim. Computing admission again in Next would duplicate business policy; retaining the Go-owned gate is the simpler correct boundary.
- `apps/api/internal/articles/reading.go:27` retains published + passed filtering; `apps/api/internal/sources/reading.go:7` still denies unknown sources, inappropriate scopes, full text and unadmitted translations. There are no migration/query/provider changes in this batch.
- `apps/web/src/lib/reading-contract.ts:26,39` requires the new string field and rejects an original title with denied original availability. Projection continues to drop unknown fields; renderers use escaped text and validated HTTP(S) original links. No original-summary fallback is invented for a non-ready translation.
- `apps/web/src/components/article-feed.tsx:34` reconstructs the navigation window through fresh API reads rather than persisting feed records. `feed-refresh.ts:9` caps traversal at fifty requests, validates descending progress, and uses the caller’s aggregate eight-second signal. Per-response server proxy buffering remains capped at one MiB, with request cancellation plus a five-second timeout; Go has a two-second request timeout. Partial traversal errors do not become an empty successful window. Worst-case bounds are fifty pages / 2,500 parsed records (normally fewer); actual latency/resource usage was not benchmarked. A cross-request snapshot guarantee would need a new backend protocol and is explicitly outside the accepted best-effort design.
- `apps/web/src/components/reading-preferences.tsx:17` retains only locale, minimum ID and scroll/focus geometry in mounted-tab memory. Those values grant no visibility rights, and readers still reach Go through the restricted fixed-path proxy. No credentials/cookies are forwarded upstream and read operations create no translation work.
- Compatibility checked against current `origin/main` (`7c15f03`): `reading.Service.LookupTranslation` still has the same exact-key/body interface. Its new real `translationstorage.Lookup` revalidates the stored article, snapshot and admission and supplies exactly that existing record contract. The four-line original-title change composes with it without bypassing storage validation or invoking Begin/Complete. This is a source-level compatibility check, not a test of a merged integration tree.

## Verification actually run

- `go vet ./...`: passed.
- `go test -race ./...`: passed (cached package results).
- `go build ./...`: passed.
- `node --test tests/reading.test.mjs tests/feed-refresh.test.mjs tests/preview-reading.test.mjs`: ten tests passed, zero failures.
- `git diff --check e4e858e..HEAD`: passed.
- Working tree remained clean and HEAD remained the reviewed hash.

The service tests meaningfully cover retained original titles across non-ready/ready/stale/missing/invalid translation bodies and denied admission; the contract tests cover denied title rejection and public projection; the range test covers withdrawal and failure during partial return recovery. Existing planner/publication tests provide surrounding boundary coverage. No regression test merely duplicates the new field assignment in isolation.

## Material limits and operational notes

- New web parser + Go response must ship together (or Go first); an older API lacking `original_title` is rejected. This is explicitly recorded in `docs/audits/ux-ui-fixes-2026-12-10.md:127`. No deployment was performed or requested by this review.
- Fresh-window recovery is best effort, bounded and can fail on large or slow windows; it is not an atomic database snapshot or immediate withdrawal guarantee. The accepted ADR already records these limits.
- No PostgreSQL integration tests were executed independently, no database was written, and no actual publication/translation/provider result was exercised. Passing package tests is not evidence of a new database integration pass.
- No frontend build/typegen, browser automation, native assistive technology, production performance benchmark, paid calls, source activation, GitHub write or deployment occurred in this review. Frontend interaction/visual validation is assigned separately.
- The branch is behind origin/main. A final updated proposed head must receive exact-head checks/review after integration; this review does not approve an unseen merge or subsequent edits.
