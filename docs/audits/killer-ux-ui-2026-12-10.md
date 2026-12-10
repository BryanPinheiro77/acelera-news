# UX/UI review: Acelera News

This is the historical baseline. See the [authorized corrections and verification](ux-ui-fixes-2026-12-10.md) for the follow-up implementation.

**Tier:** T2 routes, with trust-sensitive language/provenance regions.
**Provisional Visant Killer score:** 60/100. **Verdict:** address the findings before a reader-facing release; this is not a redesign recommendation or accessibility certification.

Two functional priorities precede visual polish: preserve the paginated feed when returning from reading, and fix small green text contrast on light surfaces. The strongest anti-slop improvement is to give headlines and summaries more attention by reducing repeated explanations and inactive controls.

This is a review-only increment. Application code, brand choices, source admission, accounts, providers and publication behavior were not changed. Findings are recommendations, not accepted product decisions. GitHub issue #23 remains incomplete because production measurements, real published multilingual records and assistive-technology checks are still missing.

## Scope and method

Reviewed the landing, live feed shell, development feed preview, internal reading, development reading preview, brand study, shared navigation, preferences, responsive CSS, loading/failure states and interface dictionaries. Read README, PRODUCT, HANDOFF, DESIGN, the frontend instructions and internal-reading contract. Checked Git history, open issues and PR state before writing. The frontend baseline was merge `e4e858e`; unrelated translation-planning documentation advanced to `58858e3` during this review and was preserved.

Applied Impeccable **audit**, Visant Killer, Visant Frontend, Visant Motion and Visant Copy directly. Used Orca CLI for browser inspection. No agents were delegated, following the project instructions. The isolated dual-agent Impeccable critique workflow was not run. Revenue/positioning and chart-specific references were not loaded: there is no billing/account flow or chart in this target. The refine detector was still run as an animation side gate.

The existing Next development server was used because the populated previews are development-only. Fonts were awaited; actual viewport widths, DOM node counts and React event-prop attachment were checked. `main` clipping/spacing scans ran after rendering. These are geometry and behavior observations, **not production performance results**. Browser screenshots include the Next development badge; it is tooling, not product chrome.

### Surfaces

| File | Surface (A/B/C) | Business variable it moves | Notes |
|---|---|---|---|
| src/app/page.tsx | A | Understanding coverage and deciding to read | Persuade; feed CTAs outside hero are accepted |
| src/app/feed/page.tsx | B | Time to useful content and reading continuity | Read/operate; open without an account |
| src/app/articles/[id]/page.tsx | B | Comprehension and source traceability | Language/provenance regions also require C-level honesty |
| src/app/feed/preview/page.tsx | B | Validation of scan density and topic discovery | Development-only fictional data |
| src/app/feed/preview/[id]/page.tsx | B | Validation of reading hierarchy and language controls | Development-only authored variants |
| src/app/brand/page.tsx | B | Time to compare identity treatments | Unindexed internal study |
| src/app/layout.tsx | B | Accessible navigation and stable preferences | Shared shell and language/theme initialization |

## Screen seen

| Route | Actual width | Data state | What happened |
|---|---|---|---|
| / | 1440, 390 | Static, light/dark | Complete poster, hydrated preferences, zero document overflow |
| /feed | 1440, 390 | Actual API failure | Failure and retry appeared, not empty results |
| /feed | 390 | Browser-memory synthetic loading/empty/populated | Three skeletons, distinct empty copy, long unbroken titles wrapped; zero document overflow with populated fixture |
| /feed/preview | 1440, 1024, 768, 390, 320 | Six clearly fictional records | Three/two columns and editorial list; zero document overflow |
| /feed/preview | 390 | PT, EN, ES selected through UI | Localized labels/headings, zero document overflow, working Papers selection |
| /feed/preview/98 | 1440, 390 | Authored translated source summary | Shared reader visible, zero document overflow |
| /articles/1 | 390 | Actual API failure | Retry displayed with feed-oriented wording |
| /articles/1 | 390 | Browser-memory unavailable/pending/failed fixtures | Distinct messages and original alternative; title reduced to “Leitura”; choice restored focus to summary |
| /articles/194 | Client navigation | Browser-memory original fixture | Opened from the seventh loaded feed item; return link lost that item and reset scroll |
| /feed/preview/9003 | 1440, 390 | Invalid preview ID | Default English Next 404 with no product recovery navigation |
| /brand | 1440, 390 | Static study, light/dark | One identity treatment at a time, zero document overflow |

