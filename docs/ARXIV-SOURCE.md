# arXiv source research — issue #10

Reviewed 2026-12-12 using official documentation. No source is admitted/enabled.

| Reference | Finding and boundary |
| --- | --- |
| [API terms](https://info.arxiv.org/help/api/tou.html) | Descriptive metadata, including abstracts, is CC0. Full paper redistribution needs separate rights. One request per three seconds, one connection, aggregated across controlled machines. |
| [Feeds](https://info.arxiv.org/help/rss.html) | Daily announcement feeds offer Atom and combined categories, with a 2,000-result ceiling. No historical completeness guarantee. |
| [Atom specification](https://info.arxiv.org/help/atom_specifications.html) | Entry IDs can be OAI-style, summaries include an announcement preamble, dates have announcement/feed-generation semantics, creator may be a single supplied string. Preserve missing fields rather than guessing. |
| [Identifiers](https://info.arxiv.org/help/arxiv_identifier.html) | Preserve base ID plus explicit version; legacy IDs remain valid. Versionless references point to latest content. |
| [Taxonomy](https://arxiv.org/category_taxonomy) | Accepted initial categories: cs.AI, cs.LG, cs.CL, cs.CR, cs.DB, cs.DC, cs.SE. Paper type is independent of topics. |
| [Licenses](https://info.arxiv.org/help/license/index.html) | Record supplied paper-license URL without treating it as metadata policy, endorsement or proof of peer review. |

The accepted scope is original metadata/abstract, with links to arXiv abstract
pages. No PDF, external DOI target, images or publisher full text is fetched.
Source text is untrusted plain data. No paid calls, collection activation,
translation rights change or routine manual editorial queue is introduced.

Atom `updated` is generation time in the announcement format, unlike the legacy
search API's entry-update semantics. Store these separately; an absent submission
date must not become the feed download time. An explicit new/v1 announcement can
provide the first announcement date; cross/replacement announcements cannot.

See [ADR 0019](decisions/0019-arxiv-metadata-and-abstract.md). The accepted abstract
scope requires read-only original projection behind existing publication/admission
checks. Abstract translation now has an offline contract in [ADR 0034](decisions/0034-research-abstract-translations.md); real translation remains unavailable. The initial collector is
offline, tested with fictional metadata rather than committed real feed dumps.

## Offline implementation

`internal/arxiv` parses the seven-category announcement feed, retaining explicit
versions, structured authors (when supplied), creator text, categories, dates,
DOI/journal reference and license. It rejects malformed IDs, links, dates and
oversized abstracts. It does not follow PDF, DOI or license links. `New()` returns
a disabled collector; tests alone configure a private gate with local TLS.
The per-instance sequential limiter is not a distributed rate guarantee.

Migration 012 stores the complete abstract and research metadata separately from
the 1,000-character card excerpt. One transaction saves article/research/classification
and collection outcome. A replacement changes the same article and invalidates
its prior evidence/publication snapshot. Lower versions and older observations
of the same version cannot roll it back. Conflicting bodies at the same version
and feed-generation time are rejected. Announcement kind/timestamps do not cause
content revisions by themselves. Missing journal/DOI/license remains missing;
review status is always `unknown` in this integration.

Within one feed, conflicting bodies for the highest supplied version reject that
paper independent of entry order; a valid higher version supersedes conflicts
in an older version. Rejected counts represent rejected unique paper candidates,
with remaining repeated entries counted as duplicates. Missing structured authors
remain absent in stored provenance and project as an empty public list, preserving
the supplied creator string separately.

Source categories map to existing canonical topics in Go: cs.AI/cs.LG/cs.CL → ai,
cs.CR → security, cs.DB/cs.DC/cs.SE → development. Other supplied categories are
preserved without inventing additional topic mappings. Content type is `paper`.
This mapping is source metadata, not scientific or factual verification.

The publication reader loads metadata only when its version/hash matches the
current article. The `research` projection requires
the explicit `ReadAbstract` source permission. The reader selects `research_abstract`
for admitted research; original plans show the original abstract. Translated plans
require a separate `TranslateAbstract` permission, known original language, and
a ready exact-scope result.
Summary permission alone is insufficient. Runtime admission grants no such
permission, and `sources.Find("arxiv")` still fails. The `title_summary` scope
and existing translations retain their original meaning; the abstract is never
inserted into a short-summary translation. Only the separate abstract result may
be shown as a translated abstract, with attribution and an original alternative.

The web reader renders the admitted abstract as plain text, with version,
author/category information, qualified announcement date, supplied license link
and unconfirmed peer-review notice. No HTML from a feed is executed. The isolated
development preview demonstrates this using a clearly fictional paper; real
publication visibility and source admission remain Go-owned.

Before live activation: agree on shared rate/scheduling coordination, source and
abstract reading admission, withdrawal reconciliation and actual coverage needs.
There is no backfill, PDF retrieval, live translation or automatic publication in
this increment. An announcement feed alone cannot promise completeness.
