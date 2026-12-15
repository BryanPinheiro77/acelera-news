# Landing interaction and motion audit (#58, 2026-12-15)

**Author disposition:** local implementation checks complete; the subsequent independent assessment is recorded separately.
This is the implementing author's T2 acquisition-surface pass, with no helper
agents or specialists. Prior review targets, including 6d2f5d7, were superseded;
there was no final certification at that head. The coordinator owns the existing
PR Reviewer's cumulative assessment. It subsequently accepted c5077f9 and
independently revalidated the P2; see the separate [review record](../reviews/0058-landing-recent-news.md).

## Surfaces

| File | Surface (A/B/C) | Business variable it moves | Notes |
|---|---|---|---|
| apps/web/src/app/page.tsx | A | Understanding project chapters and entering reading | Proposition, related formats/topics, mechanism, actual News and reading context remain distinct. |
| apps/web/src/components/landing-walkthrough.tsx | A | Understanding the reading path | Native illustrative controls and clear state cue; no actual publication data. |
| apps/web/src/components/landing-walkthrough-motion.tsx | A | Following the mechanism while scrolling | Center crossings, manual/keyboard protection and measured fit fallback. |
| apps/web/src/components/landing-motion.tsx | A | Perceptible, readable arrival in either direction | Role grammar, true-exit hysteresis and owner cleanup. |
| apps/web/src/components/use-theme-reveal.ts | A | Stable theme change without losing preference | Shared landing/feed geometry and interruption checks. |

Skills used: Impeccable craft/animate, Senior Frontend, Visant Motion, Visant
Copy and user-invoked Visant Killer/frontend judgment. No independent review is
claimed from these skills or their scanners. No external assets/code/dependency,
backend, provider, deployment or GitHub write was added.

## Screen seen

| Route | Width | Data state | Observation |
|---|---|---|---|
| / | User's Safari captures | Fictional preview | Detached cover strips/seam; step/panel mismatch; weak state cue; merged project chapters; dry project entrances. |
| / | Chromium/WebKit1440 | Light/dark, rest/actual hover | Rendered intermediate cover paper frames inspected. One connected mint region in all 8 engine/theme/hover early-sheet checks. |
| / |1440x1000 | Actual normal/slow down/up | Active step-center changes within about13–15px of panel center; panel center about499.9px and constant height at crossings. |
| / |1440,390; light/dark | Fictional ready/long/missing fields | Full-page chapter/surface captures inspected; all demo states, source escaping and bounds tested. |
| / |390x500 and no JavaScript | Illustrative manual tour | No sticky trap; chosen state remains when scrolling to the frame. Native keyboard/FAQ/links retained. |
| / and /feed | Chromium/WebKit stable viewport | Live theme reveal | Actual pseudo animation/keyframes and heading/scroll geometry inspected; UA root geometry animation removed. |
| / | Both engines | Full-page normal down/up | Project, premise, formats/topics, tour, News and reading captures/records; focused tests additionally replay direction, FAQ and closing after real exits. |

The earlier Octo/Pulso/LockIn/NUX principles remain: product-specific mechanism,
screen/action connection, narrative chapters and concrete limits/next step.
No reference branding, commercial claims, pricing or fake publication activity
was copied.

## Findings, causes and final behavior

