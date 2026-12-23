# 0060 — Single-operator admin panel

- Status: Accepted and implemented
- Date: 2026-12-23
- Related: [ADR 0023](0023-accounts-and-cookie-sessions.md) (reader accounts, proposed), [ADR 0038](0038-single-vps-deployment.md), issue #138

## Context and constraints

Bryan wants one page to see newsletter subscribers, what was collected,
published and withheld, translations, AI bodies and DeepSeek spend. Until now
these numbers came from SQL over SSH or `cmd/pipeline-report`. Reader accounts
(ADR 0023) are not implemented, and the only person who needs this page is
Bryan. Subscriber emails are personal data (LGPD): the page must not be public
or indexed, and it must not log them.

## Options

1. **One admin password, held as a hash in a server environment variable,
   with an opaque cookie session in PostgreSQL.** No account tables or
   recovery flow; rotating the password is an environment change.
2. **Admin role on the ADR 0023 account system.** Right once accounts exist,
   but would first require shipping registration, verification and recovery.
3. **Caddy basic auth in front of `/admin`.** No code, but the password is sent
   on every request, there is no logout or attempt limit, and Go would have to
   trust the proxy for authorization.

## Decision

Option 1, chosen by Bryan on 2026-12-23 ("Senha única de admin").

- `ADMIN_PASSWORD_HASH` (API only) holds `pbkdf2-sha256:<iterations>:<salt>:<key>`
  from `cmd/admin-hash`, which reads the password from standard input. PBKDF2-
  HMAC-SHA256 at 600,000 iterations (OWASP 2023) comes from the Go standard
  library, so no dependency is added; the encoding has no `$`, which Compose
  would interpolate. Passwords need 16 or more characters. An empty value
  disables the panel (404); a malformed value stops the API at startup.
- Go owns authentication. `POST /v1/admin/login` returns a 256-bit random
  token; only its SHA-256 is stored in `admin_sessions`, with a digest of the
  configured hash, so changing the password ends every session. Sessions last
  at most 12 hours and end after 2 idle hours; activity refreshes the idle
  clock at most every 5 minutes. `POST /v1/admin/logout` deletes the row.
- Failed logins are throttled in PostgreSQL: 5 per client address and 30
  overall per 15 minutes, checked under an advisory lock so concurrent guesses
  cannot pass together. Rows older than a day are pruned on each login. The
  overall ceiling lets anyone who keeps failing block new logins, including
  Bryan's, for as long as the failures continue; each window is 15 minutes,
  so continuous attempts can extend it indefinitely. Existing sessions are
  unaffected. To recover, wait, or delete `admin_login_failures` rows on the
  server (blocking the source in Caddy if the attempts persist).
- Next.js presents. `/admin` is a server component; login and logout are
  Server Actions that first apply ADR 0023's origin check against `SITE_URL`,
  which must be the canonical origin readers end on (the apex domain, since
  Caddy redirects `www`).
  The token lives in an HttpOnly, `SameSite=Strict`, `__Host-` cookie (Secure,
  production) and is forwarded to Go as `Authorization: Bearer`; Go never reads
  cookies. The API port stays unpublished (ADR 0038). `/admin` is `noindex`
  and disallowed in robots.txt.
- `GET /v1/admin/overview` reads two read-only snapshots (the existing
  pipeline report, then the rest), so their numbers can differ by moments: newsletter counts and
  up to 500 newest active or pending subscribers (email, state, dates), stored
  articles, entries into published by path (checking, attribution, primary
  source) and withholding reasons in the last 24 hours, the news
  backlog awaiting checking, per-source activity over 7 days, stored
  translations and AI bodies per language, and the existing 24-hour pipeline
  report with DeepSeek allowances.

## Consequences

- Bryan can check the system and the subscriber list without SSH. The panel
  is read-only: it cannot change sources, publication or the newsletter.
- One shared secret: anyone with the password has full read access, and there
  is no recovery other than setting a new hash on the server.
- Emails appear on screen for the authenticated admin only; they are never
  exported or logged by this code.
- Dollar values are the ledger's estimates, not provider invoices.

## Revisit when

- A second person needs access, or reader accounts (ADR 0023) ship: move to
  an admin role with per-person credentials.
- The panel needs actions (pausing sources, withdrawing stories, sending a
  newsletter): those need CSRF-checked mutations and an audit trail.
- The subscriber list outgrows 500 rows: add pagination or search.
