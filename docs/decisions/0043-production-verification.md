# 0043 — Production verification with automatic publication

- Status: Accepted and implemented. On by default in `deploy/.env.example`; paid calls start once the key and a price review are set.
- Date: 2026-12-15
- Tracking: [#82](https://github.com/BryanPinheiro77/acelera-news/issues/82)

## Context and constraints

Qualification (`docs/qualification/`) ran the real verification pipeline
against DeepSeek with frozen authored and real InfoQ cases. Final runs had
zero false publications. Coverage of real good news rose to 6 full and 2
partial of 13 after the registry fixes. Until now the worker could not make
provider calls or publish:
- the client and the publication store were disabled in code;
- the price book expired after 24 hours;
- the cumulative USD 5 experiment allowance applied to every call.

## Decision

Bryan decided on 2026-12-15:

1. **Automatic publication.** A story that passes the policy fully, or
   partially under ADR 0042, is published without manual approval. The audit
   trail (`publication_events`) stays available. The operator takes an
   article down with `cmd/withdraw`, which needs the article ID, the content
   version, a reason and an operation ID; repeating the same operation is
   safe.
2. **Budget.** Production keeps the limits already in code:
   - USD 0.25 per run (also 32 calls per run);
   - USD 2 per day (also 512 calls per day, 2,000 since ADR 0056);
   - USD 30 per month.

   The qualification runs cost about USD 0.003 per story, so the daily limit
   covers several hundred checked stories. The cumulative USD 5 experiment
   allowance now counts only runs whose ID starts with `qualify-`.
3. **Activation keys.** The worker turns this on only when all of these are
   set:
   - `WORKER_VERIFICATION_ENABLED=true`;
   - `DEEPSEEK_API_KEY`;
   - `DEEPSEEK_PRICES_REVIEWED_AT`, the RFC3339 time a person compared the
     official price page with `pricing.go`.

   `deepseek.NewProduction` and `publication.NewProduction` are the only
   enabled constructors outside qualification. A test keeps them inside
   `cmd/worker`.
4. **Price review lifetime.** A production review stays valid for 30 days;
   qualification reviews still last 24 hours.
   - A missing key, or a missing, malformed, expired or future review, turns
     off only the paid work. The worker logs an error and collection keeps
     running.
   - When a review expires while the worker runs, the production client
     reports itself disabled, and each round stops before capturing anything.

   The rates are the provider's peak uncached rates, and the dollar limits are
   hard.
5. **Refusals that stop a round.** Any refusal by the budget ledger stops the
   round: spent limits, an expired price review, an accounting halt, an
   unresolved attempt or unavailable ledger storage. Such a refusal does not
   count toward an article's three attempts.
6. **Translation stays off.** The translation stage keeps its disabled
   client. Published stories appear in their original language until
   translation is qualified and approved separately.

## Consequences

- The feed starts filling with verified stories as soon as the variables are
  set.
- A price change within the 30 days can make the estimates low. The monthly
  USD 30 limit bounds the exposure, and the operator re-reviews prices at
  least monthly.
- English stories are not translated yet. That is the next decision for a
  Portuguese-first reader.
