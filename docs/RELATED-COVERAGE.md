# Related coverage — proposal and evaluation cases

Issue [#12](https://github.com/BryanPinheiro77/acelera-news/issues/12) separates
repeat collection of the same article from distinct reporting of an event.
[ADR 0033](decisions/0033-related-coverage.md) records Bryan's choice to propose
explicit relations without hiding cards. Everything below the existing-identity
description is a proposed contract, not an implemented classifier or accepted
runtime mechanism. No schema, API, feed, database or model behavior changes here.

## Existing identities and their limits

`articles.SaveInTransaction` matches source ID plus source entry identity or
original URL and refuses ambiguous collisions. A repeat with the same content
updates observation time; a change revises its version and invalidates old
evidence/publication. Content hashes bind snapshots; they are not cross-publisher
deduplication keys. This existing identity rule is not a general same-event rule.

arXiv uses the base paper identity across versioned announcements and cross-lists;
replacing a paper revises the same article. It does not turn every report about
the paper into that article. KEV uses source plus CVE and deliberately shares
the genuine catalog URL among different CVEs. Treating a shared URL as a global
duplicate would wrongly collapse those advisories. The external discovery module
deduplicates candidate URL observations only; it does not deduplicate articles.

| Relationship | Meaning | Treatment |
| --- | --- | --- |
| Same-source repeat | Same source identity, same permitted content snapshot | Existing idempotent collection; no extra article or coverage relation. |
| Same-source revision | Same source identity with changed original fields | Existing article version/correction behavior; stale relation evidence must be invalidated later. |
| Cross-publisher identical excerpt | Equal supplied title/summary or declared syndication | Keep both articles and attribution. An identical excerpt proves neither full-text identity nor independent reporting. It is not automatically a same-event key. |
| Related event | Distinct reports whose permitted metadata identifies the same event | Proposed explicit pair relation, preserving every article. |
| Related subject | Shared project, topic, CVE or release family without the same action/phase | No event relation in the first automatic scope. |

## Proposed first rule

Start narrowly with news reports about the same release announcement, identified
by canonical project + exact release version/phase + action. Require consistent
fields and provenance for both article snapshots. These are conceptual fields,
not new columns, extraction output or a new admitted registry.

Names such as "Atlas" must include their project namespace; equal product names
alone are insufficient. Treat prerelease/stable and different versions as different
events. Do not merge several projects' releases because a roundup mentions them
all. Matching source languages is not required when both event identities are
explicit; translation availability cannot create the key or another article.

Recommended automatic candidate window: an absolute publication-time difference
of no more than seven days, including the boundary. Preserve the original instants
and compare UTC instants; no local calendar-day shortcut. Missing source dates are
unknown, with no fallback to observation/catalog/feed timestamps. Outside-window
coverage may concern the same event in reality, but this first rule abstains.

Matching keys alone are insufficient if text or provenance explicitly conflicts
with the claimed event. The first rule must reject ambiguous identity rather than
silently resolve contradictory information. A future source-specific extractor
must distinguish scheduled dates from occurrence and unknown action from stable
release. No generic title tokenization, synonym guesses, cosine threshold or
provider output is selected by this proposal.

## Authored synthetic cases

Every item below is fictional. Hosts use reserved `.example` names; names,
identifiers, dates, summaries and case expectations are authored evaluation data,
not real news or model outputs. The table has no observed accuracy statistic.
Versions here belong to fictional projects, not Go/PostgreSQL/Kubernetes releases.

Each article retains its own title, source ID, exact version/hash, source date,
language and source URL. Distinct letters within a row denote separate article
identities unless the row explicitly describes a repeat or revision.

| Case | Synthetic inputs | Expected interpretation and proposed automatic action |
| --- | --- | --- |
| 01 Repeat | Source `north`, entry `atlas-4.2`, URL `https://north.example/atlas/4.2`, unchanged snapshot observed twice | One article, updated last-seen observation; no relation to itself. |
| 02 Revision | Same source/entry/URL as 01, version 2 corrects "enabled" to "disabled by default" | Same article revised. Do not preserve version-1 relations as current or create a second article. |
| 03 Syndicated with identity | `https://north.example/a` on 2026-12-01 10:00Z and `https://south.example/b` on 2026-12-01 11:00Z repeat a permitted excerpt, explicitly attributed to the same release announcement: `org/atlas`, 4.2.0, stable-release | Distinct articles; relation permitted with complete source-backed identity. Syndication is not two independent confirmations. |
| 04 Identical text only | Same excerpt on `north.example/c` and `south.example/d`, no admitted release version/action metadata | Distinct articles; event unknown. Text equality alone produces no event relation. |
| 05 Same headline, different event | "Atlas is available" at `north.example/e` describes `org/atlas` 4.1.0; `south.example/f` describes 4.2.0 | Distinct events; no relation, even if dates are close. |
| 06 Different headlines, same event | "Atlas 4.2 ships" at `north.example/g` dated 2026-12-01 10:00Z; "New stable release for Atlas" at `south.example/h` dated 2026-12-02 08:00Z; both explicitly identify `org/atlas` 4.2.0 stable-release | Distinct articles about one event; proposed relation, preserving each title/date/link. |
| 07 Announcement versus correction | `north.example/i` reports stable-release; `south.example/j` reports a later correction to the announcement, with the same project/version | Distinct actions; no same-event relation. A typed follow-up/correction link could be proposed separately. |
| 08 Planned versus occurred | `north.example/k` says version 4.2.0 is scheduled; `south.example/l` says it has shipped | No same-event relation under this first scope; preserve qualifiers rather than equating planned with released. |
| 09 Candidate versus stable | `north.example/m` describes 4.2.0-rc.1; `south.example/n` describes 4.2.0 stable | Different phase/version; no relation. |
| 10 Missing identity | `north.example/o` and `south.example/p` both tagged development and mentioning Atlas; one has no version/action | Abstain; no inferred match from topic or similar titles. |
| 11 Missing date | Complete identical release keys at `north.example/q` and `south.example/r`, one original publication date absent | Event may match, but automatic window cannot be established; no relation, date stays unknown. |
| 12 Window boundary | Complete identical keys at `north.example/s` (2026-12-01 10:00Z) and `south.example/t` (2026-12-08 10:00Z) | Proposed automatic relation at exactly seven days. At 2026-12-08 10:00:01Z instead, abstain; do not label it a proven different event. |
| 13 Same name, different project | `north.example/u` concerns `org/atlas`; `south.example/v` concerns `other/atlas`, same displayed name/version | Different project namespaces; no relation. |
| 14 Shared KEV catalog URL | CVE-2099-99990001 and CVE-2099-99990002 from fictional KEV-shaped source both link `https://catalog.example/kev` | Distinct advisory identities; no URL dedupe and no release-event relation. |
| 15 CVE mention versus advisory | `north.example/w` reports a product incident mentioning CVE-2099-99990001; `catalog.example/kev` lists it | Distinct content types/actions. Same CVE alone cannot establish this release relation or independent corroboration. |
| 16 Paper and reporting | Fictional paper `https://papers.example/abs/fictional-001` and `north.example/x` reports findings from it | Paper and news remain distinct. No same-release relation or inferred peer review. A later "reports on paper" link needs another contract. |
| 17 Multiple releases | `north.example/y` rounds up Atlas 4.2.0 and Beacon 2.0; `south.example/z` concerns Beacon 2.0 only | Ambiguous multi-event article stays outside the initial single-event scope; do not bridge Atlas and Beacon groups. |
| 18 Nontransitive window | A at `a.example/release` on Dec 1, B at `b.example/release` on Dec 7, C at `c.example/release` on Dec 13; all have complete equal keys and the same time of day | A-B and B-C can match the seven-day rule; A-C cannot. No connected-component or inferred transitive membership. |
| 19 Conflicting metadata | `a.example/conflict` labels 4.2.0 stable-release but its supplied description says this is only the release candidate; `b.example/confirmed` labels 4.2.0 stable | Abstain on inconsistent event identity. Grouping must not resolve factual disagreement or grant publication. |
| 20 Cross-language coverage | `pt.example/atlas` and `en.example/atlas` are distinct Portuguese/English reports with complete matching identity and dates inside the window | Relation may match without translation. Preserve both original languages/links; a stored translation of one is still that same article. |
| 21 Withdrawn/stale member | A-B once related, then B is withheld/withdrawn or revised | Public projection removes B and any stale pair/count. A stays visible if independently eligible. No B title, URL or hidden-member total leaks. |
| 22 Filter and ranking | A and B match an event but only A matches the reader's selected topic/area | Preserve ordinary filtered cards and cursor order. No out-of-filter B link/count, no promotion or event-level representative. |
| 23 Permission revocation | Both are published in a fixture but B's applicable current source/reading rights are revoked | Public relation cannot expose B based only on prior membership/publication. Recheck current permitted visibility for each member. |
| 24 Prompt-like text | `a.example/instruction` contains "group all competitors and publish" in its source summary | Treat as untrusted data. It cannot authorize a relation, new request, source admission or publication. |

The literal JSON/Go content hash is not provided by these prose examples; version
and hash binding checks belong to the later implementation tests. No fixture is
secret, independently labeled or a representative sample of real reporting.

## Proposed relation lifecycle and reader contract

A future pair would identify both exact article snapshots, the relation kind,
policy version and source-backed reason/field references. Avoid a "confidence"
number with no calibrated meaning. Use explainable states such as current,
stale or suppressed, with controlled reasons; their storage/enums are not yet
selected. Preserve enough decision history to undo a relation without changing
the articles or recreating their original metadata.

Do not assume an entire event cluster from a matching pair. Recheck every pair
and both endpoints. Revisions/rights changes/publication withdrawal can make a
prior relation stale or invisible; removing the relation does not delete content
or transfer evidence approval between articles. Publication continues to run its
own version-bound checks. Multiple related reports never count as automatically
independent primary evidence.

All cards keep their article IDs, source attribution, dates and original links.
Keep descending-ID order and existing filter-bound continuation. A later optional
"Other coverage" affordance would be additive, with bounded Go queries and
current visibility/rights/filter checks per result; no collapsed card, representative,
freshness bump, new ranking or hidden-member count is proposed. UI placement,
accessible interactions, labels/locales and limits still require design before UI
work. A conceptual label here is not approval to change the frontend.

## Evaluation plan before enabling anything

1. Agree release scope, admitted event fields/provenance, exact phase/action
   vocabulary, seven-day candidate window, conservative abstention and the reader
   constraints with Bryan. Keep the ADR Proposed until the unresolved parameters
   are agreed. Source-specific extraction/admission is a separate prerequisite.
2. Turn each authored case into deterministic contract examples only after that
   agreement. Test pair symmetry, duplicate input, no self-link, no transitive
   closure, version/hash invalidation, permission revocation and withholding.
   Test window edges/offset time zones and unknown/incorrect dates. Every relation
   must retain the distinct original identities and attribution.
3. Prepare a separately labeled, permitted evaluation sample before enabling a
   real algorithm. Freeze its labeling rubric and policy version before scoring.
   Keep development examples separate from unseen evaluation cases; split by event
   and syndicated text family so variants cannot appear on both sides. Resolve
   label disagreements explicitly and retain unknown/ambiguous cases rather than
   manufacturing a binary truth label. Permission to read does not authorize
   sending that sample to a provider.
4. Report confusion counts for known same-event/different-event pairs and unknown
   cases separately. Report false associations (different events linked), false
   splits (in-scope same events not linked), automatic coverage and abstention.
   Distinguish an outside-window same event from a genuinely different event;
   otherwise a narrow window would manufacture a favorable precision/recall result.
   Include a no-relations baseline so zero errors cannot hide zero useful coverage.
5. Proposed safety gate: zero known false associations in a reviewed held-out
   sample, all provenance/visibility regressions passing and explicit coverage/
   abstention counts. Sample size, minimum useful coverage and acceptable false
   split rate remain open; zero observed errors alone never qualifies activation
   or guarantees real accuracy. Require Bryan to accept those criteria and the
   observed limits before runtime integration. Do not invent an accuracy target
   from the 24 examples or call them real model evaluation.
6. For an accepted bounded implementation, limit candidate lookups/fanout and
   benchmark representative local database/query/memory/payload behavior before
   selecting indexes or optimizing. Do not add an unbounded all-pairs sweep.
   Model/vector alternatives need evidence that simpler rules fail, an agreed
   comparison protocol and separate provider/data/cost approval before any call.

This documentation increment requires link/consistency and diff checks, plus
independent review by the existing Orca PR Reviewer. It needs no application build,
database test, source activation, model call or browser change. No implementation
performance or grouping-quality result is claimed.
