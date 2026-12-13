# Independent PR Reviewer assessment — local PR36 increment

Final corrected local head: `a5c1e4a18c82eba750b0716a243ac08071a7bc1e`. Initial full-review/check head: `4421eb3a2f6ebb6a12f7c8b576fa76d6b26408ab`. Branch `fix/23-reading-ux`, worktree `/Users/bryan/orca/workspaces/acelera-news/ux-ui-23`.
Merge base: `e4e858ee8ce0918caf70aa0c205f418f5d5c4b63`.
Current main at completion: `4a7f3a2216e5cd22b0d626e756f88f4fb3c52e1b` (PR49 merged while this review was running); initial comparison main was `d404f8cba401f5def37a0c1dbde1eff3604f927f`.
Remote PR36 still points to `bd3c69eb9509e35462b65e04cdc2df8ae8e3ebe1`, is OPEN and CONFLICTING/DIRTY. It does not contain this local head.
Requests: initial `msg_ac233099c511`, corrected-head follow-up `msg_b4427cda5eee`. Reviewer: existing Orca PR Reviewer session `orca_session_id:6dea1831-720c-4dbd-a461-006150f131a7`. No specialists or replacement agents were used by this review.

## Assessment

The account menu and explicit latest-page recovery work in the independently exercised local scenarios. No new blocking permission/publication defect was found in the isolated old-base implementation. This head is **not merge-ready against current main**: the discovery/reader integration work below remains necessary. The ADR identifier correction remains; the small recovery-focus finding was fixed and independently rechecked in the final head. No push, merge, implementation, source activation or spending is authorized by this report.

## Findings

### F1 — P2: navigation restoration must be integrated with the merged discovery contract

Locations at the reviewed head: `apps/web/src/components/reading-preferences.tsx:9`, `:18`; `apps/web/src/components/article-feed.tsx:38`, `:180`; `apps/web/src/components/article-reader.tsx:59`.

Saved state contains locale, a numeric minimum ID and geometry, but no canonical area/topics, origin route or Go continuation token. Restoration calls the legacy helper without a selection; pagination uses `before`/`next_before`; the visible return link always points to `/feed`.

That is internally consistent with this branch's old single-feed base, but current main has `/papers`, dedicated topic routes, selection-keyed remounts and filter-bound `next_cursor`/`cursor_after`. Carrying the old restoration logic into that flow makes a paper/topic return navigate to News and allows a same-locale saved boundary to be consumed by a different selection. Keeping the old ArticleFeed wholesale would also discard current discovery behavior. This is a source-level compatibility finding, not a claim that an unresolved combined tree was browser-tested.

Correction: retain main's selection/request/cursor pipeline and extend it with a small navigation record keyed by locale plus canonical selection/origin, including the Go-issued boundary cursor. Derive the return destination from that origin with an ordinary `/feed` fallback for direct article access. Preserve stale-request abortion, reset-on-filter-change, OR topics/area restrictions and the loaded-boundary lifecycle. Exercise visible return and Back from News/Papers/topic pages, rapid selection changes, withdrawal, empty windows and failure/retry/latest recovery. A new cache or state-management dependency is unnecessary.

**Related inherited defect, already fixed on main:** the unchanged local `lib/feed-refresh.ts:29` returns untrimmed rows if all retained rows disappear. My fresh probe at this head used minimum ID3 and a response containing only2/1; it returned `[2,1]` rather than an empty loaded window. This is not newly introduced helper code. Preserve main's empty-window result and previous boundary/token across repeated applied updates instead of restoring the old helper behavior. The new recovery button handles failed restoration, not this successful-but-wrong result.

### F2 — P2: preserve the now-merged research reading contract during integration

Locations: `apps/web/src/lib/reading-contract.ts:46`, `apps/web/src/components/article-reader.tsx:110`, `apps/api/internal/reading/service.go:107`.

PR49 is now on main, with original-only research metadata/abstract projection behind `ReadAbstract`. The local strict parser has no research projection and the local reader renders only `content.summary`, always labels its prose as a source summary and has no research metadata view. Selecting the local implementation wholesale to resolve conflicts would drop that merged behavior. Conversely, dropping the local original-title addition would lose this PR's admitted heading in non-ready translation states.

