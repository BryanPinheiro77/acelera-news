# Reference-led landing audit (#58, 2026-12-15)

**Author disposition:** materially fuller presentation implemented and locally
verified; cumulative existing PR Reviewer assessment pending. This is a T2
acquisition surface. Detector results are scoped checks, not an overall quality
score or independent review.

Skills applied: Impeccable craft/animate, Senior Frontend, Visant Motion,
Visant Copy and user-invoked Visant Killer/frontend judgment. No helper agents,
specialists or replacement reviewers were used. The existing PR Reviewer's
prior certification at 6d2f5d7 is suspended; the coordinator owns the new request.

## Surfaces

| File | Surface (A/B/C) | Business variable it moves | Notes |
|---|---|---|---|
| apps/web/src/app/page.tsx | A | Understanding the project and entering open reading | Proposition, formats, shared topics, product tour, reader controls and next step. |
| apps/web/src/components/landing-walkthrough.tsx | A | Understanding the actual reading path | Native illustrative controls, no publication data or request. |
| apps/web/src/components/landing-recent-news.tsx | A | Trust in publications and recovery | Existing Go-owned bounded read and actual API states retained. |
| apps/web/src/components/landing-motion.tsx | A | Perceptible editorial arrival with readable interruption | Sheet/masthead/title-line composition and bounded owner cleanup. |

## References actually inspected

All four user URLs were opened in Orca, scrolled below their heroes and read
through browser snapshots/captures. Running animation clocks/effects and actual
keyframes were inspected. Some hero effects had finished in the pre-existing
background tabs; this is not a claim of exhaustive normal-speed/device auditing
of those sites.

