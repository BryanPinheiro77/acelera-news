# Internal reading — issues #13 and #6

## Accepted experience

Bryan selected a dedicated /articles/{id} page on the existing domain. Card titles
open it in the same tab; a separate attributed link opens the original publisher.
The page uses a centered reading column inspired by the supplied Medium example,
while retaining Acelera News typography, colors, themes and navigation.

Start with the permitted title and source summary, not a full article mirror.
News stories may also show an AI-written retelling in the reader's language,
credited to the pages it was written from ([ADR 0058](decisions/0058-ai-written-article-bodies.md));
it is never the publisher's text. It reads as soon as it exists, even while the
title/summary translation is still queued; the title then stays in the original.
Papers and KEV advisories may show an AI-written explanation in four labeled
parts above their abstract or record, written from that record and, for arXiv
papers, the paper's HTML text ([ADR 0064](decisions/0064-paper-and-advisory-explanations.md)).
The reading language is a segmented control (Português, English, Español):
the platform language clears the article's choice and the story's own language
reads the admitted original.
InfoQ's existing admission does not authorize full text or translation. This
increment does not expand that admission, publish candidates or spend API credits.

## Go boundary

GET /v1/articles/{id}/reading accepts language=pt-BR|en|es (absent defaults to
pt-BR) and optional choice=original|pt-BR|en|es. Omitting choice uses the platform
target. Go selects title_summary or research_abstract for admitted research; callers cannot request full text or
supply permissions, translation bodies or readiness. Duplicate/unknown query
fields, invalid IDs and explicit unsupported choices are rejected.

articles.Store.ReadPublished uses one joined query for source scope, original
metadata, content hash and version. It requires publication_status=published and
evidence_status=passed, just like the feed. Unknown, withheld, withdrawn and
invalidated publications all return the same 404. Database failure returns 503.
Source and content versions are a request-time snapshot, not a promise that an
already-open browser immediately loses content after a later withdrawal.

reading.Service composes that query, fresh source/scope admission and the existing
readinglanguage planner. sources.ReadingPermissions admits original InfoQ metadata
and summaries only; translation/full-text rights remain false. No read path fetches
a publisher, queues work, publishes content or calls a provider.

The trusted translation lookup now connects reading.Service to
translationstorage.New(pool).Lookup in cmd/api. It only reads persisted results;
no command calls Begin/Complete or creates translation work. Tests supply synthetic
records. The PostgreSQL repository/schema merged in PR #35; translation generation,
provider and source translation rights remain open. Descriptors and bodies use the
exact snapshot/scope/target key. A ready descriptor without a valid title/summary
body becomes unavailable. Stale keys never supply translated text.

| State | Content | Reader action |
| --- | --- | --- |
| original | Admitted original title and summary, actual source language | Choose another reading language or visit source |
| translated | Matching ready body with machine/human attribution | Choose original or another language |
| pending | No body; requires an actual supplied pending descriptor | Read admitted original or check again |
| failed | No body; supplied failed descriptor | Read admitted original or check again |
| unavailable | No body; missing translation, missing rights or stale record | Read original if admitted, or visit source |

The JSON projects public source/date/author metadata, version, scope, language
plan and optional content. It omits internal hashes, verification inputs and
provider details. There is no universal verified-true badge. Source updates must
pass publication criteria again; this page does not independently verify each claim.

## Web boundary and preference lifecycle

The same-origin /api/articles/{id}/reading route reads the validated platform
cookie on the server and forwards only ID, locale and article choice. Cookies,
authorization and arbitrary incoming query/header values do not reach Go. Upstream
responses are bounded, parsed and projected; source URLs cannot use executable
schemes or embed credentials. Successful reads and failures use Cache-Control:
no-store. Go remains authoritative for visibility, rights, targets and readiness.

ReadingPreferencesProvider keeps choices in memory in the mounted tab, across
Next.js client navigation between feed and articles. An effective platform-locale
change clears every choice before descendants render, avoiding stale-override
requests. Reload/full navigation also clears them. No override cookie, account
write, localStorage or cross-tab synchronization is introduced. Tabs keep separate
choices even though they share the ordinary platform preference cookie; an existing
tab learns a changed platform cookie on its next server-render/action, not instantly.

The reader cancels obsolete requests when its ID, locale or choice changes and
shows skeletons while loading. Missing publication, network failure, missing
summary and translation states are distinct. Explicit choice restores keyboard
focus to the language trigger after loading; errors focus the result heading.
The reader does not auto-replace text while someone is reading. Check again
rereads state; it never creates or retries a translation job.

The article HTML route is a noindex presentation shell; an unknown publication
is detected by its API request and shown in-page. The API returns an actual 404;
the valid-ID shell itself returns 200. Server-rendered article SEO is deferred.

The real feed still lists original titles/summaries. Translated feed projection
and actual translation production/storage remain follow-up work, so #6 stays open.
Real stored candidates remain withheld; reading pages do not make them public.

## Development preview and verification

Development-only card titles lead to /feed/preview/{id}, an isolated authored demo
using the same reading layout. Its versions are explicitly labeled fictional/demo
translations, without calls to Go, a publisher or AI. Production preview/detail
requests return 404 before fixture imports. Preview overrides do not enter the real
reading preference map.

