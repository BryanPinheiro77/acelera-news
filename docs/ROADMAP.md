# Future experience and security requirements

Bryan confirmed these expectations on 2026-12-09. They are requirements to guide
incremental design, not implemented features or chosen infrastructure. Discuss
meaningful mechanisms and tradeoffs together before implementing them.

## Loading and content updates

- Use skeletons for actual initial loading, with reserved layout space and reduced
  motion support. Do not add fake delays to show a skeleton.
- Refresh available news while the reader stays on the page, preserving reading
  position, filters and current content. Background refresh should not replace
  a usable feed with a loading skeleton or erase it on a transient error.
- Discuss periodic polling, Server-Sent Events and other real needs before choosing
  a transport. A gentle new-items affordance can avoid moving an article while
  it is being read; exact behavior remains open.

## Releases while a page is open

News updates and application releases are different problems. Refreshing API data
does not replace the JavaScript/CSS already loaded in a tab.

Bryan wants updates without requiring a manual reload and without disrupting
ongoing use. This is a continuity goal, not a guarantee of live code replacement.
Before deployment, compare compatibility windows, version detection, preserved UI
state, and safe automatic refresh boundaries. Do not force reloads during forms or
assume development hot reload solves production release compatibility. Keep API
contracts compatible with older open clients while a release rolls out.

## Backend ownership and secrets

- Go owns collection, validation, persistence, authorization, AI calls and business
  decisions. Frontend interaction, display state and loading affordances remain
  presentation responsibilities; browser validation never replaces backend checks.
- Application secrets (database credentials, provider keys and signing secrets)
  come from server environment variables. Local .env files remain ignored; examples
  contain placeholders. Do not expose secrets in NEXT_PUBLIC variables or logs.
- User passwords belong neither in .env nor in plaintext storage. If password login
  is selected, persist a salted password hash in PostgreSQL. Choose the password
  hashing algorithm and work parameters together before implementation.

## Authentication later

- Use cookies for authentication sessions, with HttpOnly and Secure in production;
  discuss SameSite, CSRF protection, expiry, rotation and revocation when designing
  the actual login flow. Do not put authentication credentials in localStorage.
- Open reading remains available. Optional accounts, account recovery, notification
  consent and delivery are separate product decisions.
- Cookie sessions do not by themselves decide opaque server-side sessions versus
  signed tokens, an identity provider, or a login method. These choices remain open.

## Increment order

The current task is source research and accepted collection direction. Next:
one approved source through Go, PostgreSQL, a read API and the feed. Add initial
loading/error states when content is integrated, then agree on refresh behavior.
Deploy continuity and accounts follow their own design discussions. No deployment,
paid API experiment, scheduler or authentication feature is enabled by this document.