The initial invalid preview ID was recognized as a 404 and excluded from populated-reader measurements; the valid `/feed/preview/98` was then inspected. A long-title check whose viewport reset to 1195px after client navigation was excluded from mobile evidence and repeated at an actual 390px.

Synthetic responses were intercepted only in the audit tab's `window.fetch`, explicitly labeled `SYNTHETIC UX AUDIT`, and removed afterward. They validate presentation behavior, not Go admission, stored translation readiness, model quality or factual accuracy. No records were published or written to the database.

## Findings by priority

Ten confirmed findings: **0 P0, 2 P1, 8 P2**. Optional copy/taste proposals below are separate from this count.

### F01 · P1 · Light-theme accent text fails contrast on surfaces

**Evidence:** `apps/web/src/app/globals.css:37`, `:78`, `:249`, `:282`, `:298`. The light accent `#087d65` against card/header/menu surface `#e7eeea` measures **4.31197:1**. Original-source links are 14px; topic labels are 12px. Selected topic text and menu text can use the same pair. The same accent on page background measures 4.70928:1, so inspecting only the page misses the failure. Dark accent/surface measures 10.29687:1.

**Impact:** small actionable text is harder to read in the light theme. Normal-size text requires at least 4.5:1 under [WCAG contrast minimum](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html). Branding and inactive-component exceptions do not excuse active links.

**Recommendation:** darken the light accent token enough for both surface and background, with margin above the threshold. Keep the mint identity and check hover, pressed, focus and selected states. **Effort:** small. **Acceptance:** measured text pairs meet the threshold in both themes, including card links and selected language options.

### F02 · P1 · Returning from reading loses appended publications

**Evidence:** `apps/web/src/components/article-feed.tsx:18`, `:27`, `:110`; `apps/web/src/components/article-reader.tsx:57`. Browser reproduction: load six synthetic items, append item 194, focus its title and press Enter, wait for `/articles/194`, then activate “Voltar ao feed”. The feed returns with six items, item 194 absent, and `scrollY = 0`. The mounted page owns pagination state; the return link navigates to a new first page.

**Impact:** a reader cannot resume the list they were exploring. This is separate from the existing in-page refresh anchoring, which already addresses a different transition.

**Recommendation:** preserve a tab-memory feed snapshot, pagination cursor and return anchor across reading navigation, then reconcile publication visibility through Go before showing stale records. Do not make a client cache authoritative for withdrawn content. **Effort:** medium. **Acceptance:** page-two article → return restores the relevant list and position, while withdrawal/failure and platform-language changes follow explicit rules. Browser Back and the visible return link should both be tested; this round verified only the visible link.

### F03 · P2 · Mobile header spends too much space on utilities

**Evidence:** `apps/web/src/components/site-header.tsx:28`; `apps/web/src/app/globals.css:240`, `:261`, `:267`. At 390px the live feed header is **218.19px** tall; the preview header is **226.19px**. Disabled account buttons wrap onto another utility row, followed by another row containing only “Feed” in the real reader/feed shell.

**Impact:** returning readers repeatedly pass controls that provide no current value before reaching news. Theme, locale and account placeholders compete with navigation.