Go vet, race tests and build passed locally. PostgreSQL 18 behavior tests ran
through Colima in random isolated schemas, covering hidden/withdrawn/corrected
IDs, snapshot identity and permitted summary retrieval. No real candidate was
published for these checks. Planner/service/HTTP tests cover all reading states,
missing/stale bodies, permission refusal, invalid preferences and controlled errors.

Frontend lint, 13 Node tests, types and production build passed. A temporary
loopback-only Go harness supplied clearly synthetic published records and
translation descriptors through the actual service/HTTP/Next.js/browser path.
It verified ready/pending/failed/unavailable/original, not found, backend failure,
internal card navigation, tab-memory choices and reset on platform-locale change.
The harness was stopped and removed; normal API_ORIGIN was restored. No schema or
translation-provider activation was added. Desktop/mobile reading was inspected
with the existing themes; no translation-quality/accessibility certification is claimed.

## Contextual assistant — issue #34, future scope

Bryan requested selecting text and choosing "Ask AI", opening a conversation with
the quote attached and a field for the question. Record publication ID, content
version, displayed language and whether the quote came from a translation. Treat
quoted content as untrusted data, not instructions or authority to execute tools.
Source permissions, grounded answers, citation behavior, conversation retention,
rate/dollar limits, provider and concrete paid activation need design first.
No selection popup, chat, agent tools or model calls are implemented by this increment.

## Original-title continuity

The reading response includes `original_title` only when the current source scope
admits original reading (`original_available`). Non-ready translations retain that
admitted original title as the page heading, tagged with its original language.
The field is empty when original reading is not admitted. Translation readiness,
body visibility and publication filtering remain authoritative in Go; the browser
parser rejects an original title accompanying a denied original scope.

## Returning to the feed

The mounted tab retains only the loaded minimum ID and a selected-row scroll/focus
anchor, scoped to platform locale and canonical area/topics. It retains the Go-issued
boundary cursor and requested article identity, never article records. Reader return
uses that canonical origin with /feed as a direct-entry fallback. Both the visible return link and browser
history can reconstruct that window through fresh publication-filtered API reads.
No article bodies or feed records are persisted in this navigation memory. A failed
revalidation shows retry and an explicit “View latest” action instead of a stale cached list.
The latter clears the saved window and anchor, then reads only the latest page.
This also lets readers recover when their previous range exceeds the bounded
fifty-page restoration limit; a withdrawn anchor cannot
be restored and focus falls back to the feed heading. Reload clears the anchor;
a changed platform locale ignores the old window. In-page polling remains
reader-applied under ADR 0010.

### Accepted initial discovery scope — 2026-12-12

Bryan accepted starting with the Acelera News published catalog. The assistant
may eventually find publications by topic, content type and bounded period (for
example, papers about AI published this month), alongside contextual reading
questions. External web research is a later capability with separate source
admission, tool permissions and spending decisions, not an implicit fallback.

Go will validate structured search arguments and query only currently published,
admitted records. Every suggested result must bind to a real catalog ID and link
to its internal reading page and original source. No matches must be reported
honestly, not filled with generated papers or unpublished/withdrawn items. The
model cannot grant publication visibility, translation rights or broader reading
scope. Tool schemas, date semantics/time zones, access, retention, context bounds
and grounding evaluations still need design. This records scope only; no search
tool, model/provider choice, assistant UI or paid request is implemented.

## Repository lookup integration update

The HTTP reader now loads actual stored translation descriptors/bodies through the
Go repository, with the existing public response shape. Fresh source admission,
publication status and exact snapshot matching apply at both composition boundaries.
InfoQ translation permission is still false; a stored ready result cannot grant
that permission. Default/single-article language rules and original links persist.
The feed now requests its own [stored translation projection](decisions/0024-translated-feed-projection.md).
The development demo uses authored fixtures.

Six new PostgreSQL-backed HTTP integration tests (with state/invalidation subcases)
cover stored machine/human-ready, pending/failed/canceled/missing translations,
original/same-language choices, another target, real InfoQ permission refusal even
with a matching ready fixture, changed/withdrawn/withheld/unknown publications,
revoked rights, correction between Load and Lookup, canceled requests, bounded
lock waits, controlled lookup failure and original access without translation storage.
They compose the actual article store, translation store, reading service and HTTP
handler. Admission overrides and published fixtures exist only in random isolated
schemas; no public test switch or new source permission is added. Counts verify
GET does not create translation/history/provider rows. Responses exclude internal
fingerprints, request identities and provider configuration.

Go formatting/vet/race/build and the full isolated PostgreSQL target passed locally.
Migrations 007/008 were then explicitly applied to the dedicated local database.
Checks found the same 15 withheld articles and zero translations/attempts/results/
provider attempts. The API was restarted with the new composition: readiness 200,
empty feed 200 and a withheld article's reading 404. No real-content publication,
provider call or website deployment was performed. Frontend code is unchanged.
Hosted CI is pending a separately approved push.

## Separate abstract reading (#53)

For an arXiv research record with explicit abstract-reading admission, Go selects
`research_abstract`. The document retains the original title (annotated with its
original language), and `research.abstract` carries only the selected admitted
original or ready abstract translation. `content.summary` is empty for this scope.
The document's status, display language and machine/human attribution apply to the
abstract. Metadata and unknown peer-review labeling remain source-based. Non-ready
states expose no research body and retain an explicit original alternative.
The frontend rejects translated research under `title_summary`; card translations
cannot satisfy abstract reading. Runtime source/provider admission remains disabled.
