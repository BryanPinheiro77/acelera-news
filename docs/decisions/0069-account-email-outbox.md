# 0069 — Account email through a PostgreSQL outbox

- Status: Accepted and implemented; off in production until the account email settings are configured
- Date: 2026-12-30
- Tracking: [#234](https://github.com/BryanPinheiro77/acelera-news/issues/234), [#17](https://github.com/BryanPinheiro77/acelera-news/issues/17)

## Context and constraints

ADR 0023 accepted Resend for verification and password reset email. Until
now, though, the runtime had no sender, and the test sender delivered inside
the request. With real delivery, a request for an address that triggers an
email would wait on Resend while one that does not would answer at once. That
timing difference reveals whether an address has an account, and also makes
the request fail or hang whenever Resend is slow. The newsletter already sends
through Resend from `news.aceleranews.com.br`.

## Options

1. **Synchronous.** Simplest, but it has the timing leak and couples each
   request to Resend.
2. **In-memory background send.** No timing leak, but a restart loses the
   email.
3. **PostgreSQL outbox.** The request writes the code and the message in one
   transaction; a mailer sends them later. This costs one table and a loop.

## Decision

Bryan chose option 3 on 2026-12-30.

- `account_email_outbox` holds one pending message per kind (`verification`,
  `password_reset`) and address, together with its locale, a random 32-byte
  nonce, an expiry, an attempt count and a claim. A resend after the
  cooldown replaces the waiting message. The table never holds the code: the
  code is `HMAC-SHA256(ACCOUNT_EMAIL_SECRET, nonce)`, and the code tables keep
  only `sha256(code)`, as before. A database copy without the secret cannot
  redeem anything, and changing the secret voids pending email.
- Registration and reset requests answer 202 the same way for every address
  and never touch the transport. The database work still differs: a new
  address gets a code and a message, while an existing one (registration) or
  an unknown one (reset) gets neither. Taking Resend out of the request removes
  the large, network-bound difference, but it does not prove equal timing.
- The API process runs the mailer. It wakes when a message is queued and every
  15 seconds otherwise, and sends up to 10 messages per pass. Each message is
  claimed with `FOR UPDATE SKIP LOCKED` just before its own send, never ahead
  of it. A message that is deleted, replaced or expired while an earlier one is
  sending is therefore simply not claimed. The one-minute claim outlasts the
  10-second send, so another replica cannot take a message being sent; a claim
  lapses only if the process stopped. A send already handed to Resend is not
  cancelled.
  - A sent message is deleted only if its nonce is unchanged, so a newer code
    queued meanwhile is kept.
  - A message whose outcome is unknown is retried after 30 s, 1, 2 and 4
    minutes, with the same Resend idempotency key.
  - Rejected, expired and exhausted messages (5 attempts) are dropped.
- Templates exist in pt-BR, en and es, in the interface language the reader
  chose. They show the code and a link to `/account/confirm#verify=…` or
  `/account/reset-password#reset=…` (#241; `/account#…` before that, still
  forwarded by every account page).
  Browsers never send the fragment to the server. The page puts the code in
  a hidden field, removes the fragment and asks only for the password;
  without a fragment the reader pastes the code.
- Account email is on only when `ACCOUNT_EMAIL_SECRET` (at least 32
  characters), `ACCOUNT_EMAIL_FROM`, `RESEND_API_KEY` and an https `SITE_URL`
  are all set. A partial configuration stays off and logs a warning without
  values.
- Deleting an account deletes its pending email. A password change or reset
  deletes the pending reset email together with the code.

## Consequences

- Responses no longer depend on Resend, and an email survives a restart within
  its code's lifetime.
- A reader waits up to about 15 seconds when the wake signal is missed, for
  example when another replica claimed the message.
- A message stops being sendable when its code expires (30 minutes for
  verification, 15 for reset). It is physically deleted on the next mailer
  pass, so with account email off or the API down it can stay longer, until
  the cleanup of #235 or the next pass. Dumps can keep it for up to 7 days
  (ADR 0068).
- Turning account email on in production does not open registration by
  itself. The account page also needs `ACCOUNT_WEB_ORIGIN`, which is a
  separate launch decision.

## Revisit when

- Mail volume needs a dedicated worker or a provider webhook for bounces.
- The project adds another email type that should share the outbox.
