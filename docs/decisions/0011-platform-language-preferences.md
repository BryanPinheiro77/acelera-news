# 0011 — Platform language preferences

- Status: Accepted for unchanged URLs, preference cookie and temporary article overrides; implementation in progress
- Date: 2026-12-10

## Context and constraints

Issue #5 is merged. At the start of #6, the interface used pt-BR strings and its
real feed showed original permitted metadata. Bryan accepted Portuguese, English and Spanish
as initial locales. The platform language must govern interface and default
article reading language, with a separate per-article override. Original text,
source links and translation labels must be preserved. Translation execution,
rights, timing/provider and authenticated preference synchronization remain open.

This increment must not spend API credits or imply that changing interface
language creates a news translation. Go owns article-language policy and eventual
translation jobs; Next.js owns interface presentation.

## Options

1. Preserve / and /feed; store an explicit language preference in a cookie.
   Server rendering can use the chosen interface language without changing URLs.
   Shared links do not carry that preference; rendered content must not be cached
   across languages without a suitable key.
2. Prefix routes, for example /pt-BR/feed, /en/feed and /es/feed. Links express the
   locale and future indexing can distinguish language versions, at the cost of
   routing, redirects, canonical/hreflang rules and locale-switch navigation.
3. Browser-only preference storage. Fewer server concerns, but the initial server
   document cannot know the selection; this adds visible language changes after
   hydration and weaker metadata/language semantics.

## Decision

Bryan accepted option 1: unchanged URLs with a preference cookie and pt-BR as
default until an explicit choice. He also accepted per-article exceptions scoped
to the current tab and cleared when the platform language changes.

Start with typed interface dictionaries and existing Intl formatting, without a
new i18n dependency. Revisit a dedicated library if message/pluralization or routing
requirements justify it. Account sync, translation provider, source permissions
and production article-translation storage/execution remain open.

The interface cookie is host-only, HttpOnly, SameSite=Lax, path /, one-year
max-age and Secure in production. Invalid or absent preferences fall back to
pt-BR without consulting Accept-Language. This is a non-authentication presentation
cookie. Cookie writes occur only in a validated Next.js Server Action.

The local interface increment implements localization. The Go article-language
contract/tests merged separately in PR #32, including accepted tab-override
semantics and version/scope-bound availability. The local internal reader now
integrates runtime choices and the planner through Go; see ADR 0012. Production
translation-body storage/execution are not implemented. Interface
localization may proceed independently of live translation once its design is
accepted. Never silently claim original-language text is a requested translation.

## Consequences

An explicit reading target does not grant redistribution/translation rights.
Pending, unavailable and failed translations need honest states and access to the
original. No AI is necessary to translate static interface messages. Tests must
cover preference combinations and missing translations, with production behavior
remaining independent of fictional development preview text.

## Revisit when

Locale-specific share links/indexing become a requirement, account synchronization
is designed, or actual translation availability/source permissions change.
