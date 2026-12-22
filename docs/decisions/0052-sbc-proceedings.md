# 0052 — SBC OpenLib proceedings as peer-reviewed papers

- Status: Accepted and implemented. On by default with collection (`deploy/.env.example`).
- Date: 2026-12-22
- Tracking: [#132](https://github.com/BryanPinheiro77/acelera-news/issues/132)

## Context and constraints

All papers came from arXiv. They are preprints in English, and none is
Brazilian.

SBC OpenLib (sol.sbc.org.br) publishes the proceedings of Brazilian Computer
Society events. The papers are peer-reviewed and many are in Portuguese.

What was checked on 2026-12-22:
- **Access.** Each event runs Open Journal Systems with an OAI-PMH endpoint
  (`/index.php/<event>/oai`, `oai_dc`). Records carry:
  - titles and abstracts per locale;
  - authors;
  - the publication date (`dc:date`);
  - the record language;
  - the article page and DOI.
- **License.** The [SOL FAQ](https://sol.sbc.org.br/index.php/indice/faq) says
  CC BY 4.0. The authorization authors sign says CC BY-NC 4.0, and records
  carry no `dc:rights`. Showing a title, a bounded abstract excerpt and a link,
  with credit and no commercial use, fits both.
- **Publication rhythm.** Proceedings come out once a year per event, a few
  hundred papers at once. The OAI datestamp changes when records are edited, so
  only `dc:date` tells when a paper was published.
- **Front matter.** Each edition has an opening section ("Abertura") with the
  foreword and committee lists, also typed as articles.
- **Record language.** Some authors fill the Portuguese title or abstract with
  English text.

## Options

| Option | Tradeoff |
| --- | --- |
| Primary-source publication, like arXiv (ADR 0047) | The record is the authors' own description, and verification against other sources would always withhold it. Needs a peer-review label. |
| Verification like news | Spends provider calls on abstracts that no other source repeats; papers would be withheld. |
| Generalize the arXiv research tables | Complete-abstract reading for SBC papers too, but a large schema and reader change. |

## Decision

Bryan decided on 2026-12-22:

1. **Events.** Five sources, one per event, each with its topic:

   | Source | Event | Topic |
   | --- | --- | --- |
   | `sbc-sbseg` | SBSeg | Security |
   | `sbc-sbbd` | SBBD | Development |
   | `sbc-sbes` | SBES | Development |
   | `sbc-bracis` | BRACIS | AI |
   | `sbc-eniac` | ENIAC | AI |

2. **Primary-source publication.** Papers are published as collected through
   `publication.PublishPrimary`, never through verification. They are stored as
   papers (`content_type` `paper`) without arXiv research metadata, and the
   title and summary are translated like any published story. The API marks
   them `peer_reviewed`, and the feed and reader say "Revisado por pares"
   instead of "Revisão por pares não informada".
3. **Volume.**
   - Only papers published (`dc:date`) in the last **180 days** are harvested
     and published, so activation does not publish years of proceedings. A
     90-day window was first chosen; on 2026-12-22 it would have left out
     SBSeg, SBBD and SBES 2026 (published in September), so Bryan widened it
     to keep each event's latest edition. About 930 papers, spread over about
     six weeks.
   - At most **20 SBC papers per UTC day** are published. They are taken newest
     first and in turn across events, so one edition arrives over days and
     does not crowd out the other sources.
   - The stage runs every 24 hours, paced at one request every two seconds,
     with at most 20 pages per event.
4. **Harvested records.**
   - Opening sections (`OPEN`, `PRE`, `PREF`, `ABT`) and deleted records are
     skipped.
   - The record language (`por`, `eng`) selects the title and abstract. When
     the abstract's own words clearly say otherwise (local function-word check,
     ADR 0048), the stored language follows the text.
   - The abstract is cleaned of markup and cut to 1,000 characters.

## Consequences

- Brazilian, peer-reviewed papers appear in Papers and topic pages, with
  translations into the other platform languages.
- A paper with an English title and a Portuguese abstract keeps the record's
  language; only the title reads in English.
- `language_evidence` is `record_metadata` for every SBC paper, including the
  ones whose language the abstract check corrected; it does not tell the two
  apart.
- The complete abstract stays arXiv-only. SBC papers show the stored excerpt
  and link to the article page.
- Every worker start harvests the five events again (about a minute of paced
  requests). Unchanged papers are not stored again.
- An edition is published for about six months after it comes out; a paper
  not yet published when it leaves the window stays withheld.

## Revisit when

- SBC publishes an explicit per-paper license or terms that change the reuse
  scope.
- More events are requested, or 20 papers a day proves too few or too many.
- SOL changes its OAI-PMH layout or section codes.
