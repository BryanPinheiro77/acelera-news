# Visant Killer: landing preview revision (#58)

**Tier:** T2 route. **Author score:** 76/100. **Disposition:** ready for the
existing PR Reviewer's assessment, not publication approval.

Score: gate 0/20 because the aggregate runner skipped its npm-based Impeccable
invocation, judgment 40/40, interrogation 40/40, minus four for limited device and
assistive-technology verification. The installed standalone Impeccable binary ran
separately with zero findings. This author audit is not an independent review.

Bryan explicitly requested the design/content/motion revision after inspecting
the preview, so these changes do not require another taste-selection round.

## Surfaces

| File | Surface (A/B/C) | Business variable it moves | Notes |
|---|---|---|---|
| apps/web/src/app/page.tsx | A | Progression from introduction to open reading | Explain News/Papers, sources and current limits before asking for an account. |
| apps/web/src/components/landing-recent-news.tsx | A | Trust in a reading sample and recovery from failure | API-owned publications, bounded read, honest pending/error/empty states. |

The landing and product both offer topic-based news/research reading with original
sources. There is no onboarding or pricing surface; neither is invented here.

## Screen seen

| Route | Width | Data state | Observation |
|---|---|---|---|
| / | Safari desktop, user captures | Fictional pending then ready | Rounded loading panels differ from final editorial cards; user cannot perceive scroll reveals. |
| / | 1440, 390 | Fictional long/short ready, light/dark | Author opened production-build captures; News/Papers hierarchy, mobile list and expanded reading/FAQ sections inspected. |
| / | 1195, Orca browser | Fictional ready | Controller marker ready, reduced motion false, 19 pending below-fold blocks, zero document overflow; scrolled the page. |

Static screenshots cannot prove motion quality. The browser regressions separately
check hero calls, deferred below-fold content, triggered entrances, cover hover,
active reduction, no-JavaScript reading and skeleton/result geometry.

## Confirmed defects and changes

| Finding | Evidence | Change |
|---|---|---|
| Loading promises the wrong container | User's two captures; FeedSkeleton's default rounded desktop surfaces | Parameterize the existing skeleton with editorial geometry and metadata/headline/body/footer lines. |
| Scroll trigger is too coarse | Previous controller observes a whole tall project section | Observe individual introductions, topic rows and reading/FAQ blocks near the viewport edge. |
| Hero text has no entrance | Previous controller targets only cover-stage | Sequence six readable hero blocks with shared tokens. No per-character effect. |
| Cover entrance rejected | Explicit preview feedback | Remove scripted cover entrance, preserve static composition and hover. |
| Presentation omits working reading areas | Existing landing only describes broad coverage | Add News/Papers entry points, reading principles and practical disclosures. |
| Decorative masthead overstates chrome | Uppercase source and accent-colored rules in the prior revision | Sentence-case source names and neutral double rules; headline remains the scan axis. |

The electric N, Tektur wordmark, Archivo/Inter, mint cover, themes, hero headline,
open-feed routes and source links remain established constraints. No new library,
component system, fake metrics, publisher artwork or activity claim is introduced.

## Gate and side checks

| Check | Result / scope |
|---|---|
| Aggregate killer-scan | Token fallback, visible-copy extraction and chrome noise passed; npm-based Impeccable skipped as unavailable. |
| Standalone Impeccable | Zero findings on landing page/controller/news and global CSS. |
| Copy lint | Complete interface dictionary passed; new pt-BR/en/es text uses the existing dictionary. |
| Motion/refine source scans | No findings in scoped controller checks; not proof of perceived motion. |
| Distribution | No sitemap/robots found; recorded for production SEO, not silently added as infrastructure scope. Existing metadata/OG remains. |
| Frontend | ESLint, installed Next type generation/TypeScript, 32 Node tests and production build passed. |
| Browser | Chromium/WebKit synthetic production-loopback runs cover all landing and existing reader journeys. Seventeen cases passed in the final full run. The Chromium motion assertion raced the asynchronous preference event; it was corrected to require an actual cancellation call and both motion cases passed on rerun. No application code changed for that correction. |
| Geometry/accessibility | 390/1000/1440 layouts, both themes, long/short/missing data, keyboard retry, no-JS disclosure and automated main-region Axe checks. |

The aggregate scan does not extract every dictionary value from dynamic message
access, so the separate dictionary lint is necessary. No detector rule was changed
and no mute/ignore was introduced. Three of four aggregate detectors ran; the
missing runner invocation is not presented as a full aggregate pass.

## Interrogation

