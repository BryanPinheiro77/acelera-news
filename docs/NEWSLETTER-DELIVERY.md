# Newsletter delivery — offline implementation

[ADR 0050](decisions/0050-newsletter-consent-and-delivery.md) records the accepted
Monday/Resend/consent/retention contract. Ranking remains described separately in
[NEWSLETTER-RANKING.md](NEWSLETTER-RANKING.md).
[ADR 0053](decisions/0053-newsletter-activation.md) turns mail on behind the
server configuration (`NEWSLETTER_ENABLED` and its values). The worker runs
cleanup and the Monday edition every 15 minutes.

## Flow

1. `/newsletter` discovers the Go service's availability. Disabled service means
   no address collection. Reading still needs no account.
2. Explicit consent plus a valid mailbox reserves a confirmation attempt and a
   hashed, single-use, at-most-24-hour credential transactionally. The generic
   accepted response does not distinguish existing subscription state by HTTP
   status or body. It is conditional, not a guarantee of queued/sent mail.
3. A fragment link opens a confirmation page; only pressing its button posts the
   credential. A scanner's GET cannot subscribe or cancel a recipient.
4. `RunWeekly` is a bounded callable pass, not a running timer. Latest Monday
   09:00 São Paulo defines the frozen previous-seven-day window. Catch-up is
   limited to 24 hours. A stored edition is reused after restart.
5. Go loads only ready Portuguese title/summary reading for the ranked stories,
   labels machine translations and preserves source/internal reading links.
   Missing text, changed source rights, changed pool or withdrawn content blocks
   dispatch; no replacement or newest-first fallback occurs.
6. Before each provider call, reserve `(edition, recipient HMAC)` as `unknown`.
   Only confirmed active consent predating the edition cutoff qualifies. Resume
   skips every existing attempt, including unknown/rejected attempts. Revalidate
   content and consent again after reservation, without holding locks over HTTP.
7. Acknowledged API acceptance records an opaque provider UUID. Errors or lost
   completions stay unknown, with no automatic resend. `ReconcileAccepted` is an
   internal operator boundary for independently established acceptance, absent
   from public HTTP. It does not fetch Resend or retry a request.
8. Cancellation erases the mailbox immediately. A current-generation link stops
   future attempts; an in-flight message cannot be recalled. Old-generation links
   cannot erase later consent. Link hashes expire with 90-day technical retention.

## Boundaries and privacy

Migration 024 adds consent, edition, delivery and daily-counter tables.
Migration 025 adds `newsletter_rankings`, the stored ranking and paid attempts
per Monday (ADR 0053). Existing
migrations are unchanged. Apply migrations explicitly; only random isolated
synthetic schemas are used during author tests. No production migration ran.

Account deletion can cancel a subscription by address. `EraseSubscriptionIn`
derives the recipient key from the account email, so it needs the HMAC secret but
not an enabled sender. It runs inside the account-deletion transaction, takes the
same advisory lock as every other consent change, and erases the address and
confirmation credential of pending and active rows. The erasure and the account
deletion therefore commit or roll back together. It only runs when the reader
chooses to unsubscribe while deleting the account.

Only active/pending subscription rows contain an address. Technical attempts
contain a keyed recipient digest, generation, timestamps, state, provider ID,
edition reference and optional cancellation hash; never an email or raw message.
Confirmation hashes are single-use. Secret links are never put in cookies,
local/session storage or API URLs. Client memory clears on full reload; reopening
the original email link restores the action. No open/click tracking is added.
The HMAC secret must remain stable across restarts and is server-only. Its
operational provisioning/rotation is a future activation concern.

`Cleanup` removes pending rows at seven days and technical rows/tombstones at
90 days in batches of 100. Its explicit bounded command is:

```sh
cd apps/api
NEWSLETTER_CLEANUP_APPLY=1 go run ./cmd/newsletter-cleanup
```

`DATABASE_URL` must target the specifically authorized database. This command
changes data and must not be run on a deployed environment without approval.
It prints only a removed-row count. On a server the worker's `newsletter`
stage applies the same cleanup every 15 minutes (ADR 0053), so the command is
only needed by hand. Provider-side retention is not certified by this local
policy.

`newsletterdelivery.New` and `resend.New` stay disabled. Mail is enabled only by
the production constructors that `cmd/api` and `cmd/worker` call after
`newsletterdelivery.LoadConfig` accepts the configuration (ADR 0053). Without it,
confirming and sending report the newsletter as unavailable, while cancellation
and cleanup can still erase stored data.

## HTTP and presentation

Go routes are `GET /v1/newsletter/status` and POST-only `subscribe`, `confirm`,
`unsubscribe` under `/v1/newsletter/`. Requests have at most 2 KiB, exact fields,
valid UTF-8 and configured same-origin checks. Duplicate fields, nulls, missing
consent, invalid mailboxes and non-canonical credentials are rejected. Responses
never contain a mailbox/token or a database/provider error. There is no public
edition, recipient-list, reconciliation or sending endpoint.

For syntactically valid subscribe requests to an enabled service, address-specific
limits and operational outcomes share the same generic 202 response. Internal
domain errors and uncertain-attempt history remain available to operators; a
caller is never promised that an email was sent. Disabled/invalid configuration
still returns 503, and the global pre-lookup request limiter still returns 429.
Response timing is not equalized or certified as resistant to enumeration.

Next.js forwards only these fixed action paths, bounds bodies/responses, uses
no-store and a finite timeout, checks the configured `SITE_URL` Origin, forwards
no cookies and returns controlled error codes. UI dictionaries cover pt-BR/en/es;
the newsletter itself is explicitly Portuguese. Confirmation/cancellation pages
are noindex and no-referrer. The footer adds the newsletter entry outside the hero.

The local visual brief is Operate: one explanation and one explicit action,
inheriting Archivo/Inter, mint identity, rounded surfaces and all existing themes.
Disabled, loading, error, expired-link, accepted and canceled states are distinct.
No account, automatic opt-in or new landing animation is introduced.

## Transport contract and verification limits

The stdlib Resend adapter sends one recipient per HTTPS POST `/emails`, with
`from`, `to`, `subject`, `html`, `text` and a stable `Idempotency-Key`. It rejects
redirects, caps responses at 4 KiB, sanitizes remote errors and never retries.
400/401/403/422 are terminal refusals; 5xx, 429, malformed success or cancellation
remain unknown conservatively. Its HTTP timeout is ten seconds.

The current wire contract and 24-hour idempotency retention were checked against
official [Send Email](https://resend.com/docs/api-reference/emails/send-email) and
[Idempotency Keys](https://resend.com/docs/dashboard/emails/idempotency-keys)
documentation on 2026-12-21. These are not live-send or account qualification.

Go tests use fake transports, local TLS and PostgreSQL 18 random schemas. Browser
tests mock newsletter responses and cover presentation, not real mail receipt.
See [author verification and independent-review status](reviews/0117-newsletter-delivery.md).
Real sender setup, bounce/suppression behavior, provider retention, unsubscribe
mail-client headers, inbox rendering/deliverability, deployed cleanup/scheduling,
model/translation quality and hosted CI remain separate unverified work.
Fresh in-site source permission is checked, but it does not certify a new right
to redistribute each source's summary by email. That source-specific use must
also be qualified before the disabled sending boundary can be activated.
