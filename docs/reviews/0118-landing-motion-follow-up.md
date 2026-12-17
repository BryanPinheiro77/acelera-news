# Landing motion follow-up

## Bounded spring integration

Published head `2359cdd` passed the corrected pause assertion in hosted run
`49860851430`, but WebKit timed out waiting for the newspaper to settle after
returning from all three turned sheets to the middle spread. Other Go,
PostgreSQL and frontend jobs passed; browser results were 92/93.

The old integrator consumed at most 33ms per callback, discarding elapsed time
at lower callback rates. The correction consumes nonnegative elapsed time in
steps no larger than 1/60s, capped at 250ms and 15 steps per callback. Targets
are read once and the DOM is painted once per callback. The clock resets on
visibility changes, clear and rest. Existing spring constants, endpoint bounce,
settlement thresholds and normal-turn assertion budgets remain unchanged.

The new regression drives the actual controller with cancellable 100ms timer
callbacks. It first reaches `[1,1,1]`, then requires the settled midpoint within
four seconds and finally the exact folded endpoint within four seconds.
Only the geometrically rounded midpoint has a 0.005 tolerance; settlement and
endpoints remain required. Both Chromium and WebKit failed with the original
controller using this final regression, then passed with the correction.
Logs: `/tmp/acelera-spring-final-test-before.log` and
`/tmp/acelera-curved-touch-focused.log`.

This is a synthetic callback-rate regression, not a compositor reproduction,
device benchmark or proof of the hosted failure's exact cause. The existing
PR Reviewer has read the integrator and regression under Orca item 86; final
acceptance of the expanded proposal is still pending. No substitute reviewer
or specialist has been used.

## Curved touch paper and deferred decoration

The recovered Claude continuation also deferred decorative copies and selected
cheaper entrance variants on coarse pointers. Its proposed rigid touch sheet
was not accepted: Bryan explicitly requested retaining the curve. The final
proposal uses six strips on coarse pointers and ten on fine pointers, selected
when the effect mounts. Both retain the same semantic source and spring.

Copies are prepared near the track, one sheet per idle callback, and are built
on demand if a turn starts sooner. Clear/unmount cancels idle work; locale
changes rebuild current-language copies. Reduced motion and narrow/short
screens retain flat pages. The touch regression verifies the six-strip curve,
accessible original story and cleanup on reduction. Six focused executions
covering touch, real locale changes and synthetic 10fps return passed across
Chromium and WebKit. The Chromium half-turn raster was inspected. This does
not certify physical Safari or a touch-device performance improvement.

## Test observation and execution limits

The theme test captures the real animation's initial keyframes and computed
pseudo-element styles at creation, before a slow test roundtrip can outlive it.
It still requires recorded geometry, stable heading/scroll position, cleanup
and persistence. It does not verify every intermediate frame or modify the
application animation. The separate interruption test is unchanged.

The twelve reveal/rewind targets are split into three chapters of four, each
using the default test budget and the same behavioral assertions. Previously,
one aggregate reveal test exceeded its 60-second local budget. A broad run
with a local global 60-second override passed 63/64, not a clean full run; that
override was never applied to CI. Another intermediate candidate passed 66/70,
with failures in locale layout, entrance observation, pagination and theme
cleanup. All four passed in the subsequent default-budget focused run, alongside
the three reveal chapters in both engines (14 browser assertions). That log
also ends with a WebServer FAIL after the fixture's Go PASS; it is not claimed
as a clean integrated run, and its shutdown cause was not established. These observations
do not establish a common failure cause or erase the failed runs.

Lint, route generation/TypeScript, production build and 38 Node tests passed
on the curved-touch proposal. The full Chromium/WebKit run on `3f793a3` passed
70/70 with default budgets and no retries in 1.9 minutes, including clean
fixture completion (`/tmp/acelera-curved-final-full.log`).
Author logs remain separate from independent reviewer evidence. Hosted CI on
the next approved published head is still required; no merge is authorized.

## Capture limitation and final lifecycle guard

The author and existing PR Reviewer initially observed a wide mirrored face
in WebKit's automated midpoint raster, for both six and ten strips. A new
viewport capture preserved scroll position and reproduced it. Each then wrote
an independent minimal static flip-card, without application code or deferred
clones. WebKit captured the rear face mirrored and flattened, while Chromium
captured the expected front face; both reported identical transformed bounds.
This invalidated attributing the raster alone to a confirmed application P2.
The reviewer withdrew that attribution, retaining a verification limitation.

The author additionally launched the actual application in a fresh headed
Playwright WebKit context with coarse pointer at 1024x1100. A native macOS
capture of only that browser window shows the correct curved sheet in
perspective. Artifact: `/tmp/acelera-webkit-window.png`; script:
`/tmp/acelera-headed-raster.mjs`. This is a local compositor observation, not
physical Safari/iPad validation or independent reviewer execution. No proposed
CSS/geometry experiments were applied to the repository.

The historical [WebKit snapshot issue](https://bugs.webkit.org/show_bug.cgi?id=68276)
describes flattening but was fixed in 2011; it does not establish the current
cause. The local minimal controls and native capture are the actual evidence.

The final narrow delta adds disposal guards before scheduling/building idle
copies and uses viewport screenshots with unchanged-scroll assertions in the
touch test. The guards are defensive lifecycle protection, not a claim that a
new post-cleanup bug was reproduced. Lint, route generation/TypeScript and
production build passed again. Six focused Chromium/WebKit executions covering
touch capture/reduction, actual locale changes and 10fps return passed on this
delta, with clean fixture completion (`/tmp/acelera-curved-guard-final.log`).

The same PR Reviewer independently ran six focused authored cases plus four
lifecycle probes on `3f793a3` (ten browser executions, separate from author
counts). Its probes held idle callbacks to force on-demand creation, then
checked reduction, resize, locale and navigation cleanup. Initial probe errors
were corrected test assumptions, not confirmed application failures. It did
not repeat build/Node/Go/PostgreSQL/Firefox checks or use specialists. Request
`msg_3e92605ae481` and replies `msg_3b69a803d2de`, `msg_c8e797ffd0d9` and
`msg_35c8f39ef834` record the assessment and superseding raster errata under
Orca item 86. Final reviewer acceptance of the guards/capture/docs remains
recorded below; no hosted run has executed this local batch.

## Final independent disposition

Reply `msg_39000892e12d` to request `msg_f06265ba485f` confirmed no remaining
blockers on `a23861bf417db37c8b84f2366faa697f3ba07993`, including the complete
delta against published `2359cdd` and the four final guards/capture/docs files.
The reviewer checked the clean tree, diff and log attribution. It did not repeat
browser/build/Node/backend checks on that final narrow delta or use specialists.
Its ten independent browser executions and minimal flip-card control remain
attributed to `3f793a3`; the native compositor image remains author evidence
inspected by the reviewer. The raster erratum supersedes the initial application
paint finding. Physical Safari/iPad, human AT, exhaustive frames, performance
and hosted CI on this batch remain unverified. The complete assessment and
erratum are attached to Orca item 86. This documentation-only record changes
no application files and does not authorize push, merge or deployment.
