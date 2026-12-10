# Roadmap and contribution opportunities

Track progress in [GitHub roadmap #8](https://github.com/BryanPinheiro77/acelera-news/issues/8).
There are no committed delivery dates. Issues describe acceptance criteria; design
questions remain open where explicitly noted. Implementation status must distinguish
published work from local changes awaiting push approval.

## Delivery sequence

| Stage | Work | Issues |
|---|---|---|
| 1 | Claim extraction/evaluation, durable spending limits and version-safe automated publication | [#2](https://github.com/BryanPinheiro77/acelera-news/issues/2), [#3](https://github.com/BryanPinheiro77/acelera-news/issues/3), [#4](https://github.com/BryanPinheiro77/acelera-news/issues/4) |
| 2 | Real API reading, skeleton/error states, gentle news refresh and locale/translation behavior | [#5](https://github.com/BryanPinheiro77/acelera-news/issues/5), [#6](https://github.com/BryanPinheiro77/acelera-news/issues/6) |
| Parallel | Research one Brazilian publisher's exact metadata/excerpt permissions; good first issue | [#1](https://github.com/BryanPinheiro77/acelera-news/issues/1) |
| 3 | PostgreSQL CI tests and agreed main-branch protections after the basic content flow | [#7](https://github.com/BryanPinheiro77/acelera-news/issues/7) |

Later: collection scheduling, release continuity, optional accounts and notifications.
Each needs its own discussion. A task being listed does not authorize paid calls,
provider activation, deployment, new sources or changes to repository protections.

## Experience and security requirements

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

Bryan selected Portuguese, English and Spanish as the first supported languages.
The user-selected platform language controls application navigation, controls,
formats/messages and the default reading language for every news item. News
should be shown in that chosen language, using translation when its original
language differs. This is not an original-language-by-default experience.

A per-article language selector overrides that default for the particular article
without changing the platform preference. For example: platform English -> news
English by default -> select Portuguese for one article -> navigation and other
articles stay English. Changing the platform language resets the default reading
target; an explicit article choice remains scoped to that article. Exact override
persistence and precedence across later preference changes need discussion.

Retain original source text/language and the original source URL. Store translations
separately, with machine-translation labels and provenance. Translation pending,
unsupported language and failures need honest states; do not silently present an
untranslated story as matching the chosen language. Keep the original accessible
as an explicit alternative, without hiding translation failure.

Cache/reuse permitted translations by source-content version and target language;
provider, timing, jobs and cache implementation are still open. Interface strings
can be localized without AI. The initial InfoQ scope is permitted metadata/summary
and attribution plus source link, not full-article republication. A platform language
preference does not expand a source's redistribution/translation rights. Discuss
routing, localization library, quality checks and cost controls before implementation.

## Automated publication

Bryan rejected routine manual article review. Source/content checks and publication
must run automatically, with traceable outcomes. ADR 0007 proposes a conservative
policy that excludes failed/inconclusive candidates without creating a manual queue.
The actual evidence rules and AI involvement remain open; no truth guarantee is
claimed. Source admission is separate from recurring per-article processing.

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

After the basic content path works, agree on stronger CI, required pull requests,
required checks, review policy and main-branch protections. Public contributions
do not confer write/merge rights. Account for Bryan being the sole maintainer
when selecting reviewer requirements, rather than accidentally blocking all of
his own changes. Concrete GitHub settings remain unconfigured and pending discussion.

Keep coherent local commits, but ask Bryan before each push. Prepare a reviewable
batch and wait for explicit approval; earlier source-publication permission does
not authorize recurring pushes.

InfoQ RSS collection, PostgreSQL storage and a filtered read API now work locally.
Next: agree on the factual-evidence mechanism, implement automatic publication,
then connect the frontend feed. Current candidates remain withheld automatically. Add initial
loading/error states when content is integrated, then agree on refresh behavior.
Deploy continuity and accounts follow their own design discussions. No deployment,
paid API experiment, scheduler or authentication feature is enabled by this document.