| Reference | Observed principle | Adapted here |
|---|---|---|
| [Octo](https://octo.marujo.dev/) | Labeled simulated app and mechanism diagram, then product/category chapters | Explicitly labeled interface tour, followed by separate actual News sample. |
| [Pulso](https://pulso.marujo.dev/) | Specific feature chapters attached to product screens; practical how-to | Each tour step changes a framed view that explains the corresponding reader action. |
| [LockIn](https://uselockin.io/) | Concrete problem, staged mechanism, use scenarios and honest limits | Topic/format to internal reading to source/language context; reproduction limits stay explicit. |
| [NUX](https://nux.marujo.dev/) | Cohesive identity and one sequence from idea to use and next step | Retain our mint/editorial world and tie the cover's finite composition to reading. |

No external code, assets, brand marks, pricing, paid plans, store buttons, badges,
metrics, testimonials, fake scientific facts or activity claims were imported.

## Screen seen

| Route | Width | Data state | Observation |
|---|---|---|---|
| / | 1440,390; light/dark | Fictional ready, long/short/missing fields | Inspected full-page production captures from hero to footer. The project now has a tangible reading sequence before the real sample. |
| / | 390,1000,1440; all locales | Illustrative tour and fictional translated sample | Switched all tour steps; no horizontal overflow; existing three/two/one columns and source escaping retained. |
| / | Orca 1440 desktop and 390 mobile | Tour selection, reader and context | Native radio selection changes the schematic screen; persistent demonstration caption; zero document overflow and controller ready. |
| / | 1440 production Chromium | Normal-speed cover arrival | Captured 0/200/450/750/1100ms frames and local video; sampled real requestAnimationFrame progress without pausing or changing production timing. |
| / | Desktop/mobile | Pending/error/retry/empty and no scripts | Existing state journeys, matching ready/loading geometry, native tour, FAQ and open-reading links checked. |

Current ignored artifacts under .impeccable/review:
landing-{390,1440}-{light,dark}.png, killer-loading-{desktop,mobile}.png,
editorial-normal-{0,200,450,750,1100}.png, editorial-hover.png,
editorial-motion-video/*.webm and editorial-tour-{read,context}-orca.png.

## Implemented composition and rationale

The earlier small refinement left the project's mechanism mostly in prose and
the 12 px cover shift was perceived as vibration. The new presentation changes
the narrative and the actual visual behavior:

1. Hero identifies Acelera News as technology news/research organized by subject.
2. Project purpose connects following developments with making room for research.
3. News/Papers remain separate entry links into the same supported topic set.
4. A three-step native interface tour demonstrates selecting, reading internally,
   then inspecting source/language/original context.
5. The real News sample follows the complete project presentation before #reading.
6. Reading controls explain source permissions, topics, languages, theme choice
   and reader-applied feed updates, with a labeled example notice.
7. A compact available/planned chapter and practical FAQ retain honest boundaries.
8. The closing invitation leads directly to open reading.

The tour uses native radios and CSS :has, no client component, animation loop,
dependency, article object, data read or invented source/date/headline. Its text
is schematic UI explanation. It never fills the real News section on empty/
failure. Keyboard focus/arrow selection and no-JavaScript operation are tested.
The notice example cannot be confused with actual unread content because its
caption identifies it as an example and it has no fake update action.

The cover now reveals a sheet mask over 600 ms, masthead opacity at 90 ms for 220 ms,
whole title lines at180/270/360ms for 600 ms, then footer at450ms for 220 ms.
The last effect ends at 960 ms. Existing CSS tokens/ease-out are the source of
timing. The mask lives on the outer stage; the inner cover retains static
inclination and hover. No entrance rotation/scale, forever-floating, heavy blur,
scroll-jacking or per-character article effects.

Normal-speed runtime samples showed the initial title offsets near 100px,
different line positions at 415ms, cleared masking after 600 ms, all offsets0 by
about 1082ms, and zero remaining cover animations. Rendered intermediate/end
frames were visually inspected; this evidence goes beyond animate-call spying.
The deterministic test separately captures/pauses real effects at creation,
seeks their real keyframes, verifies staggered line positions and finite ending,
then dispatches hidden lifecycle and requires every layer to cancel into readable
final content. Real-motion/hover/reduction remains a separate unpaused journey.

## Product truth and code judgment

| Question | Conclusion / evidence |
|---|---|
| What does the visitor understand? | The project purpose and a concrete choose/read/context sequence, rather than only an abstract coverage list. |
| Does the product tour represent available behavior? | It shows format/topic filtering, admitted source-summary/abstract reading and provenance, with translation generation explicitly in preparation. |
| Are topics confused with formats? | One shared four-topic group applies to both News/Papers; step1 explicitly allows multiple topics. |
| Is reading open and internal? | Both entries, internal titles and final CTA point into existing public routes; source links stay separate. |
| Are data boundaries preserved? | Max3 actual published News, one localized bounded read, no polling/pagination and no demonstration fallback; Go rules unchanged. |
| Are planned claims honest? | Evidence checking/publication/translation generation and accounts/interests/notifications/assistant are labeled preparation/plans. |
| Does reuse fit the identity? | Existing electric N, Tektur/Archivo/Inter, mint palette, rounded tokens, Arrow and feed components; no new design system. |
| Is the interaction accessible? | Native radio focus/arrow selection, no-JS tour/FAQ, main-region Axe and existing retry/focus/reduction behavior pass. Human screen-reader use is untested. |
| Does motion have clear ownership? | Stage owns sheet composition and owner cancellation; inner cover owns hover; article text never gets character-level effects. |
| Is the resource budget proportionate? | Server-rendered tour adds no data read or client controller. Cover has6 finite effects, no new loop; default feed motion remains unchanged. No production performance claim. |
| Is mobile composition measured? | Full-page 390 captures inspected, widths 390/1000/1440 and all tour states/locales checked for document overflow; no sparse explanatory side column on mobile. |
| What is still a separate decision? | Production sitemap/robots, real activation, analytics/conversion and production performance evidence remain scoped future work. |

No further concrete defect found in this bounded author pass requires a broader
identity/backend change. Subjective motion acceptance still benefits from Bryan's
direct preview feedback; passing tests cannot settle his visual preference.

## Verification

| Check | Result / scope |
|---|---|
| ESLint / installed Next16.5.1 type generation/TypeScript | Passed. |
| Node tests / production build | 32 passed / passed; coordinator stopped/restarted the preview before/after build. |
| Full browser suite | 26 passed: 9 landing + 4 reader cases in each Chromium/WebKit. |
| Strengthened final test assertions | Cover hidden-layer cancellation and native-radio focus:4 affected cases passed afterward; application code unchanged. |
| Layout / accessibility | All locales;390/1000/1440; light/dark; long/short/missing/escaped data; main-region Axe. |
| State / lifecycle | Empty hidden, real pending delay, failure/retry, restoration/localized single read, no polling, no-JS, focus/hover, reduced motion and scroll inset. |
| Hidden-pulse P2 | Existing specificity fix retained; actual frozen-time/resume/offscreen/removal regression passed in both engines. Independent revalidation still pending. |
| Impeccable / dictionary copy / scoped motion | No findings. |
| Aggregate Killer | 4/4 ran with zero findings: Impeccable, token fallback, visible-copy and noise; not an independent review. |
| Hygiene | git diff --check; coherent local commit; preview preserved. |

Remaining limits: synthetic loopback data, no Firefox runtime, human assistive
technology session, production INP/conversion, hosted CI, paid/live provider use
or public deployment. Original/source permissions and no universal full-text
mirroring remain explicit. The coordinator owns cumulative PR Reviewer assessment
on the exact final head and any later push authorization.