**Recommendation:** retain the approved single rounded header and account position, but make the narrow-screen arrangement deliberate. Options: (1) retain both account placeholders and compact layout; (2) show one quiet availability message until accounts exist, freeing more space. Recommend option 2 for density, **subject to Bryan's choice**, because signed-out account affordances were previously requested. Keep all three theme choices accessible. **Effort:** small/medium. **Acceptance:** agree on a mobile header-height budget and verify real content starts earlier without hiding functional preferences.

### F04 · P2 · Topic destinations disappear into a clipped horizontal lane

**Evidence:** `apps/web/src/app/globals.css:245`, `:246`; `apps/web/src/components/feed-preview-content.tsx:40`. At 1024px, “Ciência” is only partially visible and later destinations are offscreen. At 390px only the first subset is visible. Papers can be reached: activating it scrolled the lane to about 290.5px and yielded one record. This is **navigation discoverability**, not document overflow or a blocked filter.

**Recommendation:** give the topic lane its own full row at the width where it becomes cramped; alternatively add an explicit overflow affordance. Prefer reflow using the existing header before adding a menu component. Preserve the distinction between topic and content type. **Effort:** small. **Acceptance:** at 768/1024/1440px and on touch, readers can discover remaining destinations; keyboard focus remains visible. Production taxonomy/filter behavior is still issue #11, not implemented by this preview.

### F05 · P2 · Metadata and explanation outweigh the article

**Evidence:** `apps/web/src/components/article-feed.tsx:192`; `apps/web/src/components/feed-preview-content.tsx:50`, `:75`; `apps/web/src/app/globals.css:151`, `:288`, `:306`. Preview cards repeat original language, displayed-language status and a language disclosure. A 390px preview card is **555.73px** tall. The preview's first headline starts at **847.01px**; the long-title preview reader's summary starts at **1000.86px**. Those last two measurements include demo notices and **must not be presented as production-feed measurements**. The synthetic populated production feed's first headline starts at **643.01px** with its real translation-unavailable notice and long fixture title.

**Impact:** the interface reads like a checklist of implemented features instead of a publication. Honest disclosures are necessary, but repeated delivery makes them less likely to be read.

**Recommendation:** keep source/date, headline, summary and original link legible. Consolidate reading-language state into one clearly labeled disclosure. Keep translation attribution when present; move detailed policy explanations into an optional disclosure after a short visible scope statement. In the development preview, keep “fictional/demo” visible while collapsing the extended mechanics explanation. Label the reader as a source summary before prose, rather than explaining its scope only afterward. **Effort:** medium. **Acceptance:** earlier headline/prose positions on the same records, with no removed provenance, fictional-data warning or translation label.

### F06 · P2 · Unavailable translation removes the publication identity

**Evidence:** `apps/web/src/components/article-reader.tsx:91`; `apps/web/src/lib/reading-contract.ts:1`. When `content` is null, the heading becomes “Leitura”. Reproduced for unavailable, pending and failed fixtures. Source/date survive, but neither identifies the chosen headline. Recovery actions themselves work and retain focus.

**Recommendation:** preserve an admitted original title or a last-confirmed title explicitly associated with its language/version. Options: extend the Go response with separately admitted original-title metadata, or retain navigation context temporarily. Prefer the Go-backed option for direct links and permission consistency; discuss the contract before implementing it. **Effort:** medium. **Acceptance:** direct navigation and feed navigation keep a meaningful identity without displaying unadmitted text or implying a translation exists.

### F07 · P2 · Invalid routes fall back to an English, disconnected 404

**Evidence:** `apps/web/src/app/feed/preview/[id]/page.tsx:13` calls `notFound`; no application `not-found.tsx` exists. An invalid preview ID rendered “This page could not be found.” with no branded header or route back. This differs from the localized unavailable-publication state for valid numeric IDs.

**Recommendation:** use the existing shell and dictionary in a route-aware not-found view with one clear recovery link. **Effort:** small. **Acceptance:** invalid article paths, unknown paths and absent development-preview records recover in the selected interface language; preserve correct status semantics.

### F08 · P2 · Copy describes the wrong scope or an old implementation state