Merge both contracts deliberately: retain `original_title` admission and required-field compatibility while preserving main's research parser/projection, exact version/hash binding, non-null public authors, original-only/ReadAbstract checks and renderer. Use the abstract-specific heading/context when research is present; do not label a complete abstract as the short source summary. Re-run creator-only JSON/web and original-versus-translated research regressions on the combined head. This is an integration requirement, not a demand to widen abstract translation rights or activate arXiv.

A non-applied merge-tree comparison with current main reports conflicts in nine files: feed/page.tsx, globals.css, article-feed.tsx, article-reader.tsx, feed-preview-content.tsx, feed-refresh.test.mjs, HANDOFF, INTERNAL-READING and decisions/README. Clean textual merges elsewhere are not proof of semantic compatibility. Preserve main's discovery/header composition and reconcile the local single-subject fictional demo with the later accepted discovery model rather than replacing production filtering with preview selectors.

### F3 — P3: navigation ADR identifier collides with accepted main ADR0016

Location: `docs/decisions/0016-reading-navigation-preferences.md:1` and references/index entries.

Current main already contains `0016-persistent-translation-job-planning.md`, also dated2026-12-11. Adding a second accepted0016 makes references such as “ADR0016” ambiguous and weakens the intended source of accepted decisions. The earlier collision-avoidance commit was made against an older main and no longer resolves the current collision.

Renumber the navigation ADR to an unused identifier coordinated with current main/open work (main now includes0019) and update its heading, index and all references. Preserve both decisions; do not overwrite the translation ADR. Refresh current-tense claims that taxonomy/storage remain unimplemented when integrating with main; historical audit reports should retain their original scope.

### F4 — P3, RESOLVED in a5c1e4a: keyboard latest-page recovery left focus on the document body

Location: `apps/web/src/components/article-feed.tsx:159`.

Reproduction in the actual local application with tab-local fictional API responses: open an article from the feed, return to an un-restorable deep window, focus “View latest” and press Enter. The new first-page row renders correctly, but the action disappears and `document.activeElement` is BODY with no ID. The handler clears `scrollAnchor.current`; the subsequent layout effect therefore has no focus destination.

Initial consequence: keyboard users lost a meaningful position after deliberately abandoning the old range. This is nonblocking and does not expose cached content. Set an explicit post-success focus target such as `#feed-title` (or a deliberate first-row link), without restoring the discarded old anchor. Keep the fallback scoped to this explicit recovery action so background updates do not steal focus. Add a real component/browser focus assertion; the helper-only fresh-page test cannot establish this behavior.

Corrected-head re-review: read the entire4421eb3..a5c1e4a delta (one source assignment plus HANDOFF/audit/JSON evidence). The handler now sets the existing anchor to feed-title/top0/fallback0/focus:true while still clearing saved navigation. The successful-load layout effect focuses the existing tabIndex=-1 heading; canceled/unmounted loads cannot apply it, and failed reads retain it for a later successful retry. I repeated the real-component synthetic keyboard roundtrip independently: restoration failure displayed no rows; View latest made exactly one fresh `/api/articles` request, displayed only article3000, and `document.activeElement.id` was `feed-title`. F4 is resolved. Full-range diff checking remained clean; no broad unchanged suite is represented as rerun on this head.

## Independently verified behavior and design

The four-line Go projection is gated by the resolved plan's OriginalAvailable, after publication-filtered loading and fresh source/scope admission. Denied originals return an empty title; pending/failed/unavailable translation states do not acquire a summary body. The browser rejects a title paired with denied original availability, and headings use the original language when falling back. Go remains the policy owner. Deploy Go first or coordinate API/web delivery because older responses without the required field fail closed.

AccountMenu uses an existing native details/summary, Radix person icon and React useActionState with the existing server action. It does not implement accounts or invent account URLs. Disabled sign-in/register remain visibly unavailable. Outside pointer/focus listeners are removed on cleanup; Escape restores the trigger; resize/toggle bounds panel height. The language form uses validated server-side cookie handling; theme selection retains external-store subscription, persistence, reveal/unmount cleanup and reduced-motion guards. No new UI dependency, generic framework, unsafe HTML rendering, provider call or business policy layer was added.

The prior preview visible-label/name discrepancy is resolved here: both the control's visible text and accessible label say Reading language, while original/demo attribution remains nearby. Historical preference/gear screenshots are explicitly marked superseded, and current account evidence shows the implemented person menu. The accepted menu arrangement is not reopened by this review.

