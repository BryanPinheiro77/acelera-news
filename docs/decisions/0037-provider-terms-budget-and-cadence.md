# 0037 — Provider terms, spending limits and checking cadence

- Status: Accepted. Limits and cadence are configured. No provider call is enabled; the paid experiment still needs the reviewed activation and Bryan's explicit go-ahead in #82.
- Date: 2026-12-14
- Tracking: [#82](https://github.com/BryanPinheiro77/acelera-news/issues/82)

## Context and constraints

ADR 0035 required confirming DeepSeek's data terms before any paid call, and
ADR 0008 defined the dollar allowances without final values for operation.
Official pages reviewed on 2026-12-14:

- [Open Platform terms](https://cdn.deepseek.com/policies/en-US/deepseek-open-platform-terms-of-service.html):
  the submitter warrants the rights needed to process inputs (§4.1); output
  rights are assigned to the user (§4.2); governed by the law of mainland China.
  They do not say whether API traffic is excluded from training and give no
  retention period or zero-retention option.
- [Privacy policy](https://cdn.deepseek.com/policies/en-US/deepseek-privacy-policy.html):
  data may be used "to train and improve our technology"; users may opt out of
  training by writing to privacy@deepseek.com; data is processed and stored in
  the People's Republic of China.
- [Pricing](https://api-docs.deepseek.com/quick_start/pricing): `deepseek-flash`
  costs USD 0.30 per million uncached input tokens and USD 1.20 per million
  output tokens at peak, half off-peak. [Search and Fetch](https://api-docs.deepseek.com/guides/search)
  cost USD 0.75 per 1,000 successful direct requests.

We submit only public titles and summaries (ADR 0035) and bounded excerpts of
public pages. No personal or reader data reaches the provider.

## Decision

Bryan accepted:

- **Data terms:** acceptable for public text only, without requesting the
  training opt-out: everything submitted is already public. Never submit
  reader, account or other personal data.
- **Spending limits:** USD 5 for the experiment, then USD 2 per UTC day and
  USD 30 per UTC month (raised from 20), with USD 0.25 per run unchanged.
  Prices are reconfirmed as `deepseek-flash-2026-12-14-peak-v1`.
- **Cadence:** checking rounds every 15 minutes with at most 3 articles each,
  replacing hourly rounds of 8 (ADR 0036). New articles are checked sooner and
  the daily limits still bound the total.
- **Qualification sample (#82):** about 30 authored cases covering every claim
  kind, including minimal-change pairs (wrong version, beta versus stable,
  negation), plus about 20 recent real InfoQ articles run end to end with web
  search. Bryan labels the expected outcome of the real articles before the
  run. Nothing from the experiment is publicly visible. Pass criterion: zero
  false publications; withheld good articles count against coverage only.

## Consequences

- One checked article costs about USD 0.006 at peak (extraction, two searches,
  assessment); a typical day of 15 to 30 new articles costs about USD 0.30.
- The experiment allowance is a single cumulative row (ADR 0008). It also
  bounds later operation, so a production allowance must be decided before
  public activation.
- Price books still expire after 24 hours; operating the worker needs a
  reviewed daily price confirmation or a decision to extend that window.

## Revisit when

- DeepSeek changes its data terms, prices or Search/Fetch billing.
- Qualification fails or volume exceeds the daily or monthly limits.
- Public activation needs a production allowance separate from the experiment.
