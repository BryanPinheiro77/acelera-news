# Landing refinement audit (#58, 2026-12-15)

**Author disposition:** focused implementation verified locally; cumulative independent
PR Reviewer assessment pending. **Mechanical gates:** 4/4 ran with no findings.
No overall numerical design score is assigned from detector counts.

This T2 acquisition-surface pass uses Impeccable craft/animate, Senior Frontend,
Visant Motion, Visant Copy and Visant Killer with its frontend judgment. It is
the implementing author's pass, with no specialists or replacement review agents.
The existing PR Reviewer reported the hidden-pulse P2; the coordinator owns the
independent review request and its final reviewed-head record.

## Surfaces

| File | Surface (A/B/C) | Business variable it moves | Notes |
|---|---|---|---|
| apps/web/src/app/page.tsx | A | Progression into open reading | Format headings are entry links; topics stay shared. |
| apps/web/src/components/landing-recent-news.tsx | A | Trust in reading samples and recovery | Existing Go-owned bounded read; no lifecycle changes. |
| apps/web/src/components/landing-motion.tsx | A | Readable arrival without hiding the cover | Separate opaque cover settle; existing cancellation guards. |

## Screen seen

| Route | Width | Data state | Observation |
|---|---|---|---|
| / | 1195 Orca desktop; 390 mobile | Fictional ready/pending | Opened the production preview in a separate background tab; hydrated marker, 3 rows and zero document overflow confirmed at390. |
| / | 1440,390; light and dark | Fictional long/short/missing fields | Inspected full-page production captures from hero through footer; clear format links, compact topic group, readable cards, reading panel, FAQs and closing CTA. |
| / | 390,1000,1440; all locales | Fictional translated/escaped text | Browser checks cover responsive columns, bounds, locale/provenance and main-region Axe. |
| / | 1440 production renderer | Normal cover entrance | Compared rendered 0/150/350/end effect frames before and after; original starts blank, revised cover stays opaque and vertically anchored. |
| / | Desktop/mobile | Pending/error/retry/empty; no JavaScript | Existing state journeys and matching ready/loading geometry checked; native FAQ and both format links work without scripts. |

Captures are local, synthetic and ignored: .impeccable/review/landing-{390,1440}-{light,dark}.png,
killer-loading-{desktop,mobile}.png and acelera58-{before,after}-{0,150,350,650}.png.
The cover frames seek the real production Web Animation at known times; they are
rendered evidence, not a claim that still images alone establish perceived quality.
Actual browser tests also exercise effect timing, hover transforms, cancellation,
scroll arrival and reduced-motion behavior. No Firefox or real Safari session is claimed.

The cover-frame regression captures and pauses the real cover animation at
creation through a test-only init hook, then immediately restores animate. It
does not depend on the 600ms effect surviving page load or CI rendering latency.
The separate real-motion/hover journey does not use this pause hook. After this
test-only correction, both cases passed in Chromium/WebKit (4 cases), along with
lint and installed Next type generation/TypeScript; no rebuild was needed.

## Confirmed findings and implemented changes

| Finding | Evidence and consequence | Final treatment |
|---|---|---|
| Vague closing promise | messages.ts closingFirst/Second claimed community origin and a future idea without explaining the action | Invite the next reading and label the feed action directly. |
| Repeated formats and topic explanation | page.tsx project introduction, two headings, separate links and shared coverage paragraph repeated the same distinction | Each format heading is its link; shorter descriptions; one shared-topic heading above the existing four topics. |
| Repeated reading lead | Lead and first reading principle both explained attribution/original access | Lead simply invites reading and identifies language/source; details remain in principles and practical FAQ. |
| Cover disappears after enhancement | Original controller applies opacity0 and translateY32 to the already-painted cover, alongside hero text; rendered frame0 is blank and frame150 tints the mint/ink | Fully opaque horizontal 12px settle on the outer stage, with existing 600ms landing/ease tokens; no animated rotation/scale or inner-hover transform ownership. |
| Hidden-tab pulse keeps running (independent P2) | globals.css active shorthand specificity0,4,0 beat hidden pause0,3,0; reproduced in Chromium and WebKit | Add landing-recent to pause selector, making it equally specific and later; test actual frozen time and resume rather than only attributes. |

The new pulse and cover regressions both failed against the unchanged be61752
production preview in both engines, then passed after the fix. The pulse test
holds the list request, scrolls it visible, synthesizes hidden/visible lifecycle,
checks computed pause, real playState and unchanged elapsed time, then resumed
time, offscreen animation removal and empty-response removal. The existing
reduced-motion test remains. No production delay was introduced.

