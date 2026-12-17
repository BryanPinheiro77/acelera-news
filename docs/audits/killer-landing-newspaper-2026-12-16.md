# Killer: landing `/` (newspaper walkthrough)

Historical design audit from the recovered Claude session. The gate, counts and
pending decisions below describe its earlier snapshots, not a final technical
approval of the current branch. Bryan subsequently approved committing the
current presentation on 2026-12-16, including the scoped newspaper typography.
Current verification and independent-review status are recorded in HANDOFF.md.

**Tier** T2 route · **Score** 48/100 at first pass (gate closed); after the fixes below the gate is open (+20) and five of seven slop items are fixed; the interrogation was not re-run, so no new total is claimed · **Verdict** goes to PR only after decision 2 and the fonts question
**Surface** A acquisition (moves: first visit → opening `/feed`)

Branch `feat/landing-newspaper-scroll`, uncommitted. Audited on 2026-12-16 against the
dev server at `127.0.0.1:3107` with the Go API down (recent news in its failure state).

## Pending decision (the user's, not mine)

1. **One picture per spread, not two.** Each spread now shows the same step twice: a real
   screenshot on the left page (`landing-walkthrough.tsx:51`) and a hand-built mock of
   the same screen on the right page (`landing-walkthrough.tsx:82-111`). At 1440px the
   screenshot is about 205px wide, and its text cannot be read (screenshot at 1440×900).
   **Recommendation:** make the right page a large, legible, tightly cropped screenshot
   (tabs + chips; summary block; source/language row) and delete the hand-built mock.
   The left page keeps the story. This removes about 30 lines of JSX and the
   `.paper-photo .demo-*` overrides, and it shows the real product, not a copy of it.
2. **Borrowed density.** The dense layout you chose fills the pages with copy taken from
   other landing sections: coverage briefs (`:54`) repeat `.coverage-list`, the column
   (`:64`) repeats `landingPremise`, `projectDescription` and `landingDirectionIntro`,
   which appear again lower on the same page. The quote box (`:48`) quotes UI labels
   ("Exemplo de seleção de temas") as if they were quotes. **Recommendation:** keep
   the dense grid but write step-specific copy for the quote and briefs (new i18n
   strings, three locales), or drop briefs and column and let the larger screenshot
   fill the space (pairs with decision 1).

## Gate

| Detector | Result |
|---|---|
| impeccable | 0 |
| token (killer-scan fallback; the repo has no `audit:design`) | 0 |
| copy | **1**: em dash, `landing-walkthrough.tsx:63` (`Fig. 01 — …`) |
| chrome noise | 0 |
| motion-lint (side gate) | 1 MEDIUM: `landing-smooth-scroll.tsx:16` `duration: 1.2` (dead: Lenis ignores `duration` when `lerp` is set) |
| repo gates | `npm run lint`, `tsc --noEmit` clean; e2e landing 28/28 (Chromium + WebKit) on the previous build |

## Confirmed slop (not fixed: waiting for the user's OK)

| # | Where | Defect | Fix |
|---|---|---|---|
| 1 | `landing-walkthrough.tsx:63` | em dash in visible copy (gate) | `Fig. 01 · Demonstração…` |
| 2 | `landing-walkthrough.tsx:51` + `public/landing/*.jpg` | screenshot shrunk to ~205px: illegible, reads as texture | crop to one element per step (see decision 1) |
| 3 | `landing-walkthrough.tsx:43` | "Nº 01 ✱ LEITURA ABERTA ✱ 1": "Leitura aberta" says nothing here; number and page repeat each other | `✱ Passo 1 de 3 ✱` (string existed in the previous round) |
| 4 | `landing-walkthrough.tsx:48,54,64` | copy borrowed from other sections; the landing repeats itself (see decision 2) | step-specific copy or removal |
| 5 | `globals.css:475-536` | raw `rgb()`/hex inside `.paper-*` rules (`rgb(42 36 32 / .05)` ×5, `rgb(0 0 0 / .1)`, `#a99f8b`, `#11130f`) instead of the `--news-*` tokens declared in `.paper-book` | `color-mix(in srgb, var(--news-ink) N%, transparent)`; add `--news-shadow` |
| 6 | `globals.css:516` + pinned intro | the lifting sheet crosses the pinned heading during a turn (screenshot mid-turn: covers "uma página de cada vez") | more gap between intro and paper, or a larger `perspective` so the sheet lifts less |
| 7 | `landing-smooth-scroll.tsx:16` | dead `duration: 1.2` copied from the portfolio | delete it |

## Kept on purpose

- `corta-scan` **overlay-empilhado** on `.paper-left`: the turned sheets cover the first story by design.
- `ritmo-scan` caption drift (7.2px vs 14.4px, `.paper-caption`): the caption belongs to its picture; tighter is the right grouping.
- `corta-scan` masthead line box 6-7px (`globals.css:482`, `line-height: 1`): no visible cut at 390/1000/1440. Optional: `line-height: 1.1`.

