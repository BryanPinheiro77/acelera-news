# 0064 — AI explanations of papers and security advisories

- Status: Accepted and implemented. Amended by
  [ADR 0065](0065-isolated-pdf-paper-reading.md), which reads PDFs.
- Date: 2026-12-24
- Amends: [ADR 0058](0058-ai-written-article-bodies.md), which kept papers and
  advisories out of AI-written text and limited bodies to stories classified
  `news` or `unknown`.
- Issue: #174

## Context and constraints

News stories read as complete AI retellings (ADR 0058). Papers showed only
their abstract and KEV advisories only their catalog record, so these pages
explained nothing, which Bryan wanted fixed. Translating whole papers was
rejected as too costly.

Production on 2026-12-23 held 446 published arXiv papers, 60 SBC papers and
54 KEV advisories:
- arXiv metadata, abstract included, is CC0. Each paper's full text carries
  its own license. Of the 446: 223 use arXiv's non-exclusive license, which
  "limits re-use of any type" by others; 185 use CC BY, 5 CC BY-SA, 10 CC
  BY-NC-SA, 21 CC BY-NC-ND and 2 CC0.
- The [arXiv API terms](https://info.arxiv.org/help/api/tou.html) prohibit
  storing and serving e-prints without permission. arXiv's robots.txt allows
  `/html` and `/pdf` with a 15-second crawl delay.
- SBC proceedings are CC BY (CC BY-NC in the authors' agreement; ADR 0052) and
  offer PDFs only.
- KEV entries are US government works.

## Options

1. **Explain from the record only** (abstract or catalog entry). Cheap and
   free of rights questions, but it cannot report results the abstract leaves
   out.
2. **Record plus the paper's own text**, read transiently. Explains method and
   results; costs about four times more and reads arXiv pages.
3. **Record only, without explaining general concepts.** Safest against
   invention, but it barely explains.

For option 2, the paper's text could be read for adaptable licenses only (CC
BY, BY-SA, BY-NC-SA, CC0) or for every paper.

## Decision

Bryan chose option 2 on 2026-12-23, reading every arXiv paper's full text
whatever its license, after seeing an example written from the record alone.
The reasoning is the same as for news (ADR 0058) and science journalism: the
text is read once, the explanation reports facts and results in its own words,
and nothing from the paper is stored or served. This is a risk assessment, not
legal advice. Robots rules allow technical access, not reuse. The
non-exclusive license limits reuse by others and the ND licenses forbid
derivatives, so the risk is higher than for news, whose terms cover summaries
and links. Not storing the text locally does not by itself authorize sending
it to the provider; Bryan accepted that risk.

- **Kinds.** The article body tables hold three kinds: `news` (ADR 0058),
  `paper` and `advisory` (migration 034). Papers are arXiv records with stored
  metadata and SBC papers; advisories are KEV entries. Outlet reports that
  verification classifies as security advisories are news and now get
  bodies; only items classified as papers are excluded from retellings.
- **Material.**
  - The record comes first (role `record`, credited to the item's page). For a
    paper: title, authors, categories, journal reference and the full stored
    abstract (the SBC summary for SBC papers). For an advisory: CVE, name,
    vendor, product, description, CWEs, known ransomware use, date added,
    required action, due date and the catalog's notes. At most 6,000 bytes.
  - arXiv papers with a current identifier also get their HTML page,
    `https://arxiv.org/html/<id>v<version>` (role `paper`), fetched with the
    story fetcher rules (HTTPS, no redirects, 2 MiB). One process-wide gate
    spaces every direct request to arXiv 15 seconds apart, from any reader:
    paper pages, evidence pages and story links.
  - From the page's LaTeXML sections, the introduction, results, experiments,
    evaluation, discussion, limitations and conclusion are kept first, then
    other sections while room remains, up to 5,000 characters each and 18,000
    in total, in document order. Related work, background, appendices,
    references, acknowledgements, ethics and LLM-usage statements and math
    markup are left out. The request stays within the 24,000-byte bound.
  - An unreadable page (no HTML version, conversion failure, oversized page)
    leaves the record alone. PDFs were not read at first; ADR 0065 now reads
    SBC papers and arXiv papers without HTML from their PDF.
- **Writing.**
  - Prompt `explainer-v1`. The model writes in its own words, never more than
    eight words in a row from the materials and no direct quotes. Every
    statement about the paper or advisory must come from the materials. It may
    briefly explain general concepts (what a benchmark or an SQL injection
    is) as general knowledge, never as a claim about the item.
  - Four parts, in order, 1 or 2 paragraphs each (4 to 8 paragraphs, both
    bounds checked in Go and in the reader):
    papers: what it is, what the authors did with the reported results, why
    it matters, and the limits of the reading (review status: peer reviewed
    for SBC, unknown for arXiv; results as the authors report them; based on
    the abstract when the page was not read). Advisories: what the flaw is,
    who is affected, the risk (known exploitation, ransomware use) and what to
    do with CISA's deadline.
  - Go validates the parts and order and rejects the same 25-word copies as
    for news, comparing with the record and the paper text.
  - The item's own language is written last, translated from an explanation
    already written in another language, as for news (ADR 0058, version 3).
- **Storage.** `article_bodies` stores the paragraphs, each paragraph's part
  (`sections`, 1 to 4), the kind, the credited URLs and the prompt version.
  Fetched paper text, prompts and raw responses are never stored.
- **Reading.** Paper and advisory pages show the explanation above the
  abstract or record, under "Explicação", labeled "Explicação gerada por IA a
  partir de" with every credited page, and with localized part headings. The
  reader shows a stored text only when its kind matches the item.
- **Queue and budget.** Explanations share the article body stage, its three
  items per round, its attempts and its 60% budget yield, ordered with news by
  most recent collection.
- **Takedown.** `NoArticleBody` now applies to primary sources too: it stops
  new explanations and hides stored ones for that source. A single paper is
  removed by withdrawing its publication.

## Consequences

- Papers and advisories read as explained in three languages, with the
  original record still on the page and the source credited.
- **Cost.** Estimated at about USD 0.004 per call for a paper with its page
  (about 24,000 bytes in, 900 words out) and less for record-only items, so
  about USD 0.012 per paper in three languages. Covering the ~560 items
  already published takes about USD 6 spread over days by the 60% yield. These
  are estimates, not invoices.
- **Checking priority.** Phase separation and the 60% yield do not guarantee
  that checking rounds run: nine writing calls of about 15 seconds can
  already exceed the 90 seconds before the next check. Admission
  coordination remains the follow-up if checking stalls.
- **Full-abstract reading.** Explanations are not shown in the dormant
  `research_abstract` reading scope (not used in production) until the reader
  handles them there (issue #188).
- **arXiv load.** At most one request every 15 seconds; at three items per
  five-minute round, rounds that read papers can wait up to 30 seconds more.
- **Accuracy.** The explanation is model prose. The prompt, the part check
  and the copy guard reduce invention and copying but cannot prove accuracy.
  The label, the credits, the review status and the "about this reading" note
  say so.
- **Rights.** If an author, arXiv or SBC objects, the source opt-out or a
  withdrawn publication removes the text. Reading only adaptable licenses
  remains the fallback if the risk changes.
