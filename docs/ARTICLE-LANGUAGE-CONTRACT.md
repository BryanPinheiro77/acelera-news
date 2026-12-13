# Publication reading-language contract

## Scope and accepted behavior

Issue #6 has two separate increments: cookie-backed interface localization and
the offline Go contract in internal/readinglanguage. This contract is independent
of the interface branch. It does not add an HTTP endpoint, database schema,
provider call, translation job, account synchronization or publication activation.
The existing public article API and currently withheld real records are unchanged.

Bryan accepted pt-BR as the initial platform default, then an explicit choice of
pt-BR/en/es. A publication may override its target without changing the interface
or other publications. Exceptions belong to the current tab and are cleared when
the platform language changes. Internal reading is required for news and papers:
permitted summaries first, full text only after source-specific admission. #13
owns that surface; #16 owns translation storage/execution and live job orchestration.

## Runtime integration update

The pure planner remains provider/storage-neutral. A local reading service now
calls it for published title/summary reads and fresh source admission; see
INTERNAL-READING.md. The PostgreSQL translation lookup is now connected to the service, which never
starts jobs or spends credits. Source translation permissions remain unchanged. The original offline boundaries below describe the
planner itself, not the entire application's current integration status.

## Preference value

NewPreferences validates a supplied platform preference, falling back to pt-BR
for missing/unsupported stored input. WithPlatform is an explicit change command:
unsupported values are errors, a different valid platform clears all exceptions,
and reselecting the current platform preserves them. WithArticle accepts a
supported target, original, or empty to remove the exception. IDs must be positive.

Preferences has private fields and copy-on-change maps. No process-global or
shared mutable state exists. A new value starts a fresh tab; it does not inherit
another tab's exceptions. This defines the lifecycle, not a browser/session storage
mechanism. A future adapter must carry validated per-tab state and discard it on
tab closure. Do not store overrides in the platform cookie or an account silently.

## Snapshot and reuse key

A Snapshot supplies publication ID, positive content version, nonzero stored
32-byte content hash, original-language metadata and requested content scope.
Scopes are title, title_summary and full_text. The enum does not grant permission
or enable full-text extraction. The backend caller must choose a scope supported
by actual admitted content; no full-text source is activated here.

A TranslationKey binds every snapshot field plus the exact supported target
locale. Changing any dimension prevents reuse of ready, pending or failed
descriptors. The hash comes from trusted stored content, not model output or a
client-supplied assertion. This is a domain value, not a selected SQL/cache schema.

Original tags are parsed using the already-present golang.org/x/text dependency,
at the same pinned version. Same-language regional variants can use the original:
en-US with target en, pt-PT with pt-BR, and es-AR with es. The displayed language
remains the actual original tag; no regional conversion is claimed. Unknown
originals (empty/und) never acquire an inferred likely language. The explicit
original choice works for source languages beyond the three interface locales.

## Resolution and display states

Resolve consumes a snapshot, tab preferences, fresh scope-specific permissions
and an optional supplied translation descriptor. It returns a plan, never text.

| Condition | Reading state | Display language | Original alternative |
| --- | --- | --- | --- |
| Original scope not admitted | unavailable | Empty | Unavailable |
| Explicit original or same language family | original | Actual source tag | Available |
| Translation not admitted, missing or bound to another snapshot/target | unavailable | Empty | Available if admitted |
| Matching pending descriptor | pending | Empty | Available if admitted |
| Matching failed descriptor | failed | Empty | Available if admitted |
| Matching ready descriptor with machine/human provenance kind | translated | Requested target | Available if admitted |

Ready results require a translation label and preserve the supplied machine/human
kind for attribution. Non-ready results never pretend the original is the requested
translation. The UI can offer an explicit original alternative using WithArticle.
Reasons are closed machine-readable constants, not provider prose.

OriginalAvailable refers to permitted in-app original content in the requested
scope. Source attribution/URLs are outside the planner and must remain accessible;
an unavailable full-text scope must not be used to hide the original source link.

Permissions must come from fresh trusted backend source admission for the exact
scope, never from a reader's request. They are checked before cached readiness,
so revocation withholds that cached plan. Original admission does not imply
translation admission. InfoQ's current metadata/summary scope is not expanded by
a language choice. No translation permission is established by this module.

## Trust and integration limits

A descriptor saying ready is supplied metadata, not evidence that translated
text exists or is accurate. Future #16 code must load the matching body/provenance,
validate its source/version/permissions and handle concurrent source changes.
This pure planner does not provide atomic database snapshot semantics or assert
factual accuracy. Publication eligibility remains a separate Go boundary.

Pending means a matching descriptor was supplied; Resolve never queues work or
spends credits. A missing descriptor is unavailable, not fictitious progress.
Malformed snapshots, targets, ready provenance and descriptor statuses return
controlled errors. No provider response, URL, credential or content body is logged.

## Verification

Synthetic Go tests cover all platform/target combinations, exception removal,
platform changes, reselecting the same platform, new-tab/copy isolation, invalid
stored values versus invalid explicit commands, original-only reading, regional
variants and unknown tags. They also cover missing/pending/unavailable/failed/ready
descriptors, every key dimension, rights revocation for all scopes, invalid snapshot
identity and invalid status/provenance. No network, database or paid provider is
used by these tests. Browser binding and real translation quality are not tested.

Run go vet ./..., go test -race ./... and go build ./... from apps/api.
PostgreSQL tests skip without TEST_DATABASE_URL; no schema/storage change requires
new PostgreSQL validation in this increment. Hosted CI remains required for merge.
