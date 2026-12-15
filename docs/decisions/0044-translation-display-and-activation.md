# 0044 — Translated display and translation activation

- Status: Accepted and implemented. On by default in `deploy/.env.example`; generation starts once the key and a price review are set.
- Date: 2026-12-15
- Tracking: [#16](https://github.com/BryanPinheiro77/acelera-news/issues/16), [#82](https://github.com/BryanPinheiro77/acelera-news/issues/82)

## Context and constraints

ADR 0035 let admitted titles and summaries reach the provider. It left open
whether a translated summary, which is a derivative display, may be shown.
Acelera News is Portuguese-first, while most sources are in English.
ADR 0015 accepted an evaluation method: 24 frozen cases, automated checks, a
bilingual review, and a fresh challenge set before activation.

## Decision

Bryan decided on 2026-12-15:

1. **Display right.** For every admitted source, the title and summary may be
   shown machine-translated. The translation is labelled "Tradução por IA",
   with the original one click away and the link to the publisher kept.
   - `sources.ReadingPermissions` grants `Translate` for the title-summary
     scope only.
   - Full text and title-only scopes are never translated.
   - Withdrawing a source's admission withdraws its translations on the next
     read.
2. **Quality acceptance.** These results were accepted:
   - **Prompt and model:** `translate-baseline-v3` on `deepseek-flash`.
   - **Frozen corpus:** 24/24 captured with 0 mechanical failures; meaning
     24/24 and naturalness 4 or 5 on every case, per Bryan's bilingual review.
   - **Fresh pt-BR challenge:** the 20 real InfoQ qualification items, with
     meaning preserved and 0 structural failures.
   - **Prompt changes during the pilot:**
     - v2 kept numbers and symbols exact ("5%", never "5 %");
     - v3 lets only decimal and thousands separators follow the target
       language (4,1; 98,4%), and asks for technical terms by meaning.

   One minor addition was accepted: "execução remota" became "remote code
   execution".
3. **Activation.** The translation stage generates text only with the same
   human price review that verification needs:
   - `WORKER_TRANSLATION_ENABLED=true`;
   - `DEEPSEEK_API_KEY`;
   - `DEEPSEEK_PRICES_REVIEWED_AT`.

   Without a valid review, the stage still reconciles and recovers but makes
   no provider call. Spending shares the run, day and month limits of ADR
   0043.
4. **What gets translated.** Only published stories are translated. Their
   text is the displayed summary (ADR 0042), so a partial publication is
   translated exactly as shown.

## Consequences

- Portuguese readers see verified English and Spanish news in pt-BR, with the
  AI label and the original available.
- Translation calls share the daily USD 2 limit with verification. On a busy
  day, translation may wait for the next day's allowance.
- Passing 24 cases and 20 real items is a smoke test, not a guarantee. The
  rubric and the challenge procedure in `docs/TRANSLATION-EVALUATION.md` are
  the way to requalify after any prompt or model change.
