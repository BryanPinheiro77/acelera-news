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

## Independent interface and article languages

Bryan requires a platform language preference that translates application navigation,
controls, dates and messages, plus an independent language choice per article.
For example, an English interface can display a particular article in Portuguese
without switching the rest of the platform. The original language and original
source link remain accessible. Portuguese is implemented today; English/Spanish
are suggested initial additions, not accepted locale choices.

Keep original source text separate from optional translations. Preserve source
language evidence and attach machine-translation labels and provenance. Unsupported
languages, absent translations, pending work and failures need honest states, with
the original remaining usable. A translation must not change publication evidence
or become a separate source. Store/reuse translations by source-content version
and target language; the concrete cache/job implementation and provider are pending.

Do not translate or republish more than a source permits. The initial InfoQ scope
is metadata/summary with attribution and the original link, not a full-article
mirror. Interface localization can work without any AI service. Discuss locale
selection/persistence, routing, library choice, supported languages, translation
scope, quality review and cost controls before implementation.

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

InfoQ RSS is the accepted first source. Next: agree on publication validation,
then implement one source through Go, PostgreSQL, a read API and the feed. Add initial
loading/error states when content is integrated, then agree on refresh behavior.
Deploy continuity and accounts follow their own design discussions. No deployment,
paid API experiment, scheduler or authentication feature is enabled by this document.