## Copy before and after (pt-BR; en/es updated consistently)

| Before | After |
|---|---|
| Da comunidade. Para a sua próxima ideia. / Ir para o feed | Sua próxima leitura começa aqui. / Começar a ler |
| Notícias e papers reunidos por assunto, com leitura no próprio site. Você acompanha as novidades e encontra pesquisas para entender o que está por trás delas. | Acompanhe os acontecimentos e explore pesquisas, com leitura no próprio site. |
| Notícias / Abrir notícias; Papers / Explorar papers | Notícias → /feed; Papers → /papers, as the two heading links |
| Notícias e papers sobre os mesmos temas + a second explanation | Os mesmos temas, nos dois formatos |
| Long lead repeating original access and attribution | Escolha uma publicação e continue a leitura aqui, com o idioma e a origem identificados. |

One optional copy alternative, not implemented: “Abra o feed e escolha o que ler.”

## General landing inspection and judgment

| Question | Conclusion and evidence |
|---|---|
| Who is this for? | A visitor choosing open reading; page.tsx keeps News/Papers entries before the recent sample. |
| Does each block add information? | Intro gives purpose, formats give destinations, topic grid gives coverage, reading panel gives controls/rights, FAQ answers practical objections. Removed duplicated links and explanations. |
| Are format/topic dimensions separate? | Both linked formats precede one shared four-topic grid; reading principle explicitly allows multiple topics per study. |
| Are claims credible? | Hero status and future-feature FAQ distinguish available reading from dormant publication/translation/accounts. No community contribution claim, metrics or full-text promise added. |
| Is the next action obvious? | Linked format headings, View all, internal article titles and the final Start reading CTA each have established destinations. |
| Can the source be reached? | Existing source/date/language/original link remain on samples and the reader; title navigation stays on-site. |
| Does reuse fit the system? | Existing Arrow, Link, typography, palette, radius and timing tokens; no new component system/dependency. |
| Is composition responsive? | Inspected390/1440 captures in both themes; tests also check1000, three/two/one columns and zero document overflow. No empty two-column explanatory layout restored. |
| Are controls accessible? | No-JS headings/links/FAQ, keyboard retry/focus outline, main-region Axe and existing reduced-motion tests pass. Human screen-reader use remains untested. |
| Does motion own the correct element? | Outer stage owns the one-time settle; inner cover retains tilt/hover. Text and scrolling retain existing discrete block reveals. |
| Is resource use proportionate? | No request/lifecycle change or dependency; one bounded three-item read and existing subtree observers. No speculative performance optimization or production-performance claim. |
| What should remain separate? | Production SEO discovery, actual activation and conversion/performance measurement require their own scoped decisions/evidence. |

The pass found no additional concrete defect requiring a broader redesign.
It deliberately retains the accepted identity, full-width groups, readable mobile
editorial list and truthful permission/future-feature disclosures. That is a bounded
author finding, not a guarantee that every accessibility or performance issue is absent.

## Verification

| Check | Result / scope |
|---|---|
| ESLint, Next16.5.1 type generation/TypeScript | Passed. |
| Node tests / production build | 32 passed / passed, with preview stopped by the coordinator before build. |
| Browser | 24 passed: 8 landing and4 existing reader cases per Chromium/WebKit. |
| Main-region accessibility / layout | Axe in all locales; width390/1000/1440, both themes, escaped and long/missing content. |
| Aggregate Killer | 4/4 ran: Impeccable, token fallback, visible-copy and chrome noise; zero findings. Repo has no dedicated design/token script. |
| Standalone Impeccable / dictionary copy / motion / refine | Zero scoped findings; dictionary checked separately because dynamic messages are not fully extracted by aggregate scan. |
| Distribution | Existing metadata/OG retained; scanner flags missing sitemap and robots. These are proposals for production SEO work, not silently added scope. |
| Diff hygiene | git diff --check; final committed files inspected. |

The first API-dependent attempt was stopped after the synthetic fixture expired;
the coordinator restored the authorized disposable fixture and the complete clean
rerun passed. The implementation did not change to mask that environment failure.

Remaining limits: synthetic loopback data, no Firefox runtime, no human assistive
technology session, no production INP or conversion evidence, no hosted CI or
public deployment. Motion acceptability still benefits from Bryan's direct preview
feedback. No paid/live calls, Go/SQL/provider or source-policy changes were made.
Independent cumulative PR Reviewer assessment and any push authorization remain
the coordinator's next gates.