## Outside this change (pre-existing, for the record)

- Hero spans clip 2-3px of their line box (`page.tsx` hero, `corta-scan` at 1000/1440).
- `.landing-direction`: 48px inside a group vs 32px between groups (`ritmo-scan` proximity inverted).

## Interrogation (T2 + fixed block)

```
Q1 Who complains in 48h if the walkthrough is deleted?
   Nobody acts differently: the feed is open without an account (page.tsx closing CTA).
   The section's job is comprehension before the first click, not a function.
   FORCES: it must be short and legible, or it costs scroll for nothing (see F4).
Q3 One sentence version?
   "Choose News or Papers and topics, read the summary here, check source and language."
   The newspaper beats the sentence only if the pictures are readable (slop 2).
Q5 Decision produced? "So I'll open the feed." Only the closing CTA produces it; the
   pinned section has no link out (landing-walkthrough.tsx has no <a>). Acceptable:
   the reading section right after carries "Explorar o feed".
Q6 Heaviest element: the "ACELERA NEWS" masthead (3.35rem, ×3). It decides nothing;
   the step headline should outweigh it. FORCES: masthead smaller than the headline
   on pages 3 and 5, or only on the first story page.
Q7 Answer or raw material? Raw material twice over (mock + screenshot of the same screen).
Q8 Default: the paper starts open on step 1; defended (no cover, per the user).
Q11/Q12 Backend down: recent news shows the failure state, not an empty or zero list
   (e2e "landing separates pending, failed and empty results"). The walkthrough has no data.
Q13 Promise the database does not back: none; the screenshots come from the
   development preview with fictional, labeled content ("Fonte fictícia: demonstração").
Q16 Pixels to the first real content of the section: ~60px of heading, then the paper.
Q17 Where missing: below 900px wide or 620px tall there is no turn (flat pages); on
   390px the section is six stacked pages, about 3,400px of scroll for three steps.
Q18 What it teaches wrong: quote marks around UI labels teach that quotes are decoration.
```

| Fixed | Answer |
|---|---|
| F1 reuse | Reused: Lenis (portfolio config), the repo's i18n, `sr-only`, the dev preview route for screenshots. New: the page-turn engine (no Visant registry piece turns pages; `fold-motion` folds, does not curl). |
| F2 design system | Paper palette lives in `--news-*` tokens but six raw colors escape them (slop 5). Oswald and Libre Caslon are new fonts against the AGENTS.md "Archivo/Inter" rule: needs Bryan's explicit OK. |
| F3 responsive / performance | 390px overflow 0. Turn at 60fps in headless dev (p50/p95 16.7ms). Cost: the curl clones are **880 of 1,265 DOM nodes** and 20 duplicated `<img>`; not measured on a low-end device or in a production build. |
| F4 flow | 1 hero → 2 project → 3 walkthrough (aha: "I can read here") → 4 reading section CTA → `/feed`. Drop-off risk: step 3 on mobile (3,400px). |
| F5 hide / compact | Hide on ≤700px: right-hand mock pages (−~1,700px). Compact: issue bar into one line with the step. Do not hide: the step headline and its paragraph. |
| F6 top three | (1) one legible screenshot per step instead of mock + thumbnail; (2) clone only what bends (mount curl strips on first turn, drop clones' `<img>` decoding until visible); (3) mobile: two pages per step instead of six stacked. |

## Not verified

- Firefox (does not launch on this Mac).
- Production build performance and a low-end GPU; the dev server measurement can be off by 2×.
- Screen reader pass (structure checked: one `<article>` per story, clones `aria-hidden` + `inert`, no duplicate ids).

## After fixes (same day)

Bryan accepted decision 1 and fixes 3, 5, 6 and 7.

- Decision 1 applied: each right page is now one tight screenshot of the development
  preview (topics menu open with two topics selected; reader title and summary;
  source, original language and labeled translation), 1440px wide at 2× density,
  with a caption naming what it shows. The hand-built mock, its `.demo-*` CSS,
  three unused tokens and 14 unused strings are gone. Screenshots stay
  Portuguese in every locale (open item).
- Slop 1: the em dash and then the `·` separator are gone; the figure label is its own element.
- Slop 3: the issue bar now reads `✱ Passo 1 de 3 ✱`.
- Slop 5: paper colors derive from `--news-ink`, `--news-shade`, `--news-crease`, `--news-tint`.
- Slop 6: more room above the paper and a flatter lift (`perspective: 3400px`); the sheet no longer crosses the heading at 1440×900.
- Slop 7: dead Lenis `duration` removed.
- Gate after fixes: impeccable 0, token 0, copy 0, noise 0 (GATE OPEN). motion-lint 0.
  Lint, typecheck, build and e2e landing 28/28 (Chromium + WebKit) pass.

Still open: decision 2 (borrowed copy in quote, briefs and column), the Oswald/Libre
Caslon fonts against AGENTS.md, the six-page mobile length, localized screenshots,
and the clone cost (880 of 1,265 nodes).
