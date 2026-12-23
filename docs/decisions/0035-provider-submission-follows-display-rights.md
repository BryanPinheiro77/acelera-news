# 0035 — Provider submission follows display rights

- Status: Accepted. Supersedes the provider-submission rule in ADR 0022 step 1 and the InfoQ submission note in the evidence excerpt policy.
- Date: 2026-12-14
- Tracking: [#51](https://github.com/BryanPinheiro77/acelera-news/issues/51), [#82](https://github.com/BryanPinheiro77/acelera-news/issues/82)

## Context and constraints

ADR 0022 required that each source separately permit submitting its captured
title and summary to a provider; reader rights alone were not enough. No
admitted news source grants that explicitly, so no real article could be
checked. InfoQ, the only admitted news source, permits a summary plus a link
back.

The product will collect from many sites, including results from bounded
DeepSeek discovery (ADR 0027). Asking every publisher for a separate
processing permission does not scale.

The legal exposure is in what the product **displays**: the title, a short
summary, attribution and the original link. Sending those same fields to a
model to extract and check claims analyzes them. It does not republish them.
DeepSeek's Open Platform terms require the submitter to warrant the rights
needed for DeepSeek to process inputs.

## Options

1. **Keep per-source provider permission.** Strictest, but blocks every real
   candidate and requires a request to each publisher.
2. **Provider submission follows display rights.** Any field the product may
   display for an admitted source may also be sent to the configured provider
   for checking and translation. Full articles stay out.
3. **Submit anything collected.** Simplest, but it would send fields the
   product cannot display, such as full-content RSS fields.

## Decision

Bryan chose option 2.

- The fields a source's reading scope already permits the product to display
  (title, permitted summary, attribution, original URL) may be sent to the
  configured provider for claim extraction, assessment and translation.
- Never submit or store full article bodies, full-content RSS fields, images
  or anything outside the displayed scope. Evidence excerpts keep the limits
  in the [evidence excerpt policy](../EVIDENCE-EXCERPT-POLICY.md).
- Send only the minimum necessary per call, as already required by the
  verification contract. Do not persist raw prompts or provider responses.
- This changes rights, not activation. Paid calls still require the approved
  experiment in #82, and every worker stage still starts disabled (ADR 0031).
- Translation display rights are a separate question: publishing a translated
  summary is a derivative display. Decided in
  [ADR 0044](0044-translation-display-and-activation.md).

## Consequences

- InfoQ candidates and discovery results within a displayable scope become
  eligible for checking. No publisher outreach is needed.
- [#85](https://github.com/BryanPinheiro77/acelera-news/issues/85) (official
  release announcements as news sources) leaves the beta critical path. It still
  adds candidates that pass the initial release policy.
- The initial policy still accepts only claims about a project's own release
  (ADR 0022). Most general news will remain withheld until that scope widens.
- Residual risk: a publisher may object to model processing. A takedown or
  objection disables that source's submission and is recorded here.
  Whether DeepSeek retains or trains on API inputs was not confirmed. Check
  before #82 starts.

## Revisit when

- A publisher objects or its terms explicitly forbid automated processing.
- The provider's retention or training terms change in a way that conflicts
  with source terms.
- The product starts displaying more than title, summary and link. Revisited
  by [ADR 0058](0058-ai-written-article-bodies.md): the story page, or pages the
  check confirmed, may go to the provider for one `write` call. Their text
  stays unstored, and only the model's own retelling is displayed.
