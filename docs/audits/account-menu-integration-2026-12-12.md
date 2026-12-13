# Account menu and current-main integration

The [PR Reviewer assessment](pr-reviewer-2026-12-12.md) covered the complete
old-base reading UX diff through `a5c1e4a`, under requests `msg_ac233099c511` and
`msg_b4427cda5eee`, in existing Home session
`6dea1831-720c-4dbd-a461-006150f131a7`. The bot used no specialists. It confirmed
the menu and keyboard recovery, but required integration with current main.
Those old-head checks are not represented as checks of this combined tree.

## Corrections

- Main `4a7f3a2` is incorporated with an ordinary merge, preserving published
  history. Current discovery routes, canonical selection, Go-bound cursor tokens,
  request abortion, loaded boundaries and empty-window refresh behavior remain.
- Tab memory retains locale, canonical area/topics, clicked article identity,
  boundary ID/cursor and scroll/focus geometry. It stores no article records.
  Only the matching selection consumes the window. Reader return uses the
  canonical origin for that article; direct entry falls back to `/feed`.
- The reader retains both admitted `original_title` and main's separately
  admitted research abstract/metadata. Original research is labeled Abstract;
  translated short summaries keep their own label and never inherit abstracts.
- ADR 0020 replaces the colliding local navigation identifier. Main's accepted
  translation-planning ADR 0016 is untouched. The preview now reuses accepted
  News/Papers and OR-topic discovery rather than the superseded local selectors.
  Unused selector code, styles, messages and its obsolete helper test were removed.

## Verification

Author-side lint, type generation/TypeScript, 24 Node tests and frontend build
passed, along with Go vet, race tests and build. No database integration target
was run in this increment; prior main checks do not substitute for one here.

The actual integrated Next application on port 3010 passed six opt-in
`test:feed-return` browser cases. These intercept only fictional tab-local HTTP
responses and never write to PostgreSQL or invoke sources/providers:

- Visible return and browser Back from News, Papers, a News topic and a Papers
  topic preserve the canonical origin and selected query/cursor.
- Removed anchors fall back to the heading; fully withdrawn windows stay empty
  instead of admitting older unread rows.
- Failure/retry retains the same selection; the capped window performs fifty
  helper requests, then explicit latest recovery performs one fresh selected
  request and focuses `feed-title` after keyboard activation.
- News does not consume a saved Papers window; full direct article entry uses
  the ordinary News fallback.

Reproduce with the local Next server running:

```sh
cd apps/web
ACELERA_READING_ORIGIN=http://127.0.0.1:3010 npm run test:feed-return
ACELERA_RESEARCH_ORIGIN=http://127.0.0.1:3010 npm run test:research-reading
```

The two research-reading browser cases passed: original abstract/metadata and
their removal from short-summary demonstration translations, plus light/dark
and mobile/desktop geometry. The suite now opens the real account disclosure
before selecting theme. An initial return harness used invalid JavaScript in
its mode setter and then targeted a closed remounted disclosure; those failed
runs were corrected in the test harness and are not counted as passing evidence.

The integrated account checks also passed at 320/390/1440px, including a short
568px viewport, three actual locale submissions, invalid-locale recovery,
Escape/focus, theme persistence and runtime clipping. Fresh
[measurements](account-menu-integration-2026-12-12/measurements.json) and screenshots
retain the fictional preview attribution:

![Integrated mobile account menu](account-menu-integration-2026-12-12/mobile-dark.png)

![Integrated desktop account menu](account-menu-integration-2026-12-12/desktop-light.png)

No live publication/translation, paid call, deployment, native assistive-technology
matrix, production benchmark or hosted CI is claimed. The integrated exact head
requires the existing PR Reviewer's assessment before completion and a separate
explicit approval before push. Historical screenshots remain scoped to their
original report rather than relabeled as this integrated implementation.
