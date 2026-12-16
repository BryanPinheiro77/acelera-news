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

## Pending confirmation and limits

The bot's final corrected-head assessment is pending; author checks are not an
independent approval. Specialists, if any, must be identified by that assessment.
No PR, hosted CI result, push, merge or deployment is claimed here.

Screenshots inside the newspaper remain Portuguese in other interface locales.
Headless WebKit is not physical Safari certification. Firefox, a manual screen
reader pass and low-end-device performance were not verified. Decorative DOM
cloning and repeated desktop copy remain known costs. Issue #23's wider reading
audit stays open. No backend policy, real provider execution or source rights
were changed.
