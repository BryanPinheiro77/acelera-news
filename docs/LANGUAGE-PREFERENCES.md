# Language preferences — first issue #6 increment

## Accepted behavior and scope

Bryan selected unchanged URLs and a cookie preference, with pt-BR until the
reader explicitly chooses English or Spanish. Article-language exceptions are
accepted as temporary within the current tab and cleared on a platform-language
change. Internal reading for news/papers is required: permitted summaries first,
full text only where source admission permits it. See ADR 0011 and issues #13/#16.

This interface increment implements localization and its cookie. The offline Go
reading-target/tab-override/translation-availability contract and tests merged
separately in PR #32; see ARTICLE-LANGUAGE-CONTRACT.md. Runtime article-language
integration and browser override controls remain pending under #6. Actual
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

Nine Node tests cover the existing article transport/refresh contract and the new
preference/default validation, dictionary completeness and distinct status strings.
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
