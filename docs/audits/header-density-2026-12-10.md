# Header density and interaction audit

Historical proposal. See the [accepted refinement and verification](header-simplification-2026-12-11.md) and ADR 0016 for the subsequent implementation.

**Status:** proposal, not implementation. **Baseline:** `bd3c69e`, the issue #23
worktree and open PR #36. **Focus:** frontend detail, cognitive load and reading
usability, prompted by Bryan's cropped header screenshot. This is not a proposal
to split the accepted Next.js frontend into independently deployed applications.

The previous increment corrected contrast, navigation continuity and several
layout defects, but preserved the visible utility groups. The new finding is
that fitting every control still leaves too many competing groups before news.
Functional correctness and visual economy require separate judgments.

Applied the Visant Killer declutter workflow and Impeccable distill principles.
No agents were delegated. The focused noise detector returned zero on six shared
header/feed/reader components; the visible accumulation below still needs design
work. No new aggregate score is assigned for this narrower review, and the prior
process score should not be read as a usability-study result.

## Surfaces and measured evidence

| Surface | Class | Reader outcome | Evidence |
|---|---|---|---|
| Preview feed/header | B: reading | Find a relevant publication quickly | Topic navigation plus global preferences |
| Live feed/header | B: reading | Reach published records without an account | Global preferences and inactive account placeholders |
| Article reader | B: reading | Understand the source summary and choose a reading language | Global and article-specific language controls |
| Preference disclosure | C: trust-sensitive state | Understand what a platform-language change affects | Interface and default reading language share the preference |

The existing dev server was inspected at actual viewport widths after fonts
loaded. Preview records remain explicitly fictional. Counts use visible elements
(`checkVisibility()`), excluding controls inside the closed language disclosure.
Bounding rectangles alone initially counted hidden form options; those preliminary
counts were discarded. Counts describe visible targets, not measured decision
time, abandonment or user error rates.

| Route | Width | Header height | Visible active targets | Visible disabled buttons | Document overflow |
|---|---|---|---|---|---|
| /feed/preview | 390px | 210.19px | 13 | 2 | 0px |
| /feed/preview | 320px | 302.19px | 13 | 2 | 0px |
| /feed/preview | 768px | 129.19px | 13 | 2 | 0px |
| /feed/preview | 1440px | 76px | 13 | 2 | 0px |
| /feed | 390px | 110.19px | 5 | 2 | 0px |
| /feed/preview/98 | 390px | 110.19px | 5 | 2 | 0px |

The thirteen active preview targets are the logo link, eight topic/type buttons,
the platform-language disclosure and three theme choices. They represent different
tasks and frequencies. The live product does not yet have the preview's topic
navigation, so its smaller count must remain separate.

## Prioritized findings

### D1 · P1 · Reading and occasional preferences have similar prominence

`apps/web/src/components/site-header.tsx:20` mounts language, three theme options
and account placeholders beside the reading navigation. At 390px they form a dense
utility row; the preview then adds two topic rows. At 320px the header grows to
302px. Reducing font size or shrinking the existing 44px theme targets would make
the controls harder to use without resolving this hierarchy.

**Recommendation:** one labeled Preferences entry for the global language and
existing custom System/Light/Dark selector. Keep the device-based default and
current persistence/reduced-motion contracts. Occasional settings cost an extra
tap; the primary reading surface gains a clearer starting point. Validate that
tradeoff, rather than claiming all tasks become faster.

### D2 · P1 · Unavailable account actions spend useful reading space

`site-header.tsx:24` renders two disabled buttons, each with an “Em breve” line.
They honestly disclose availability but provide no present action. Removing their
borders in the earlier increment reduced decoration, not their footprint.

**Recommendation, requiring a product choice:** omit these placeholders until an
account action works, or retain one quiet availability statement outside the
reading header. When authentication exists, account access remains at the far
right after preferences, honoring the accepted ordering. This proposal does not
select an authentication mechanism or silently reverse the earlier account brief.

### D3 · P2 · Wrapping every topic makes header size depend on taxonomy

`apps/web/src/app/globals.css:247` wraps the entire preview topic list, while
`apps/web/src/components/feed-preview-content.tsx:20` derives the destinations from
all fixture topics. More topics or longer translations create additional rows.
The earlier clipping fix made the destinations discoverable but revealed this
scaling cost.

**Recommendation:** on mobile, use a clear subject chooser showing the current
selection, with the complete list on demand. At wide widths, keep useful topic
shortcuts visible when they fit. Do not hide the reading controls in the same
menu as occasional preferences. Filter semantics and production taxonomy remain
issue #11, not a backend feature added by a visual mockup.

