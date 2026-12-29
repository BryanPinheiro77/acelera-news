# 0059 — Official AI lab announcement feeds

- Status: Accepted and implemented
- Date: 2026-12-23
- Extends: [ADR 0040](0040-news-source-admission.md)

## Context and constraints

Model releases, research and policy from AI labs reached the feed only through
press coverage (TechCrunch, The New Stack), hours later and filtered by each
outlet. Bryan asked for the official blogs of OpenAI, Anthropic, DeepSeek, Meta
and Google DeepMind. The collector reads RSS/Atom only. On 2026-12-23:

| Lab | Official feed | Observed |
|---|---|---|
| OpenAI | `https://openai.com/news/rss.xml` | RSS, 1,490 items (the whole archive), short descriptions, categories |
| Google DeepMind | `https://deepmind.google/blog/rss.xml` | RSS, 100 items, descriptions sometimes empty |
| Meta | `https://about.fb.com/feed/` (newsroom) | RSS, 10 items, HTML descriptions with images |
| Anthropic | none (`/rss.xml`, `/news/rss.xml` return 404) | — |
| DeepSeek | none (API docs news pages only) | — |

The three working domains were already primary sources in the trusted-evidence
registry. Evidence retrieval excludes the story's own domain, though, and ADR
0057's attribution path accepts only trusted outlets and security authorities,
so a lab announcement that no outlet had covered yet would stay withheld.

## Options

1. **Admit the three official feeds with ADR 0040's aggregator practice**
   (title, bounded summary, attribution, link) and an age bound for archives.
2. Also collect Anthropic and DeepSeek by scraping their HTML index pages: a
   new collector type with fragile selectors and no published feed to rely on.
3. Keep relying on press coverage only.

## Decision

Option 1, approved by Bryan on 2026-12-23.

- `openai`: `/index/` paths only, skipping the `Startup` (customer stories) and
  `Guides` categories. Default topic AI.
- `google-deepmind`: `/blog/` paths. Default topic AI.
- `meta-newsroom`: `/news/` paths, no default topic: the newsroom also covers
  safety, policy and products, which verification classifies.
- A new per-source `MaxItemAge` (14 days for these feeds) drops older or
  undated items, so the first pass of an archive-sized feed does not enqueue
  years of posts for checking. A dry run on 2026-12-23 accepted 27, 9 and 10
  items, filtering 1,463 OpenAI and 91 DeepMind archive items.
- Their terms of service govern their products and sites without a syndication
  license; as in ADR 0040, Bryan accepted the aggregator practice. AI-written
  bodies (ADR 0058) apply as for other news unless a lab objects
  (`NoArticleBody`).
- The three sources are marked `Official`. When checking finds no independent
  confirmation (`retrieval_failure`/`insufficient_evidence`), a story whose
  URL is a registry primary page of the company is published through ADR
  0057's `source_attributed` path. Readers see "Anúncio oficial de {lab}"
  (API confirmation `official`) instead of "Reportada por". Bryan chose this
  on 2026-12-23 over withholding until the press covers it. Contradicted,
  out-of-scope and provider-failure results stay withheld; independent
  confirmation still yields "confirmed". The URL must also be an admitted article URL of that same source, so an
  official source never credits another company's page or an outlet page,
  and an outlet source never uses a primary page this way.
- Anthropic and DeepSeek stay covered through the press until they publish a
  feed; scraping is not adopted.

## Consequences

- Lab announcements can appear after one collection and checking round,
  labeled "Anúncio oficial de OpenAI". The label states who claims it, not
  that the claim is independently true.
- Corporate announcements are promotional by nature. Checking extracts and
  classifies the collected title and summary (technology scope) and looks for
  independent confirmation; the lab's own page is excluded from evidence, so
  an announcement nobody else covered is published on attribution alone,
  without assessment of its claims. Only an independent confirmation yields
  "confirmed".
- A feed that drops dates would collect nothing because of the age bound; the
  `filtered_by_source` count makes that visible.

## Revisit when

- Anthropic or DeepSeek publish an RSS/Atom feed.
- A lab objects, or changes its feed paths or terms.
- Customer stories or marketing posts still pass the filters in practice.