| Question | Answer and evidence |
|---|---|
| Q1: Who needs this? | A visitor deciding whether to enter News or Papers; page.tsx:51 provides both paths. |
| Q2: Need or available data? | Bryan requested three published items; landing-news.ts:1 reads only the existing public projection. No counters are invented. |
| Q3: Could one sentence suffice? | A sentence cannot open the two reading areas or explain source rights; page.tsx:51 and :78 provide direct navigation and reading context. |
| Q5: What decision results? | Open news, explore papers, or inspect a specific headline; page.tsx:55 and :60, landing-recent-news.tsx's ArticleRow. |
| Q6: What deserves weight? | The headline, not a metric: globals.css article-row heading rules and landing H3 weight. There is no numerical scan axis. |
| Q8: Defend the default | News limit three, Go ordering, after full project; landing-news.ts and ADR0039. No frontend ranking. |
| Q11: Where could data lie? | Missing dates, unprepared translations and fictional previews; ArticleRow labels unknown/missing values, and no production fixture fallback exists. |
| Q12: Backend failure or zero? | landing-recent-news.tsx:10 models separate failure/ready states; browser test holds a request then sends503 and keyboard retries. Empty success omits the section. |
| Q13: What exceeds proof? | Automatic publication and translation generation are not live. New FAQ explicitly says preparation; dictionary landingAnswerNext. |
| Q16: How far to data? | News remains after the full project by Bryan's choice. Direct News/Papers links now appear inside that presentation, page.tsx:51. |
| Q17: What disappears? | Only the News sample on empty success; the introduction and direct reading links remain server-rendered, page.tsx:44 and :78. |
| Q26: Who maintains this? | Existing Next presentation, CSS tokens and landing browser regressions; no scroll-position React state or motion dependency. Controller lines52-68 register only added/removed reveal subtrees. |

### Fixed block

- F1 reuse: ArticleRow, FeedSkeleton, Arrow library icon, Link, dictionaries,
  theme system and native details are reused. Skeleton gains a consumer variant;
  its default feed behavior remains unchanged.
- F2 consistency: shared palette/type/radius/easing tokens; editorial ready and
  pending containers share one CSS rule. The mint cover remains the focal artwork.
- F3 responsiveness/performance: document overflow is checked at390/1000/1440;
  no per-frame JS. Two tiny normal/reduced Chromium anchor probes recorded no
  LoAF entries or reduction leaks; INP was disabled, not measured as null/zero.
- F4 progression: introduction, News/Papers choice, sample, reading/source
  explanation, practical questions, final feed action. Value precedes account
  access; no sign-up gate is introduced.
- F5 compacting: detailed account/content/status answers stay behind native FAQ
  disclosures; source/date/translation labels remain visible where decisions need them.
- F6 missing proof: live publication evidence and production/browser telemetry
  remain prerequisites for service claims. Ornament cannot substitute for them.

## Copy before / after

| Before | After |
|---|---|
| Em construção. Primeiras fontes em preparação. | Feed e leitura disponíveis. Publicações em preparação. |
| No explanation of News/Papers entry points | Notícias: Lançamentos de software, segurança e negócios. Acompanhe as mudanças e abra a fonte pra conhecer os detalhes. |
| No practical status answer | Publicação automática e geração de traduções ainda estão em preparação. Contas, interesses por assunto e notificações vêm em etapas futuras. |

The existing hero headline is retained. New public text is localized in all three
accepted languages. No unrelated clean text was rewritten for stylistic preference.

## Not verified

No independent assessment of this revision yet, Firefox execution on this host,
physical touch device, screen-reader session, manual Safari inspection by the
author, production p75/INP, peak memory or live-data behavior. All preview data is
explicitly fictional. Automated Axe is not full accessibility certification.
Full Go/SQL suites were not repeated for untouched backend code. The demonstration
proxy delays only the loopback fixture and is outside the repository.

Bryan subsequently selected rounded desktop News cards. Ready cards and loading
skeletons now share the existing panel-radius token; mobile retains the editorial
list. Headline/source hierarchy and the matching geometry remain unchanged.

## Subsequent timing clarification

Bryan then requested one final headline period, a simpler cover entrance and
scroll motion starting farther inside the visible viewport. The controller now
uses a 128px inset, cover translation/opacity only and individual News/loading
row targets. The latest timing regression checks a pending block at 80px inside
the viewport, reveal at 200px, and independent first/third mobile-card arrival.
Earlier no-cover/group-list descriptions above record the prior audit iteration.

## Product-presentation correction (2026-12-15)

User captures confirmed three presentation defects: format descriptions implied
topic separation, the reading description emphasized leaving the site, and
asymmetric coverage/FAQ columns created unused space. Decorative format-heading
rules were also explicitly rejected. These were corrected at their shared layout
roots: one full-width coverage group with a two-column topic grid, three reading
principles below their introduction, and full-width FAQ rows below the heading.
News/Papers headings now use spacing and type without top rules.

| Before | After |
|---|---|
| Acompanhe as mudanças e abra a fonte pra conhecer os detalhes. | Abra a notícia para ler no Acelera News. |
| Pesquisas em uma área própria, com os assuntos que elas atravessam. | Pesquisas científicas sobre esses mesmos temas, em uma área dedicada. |
| O texto completo fica aqui? | Posso ler sem sair do site? |

The answer now starts with internal reading and names available summaries and
abstracts, retaining reproduction permissions and the original link. This fixes
positioning without claiming full-text mirroring or changing source admission.
The surface remains acquisition, measured by progression into open reading;
scope and status claims still follow the existing product/backend contracts.

The author opened updated desktop-dark and mobile-light production captures and
checked the Orca page: controller hydrated, format rule 0px, coverage full-width,
FAQ block layout and document overflow 0 at 1195px. Existing browser geometry checks
cover 390/1000/1440 and both themes. Scoped Impeccable and dictionary copy lint
passed. These extend the author evidence, not the independent assessment or score.
