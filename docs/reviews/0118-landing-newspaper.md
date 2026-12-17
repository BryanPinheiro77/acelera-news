# Issue #118: newspaper landing, legal navigation and sharing image

## Scope and reviewer

The existing Orca **PR Reviewer** bot, ID
`dcf4dc9d-5fa3-43c0-a9a0-fa4df250dd30`, reviewed the complete cumulative
application diff against `origin/main`, surrounding code, accepted decisions,
tests and assets. Its session is `6dea1831-720c-4dbd-a461-006150f131a7`;
Orca item 82 tracks its work. The author started no substitute review agent.

Initial request `msg_0c3e4e682ae1` covered the recovered working tree. Request
`msg_0cdfacc1eda6` updated the target after merging main at `a8a6f53`.
Messages `msg_3eebbc343405`, `msg_7ee93530b17d` and `msg_d359d91f9483`
carried validation and corrected-flow context. After interrupted reviewer turns,
Bryan requested retrying the same models; `msg_72404dea054f` asks the same bot
to assess application head `b0613ccb1d690cc02ecaa94d1560bb0eec788b2d`.
Final request `msg_348f75fd6ff9` includes the documentation-only head
`5c8f769835a981e32d60bcc879a11a9fd11c46b0` against merge base
`5da93087dbaa14b2a54552045665a14fbcd65f54`.

## Findings and corrections

| Finding | Reproduction and consequence | Correction |
| --- | --- | --- |
| P2: stale bending copies after language changes | Actual pt-BR → en preference change updated semantic titles but left decorative copies in Portuguese, in both engines | `c4fb349` rebuilds the motion effect from the current locale and clears old copies |
| P2: half-turn removes semantic reading | At a stopped midpoint, originals used `visibility:hidden` while all bending copies were inert/aria-hidden; the article disappeared from the accessible tree | `1c97fff` hides paint with opacity while retaining semantic stories |
| P2: mirrored WebKit rear face | Settled turns `[1,0,0]` painted a mirrored step-two story instead of the first screenshot | `bf2144d` explicitly selects each leaf's painted face rather than relying solely on backface culling |
| P2: compressed mobile update example | At 390px, the removed stacking rule left narrow columns and clipped the example surface | `b68f30f` restores a single column below 900px and checks containment |
| Paper copy exceeded current translated scope | English audience copy promised a translated abstract while current source permissions admit title/summary excerpts | `d1148f3` describes summaries/translations when available in all locales |
| Privacy copy omitted storage and overstated deletion speed | Release restoration uses sessionStorage for URL/scroll/timestamp; client entries can remain until capacity cleanup/restart | `b0613cc` describes both behaviors without changing runtime storage |

Bryan's additional mobile feedback is included in `b68f30f`: compact masthead
and step text, no repeated decorative furniture, and complete phone screenshots.

## Author verification

- Lint, route generation/TypeScript and production build passed on the corrected
  application tree. The 38 frontend unit tests passed on the merged application
  baseline; later changes affect presentation, effect lifecycle and copy.
- Four failing-before browser regressions reproduced stale locale copies and
  missing semantic stories across Chromium and WebKit.
- The final complete browser run passed all 62 cases against isolated disposable
  PostgreSQL 18. It covers landing, actual preference changes, compact mobile
  layouts at 320/390/650px, decoded screenshots, legal routes in three locales,
  reading/search, theme transitions and the advertised sharing PNG.
- A sequential-reveal test exceeded its former 30-second global limit in an
  intermediate run. Its explicit budget is now 60 seconds for several dozen
  shipped-duration animations; individual behavior assertions retain their
  own timeouts. The complete corrected run passed.
- Inspected the final WebKit first-spread capture and actual 390px light mobile
  view. The advertised sharing image returns HTTP 200 and decodes to 1200×630.

## Independent assessment and limits

On 2026-12-16, reply `msg_cdffad47f791` to `msg_348f75fd6ff9` confirmed no
remaining blockers in the corrected scope at `5c8f769`. The bot reviewed all
38 changed files, callers, contracts, dependencies, the six JPEG fixtures and
the approved sharing PNG/alt text. It independently reconfirmed all four P2
corrections and the two public-copy corrections. Its final raster capture shows
the correct WebKit face, and the mobile example is contained in one column.

In its own disposable copy, the reviewer passed 38 Node tests, lint, route
generation/TypeScript and production build, plus 34 selected Chromium/WebKit
executions without retries and two navigation/Lenis-cleanup probes (36 browser
executions total). Its initial probe incorrectly required an empty attribute
instead of presence; correcting the probe made those two cases pass. These
results are separate from the author's 62-case run. No specialist or substitute
reviewer was used. The complete original assessment is attached to Orca item 82;
its local artifact is `/tmp/acelera-newspaper-review-5c8f769.md`.

Observed desktop cost: 1,445 DOM nodes, 1,010 decorative curl descendants and
23 image elements selecting three unique resources. The six JPEGs total
795,405 bytes; the sharing PNG is 519,195 bytes. These are local observations,
not FPS, INP or physical-device performance certification. The reviewer used
synthetic/unavailable responses and ran no Go/PostgreSQL suite or hosted CI.

The follow-up commit records this assessment only; it changes no application
code. Concrete push approval and hosted CI on the published head remain
required. No PR, push, merge or deployment is claimed here.

Screenshots inside the newspaper remain Portuguese in other interface locales.
Headless WebKit is not physical Safari certification. Firefox, a manual screen
reader pass and low-end-device performance were not verified. Decorative DOM
cloning and repeated desktop copy remain known costs. Issue #23's wider reading
audit stays open. No backend policy, real provider execution or source rights
were changed.

## Hosted CI follow-up: wait for the confirmed animation pause

After Bryan approved publication, PR #119 opened at `f2956d9`. The reviewer
posted its [assessment](https://github.com/BryanPinheiro77/acelera-news/pull/119#issuecomment-7779506441).
[CI run 49857747167](https://github.com/BryanPinheiro77/acelera-news/actions/runs/49857747167)
passed Go, PostgreSQL and frontend checks, plus 92 of 93 browser cases,
including all Firefox cases. One WebKit test sampled a paused skeleton animation
at 644ms and then 573ms; the exact frozen-time assertion failed.

The [Web Animations pause algorithm](https://www.w3.org/TR/web-animations-1/#pausing-an-animation)
permits a pending pause task even while `playState` reports `paused`. That is
consistent with a clock-settlement race, but the recorded time delta alone
does not prove the cause. Eight instrumented original-test repetitions passed
locally with no pending task at their sample; they did not reproduce the CI
failure and are not represented as failing-before evidence.

The narrow follow-up awaits `ready` on the same animation instance, then
asserts that it is still current, paused and not pending before the baseline
time sample. It preserves exact equality after 120ms, advancing time after
resume and animation removal offscreen/on response. It does not call `pause`,
catch a readiness rejection, add retries, relax tolerances or change runtime
code. Lint/TypeScript and 16 repetitions across Chromium/WebKit (eight per
engine, two workers) passed. A new hosted run remains required after the next
approved push; the existing bot is reviewing this follow-up under Orca item 83.