| Finding | Evidence / diagnosis | Implemented treatment |
|---|---|---|
| Detached strips / black seam around cover | User capture confirmed the symptom. Source masked the outer stage using negative insets across a rotated, rounded container-query surface. Exact detached-strip shape was not reproduced in this host's baseline engines, so a pixel-identical Safari causal claim is not made. | Mask .cover-paper locally inside the tilted/hovering outer wrapper, with positive0–100% insets; preserve finite sheet/masthead/whole-line sequence. Updated raster matrix showed no detached strips or perimeter seam. |
| Theme appears to zoom | Stable baselines showed a running UA root-group size animation with identity transform and unchanged1440x950 dimensions in both engines. Exact visual zoom was not reproduced. | Disable group/image-pair geometry animation, keep snapshots at 1:1 with object-fit:none, and retain the circular new-color reveal. Resize/hidden/reduction/navigation cancel or skip snapshots without losing preference. |
| Steps not centered / change too subtle | The frame was stuck at 2rem while selection used viewport center; panel contents mostly replaced prose. | Center the measured fit frame; align first/last runway; choose when label centers cross actual frame center. Add 01/03–03/03 cue, distinct selection/paper-reading/context layouts and 300ms content arrival. |
| Project text pops / motion too uniform | Initial pending opacity0 was removed before a heading animation that had full opacity and only 220ms travel. Other blocks shared the same 32px fade/up. | Heading 18px/600ms fade/lift, anchored supporting text 600ms, editorial 20px/600ms with bounded sibling stagger, separate demo-state motion and cover composition. No letter effects. |
| Upward replay not perceptible | WeakSet originally allowed one entrance. Normal upward inspection later showed the top-edge trigger played while most heading text was still clipped. | Re-arm only after a full 80px outer exit; use symmetric adaptive entry insets (128px at normal heights). No hiding of already-read offscreen content; focused blocks, theme and tiny reversals do not re-arm. |
| Chapters and surfaces merge | Proposition, two entry formats, shared topics and mechanism were one flat run; demo looked like actual article cards. | One related formats/topics tonal group, major mechanism separator and measured chapter spacing; mint demo, neutral editorial paper and green reading wash. No decorative rule above each format heading or random card coloring. |
| New inner sample text contrast | Initial validation found4:1 muted text on the darkened illustrative sample background. | Use the stronger cover-ink foreground there; all-locale main-region Axe passed after correction. |

