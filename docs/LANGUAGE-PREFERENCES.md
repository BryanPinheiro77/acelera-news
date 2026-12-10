# Language preferences — first issue #6 increment

## Accepted behavior and scope

Bryan selected unchanged URLs and a cookie preference, with pt-BR until the
reader explicitly chooses English or Spanish. Article-language exceptions are
accepted as temporary within the current tab and cleared on a platform-language
change. Internal reading for news/papers is required: permitted summaries first,
full text only where source admission permits it. See ADR 0011 and issues #13/#16.

This interface increment implements localization and its cookie. The offline Go
reading-target/tab-override/translation-availability contract and tests merged
separately in PR #32; see ARTICLE-LANGUAGE-CONTRACT.md. The local internal reader now integrates the Go language planner and production
browser choices; see INTERNAL-READING.md. Actual translation storage/execution and
translated feed projection remain pending under #6/#16.
The development-only preview now demonstrates that interaction with authored
fictional variants; it is not wired to the Go planner or a translation provider. Actual
translation execution is #16. Do not close #6 or claim translated news for this
first increment. No provider calls, jobs or database changes are introduced.

## Implementation

- locales.ts validates exact pt-BR/en/es values. Missing/invalid preferences fall
  back to pt-BR. Accept-Language does not override the explicit default.
- messages.ts contains typed three-language tuples. Existing Intl APIs format
  dates and language names. No new internationalization dependency is installed.
- server.ts reads the preference through async Next.js cookies(), cached only
  within the React server request. Root layout and page metadata use it.
- Only the selected dictionary crosses the server/client boundary. I18nProvider
  exposes that locale/dictionary to interactive presentation components.
- LanguageControl is a custom native disclosure with autonym buttons and a form
  Server Action. Saving re-renders server content through Next.js, preserving
  mounted client state. Escape closes the disclosure. Focus returns to its trigger
  after success, or a retry option after an error.
- The Server Action validates the input before writing a host-only cookie named
  acelera-news-language. It uses path /, a one-year max-age, HttpOnly, SameSite=Lax
  and Secure in production. This preference cookie is not identity/authorization;
  no authentication or account synchronization mechanism is chosen by it.
- Landing, feed, brand study, navigation, statuses, shared controls, metadata,
  dates and accessible interface labels are localized. Publisher text/proper names
  remain original. Preview source/topic labels are explicitly fictional display
  data. The fixed Open Graph artwork is not regenerated per locale.

Reading a cookie makes the page request-rendered rather than a fully static shell.
Keep language-dependent HTML private/uncached across readers. There is no locale
URL prefix; a shared URL does not carry the sender's chosen language. Ordinary
links and the public Go article contract remain unchanged. The Next.js action is
presentation-only; article-language, permission and translation business rules
continue to belong in Go.

## Validation

Thirteen Node tests cover the existing article transport/refresh contract and the new
preference/default validation, dictionary completeness, distinct status strings,
complete demo variants and every platform/article-choice combination without
mutating original fixture data, plus reading-response and proxy boundaries.
Frontend lint, TypeScript and production build passed locally. Hosted CI has not
run for this unpushed increment.

Browser checks verified pt-BR to English to Spanish through keyboard form
submission, translated navigation/status/date/language labels and html lang,
cookie persistence between feed and landing, menu closure/focus restoration,
and a rejected unsupported locale retaining the current choice with an error.
Original publication text remained unchanged with a translation-unavailable
notice. At 390px, the open language menu remained inside the viewport; the page
did not overflow. Desktop was checked at 1440px with the same reading layout.

Separate HTTP requests with no preference, pt-BR, en, es and an unsupported value
returned the expected server-rendered html language. Production HTTP checks confirmed private/no-cache/no-store HTML for the tested
preferences and a 404 for the development-only preview.
No complete accessibility, translation-quality or production performance claim
is made. The Go suites are unchanged; no PostgreSQL validation is needed here.

## Development-only publication language demonstration

At /feed/preview, six fictional publications have authored title/summary versions
in pt-BR, en and es. The development gate runs before importing those fixtures;
production requests still return 404. The real /feed remains API-backed, showing
original text and the translation-unavailable notice. No translation provider,
Go runtime request, admission decision, job or database write is introduced.

Changing platform language switches every demo publication to its corresponding
version. Each card offers platform default, original, or an explicit language.
Non-original versions say "Demo translation"; originals keep their actual locale
and the original source URL. The shared ArticleRow receives display text separately
from original metadata, and exposes a children slot for preview-only controls.

PreviewPublications is keyed by platform locale: a change clears every temporary
choice. Topic filters preserve its instance and hidden articles' choices. State
lives only in the mounted view, isolated from other tabs; reload or leaving this
view also clears it. No account/cookie/session storage of overrides is claimed.
Production preference resolution, permission checks and exact translation-version
matching remain Go-owned and are not reproduced by the demo text selector.

Keyboard browser checks verified global PT/EN/ES titles and summaries, a Portuguese
exception under English without affecting other cards, preservation across topic
filters, reset on switching to Spanish, original choice, unchanged source links,
menu closure and focus restoration. Desktop had three columns at 1440px; mobile
used a list at 390px without horizontal overflow. Both themes were inspected.
These are functional/visual checks, not a translation-quality evaluation.

## Internal reader integration update

/articles/{id} sends the validated platform locale and optional article choice
through the same-origin API route to Go. The reader displays Go's original,
translated, pending, failed or unavailable state and provides an explicit original
alternative. Current source admission and an unset translation lookup mean that
real translated text is not yet available. The feed still projects originals.

Real article choices now live in a root presentation provider so they survive
client navigation in the tab. They clear before rendering on a platform-language
change, and on full reload. They remain separate from fictional preview choices.
See INTERNAL-READING.md for bounds, tests and runtime limitations.