**Evidence:** `apps/web/src/components/article-reader.tsx:49` reuses `loadFailure/loadFailureDetail` from `apps/web/src/lib/i18n/messages.ts:59`. A single-article failure says the *feed/publications* could not load. `messages.ts:123` still groups internal reading and translation together as “em preparação”, although the summary reader was merged.

**Recommendation:** separate article failure wording and distinguish implemented summary reading from pending translation, while retaining the fact that real published content is withheld. **Effort:** small. **Acceptance:** all three locales describe the actual surface and availability consistently. Proposed exact wording is below; no copy was silently replaced.

### F09 · P2 · Skeleton geometry understates the loaded content

**Evidence:** `apps/web/src/components/article-feed.tsx:204`; `apps/web/src/components/article-reader.tsx:53`; `apps/web/src/app/globals.css:170`, `:173`, `:315`. The feed skeleton has one 32px title block and two short summary lines. Observed desktop titles use about 94–125px and cards include additional attribution/actions; the reader reuses the feed-row placeholder despite a different hierarchy. Synthetic delayed loading confirmed the actual three-row skeleton branch.

**Impact:** placeholder shape does not prepare the reader for the final layout. This is a confirmed structural mismatch; **CLS magnitude was not measured**.

**Recommendation:** adapt the existing skeleton structures to feed/reader roles, reserving representative title, tools and attribution space without forcing every real card to a fixed height. Keep static skeletons and reduced-motion behavior. **Effort:** small/medium. **Acceptance:** compare delayed loading with short/long/missing-summary fixtures and measure layout shifts on a production build before claiming a performance target.

### F10 · P2 · Several standalone links have thin touch targets

**Evidence:** `apps/web/src/app/globals.css:102`, `:132`, `:133`; `apps/web/src/components/brand-study.tsx`. At 390px: “Conhecer o projeto” measures 16.5px high, “Explorar o feed” 20px, footer About 14px, and the brand-study return link 16.5px. Theme, source and main action buttons already provide 44px targets.

