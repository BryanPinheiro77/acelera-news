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
checks. Translation of abstracts remains unavailable. The initial collector is
offline, tested with fictional metadata rather than committed real feed dumps.
