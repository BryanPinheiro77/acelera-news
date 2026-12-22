# 0053 — Newsletter activation behind server configuration

- Status: Accepted and implemented. Off until the server `.env` sets every newsletter value.
- Date: 2026-12-22
- Tracking: [#117](https://github.com/BryanPinheiro77/acelera-news/issues/117)

## Context and constraints

ADR 0049 (ranking) and ADR 0050 (consent and delivery) are implemented
offline. No public constructor enabled mail, and no timer ran the Monday
edition or retention cleanup.

On 2026-12-22 Bryan asked to turn sending on so the site can be announced.
`news.aceleranews.com.br` is set up in Resend: São Paulo region, open and click
tracking off, DKIM, SPF and a `p=none` DMARC record.

## Options

| Option | Tradeoff |
| --- | --- |
| Server configuration switch with fail-closed checks | One switch plus four values; anything missing keeps mail off with a warning. |
| Keep offline and send by hand | No risk of automatic mail, but nobody can subscribe and no edition goes out. |
| Separate newsletter service | More isolation, more operations for a weekly mail to at most 100 people. |

## Decision

1. **Switch.** `NEWSLETTER_ENABLED=true` turns mail on only together with:
   - `NEWSLETTER_SECRET` (at least 32 characters, generated once on the
     server and never changed);
   - `NEWSLETTER_FROM`;
   - `RESEND_API_KEY` (sending access only);
   - an https `SITE_URL`.

   `newsletterdelivery.LoadConfig` checks them. A missing or invalid value
   keeps mail off, logs which one is missing (never a value), and does not stop
   the API or the worker. A mistyped switch stops startup.
2. **Constructors.** Mail is enabled only through these, and only from
   `cmd/api` and `cmd/worker` after `LoadConfig` accepted the configuration:
   - `resend.NewProduction`;
   - `newsletterdelivery.NewProduction`;
   - `deepseek.NewNewsletterProduction`.
3. **API.** The newsletter routes use the enabled service, so `/newsletter`
   accepts signups and sends confirmations. Compose now passes `SITE_URL` and
   the newsletter values to the API.
4. **Worker.** A `newsletter` stage runs every 15 minutes. Each pass applies
   retention cleanup (ADR 0050 deadlines), whether or not mail is enabled.
   - **Edition.** With mail enabled and a current DeepSeek price review
     (ADR 0043), the pass also runs `RunWeekly`. That ranks the week's
     highlights (one paid assessment per Monday edition, within the shared
     budget), stores the edition and sends it within 24 hours of Monday 09:00
     São Paulo.
   - **Retries.** An edition that fails is retried at most three times per
     Monday, so a missing translation cannot spend the day's budget.
5. **Bounds for this activation.** The existing application caps stay: at most
   100 active subscriptions and 100 sends a day, which matches Resend's free
   plan.

## Consequences

- Anyone can subscribe once the values are set; confirmation mail goes out at
  once. Editions need DeepSeek: without it, subscriptions work but no edition
  is ranked or sent.
- A Portuguese title and summary must be ready for every highlight; a missing
  translation blocks that week's edition after three attempts.
- **Still not done:**
  - bounce and complaint handling relies on Resend's suppression, and a
    refused send is recorded as rejected;
  - Resend-side retention was not verified;
  - deliverability and legal compliance are not certified;
  - growing past 100 subscribers needs a paid plan and a new decision.

## Revisit when

- Subscribers approach 100, or Resend limits or prices change.
- Bounces or complaints appear in Resend.
- Ranking quality or translation readiness blocks editions.
