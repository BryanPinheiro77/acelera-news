# 0023 — Account authentication and cookie sessions

- Status: Proposed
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

Maintainer direction (discussion on #17): cookie sessions and salted password
hashes are the current direction. This record documents alternatives and
tradeoffs before the details are settled.

Current state: no account code, tables or UI exist (migrations 001–010 contain no
user data). Hosting (#20), a message-delivery channel and any paid service are
undecided and unauthorized. This record covers identity and sessions only.
Saved interests and notification preferences belong to #18, and topic surfaces to #11.

Assumptions to confirm with Bryan: the expected number of accounts is small at
first, and the first account feature is saved topic interests (#18).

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

Recommendation, pending Bryan's acceptance. Nothing below is implemented.

- **Session model: A (opaque, server-side).** It fits the existing PostgreSQL
  foundation and makes revocation and "sign out everywhere" straightforward. It also
  avoids a long-lived signing secret.
- **Login method: option 1 (email and password), following the current direction.**
  It has the fewest external dependencies for the login itself. Its main cost is
  that safe recovery needs email delivery, which is still undecided (see
  Recovery). Options 2 and 3 stay documented as alternatives to revisit if
  email delivery or provider tradeoffs change. Store credentials in a table
  separate from users so another method can be added later without reshaping
  accounts.

### Session mechanics

- Token: at least 256 bits from `crypto/rand`, unrelated to the user ID. Store only
  a hash of the token (a fast hash such as SHA-256 is adequate for a high-entropy
  random value), so a database read does not yield usable sessions.
- Issue a new token at login and on password change. Never accept a client-chosen
  session identifier. This addresses session fixation.
- Expiry: an idle timeout and an absolute timeout. The values are product decisions
  to agree with Bryan. Update `last_seen_at` at a bounded rate rather than on every
  request, to limit write load.
- Revocation: logout deletes or revokes the server record. Password change revokes
  the other sessions. A "sign out everywhere" action revokes all of a user's sessions.
- Cleanup: no scheduler exists (#9). Purge expired sessions through an explicit
  command or lazily on access, following the existing explicit-command pattern.

### Cookie and trust boundary

- Host-only, HttpOnly, `Secure` in production, `SameSite=Lax`, `Path=/`. Evaluate the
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

Open for discussion: whether rejecting a missing `Origin` is acceptable for privacy
tools that strip it, whether `Sec-Fetch-Site` should be a primary signal, and whether
`allowedOrigins` is needed once hosting is chosen.

### Password handling (if option 1)

- argon2id through `golang.org/x/crypto`. This is a **new dependency** and needs
  approval. Choose the algorithm and its parameters together, benchmark them on the
  intended hardware, and follow current OWASP guidance for minimums.
- Store the encoded hash with its parameters and per-password salt, so parameters
  can be raised and hashes upgraded at the next login.
- Bound the accepted password length to avoid hashing-based resource exhaustion.
  Prefer length over composition rules and avoid forced periodic rotation.
- An optional server-side pepper in a server-only environment variable adds
  protection against database-only leaks but complicates rotation. Open question.

### Abuse resistance

- Throttle failed logins per account and per source, with state in PostgreSQL (the
  architecture has no broker or cache). Prefer throttling over hard lockout, which
  lets an attacker lock out a victim.
- Return the same response for unknown email and wrong password, and perform
  equivalent hashing work for unknown users to avoid timing differences.
- Rate-limit registration and recovery requests. Where to enforce limits (the
  application or the hosting layer) depends on #20.

### Recovery

Open. Options are no recovery in the first iteration (documented as a limitation),
or a single-use, short-lived token sent by email, stored only as a hash and
revoking existing sessions when used. The second requires the email-delivery
decision from ADR 0003. No paid messaging service is authorized.

### Privacy and deletion

- Store the minimum: normalized email, credential hash, timestamps. Do not store IP
  addresses or user agents unless a concrete need and retention period are defined.
- Account deletion removes credentials, sessions and, once they exist, saved
  interests and notification preferences (#18). Published articles are unaffected.
- Never log passwords, tokens or reset secrets. Treat email addresses as personal
  data in logs.
- Brazilian data-protection rules (LGPD) apply to account data. Bryan should review
  retention and deletion obligations. This record is not legal advice.

### Data model sketch (illustrative, not a migration)

- `users`: id, normalized unique email, created_at, deletion state.
- `credentials`: user_id, kind, secret hash, updated_at.
- `sessions`: id, user_id, unique token_hash, created_at, last_seen_at, idle and
  absolute expiry, revoked_at.

Implementation would add numbered migrations and never edit applied ones.

### Threats and mitigations

| Threat | Mitigation |
| --- | --- |
| Session theft through XSS | HttpOnly cookie, no credentials in browser storage, existing sanitization; add CSP separately |
| Stolen cookie replay | Server-side revocation, idle and absolute expiry. Device binding is out of scope here |
| Session fixation | Server-generated tokens, new token on login and password change |
| CSRF | SameSite, explicit origin check in Next.js before any mutation, no cookie handling in Go, no state change on GET |
| Access to another account's data | Owner always derived from the session in Go, ownership checks, uniform responses |
| Credential stuffing and brute force | Throttling, uniform errors, breached-password handling to be decided |
| Account enumeration | Uniform responses and equivalent timing |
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
production settings.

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

## Consequences

Readers keep full access without an account. Opaque sessions give simple, immediate
revocation at the cost of one lookup per authenticated request. Whatever login
method is chosen, the project takes on personal data, abuse handling and, for
password login, recovery and hashing responsibilities. Recovery and the login
method both depend on decisions about email delivery and hosting that are still open.

## Revisit when

Bryan changes the login direction or selects an email-delivery channel; hosting (#20) determines
whether rate limiting and the private Go API boundary can be enforced outside the
application; #18 needs account-synchronized preferences; or measured session lookup
cost justifies reconsidering the session model.

## Open questions for Bryan

1. Should the account identifier be an email address (needed for recovery and
   later notifications) or a separate username with optional email?
2. Is launching without account recovery acceptable, or is email delivery a
   prerequisite for accounts?
3. Idle and absolute session lifetimes, and whether a pepper is wanted.
4. Approval to add `golang.org/x/crypto` if password login is chosen.
5. Which retention and deletion commitments should be written in the product
   documentation?
6. Is rejecting state-changing requests with a missing `Origin` (unless
   `Sec-Fetch-Site` is `same-origin`) acceptable, given that the framework default
   lets them through?
