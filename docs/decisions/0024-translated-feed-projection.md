# 0024 — Translated titles and summaries in the feed

- Status: Accepted
- Date: 2026-12-13
- Tracking: [#52](https://github.com/BryanPinheiro77/acelera-news/issues/52)

## Context and constraints

[ADR 0011](0011-platform-language-preferences.md) defines the platform language
cookie and temporary article choices. The [reader](../INTERNAL-READING.md) already
shows versioned stored translations and explicit language states. The feed,
Papers and topic routes previously showed original titles and summaries. This change
projects stored results for already published articles. Translation generation,
abstract translation and new source rights have separate scopes.

The public feed preserves the original source link and metadata. Translation
availability cannot change discovery filters, descending ID order or continuation.
Opening the feed must perform no write, enqueue or model call.

## Options

| Question | Recommended | Alternative |
| --- | --- | --- |
| Feed reading language | Cards follow the platform language; the temporary choice stays in the reader. This keeps pagination and server projection independent of tab state. | Reflect per-article choices on cards. This requires a bounded override payload and another set of refresh, race and restored-window cases. |
| Translation pending, failed or unavailable | Show the admitted original with its language and a localized state. Readers can still scan the feed. | Show state and source link only. This hides useful original text in the feed. |
| Feed response | Add an optional reading projection to the existing response. Legacy clients retain original fields. | Introduce a separate localized feed endpoint. This increases routing and compatibility work and risks divergence in selection. |

## Decision

Cards follow the platform language. Per-article choices stay in the reader. Cards
show the admitted original and identify its language and state when a translation
is pending, failed or unavailable.

Add opt-in `language=pt-BR|en|es` on `GET /v1/articles`. Without it, keep
the current original response and query behavior. Reject an invalid or repeated
language with the existing invalid-query response. Next.js reads the validated
locale cookie and passes only that locale to Go along with existing filter and
pagination fields, with no forwarded cookies or authorization headers.
Deploy Go support before enabling the new parameter on the web proxy.

Add `reading_language` at page level when opted in, and a `reading` field on
each item. Keep existing `title`, `summary`, `original_language` and original
source metadata. A translated item carries a body and kind in the new projection.

```json
{
  "reading_language": "en",
  "items": [
    {
      "id": 123,
      "title": "Novo modo de execução",
      "summary": "O modo está disponível em testes.",
      "original_language": "pt-BR",
      "reading": {
        "status": "translated",
        "display_language": "en",
        "translation_kind": "machine",
        "content": {
          "title": "New execution mode",
          "summary": "The mode is available in tests."
        }
      }
    }
  ]
}
```

The example omits unrelated source and pagination fields. Reuse the reader's
language-family rules and statuses. `original` uses the original fields without
a translated body. `pending`, `failed` and `unavailable` also omit the translated
body. The card identifies the actual original language and the localized
translation state. A missing, mismatched or disallowed result counts as
`unavailable`; only a stored pending state appears as `pending`.

Returning the original text requires current original-reading admission. If
that admission is denied for a selected row, fail the opted-in response with
the existing generic availability error before serializing the page. This
keeps unadmitted originals out of the response and avoids dropping rows after
pagination. A denial of translation alone can still show an admitted original
with the unavailable state. Storage failures also fail the request. Legacy
requests retain their existing contract.

Go keeps source and scope admission authoritative and uses exact article ID,
version, content hash, original language, `title_summary` scope and target locale
for lookup. Read only currently published and evidence-passed rows. Load matching
translation metadata and bodies for the bounded page with one batch lookup after
the discovery query, in a read-only REPEATABLE READ transaction. Empty pages
need only the discovery query. Perform no per-card lookup or reader call.
Keep internal hashes, attempt IDs and provider information out of the response.

The Next.js proxy validates the optional page and item fields without choosing
translation eligibility. Compare the response language to the mounted locale.
Cancel obsolete pagination and refresh requests on locale and filter changes.
Keep the cursor tied to discovery filters, and preserve the existing continuity
rules for loaded windows. A change to a translation may appear in the staged
refresh even when no article ID changes. Keep the current reader-applied update.

## Consequences and verification

The new projection adds payload and query work only on opted-in requests.
The proxy allows an additional 512 KiB for up to 50 translated title and summary
pairs, including JSON escapes. Legacy feed and reader responses keep the 1 MiB
limit. Measure database statement count. Verify request-language races, concurrent correction
and withdrawal, source permission revocation, stored state transitions,
Portuguese/English/Spanish, valid source links and loading/failure distinctions.
Check that replacing the locale preserves selection and sort semantics.

Test synthetic PostgreSQL results and the client in the browser. No live
translation model, source admission change or production activation is required.

[ADR 0025](0025-translation-job-consumption.md#reading-projection) extends the
feed and reader with an explicit queued state and lease-aware pending results.

## Revisit when

Readers need card-level overrides, translated abstracts gain separate admission,
or measured lookup or payload cost requires a different projection.
