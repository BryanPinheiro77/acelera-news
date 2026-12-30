# 0023 — Account authentication and cookie sessions

- Status: Accepted; registration, sessions, password lifecycle and the account deletion API implemented; email delivery through the outbox of ADR 0069
- Date: 2026-12-13

## Context and constraints

Issue #17 asks for a comparison of login/session options and a definition of
expiry, rotation, revocation, CSRF and recovery, plus a plan for authentication
and failure tests and for privacy/deletion behavior. [ADR 0003](0003-open-feed-and-optional-accounts.md)
proposes open reading with optional accounts; this record does not change that.

Constraints already stated in the repository:

- Reading stays open. An account is optional and never gates the feed.
- Business rules belong in Go. The browser talks only to Next.js (`API_ORIGIN` is
  server-only), and Next.js delegates behavior to the Go API.
- Authentication credentials never go in `localStorage`. Session cookies are
  HttpOnly, and Secure in production.
- If password login is selected, passwords are stored only as salted hashes in
  PostgreSQL. Application secrets live in server environment variables.
- Account creation and notification consent are separate (ADR 0003, #18).
- [ADR 0011](0011-platform-language-preferences.md) defines the language cookie as
  a non-authentication presentation cookie, written only by a validated Server
  Action. Authenticated preference synchronization is explicitly open.

Decisions agreed in the discussion on #17: email and password sign-in with
PostgreSQL-backed cookie sessions, and the details recorded under Decision below.
This record keeps the alternatives that were compared.

Current state: the first slice implements email-first registration, verification,
sign-in and sign-out with PostgreSQL and a test sender. The second slice adds
password reset and signed-in password change. ADR 0069 adds real delivery.
Resend is the agreed provider, and real delivery awaits verified-domain setup and
approval. Saved interests and notification preferences belong to #18, and topic
surfaces to #11.

Assumptions: the expected number of accounts is small at first, and the first
account feature is saved topic interests (#18).

## Options

### Login method

1. **Email and password.** No external dependency for the login itself, and it
   matches the guidance already recorded. The project becomes responsible for
   password storage, credential-stuffing resistance and recovery.
2. **Email link or one-time code (passwordless).** No passwords to store, but every
   login depends on email delivery, which needs a provider, cost and deliverability
   work that ADR 0003 leaves open.
3. **External identity provider (for example GitHub or Google OAuth).** Fewer
   credentials held locally, but adds an external dependency, redirect/state
   handling, and privacy and availability questions for readers without that account.

### Session model

A. **Opaque server-side sessions in PostgreSQL.** The cookie carries a random
   token. Go looks it up on each authenticated request. Revocation is immediate,
   and the infrastructure already exists. Costs one indexed lookup per authenticated
   request.

B. **Signed stateless tokens.** No lookup per request, but revocation, rotation and
   key management are harder, and a leaked signing secret allows forging any
   session. The project has no need yet for stateless scaling.

## Decision

Agreed with Bryan in the discussion on #17. See implementation status below.

- **Login method: option 1, email and password.** The email address is the sign-in
  identifier. A public username can be added later if needed. Store credentials in a
  table separate from users so another method can be added later without reshaping
  accounts. Options 2 and 3 stay documented as alternatives.
- **Session model: A (opaque, server-side, in PostgreSQL).** Go validates the
  session against PostgreSQL, which stores the token hash and supports immediate
  revocation. It fits the existing foundation and avoids a long-lived signing secret.
- **Email verification before the first sign-in.** An account cannot sign in until
  its email address is verified.
- **Verification and password-reset email through Resend.** Go handles delivery and
  keeps the API key server-side. Tests use a fake sender. Real delivery is enabled
  only once the sending domain is verified and activation is approved. Both flows
  must be available before public registration opens.
- **CSRF:** validate `Origin` on state-changing requests. If it is missing, accept
  the request only when `Sec-Fetch-Site` is `same-origin`. Login and logout are
  covered by the tests (see CSRF and origin boundary).

### Session mechanics

- Token: at least 256 bits from `crypto/rand`, unrelated to the user ID. Store only
  a hash of the token (a fast hash such as SHA-256 is adequate for a high-entropy
  random value), so a database read does not yield usable sessions.
- Issue a new token at login and on password change. Never accept a client-chosen
  session identifier. This addresses session fixation.
- Expiry: a 24-hour idle timeout and a 7-day absolute lifetime as the starting
  values. Update `last_seen_at` at a bounded rate rather than on every request, to
  limit write load.
- Revocation: logout deletes or revokes the server record. Password change after
  sign-in revokes the other sessions. A password reset revokes all of the user's
  sessions. A "sign out everywhere" action does the same.
- Cleanup: the API purges expired records once an hour (see "Launch safeguards").

### Cookie and trust boundary

- Next.js stores only the random session token, in a host-only, HttpOnly,
  `SameSite=Lax` cookie with `Path=/`, and `Secure` in production. Evaluate the
  `__Host-` prefix, which requires HTTPS, and verify its behavior in local development.
- Written only by a validated Next.js Server Action or route handler, as in ADR 0011.
- Next.js forwards the token to Go server-to-server. Go validates the token against
  the database and does not accept a user identity asserted by Next.js. The Go API
  must not be exposed to browsers (consistent with the server-only `API_ORIGIN`).
  Whether it can stay private depends on the hosting decision (#20).

### CSRF and origin boundary

Where each check happens:

1. **Server Actions (Next.js).** Per the installed Next.js 16.5.1 documentation, the
   framework accepts only `POST` and compares the host of the `Origin` header with
   `x-forwarded-host` (or `host` when it is absent), aborting mismatches.
   `experimental.serverActions.allowedOrigins` adds trusted hosts. In the
   installed action handler, a missing `Origin` skips this comparison. The
   application check still runs when the framework lets the action proceed.
2. **Route handlers (Next.js).** In the documentation reviewed, the Origin comparison
   is described for Server Actions only; no equivalent is stated for route handlers.
   No state-changing route handler exists today (the current ones are read-only GET
   proxies). Any future one must run the application check below.
3. **Go API.** Browsers do not call it. It reads no cookies and trusts no
   browser-supplied identity.

Application-level origin check: one shared helper in Next.js, called first in every
state-changing Server Action and route handler, before any cookie is read and before
any request is sent to Go.

- Compare `Origin` against an explicit allow-list taken from a server-only setting
  that holds the canonical public origin (scheme, host and port). The allowed origin
  is never derived from the request's `Host` or `X-Forwarded-Host`.
- Missing `Origin`: accept only when `Sec-Fetch-Site` is `same-origin`; otherwise
  reject. This is deliberately stricter than the framework default.
- `Origin: null`, malformed values, and any other scheme, host or port (including
  lookalike hosts and unlisted subdomains): reject.
- A Route Handler returns HTTP 403 with a generic body when its application
  check rejects a request. A Server Action rejected by that check reports a
  generic action error. Next.js can also reject the request before the action
  runs, with a framework-defined status. Every rejection leaves state and
  sessions unchanged, makes no request to Go, and logs without credentials.
- Login and logout are covered as well (login CSRF). State changes use
  POST/PUT/PATCH/DELETE only; GET never changes state.
- For Server Actions, the framework check and the application check must both
  pass. A Route Handler uses the application check.

Proxy headers:

- By default no forwarded header is trusted: `X-Forwarded-Host`, `X-Forwarded-Proto`,
  `Forwarded` and `X-Forwarded-For` are ignored by the application check.
- Trusting them is an explicit setting, allowed only when the hosting decision (#20)
  names a specific proxy that overwrites these headers rather than appending to them
  and when the application is reachable only through it. Only in that mode would the
  client address for rate limiting come from a forwarded header.
- Go never takes a user identity, role or owner from any header. It authenticates by
  the session token alone.

Credential transport between Next.js and Go: Next.js forwards the session token in
the `Authorization` header, server to server. Go does not read the `Cookie` header and
sends no CORS headers, so a cross-site browser request to Go carries no ambient
credential and cannot be authorized. If the Go API were reachable from browsers by
mistake, cookie replay would still not work against it.

Agreed: validate `Origin` on state-changing requests, accept a missing `Origin` only
when `Sec-Fetch-Site` is `same-origin`, and cover login and logout in the tests.
Still to settle during implementation: whether `allowedOrigins` is needed once
hosting is chosen.

### Password handling

- Argon2id through `golang.org/x/crypto` (approved as a new dependency), with a
  unique salt for each password. The first slices used 19 MiB of memory, 2
  iterations and parallelism of 1 (the OWASP minimum); "Launch safeguards" records
  the measured parameters now in use.
- Store the encoded hash with its parameters and per-password salt, so parameters
  can be raised and hashes upgraded at the next login. Validate stored cost
  parameters against bounded ranges before hashing. Upgrade a verified hash
  atomically with session issuance and never lower its stored costs.
- Require at least 12 characters and accept up to 1,024 UTF-8 bytes. The byte
  limit bounds password input to Argon2id.
  Prefer length over composition rules and avoid forced periodic rotation.
- No pepper for now. Defer it until there is a rotation plan.
- Changing the password after sign-in and deleting the account require the current
  password.

### Abuse resistance

- Throttle failed logins per account and per source, with state in PostgreSQL (the
  architecture has no broker or cache). Prefer throttling over hard lockout, which
  lets an attacker lock out a victim.
- Return the same response for unknown email and wrong password, and perform
  equivalent hashing work for unknown users to avoid timing differences.
- Rate-limit every request that sends email (registration, verification resend and
  password reset). Where to enforce limits (the application or the hosting layer)
  depends on #20.
- Registration and password-reset requests return the same public response whether
  or not the email address is already registered.

### Email verification and recovery

- Verification and password-reset tokens are random, short-lived, single-use and
  stored only as hashes.
- A successful password reset revokes all existing sessions.
- Email is sent through Resend from Go, which keeps the API key server-side. Tests
  use a fake sender. Real delivery is enabled only after the sending domain is
  verified and activation is approved.
- Verification and reset must both be available before public registration opens.

### Privacy and deletion

- Store the minimum: normalized email, credential hash, timestamps. Do not store IP
  addresses or user agents unless a concrete need and retention period are defined.
- Deleting an account requires the current password and an explicit confirmation
  that deletion is permanent and cannot be undone. The API requires `confirm: true`
  and rejects a missing, false or non-boolean value; clients present it as a required
  checkbox. Once confirmed, all sessions are revoked immediately, and the account,
  credentials and password-reset codes are deleted from active storage in one
  transaction. Saved interests and preferences will follow the same rule when they
  exist. Published articles are unaffected.
- The same request can also cancel the newsletter subscription for the account email
  (`unsubscribeNewsletter`, default false). Cancelling happens only on an explicit
  choice, after the session and password are verified, and erases the address and
  confirmation credential of a pending or active subscription in the same transaction
  as the account deletion, so a failure leaves both unchanged. It needs the newsletter
  recipient secret. When that is unavailable, `GET /v1/accounts/session` omits
  `newsletterErasure` so clients do not offer the choice, and a request for it fails
  with 503 without deleting anything.
- Never log passwords, tokens or reset secrets. Treat email addresses as personal
  data in logs.
- Log and backup retention for deleted accounts follows ADR 0068: journald logs
  and the daily database dumps are kept for at most 7 days, so a deleted account
  leaves the dumps within 7 days. Hostinger snapshots follow the plan's own
  retention. Restoring a dump brings back accounts deleted after it until #229
  replays those erasures.
- Brazilian data-protection rules (LGPD) apply to account data. Retention and
  deletion obligations should be reviewed. This record is not legal advice.

### Data model sketch (illustrative, not a migration)

- `users`: id, normalized unique email, email_verified_at, created_at.
- `credentials`: user_id, kind, secret hash, updated_at.
- `email_tokens`: user_id, purpose (verification or reset), unique token_hash,
  expires_at, used_at.
- `sessions`: id, user_id, unique token_hash, created_at, last_seen_at, idle and
  absolute expiry, revoked_at.

#### Deletion request contract

Clients call the Go API from the server, never from the browser:

```text
POST /v1/accounts/delete
Authorization: Bearer <session token>
{"currentPassword": "...", "confirm": true, "unsubscribeNewsletter": false}
```

| Status | Meaning |
| --- | --- |
| 204 | Account deleted. The session token no longer works; clients should clear their cookie |
| 400 | Invalid body: `confirm` missing, false or not a boolean, empty password, or an unknown field |
| 401 | No valid session, or the current password is wrong. Nothing is deleted |
| 429 | Too many attempts, with `Retry-After`. Nothing is deleted |
| 503 | Storage failure, or `unsubscribeNewsletter` was requested while erasure is unavailable. Nothing is deleted and the request can be retried |

`GET /v1/accounts/session` returns `{"email": "...", "newsletterErasure": "available"}`
only when the subscription for the account email can be cancelled.

Implementation would add numbered migrations and never edit applied ones.

### Threats and mitigations

| Threat | Mitigation |
| --- | --- |
| Session theft through XSS | HttpOnly cookie, no credentials in browser storage, existing sanitization; add CSP separately |
| Stolen cookie replay | Server-side revocation, idle and absolute expiry. Device binding is out of scope here |
| Session fixation | Server-generated tokens, new token on login and password change |
| CSRF | SameSite, explicit origin check in Next.js before any mutation, no cookie handling in Go, no state change on GET |
| Access to another account's data | Owner always derived from the session in Go, ownership checks, uniform responses |
| Credential stuffing and brute force | Global and per-client throttling, uniform errors, breached passwords refused |
| Account enumeration | Uniform responses (including registration and reset) and equivalent timing |
| Email abuse (spam, sending quota) | Rate limits on every email-sending request, identical public responses |
| Database leak | Hashed passwords, hashed session tokens |
| Forged sessions | Random opaque tokens, no user-derived identifiers, no signing secret to leak |

### Test plan

Use synthetic fixtures and isolated PostgreSQL schemas (`TEST_DATABASE_URL`); a
skipped database test is not validation. Cover: login success and every failure
path; uniform responses for unknown users; token rotation at login and password
change; idle and absolute expiry; logout and "sign out everywhere"; revocation
effective on the next request; concurrent logins; throttling behavior; password
verification and hash upgrade; token and password absence from logs and responses;
deletion removing dependent rows; and cookie attributes for both development and
production settings. Also cover: sign-in refused before email verification;
single-use, expired and tampered verification and reset tokens; session revocation
after a reset; identical public responses for registered and unregistered emails;
rate limits on email-sending requests; a fake sender in every test; and deletion
requiring the current password and an explicit confirmation.

### Negative tests: origin checks and cross-account access

Origin and CSRF (Next.js):

- Server Action `POST` with a foreign `Origin`: rejected, no cookie set, no call to Go.
- Missing `Origin` without `Sec-Fetch-Site: same-origin`: rejected. With it: accepted.
- `Origin: null`, a malformed `Origin`, a different scheme or a different port: rejected.
- Lookalike hosts (for example `example.com.evil.test`, `evil-example.com`) and
  unlisted subdomains: rejected.
- Test the helper and Route Handler with a valid `Origin` and forwarded headers
  naming another host. The helper compares only against the canonical origin.
- Separately test a Server Action with a valid `Origin` and a conflicting
  `X-Forwarded-Host` under the default framework configuration. Verify the
  framework rejects it before the helper, with no cookie, state change or
  request to Go. Leave the HTTP status to the framework.
- Cross-site form `POST` (`application/x-www-form-urlencoded`, `multipart/form-data`,
  `text/plain`) to a state-changing route handler: rejected.
- `GET` to any state-changing path: no side effect.
- Login and logout from a foreign origin: rejected.

Go API:

- A valid session cookie without an `Authorization` header: unauthenticated.
- Identity headers such as `X-User-Id` or `X-Forwarded-User`: ignored.
- Cross-origin preflight (`OPTIONS`) and normal responses carry no `Access-Control-Allow-*` headers.

Cross-account access (authorization):

- User A with a valid session tries to read or change user B's account, credentials,
  saved interests, notification preferences or sessions through an ID in the path,
  query or body: rejected, no row changes.
- A body or query carrying `user_id` (or any owner field): ignored or rejected. The
  owner always comes from the session.
- User A tries to list or revoke user B's session by session ID: rejected.
- Account deletion and password change affect only the session owner's account.
- Unauthenticated, expired, revoked and malformed tokens: 401 on every protected operation.
- A missing resource and a resource owned by another user produce the same response,
  so IDs and accounts cannot be enumerated.
- After a password change or "sign out everywhere", the old token fails on the next request.

### Interaction with other decisions

- Signing in does not change what is published. Content eligibility stays identical
  for every reader.
- Language preference: the cookie remains the default. Whether an account setting
  overrides it, and how conflicts resolve, needs a decision when #18 is designed.
- Per [ADR 0020](0020-reading-navigation-preferences.md), sign-in and register are
  visibly unavailable inside the account section of the person-icon menu until
  authentication exists. Functional account access should replace those disabled
  actions in the same menu. No signed-in preview is added before the backend exists.
- Saved topic interests (#54) are coordinated with this decision. Interests never
  implicitly enable notifications.

## First implementation slice

- Start registration with an email address and choose the password when redeeming
  the verification code. A pending request holds only the normalized email and
  token hash. A successful redemption creates the account and its credential
  atomically. Codes last 30 minutes. After five minutes a new request can replace
  the previous code.
- Go stores and validates opaque bearer sessions with 24-hour idle and seven-day
  absolute expiry. Authenticated account-page activity refreshes the idle window
  with a POST, at most once every five minutes; that POST answers 204 for a live
  session and 401 for a missing, revoked or expired one, and Next.js then clears
  the cookie. GET requests only read session state. Logout revokes the current token before Next.js clears the cookie.
- The Next.js account page requires a canonical server-only `ACCOUNT_WEB_ORIGIN`
  (HTTPS in production). It exposes registration only when Go has a sender.
  Go uses per-operation global minute budgets and a recipient cooldown for
  verification email. These are provisional beta limits, not a public abuse
  policy.
- Before public registration, verify the private API and HTTPS cookie in the
  deployment and replay erasures after a restore (#229). Per-client limits and
  expired-record cleanup are in place (see "Launch safeguards"). Email goes through the outbox of ADR 0069, so
  requests answer the same way and never wait on Resend, whether or not an
  email is queued.

## Second implementation slice

- Password recovery requests return a generic response. Reset codes are random,
  stored only by hash, valid for 15 minutes and subject to a five-minute
  recipient cooldown. A resend after the cooldown supersedes the previous code.
- Reset consumes the code, replaces the salted password hash and revokes every
  session in one transaction. The reader signs in with the new password.
- Signed-in password change requires the current password. It invalidates any
  outstanding recovery code and revokes the previous sessions. The browser making
  the change receives a new token with the previous session's absolute deadline.
- Password updates, session issuance and reset-code issuance serialize on the
  credential row. A login that verified a retired hash cannot insert a session
  after revocation.
- Both email flows use the same test-only sender boundary. The runtime leaves
  recovery and public registration disabled pending delivery and launch safeguards.

## Launch safeguards (#235)

Accepted with Bryan on 2026-12-30.

- Per-client limits in Go process memory, on top of the global per-operation
  budgets. Registration and reset requests allow a burst of 3 per client, then
  one every 10 minutes. Sign-in, code redemption, password reset and change, and
  deletion allow 10 a minute. An empty bucket answers 429 with `Retry-After`.
  The client is the address Next.js forwards in `X-Acelera-Client` (taken from
  Caddy's `X-Forwarded-For`, ADR 0038), or the TCP peer without it; IPv6 is
  grouped by /64. The limiter is shared with the public API (#56) and tracks at
  most 100,000 clients per bucket, so no address is stored in PostgreSQL. This
  replaces the earlier plan of per-account and per-source throttling state in
  PostgreSQL: one API replica runs (ADR 0038), and limits keyed by client never
  let an attacker slow down a victim's own sign-in. Limits reset when the API
  restarts, and a shared address (NAT) shares a bucket.
- New passwords (registration, reset and change) are checked against Have I Been
  Pwned's range API with k-anonymity: only the first five hex characters of the
  SHA-1 leave the server, with response padding. The check runs only after the
  session and current password, or the code, have been validated, so a request
  that fails authentication answers 401 and never calls it. A match answers 422
  and the interface asks for another password. The check has a 2-second timeout and
  fails open, so an outage of the service never blocks an account; the length
  rule still applies. Sign-in does not call it.
- The API deletes, once an hour, expired verification and reset codes, account
  email whose code expired, and sessions past their absolute expiry or 24 hours
  idle. Every removed row had already stopped working; this bounds how long it is
  stored, including when account email is off and no mailer runs.
- Argon2id uses 64 MiB, 2 iterations and parallelism 1. Measured on the
  production VPS: 19 MiB/t=2 26 ms, 46 MiB/t=1 37 ms, 64 MiB/t=2 81 ms,
  64 MiB/t=3 118 ms, 128 MiB/t=2 185 ms per hash. Earlier hashes upgrade at the
  next sign-in. The four hashing slots allow four derivations at once: about
  256 MiB at the current cost, and up to about 512 MiB if four stored hashes use
  the largest accepted cost (128 MiB). These figures are arithmetic from the
  parameters, not a measured or enforced limit on process memory.
- The interface does not state how long to wait after a 429: the email routes
  refill one request every 10 minutes, so it asks the reader to wait a few
  minutes.
- Alternatives considered: limits in PostgreSQL (survive restarts and replicas,
  but add writes per attempt and store addresses) and limits at the proxy (Caddy
  has no built-in rate limiter). For breached passwords, a local list (no network
  call, but a multi-gigabyte download to maintain) or no check.

## Consequences

Readers keep full access without an account. Opaque sessions give simple, immediate
revocation at the cost of one lookup per authenticated request. The project
takes on personal data, abuse handling, password hashing and recovery
responsibilities, and an external dependency on Resend for email delivery. Real
delivery depends on a verified sending domain, approved activation and the hosting
decision (#20), which are still open.

## Revisit when

The login direction changes, the sending domain is verified and real email delivery
is approved; hosting (#20) determines
whether rate limiting and the private Go API boundary can be enforced outside the
application; #18 needs account-synchronized preferences; or measured session lookup
cost justifies reconsidering the session model.

## Questions

Resolved in the discussion on #17:

1. Account identifier: email. A public username can be added later if needed.
2. Verification and recovery: Resend email for both, available before public
   registration opens.
3. Session lifetimes: 24-hour idle and 7-day absolute. No pepper until there is a
   rotation plan.
4. `golang.org/x/crypto` is approved for Argon2id.
5. Deletion: current password plus explicit confirmation, with immediate session
   revocation.
6. Missing `Origin`: accepted only when `Sec-Fetch-Site` is `same-origin`.

Still open:

- Replaying account erasures after a database restore (#229), before public
  registration opens. Retention itself is settled in ADR 0068.
- A pepper rotation plan, if a pepper is wanted later.
- Whether limits move out of the application if the API ever runs as more than
  one replica.
