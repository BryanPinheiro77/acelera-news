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
   the newsletter values to the API. Go and the Next.js proxy compare the
   browser's `Origin` with the canonical origin of `SITE_URL`, so a trailing
   slash does not refuse every action.
4. **Privacy notice.** The public privacy policy describes the active
   newsletter before mail is on. Resend's retention was checked on
   2026-12-22 ([Resend: GDPR](https://resend.com/security/gdpr)):
   - email content and delivery logs are kept for 30 days on the free plan;
   - they are stored in the United States, whatever the sending region;
   - a sent email cannot be deleted through the API, so an erasure request is
     forwarded to Resend support with the email IDs.
5. **Worker.** A `newsletter` stage runs every 15 minutes. Each pass applies
   retention cleanup (ADR 0050 deadlines), whether or not mail is enabled.
   - **Edition.** With mail enabled and a current DeepSeek price review
     (ADR 0043), the pass also runs `RunWeekly` within 24 hours of Monday
     09:00 São Paulo. The worker loads the provider settings for the
     newsletter even when verification and translation are off. `RunWeekly`:
     1. ranks the week's highlights: up to 16 assessment requests (128
        candidates in batches of eight), within the shared budget and one run
        allowance per pass;
     2. stores the ranked selection in `newsletter_rankings`;
     3. prepares the edition, which needs a ready Portuguese title and summary
        for every highlight;
     4. sends it.
   - **Retries.** A later pass reuses the stored selection, so waiting for a
     translation does not pay for the ranking again. Rankings that reached the
     provider are capped at three per Monday in the same table: the attempt is
     committed before any paid call, so restarts and other workers keep the
     count. A ranking refused by the budget before any request is not counted.
6. **Bounds for this activation.** The existing application caps stay: at most
   100 active subscriptions and 100 sends a day, which matches Resend's free
   plan.

## Consequences

- Anyone can subscribe once the values are set; confirmation mail goes out at
  once. Editions need DeepSeek: without it, subscriptions work but no edition
  is ranked or sent.
- A Portuguese title and summary must be ready for every highlight. The
  stored selection is retried every pass for 24 hours without paying again;
  if a translation is still missing then, that week's edition is skipped.
- **Still not done:**
  - bounces and complaints rely on Resend's automatic suppression list. The
    application does not learn about them: a later send to a suppressed
    address may still be recorded as accepted, since acceptance only means
    Resend took the request;
  - deliverability and legal compliance are not certified;
  - growing past 100 subscribers needs a paid plan and a new decision.

## Revisit when

- Subscribers approach 100, or Resend limits or prices change.
- Bounces or complaints appear in Resend.
- Ranking quality or translation readiness blocks editions.
