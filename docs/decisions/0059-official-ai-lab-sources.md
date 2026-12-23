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
registry, so checking can confirm their announcements from the page itself.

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
- Anthropic and DeepSeek stay covered through the press until they publish a
  feed; scraping is not adopted.

## Consequences

- Lab announcements can appear within one collection interval, labeled with
  the lab as the source ("Reportada por OpenAI" until corroborated).
- Corporate announcements are promotional by nature; verification checks
  claims against the page and other evidence, not the lab's framing.
- A feed that drops dates would collect nothing because of the age bound; the
  `filtered_by_source` count makes that visible.

## Revisit when

- Anthropic or DeepSeek publish an RSS/Atom feed.
- A lab objects, or changes its feed paths or terms.
- Customer stories or marketing posts still pass the filters in practice.
