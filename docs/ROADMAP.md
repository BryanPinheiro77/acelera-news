# Detailed product requirements

The project roadmap is [ROADMAP.md](../ROADMAP.md) at the repository root.
This document retains detailed experience/security requirements; GitHub issues
track implementation work and do not replace the Markdown roadmap.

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
- Accepted in ADR 0010: poll every 60 seconds in visible tabs and show a notice
  before applying changes. This is implemented locally; no provider is invoked.
- Use compact three-column desktop cards (two at intermediate widths) and a mobile list in the feed and future
  topic pages. Each article may belong to multiple topics. Dedicated topic pages
  are required; ADRs 0017/0018 accept taxonomy, routes and query/filter semantics.
  The #11 integration merged in PR #47 after independent review and hosted CI,
  with synthetic API/browser checks. Real classification is disabled.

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
target. ADR 0011 accepts mounted-tab article overrides across client navigation;
changing the platform language or fully reloading clears them. URLs stay unchanged
and the explicit platform preference uses a server-set cookie.

Retain original source text/language and the original source URL. Store translations
separately, with machine-translation labels and provenance. Translation pending,
unsupported language and failures need honest states; do not silently present an
untranslated story as matching the chosen language. Keep the original accessible
as an explicit alternative, without hiding translation failure.

Cache/reuse permitted translations by source-content version and target language;
the offline storage/executor/intents foundation is merged under #16. ADR 0014
accepts post-publication generation; runtime consumption/recovery is #44 and
durable publication linkage is #45. Feed projection is #52 and separate abstract
translation scope is #53. Provider activation and source rights remain gated. Interface strings
can be localized without AI. The initial InfoQ scope is permitted metadata/summary
and attribution plus source link, not full-article republication. A platform language
preference does not expand a source's redistribution/translation rights. Discuss
routing, localization library, quality checks and cost controls before implementation.

## Internal reading

Bryan requires readers to open a summary or permitted full publication inside
Acelera News, including papers, with translation of that available content. The
feed is an entry point to reading, not only a list of outbound links. Issue #13
tracks the reading surface; #16 tracks actual versioned translations. InfoQ
currently admits metadata/summary only, so start with that scope and retain the
original link. Full text requires source-specific admission; no extraction or
republication rights are inferred from a feed or locale preference.

## Automated publication

Bryan rejected routine manual article review. Source/content checks and publication
must run automatically, with traceable outcomes. ADR 0007 proposes a conservative
policy that excludes failed/inconclusive candidates without creating a manual queue.
ADR 0036 later accepted the broad verification policy; it is implemented offline
and not yet qualified live (#82). No truth guarantee is claimed. Source admission is separate from recurring per-article processing.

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
- Agreed in #17 (recorded in ADR 0023 by open PR #69; ADR 0023 is still Proposed
  on main and nothing is implemented): email/password sign-in, opaque
  PostgreSQL-backed sessions, Argon2id password hashes, email verification and
  reset, and Origin-based CSRF checks. Final Argon2id parameters, retention for
  deleted accounts and edge rate limits remain open.

## Explicit interests and personalized reading

Bryan requested topic interest controls, a personalized "Para você" feed and
optional topic notifications. A logged-in reader accesses their account from the
far-right header action, replacing the signed-out sign-in/register controls.
Theme controls precede account access. Only the signed-out ordering is implemented.

Recommendation, not a selected backend design: call the topic action "Seguir"
rather than conflating topic preferences with article likes. Exact terminology
and persistence need agreement when implementing #17/#18. Accepted on 2026-12-14:
following topics requires a signed-in account; guests use the existing public
topic filters, without device-only interests or a guest-to-account merge.
Use explicit saved topic interests for the initial personalized experience; do
not infer engagement tracking, an AI recommender or a ranking formula from this
requirement. Those mechanisms have not been selected. Content must still pass
the same publication policy as the public feed, irrespective of personal interests.

Notification consent is independent from following or account creation. Readers
must be able to disable it. Channel, cadence, provider, permissions and retention
remain design work. All account interests, authorization, publication eligibility
and delivery rules belong in Go. Do not fake a signed-in account or working
notification controls in the preview before the corresponding backend exists.

## Increment order

After the basic content path works, agree on stronger CI, required pull requests,
required checks, review policy and main-branch protections. Public contributions
do not confer write/merge rights. Account for Bryan being the sole maintainer
when selecting reviewer requirements, rather than accidentally blocking all of
his own changes. Main protection settings were agreed and applied in #57 (PR #78).

Keep coherent local commits, but ask Bryan before each push. Prepare a reviewable
batch and wait for explicit approval; earlier source-publication permission does
not authorize recurring pushes.

InfoQ RSS collection, PostgreSQL storage and a filtered read API now work locally.
The frontend is connected locally with initial skeletons, empty/error states,
pagination and reader-applied refresh. Next: agree on the factual-evidence mechanism
and implement automatic publication. Current candidates remain withheld.
Deploy continuity and accounts follow their own design discussions. No deployment,
paid API experiment, scheduler or authentication feature is enabled by this document.

## Contextual reading assistant — requested, not implemented

Select a passage in the internal reader and choose "Ask AI". Open a conversation
with the quote attached and let the reader write a question. Bind the quote to
publication ID, content version and displayed language, including translation
provenance. Do not invent citations or let source text authorize tools. Discuss
answer grounding, source/translation rights, conversation retention, abuse/cost
limits, model and concrete activation before implementation. This requirement
does not enable paid calls or grant any publisher's full-text rights.
