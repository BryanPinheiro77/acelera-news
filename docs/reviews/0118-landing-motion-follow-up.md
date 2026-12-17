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