**Recommendation:** increase the clickable padding on standalone links while preserving editorial typography. **Effort:** small. **Acceptance:** target 44px for these separate actions and verify nearby focus outlines do not overlap. This is a usability recommendation, **not an automatic WCAG failure**: [WCAG 2.5.8](https://www.w3.org/WAI/WCAG22/Understanding/target-size-minimum.html) has a 24px minimum with spacing/inline/equivalent exceptions; 44px is the enhanced target.

## Anti-slop judgment

The identity is specific enough to preserve: the electric N, Tektur wordmark, Archivo/Inter contrast, green paper surfaces and mint TECH EM PAUTA poster form a recognizable system. Three/two-column cards with mobile editorial rows follow the accepted product direction. There is no justification for replacing this with gradients, glass, arbitrary illustrations, a new font or a component-library template.

Four unresolved catalog patterns account for the judgment deductions:

| Catalog | Confirmed expression | Direction |
|---|---|---|
| 5 · Duplicated data | Original/display language appears in multiple preview-card regions | One concise language/provenance unit, with details on demand |
| 20 · Page explains itself | Long demo mechanics before any headline | Keep explicit fictional status; progressively disclose mechanics |
| 38 · Secondary control louder than the piece | Mobile utility/header footprint before reading | Reduce utility chrome and preserve article emphasis |
| 44 · System scrollbar and sideways list | Topics clipped within a crowded desktop header | Give destinations sufficient room and a discoverable overflow path |

The selected mint poster is an **accepted brand artifact**, not evidence for replacing it under the catalog's synthetic-cover warning. The 650ms circular theme reveal is an accepted, documented exception to ordinary control timing; preserve it and its immediate reduced-motion fallback. Do not add entrance animation to news text.

### Taste and copy proposals, not applied

These proposals use the Visant Copy emphasis on concrete tasks and reduced repetition, while retaining Acelera News's editorial voice rather than importing Visant marketing slang.

| Key | Before, PT-BR | Proposed PT-BR | Why |
|---|---|---|---|
| heroFirst/Second/Accent | “O mundo tech / não espera. / Acompanhe.” | “Acompanhe tecnologia / do Brasil / e do mundo.” | Names the task and scope; optional, preserve the current headline if preferred |
| projectFirst/Accent | “Menos abas abertas. / Mais contexto.” | “Notícias, pesquisas / e suas fontes.” | Replaces a familiar slogan formula with the actual deliverable |
| readingTranslation | “Leitura interna e traduções estão em preparação. Os originais continuam acessíveis.” | “A leitura interna apresenta o resumo permitido pela fonte. Traduções ainda estão em preparação.” | Separates implemented scope from pending work; public content availability still needs its own truthful notice |
| article load failure | “Não foi possível carregar as publicações.” / “O feed está indisponível no momento. Tente novamente em instantes.” | “Não foi possível abrir esta publicação.” / “Tente novamente ou volte ao feed.” | Names this operation and offers recovery |
| original-language card metadata | “Idioma original: português (Brasil)” plus another original-text status | One language status; retain original language inside its disclosure | Less repeated chrome, same information |
| reader scope | “Resumo da fonte” after prose plus long explanation | “Resumo da fonte” immediately before prose; “Texto completo na fonte original.” nearby | Sets the expectation before reading |

Avoid treating paired short phrases as proof of AI authorship. The issue is their accumulation and lack of specific information. No copy or layout change above was accepted merely by being recommended here.

## Detector results and limits

| Check | Result | Interpretation |
|---|---|---|
| Killer `--roots` | No shared root with static findings; five local title separators | Shared shell still has runtime UX issues; static roots are not sufficient |
| Killer `--report` | Surface/screen table supplied; gate closed | Initial report pass ran three detectors; final persisted-report pass ran all four, with five copy findings |
| Impeccable installed launcher, direct `detect --json apps/web/src` | `[]`, exit 0 | Required detector executed separately; not a full runtime/accessibility pass |
| Token fallback | Zero | Raw-token use is consistent; numeric contrast is not checked |
| Wrapper copy extraction | Five `pipe-separator` findings in route metadata | Style preference in browser titles; no demonstrated reading blocker |
| Copy lint, direct on dictionary + consumer files | Nine occurrence groups | Six middle-dot occurrences, two negative-definition warnings, one repeated-credibility warning |
| Chrome/noise | Zero | Did not identify the measured header footprint |
| Motion lint, target `apps/web/src`, JSON | Zero | Existing CSS duration/easing tokens and guarded animations retained |
| Refine scan, target `apps/web/src` | Zero in 21 files | No charts/gauges to assess; not an endorsement of information hierarchy |
| Distribution scan, `apps/web` | Missing sitemap and robots, no HIGH | Already intentionally deferred until deployment origin/policy is agreed |
| `corta`, `main`, 390px | Zero on landing, preview feed and preview reader | No clipped text/stacked overlays identified in these regions |
| `ritmo`, `main`, 390px | Zero landing; 12 feed and 2 reader candidates | Different semantic groups compared as siblings; not fourteen confirmed spacing defects |
| Document overflow | Zero in listed observed cases | Does not mean horizontal topic navigation is discoverable |
| Source diff checks | `git diff --check` | Documentation validation only; no application change or build claimed |

The wrapper invokes `npx impeccable`, while the available installed skill has its own launcher. Discovery was inconsistent: the root pass reported four detectors, the first report pass reported three, and the final pass against this persisted report ran all four. The direct installed detector also succeeded. The final gate remains closed on the five metadata punctuation findings; no all-green gate is claimed.

### Detector triage and changes

No scanner code, baselines, ignores or exceptions were modified. Wrapper copy extraction misses some dictionary tuples that the direct dictionary scan sees. The repeated “real” warning counts three translations of one warning as if they were repeated claims in one page. The two negative-definition warnings target safeguards that intentionally distinguish fictional content and limit truth claims; do not delete those safeguards to satisfy a tone detector. Middle-dot/pipe punctuation is a stylistic finding, not evidence of AI authorship. Any future scanner change should add fixtures for multilingual tuples and safety/provenance disclosures before broadening suppression.

The runtime spacing candidates compare title/summary proximity (12px) with metadata/tool gaps (16px), or reader tool spacing with prose labels. Those are different roles, so the candidate count is not a defect count. The actual density problems are F03/F05, supported by screenshots and measured positions. Initial scanner injection had a syntax error in the temporary audit harness; it was corrected and the scans rerun successfully. No clean result is attributed to the failed attempt.

## Twelve T2 questions and fixed block

| Question | Evidence and consequence |
|---|---|
| Q1 · Who needs this? | A community reader can open `/feed` without an account (`feed/page.tsx:13`). Put content ahead of future account affordances; F03. |
| Q2 · Available data or needed information? | Card original-language metadata plus preview reading status repeat related facts (`article-feed.tsx:196`, `feed-preview-content.tsx:75`). Consolidate, F05. |
| Q3 · Can one sentence replace it? | The reader summary may be one paragraph, but attribution, language and original access justify the route (`article-reader.tsx:90`). Reduce preamble, not the route. |
| Q5 · What decision does it produce? | Headline opens internal reading; source link opens the publisher (`article-feed.tsx:193`, `:197`). Keep both meanings visually distinct. |
| Q6 · What deserves the greatest weight? | Article headline is the decision axis, not a numeric KPI (`article-feed.tsx:193`). Reduce surrounding chrome rather than inventing relevance scores. |
| Q7 · Answer or raw material? | Title/summary is explicitly admitted source material, not independent evidence or a full-text mirror (`article-reader.tsx:117`). Place the scope label before the prose. |
| Q8 · Which defaults are defensible? | Device theme, cookie interface locale and platform-derived reading choice are accepted (`layout.tsx:29`, `reading-preferences.tsx:14`). Preserve them and the reset contract. |
| Q11 · Where could it lie? | A translation without content must not look ready (`reading-contract.ts:36`). Synthetic unavailable/pending/failed states remained distinct; retain that honesty while restoring identity, F06. |
| Q12 · Failure or zero? | Actual API failure rendered retry, while an isolated empty response rendered empty copy (`article-feed.tsx:143`, `:151`). Preserve this distinction. |
| Q13 · Which promise lacks backing? | Landing still groups internal reading with pending translation (`messages.ts:123`). Disabled accounts honestly say “Em breve” but spend attention, F03/F08. |
| Q16 · How many pixels before content? | At 390px: live-shell header 218px; synthetic live-feed headline y643; preview headline y847. Different datasets/notices are reported separately. F03/F05. |
| Q17 · What happens with worst-case content? | Long unbroken synthetic title wrapped at actual 390px without document overflow; returning from an appended item lost the window. Responsive geometry passes that fixture; continuity fails F02. |

| Fixed question | Evidence and consequence |
|---|---|
| F1 · Reuse | Header, ArticleRow and ReadingView are shared; Radix icons already exist. Reuse these before introducing a new design-system component. No dependency was added. |
| F2 · Consistency | Tokens are centralized in `globals.css:1`, but F01 proves consistent tokens can still be inaccessible. Keep identity while adjusting the actual light pair. |
| F3 · Responsive/performance | 320/390/768/1024/1440 widths were measured where listed. No production CWV/INP/CLS or low-end device result exists; this answer is incomplete. |
| F4 · Progressive flow | Landing → lower CTA → feed → title → source summary → original publisher. Open access works; actual public content remains withheld and return continuity fails. Prioritize the reading loop. |
| F5 · Hide/compact/iconize | Compact duplicated language metadata and disclose demo mechanics; consider hiding inactive account placeholders by agreement. Keep source identity, original link and translation/fictional labels visible. No fabricated pixel savings are promised. |
| F6 · Highest leverage | First contrast (small), return continuity (medium), then header/topic reflow (small/medium). More animation and a rebrand do not resolve these tasks. |

F6 detail status: keyboard/focus **partially verified**; loading geometry **needs work**; reversible writes **not applicable**; loading/empty/error separation **verified within stated fixtures**; truthful data states **verified within fixtures**; latency **not production-measured**; motion **static scan plus previously documented guards, no fresh complete runtime matrix**; chrome density **needs work**; primary-action clarity **partly obscured by utilities**; defaults **documented**; return position **fails visible return link**; copy/recovery **needs F08**. Native screen-reader behavior remains unverified.

### Score calculation

- Gate: **0/20**, because the final four-detector gate retains five copy style findings. Earlier wrapper discovery inconsistency is recorded separately.
- Judgment: **24/40**, four unresolved catalog patterns at four points each.
- Interrogation: **36/40**, twelve questions and six fixed checks answered, with four points withheld for incomplete production-performance/assistive-technology evidence.

Total **60/100**, provisional. This is a process score, not a measured user-satisfaction metric. The historical 80/100 in the foundation audit used a different, mostly empty target and is not a trend comparison.

## Recommended increments

1. **Functional reading loop:** `$impeccable harden` for F02/F06/F08. Use issue #23 for the quality work, and discuss any Go reading-contract extension before implementation. Verify the loaded window, anchor, publication withdrawal and original-language fallback.
2. **Accessibility:** `$impeccable colorize` for F01 and `$impeccable adapt` for F10. Adjust existing tokens/targets; test both themes and selected states.
3. **Density and discoverability:** `$impeccable distill` plus `$impeccable layout` for F03/F04/F05/F09. Agree on account-placeholder treatment; keep the chosen poster/fonts/header identity. Keep topic behavior within #11 until the production model is designed.
4. **Recovery and editorial copy:** `$impeccable clarify` / `$impeccable harden` for F07/F08, then review optional headline proposals with Bryan. Preserve factual disclaimers rather than mechanically obeying punctuation/tone detectors.
5. **Finish:** `$impeccable polish`, followed by one bounded visual confirmation across the same records, themes and viewports. Run frontend lint/types/build after implementation, with dev stopped before build. Measure production performance on a separate, appropriate run.

## Evidence artifacts

- [Preview mobile screenshot](ux-ui-2026-12-10/feed-preview-mobile.png): fictional data; header and notice footprint.
- [Preview at 1024px](ux-ui-2026-12-10/feed-preview-1024.png): fictional data; partially visible topic destination.
- [Reader mobile screenshot](ux-ui-2026-12-10/reader-preview-mobile.png): fictional data; attribution/tools preceding summary.
- [Measured geometry and contrast](ux-ui-2026-12-10/measurements.json): selected valid observations, with actual widths and fixture scope.

## Not verified

- Real published source/translation records; candidates remain withheld. Browser fixtures do not exercise backend publication or permission checks.
- VoiceOver/NVDA, screen-reader announcements, full keyboard order/traps, forced colors, browser zoom/text scaling and a cross-browser/device matrix.
- A complete fresh reduced-motion/native theme-animation matrix; source guards and motion lint were inspected, but prior audit evidence is not a new runtime pass.
- Production build performance, bundles, font transfer cost, CWV/INP/CLS, slow networks and low-end devices. The existing dev server was not stopped or rebuilt for this review.
- Browser Back restoration, background polling/update overlay interactions, concurrent tabs, withdrawal while returning from reading and all pagination failure combinations in this round.
- Public deployment, real sharing crawlers, robots/sitemap policy or notification/account flows. No deployment, paid calls, GitHub changes or push occurred.

Questions skipped: this review makes concrete recommendations but applies no UX/product decisions. Account-placeholder treatment, optional headline changes and the original-title contract should be decided during their implementation increments.