### D4 · P2 · Topic and content type look interchangeable

`feed-preview-content.tsx:18` stores one exclusive selection: all, one topic, or
Papers. Selecting Papers therefore replaces the topic choice. “Todos” in that
same row does not explain which dimension is being reset.

**Recommendation:** distinct subject and type controls with explicit defaults,
for example “Assunto: todos” and “Tipo: todos”. The future model must permit a
paper to have multiple topics. Combining filters, URL persistence and multi-topic
AND/OR behavior require design with Bryan; this audit does not choose those
policies. This is a limitation of the declared demo, not a claim that a production
filter endpoint is broken.

### D5 · P2 · Global and article-specific language need clearer scopes

`apps/web/src/components/language-control.tsx:31` labels the global entry simply
as language. The reader also exposes a publication-language choice at
`apps/web/src/components/article-reader.tsx:100`. Changing the global locale also
clears temporary article overrides under the accepted preference contract.

**Recommendation:** label the groups “Idioma da plataforma” and “Idioma da
leitura”. Inside the expanded global preference, explain the consequence in one
short line, such as “Interface e leitura padrão”. Keep translation availability
honest. Do not add another permanent explanatory paragraph to every card.

### D6 · P2 · A language action is worded mainly as content status

`feed-preview-content.tsx:83` makes “Texto no idioma original: português (Brasil)”
or “Tradução demonstrativa: ...” the disclosure trigger. The chevron helps, but
the text primarily describes content rather than naming the reader's action.

**Recommendation:** use an explicit language control label and concise displayed
value; preserve original/translation attribution as nearby context. For example,
“Idioma da leitura: Português” with the appropriate original/demo/AI attribution
still visible. Keep the headline as the entry to internal reading and the original
source as a separate link. Do not make the entire card one competing click target.

## Two realistic directions

| Direction | Benefit | Cost | Recommendation |
|---|---|---|---|
| A: regroup the current exposed controls | Small change; theme and locale stay one tap away | Preserves most visible choices and unavailable-account footprint | Useful if constant direct preference access is the priority |
| B: Preferences on demand, separate reading filters, defer inactive accounts | Clear separation of frequent reading actions from occasional settings | One more tap to change theme/language; mobile subject selection opens a chooser | Recommended for the reading-first product |

Direction B preserves one rounded header, the electric N and selected typography.
It does not require a component-library migration, new frontend architecture,
provider calls or accounts. The study shown in chat illustrates organization only:
its native form controls do not implement product filtering/persistence, and the
existing custom theme controls would be reused in the application.

## Micro-interaction acceptance criteria for a later increment

- Preferences has an accessible name; keyboard activation, Escape, outside dismissal
  for an actual overlay, and focus restoration have explicit behavior.
- System/Light/Dark remain available with labels and a visible selected state;
  preserve the existing theme reveal and immediate reduced-motion fallback.
- Selecting a subject updates the chooser's visible value; resetting the subject
  does not silently reset content type or reading language.
- Changing platform language keeps the accepted article-override reset behavior
  and explains its scope where the reader makes that choice.
- Popover/sheet placement keeps all options reachable at 320px and with enlarged
  text. Closing one should return focus without shifting the current article.
- Original source, displayed/original languages and translation attribution remain
  accessible. Compactness must not erase provenance or remove real loading/error
  distinctions.
- Prefer an initial mobile closed-header budget around 100–140px as a **design
  target**, then measure with PT/EN/ES, real topic lengths and actual controls.
  This target is not a measured result of the conceptual study.

## Verification and limits

The focused noise scan found zero patterns in the six inspected components.
The browser confirmed the measurements above; these show why a static clean
result does not establish a clear hierarchy. Existing PR #36's Go, PostgreSQL and
frontend CI jobs were separately observed passing; those checks do not validate
this proposed arrangement or replace user testing.

[Measurements](header-density-2026-12-10/measurements.json) record the current
implementation. No application code, ADR, PR or remote branch was changed for this
audit. Application builds are unnecessary for the documentation-only additions.
No screen-reader, new touch-device/zoom matrix, production-performance or observed
user-efficiency result is claimed. The proposed header has not been implemented
or tested as a real product flow.

Next decision: choose whether global preferences should move behind one entry
and whether inactive accounts can leave the reading header. Implement the approved
arrangement in a separate increment and verify it with the actual reading flow.