The latest action clears saved navigation and makes a fresh bounded read rather than displaying cached rows or increasing traversal limits. Failures keep publication revalidation authoritative. The bounded polling/return algorithm is best effort, not an atomic snapshot or instantaneous withdrawal guarantee.

## Checks actually run on4421eb3, followed by the focused a5c1e4a re-review

All execution checks used a disposable git export with existing dependencies copied locally; nothing was installed or built in the author's workspace.

- Frontend:16 Node tests, ESLint, Next type generation, TypeScript and default Turbopack production build passed with installed Next16.5.1/React19.3.1. Existing informational Node module-type warnings remained.
- Go: `go vet ./...`, `go test -race -count=1 ./...`, `go build ./...` passed. TEST_DATABASE_URL was absent: database integration cases were not validated and no database writes were performed. These results must not be called a PostgreSQL pass.
- Go formatting and full-range `git diff --check` passed.
- Fresh synthetic helper probe reproduced the inherited fully-empty-window defect described above. Existing meaningful cap/failure/first-page tests passed, including the helper's50-request cap.
- Browser on author's local fictional dev preview3010:320×568 account trigger measured44×44, panel bottom552, zero document overflow, three labeled groups and disabled account entries. Escape closed the panel. Actual English, Spanish and Portuguese submissions each changed html lang, closed the panel and focused SUMMARY.
- Real-component synthetic keyboard roundtrip reached restoration failure with no rows, then View latest displayed only article3000 with one `/api/articles` request and no remaining recovery UI. Focus ended on BODY, supporting F4. My dev interception counted51 calls before the bounded failure; I do not claim an independently established50-total-call component result. The per-helper cap is independently tested. An initial pointer-driven harness attempt timed out awaiting the reader; the completed roundtrip used keyboard navigation, and no clean result is attributed to that interrupted attempt.
- Browser interception used only fictional tab-memory responses; no record was published or persisted and no provider/publisher was called. The original fetch was restored and my tab was closed.
- Inspected stored current account/header PNGs, historical audit/report scope and JSON observations as author artifacts. They are not independent runtime measurements or accessibility certification. Unchanged initial audit artifacts were already inspected as historical baseline, while source changes and new evidence were reread for this full-head assessment.
- Reconfirmed local head/clean tree and remote PR36 head/status. Historical hosted run48654880366 belongs to remote bd3c69e, not4421eb3 or a future merged tree. No hosted CI for this local head was established.

## Coverage, alternatives and limits

The54-file base-to-head scope includes Go projection/tests, every changed frontend component/route/contract/test/CSS/dictionary, PRODUCT/DESIGN, navigation ADR/index, HANDOFF/INTERNAL-READING/UI-AUDIT and historical/current audit artifacts. Reviewed surrounding loader/admission/planner, API proxy, root providers, language action, theme reveal, refresh/pagination and current main's discovery/research callers and ADRs. Previous specialist reports were read as historical evidence only; they do not constitute this bot's review or checks.

No schema/query changes occur on this old-base branch. The original-title field adds no query. Navigation memory stores only geometry/IDs, not article records. Re-reading a saved window adds bounded HTTP/JSON work; no query-volume, bundle delta, latency/CPU/INP/CLS or production throughput measurement was performed. Fixed response/deadline limits do not establish production performance. No paid or live source/model execution was used.

The proportional alternative is to keep current main's data/cursor/reading contracts and layer the accepted menu, admitted original title, geometry-only continuity and explicit fresh-start recovery onto them. No monorepo split, replacement frontend, client article cache or new provider infrastructure is justified by the observed problems.

Not independently completed: PostgreSQL tests, full browser theme/locale/device matrix, native screen reader/forced-colors/zoom, Safari/physical hybrid input, production performance, long-running live polling or an integrated-main build/browser/CI run. The actual combined tree is unresolved; this review does not approve an unseen resolution. Issue23 should remain open for its declared real-content/accessibility/performance follow-ups.

Final: local menu/latest recovery changes are substantively improved, and F4 is resolved at a5c1e4a18c82eba750b0716a243ac08071a7bc1e. Resolve F1/F2 integration, F3 ADR collision and preserve main's empty-window fix, then request exact-head checks/re-review. PR36 is not ready to merge at this final local head. The author-reported repeated lint/types/16tests/build on a5c1e4a are author evidence; my broad checks remain explicitly tied to4421eb3.