The shared UA snapshot behavior is documented by
[MDN's view-transition-group reference](https://developer.mozilla.org/en-US/docs/Web/CSS/Reference/Selectors/::view-transition-group)
and [view-transition guide](https://developer.mozilla.org/en-US/docs/Web/API/View_Transition_API/Using).
The source change prevents unwanted geometric interpolation; it is not evidence
that every Safari zoom report has the same cause.

## Scroll interaction and safety

The walkthrough stays server-rendered and uses native radios. Its small client
enhancement observes chapter visibility and schedules at most one bounded read
of three labels per actual scroll frame. It does not re-render React on scroll,
run a perpetual loop, write scroll position, call data APIs or move focus.
A resize observer measures the intrinsic frame; the effect cleans observers,
listeners, pending frames and owned animation on unmount.

Automatic following is enabled only at width >= 1000 when the actual panel fits
with 96px clearance. Otherwise the natural, manual/native layout remains. This
explicit fallback prevents a compact-screen click from being undone while the
reader scrolls down to see the selected panel. No-JS works the same way.

Manual choices survive small scrolling; resumption requires max(160px, 35% of
viewport) of further scrolling. Keyboard-visible focus holds the selected
control. Hidden/theme states suspend animation. Reduced motion changes the
content without spatial effects. Panels share one grid area, reserving maximum
intrinsic height; their transitions do not resize the frame or move News.

## Motion grammar

| Role | Finite treatment |
|---|---|
| Hero | Existing six readable groups; no per-character effect. |
| Cover | Local sheet 600ms; masthead 90ms/220ms; lines180/270/360ms for 600ms; footer 450ms/220ms.960ms maximum, no entrance rotation/scale. |
| Heading groups | 18px lift and opacity0.2–1 over 600ms; complete heading/group stays intact. |
| Supporting prose/topics/FAQ | Anchored opacity0.3–1 over 600ms; no spatial movement. |
| Format entries/News/loading rows | 20px lift and opacity0.65–1 over 600ms; at most 180ms sibling delay only when they enter together. |
| Walkthrough content | 24px/300ms content arrival and explicit numbered state cue, with native no-motion fallback. |
| Theme | 650ms circular color reveal, no group interpolation/resampling; immediate fallback where appropriate. |

Whole-cover replay requires a genuine exit and return, never ongoing visibility.
All owned layers cancel into readable content for hidden/reduced/focus/removal/
unmount. Ordinary feed rows keep their original behavior. The existing pulse
specificity fix and actual frozen-time/resume test remain unchanged.

## Adaptive-inset readability correction

The coordinator found a concrete regression at 1195x220: fixed 128px top/bottom
margins left no usable observer root, and .project-premise remained pending and
opacity0 after settling despite a visible box. The initial-tiny and shrink/
restore regressions both failed at bd2f5ef in Chromium/WebKit (4 expected failures).

The controller now computes min(128, max(0, (innerHeight -256)/2)). Normal
heights >=512 retain 128px; intermediate heights retain 256px usable, and very
short viewports use zero inset. Registration and observer margins share the
same value. On an inset change, resize rebuilds the observer, cancels active
effects and releases already-visible pending content without replay or re-hiding.
Offscreen blocks retain ordinary observation and the existing 80px full-exit
hysteresis. No new scroll loop, UI or data contract change.

Rendered 1195x220 probes showed pending:false and opacity:1 in both engines;
the paragraph was about 61.6px tall at the viewport top. Subpixel scroll rounding
(-0.16/-0.22px) is allowed within 1px in the test. Resize tests await actual frame/
resize delivery, then check 220px and restored 800px readability plus unchanged
normal 80px-pending/200px-enter semantics. Evidence:
.impeccable/review/tiny-220-{chromium,webkit}.png.

Lint/types, 32 Node tests and the adaptive production build passed. The clean
isolated landing run passed all 28 cases (14 each in Chromium/WebKit), including
the two new regressions, all-chapter replay, focus/reduction/hidden guards and
tour fallback. The four new engine/test combinations also passed separately.
An initial run shared an output directory with a parallel targeted run, causing
artifact-write failures; another run encountered expiration of the bounded
synthetic fixture. Neither is counted as a successful suite. The coordinator
renewed that fixture before the clean run; frontend/proxy stayed unchanged.
Theme/reader results below predate this correction and are not represented as
fresh full-suite results.

## Verification and provenance of results

| Check | Result / exact scope |
|---|---|
| ESLint / installed Next 16.5.1 type generation/TypeScript | Passed on final implementation. |
| Node tests / production build | 32 passed / adaptive-inset production build passed after coordinator stop/restart. |
| Adaptive-inset exact-source landing run | 28 passed: 14 landing cases each in Chromium/WebKit, including initial 220px, shrink/restore and normal inset regressions. |
| Historical complete browser run (before adaptive correction) | 38 passed before the last one-line top inset changed from 0 to 128px. Reader tests from this run are not described as re-run on the changed line. |
| Historical symmetric-inset source run (before adaptive correction) | 30 passed: all 12 landing and 3 theme cases in each Chromium/WebKit. Covers all data states, width/theme/locales, slow up/down alignment, all 14 chapter targets, hysteresis, focus/reduction/hidden and short/no-JS behavior. |
| Additional final theme assertions | Device-change and simulated rapid client navigation coverage: 6 cases passed in a final targeted theme rerun; no application source changed. |
| Visual / motion evidence | Normal cover frames/video; both-engine slow crossings; normal full-page down/up role frames/records/video; full desktop/mobile light/dark captures. Video was recorded; inspected frames and timing records support the visual conclusions. |
| Cover raster check |32 intermediate frames across two engines/two themes/rest/hover;8 early-sheet connectivity checks each had one substantial mint component. Later title/rule frames inspected separately. Not a proof against every compositor defect. |
| Mechanical scanners | Impeccable, dictionary copy and motion passed; aggregate Killer ran 4/4 scoped detectors with zero findings (token fallback), not an independent review. |

Ignored artifacts under .impeccable/review:
- cover-final-{engine}-{theme}-{rest,hover}-{20,80,240,450}.png and cover-final-connectivity.json.
- final-normal-{0,200,450,750,1100}.png, final-hover.png and final-motion-video/.
- center-{engine}-{down,up}-{state}-{start,mid}.png and center-scroll-video/.
- symmetric-role-{engine}-{direction}-{chapter}.png, symmetric-role-{engine}-records.json and symmetric-role-video/.
- landing-{390,1440}-{light,dark}.png plus matching loading/News captures.

The full normal reverse sweep intentionally does not replay closing/FAQ/direction
when they never genuinely leave the viewport at the document end. The targeted
test moves each of those fully away and returns, confirming re-entry without
claiming that a tiny reversal is an exit.

## Limits and next gate

No actual Safari/physical-device or Firefox runtime, human screen-reader session,
production INP/conversion, hosted CI, paid provider use or deployment is claimed.
The user's exact physical-Safari strips and zoom remain a reproduction limit;
Bryan's direct Safari recheck can verify the structural fix on his environment.
The source/media/device/storage rules and all max 3-News/pending 300ms/empty-hidden/
failure-retry/internal-original/provenance contracts remain intact.

No outstanding confirmed author defect remains after the scoped checks.
This author audit is distinct from the existing PR Reviewer's subsequent
cumulative c5077f9 acceptance and independent P2 revalidation. Push authorization
and hosted exact-head CI remain separate. Preview/fixture/proxy stay coordinator-owned.
