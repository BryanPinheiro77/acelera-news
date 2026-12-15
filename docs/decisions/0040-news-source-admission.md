# 0040 — Admitting twelve more news sources

- Status: Accepted and implemented. Collection of each source still needs its worker gate (`WORKER_COLLECTION_SOURCES`); nothing is published without verification.
- Date: 2026-12-15
- Tracking: [#1](https://github.com/BryanPinheiro77/acelera-news/issues/1), [#85](https://github.com/BryanPinheiro77/acelera-news/issues/85)

## Context and constraints

InfoQ was the only collected source, so the feed could not cover security
incidents, layoffs, funding, hiring, the labor market or Brazilian technology
news. ADR 0035 already lets the product display and verify a title, a bounded
summary, attribution and a link back, as aggregators do, without asking each
publisher. A research pass on 2026-12-15 checked 28 candidate feeds for
validity, summary versus full content, sponsored items and published terms.

## Decision

Bryan admitted twelve sources alongside InfoQ:

| Source | Topics | Language | Editorial filter |
|---|---|---|---|
| TechCrunch | business, funding, layoffs, AI | en | excludes `/sponsor/`, `/sponsored/`, `/events/` and event-promotion categories |
| LWN.net | Linux, open source, development | en | `/Articles/` only; skips subscriber-only `[$]` and "Security updates for" items; summaries capped at 400 characters because the feed carries whole briefs |
| CISA | security advisories and guidance | en | `/news-events/` only (title-only feed) |
| The Record | security incidents, policy | en | none needed |
| SecurityWeek | security | en | skips sponsor, webinar and virtual-event categories |
| BleepingComputer | security incidents | en | `/news/` only, excluding deals and sponsored |
| The New Stack | development, cloud, AI | en | skips `sponsor*` categories |
| Tecnoblog | Brazilian technology | pt-BR | `/noticias/` only (no offers, guides or advertorials) |
| Convergência Digital | Brazilian IT market and regulation | pt-BR | excludes special sections and opinion; skips sponsored categories |
| Mobile Time | mobile, AI, fintech in Brazil | pt-BR | `/noticias/` only |
| Baguete | executives, hiring, M&A in Brazil | pt-BR | `/noticias/` only |
| NeoFeed | Brazilian venture capital and business | pt-BR | excludes `/brand-stories/` and branded categories |

- The collector reads only the RSS `description` or Atom `summary`, never
  full-content fields, and keeps at most 1,000 characters.
- Filtered items are counted (`filtered_by_source`) but never stored.
- Every source also skips items whose byline marks them as paid ("Sponsored by",
  "Patrocinado por", "Apresentado por"): BleepingComputer publishes sponsored
  posts in ordinary news paths flagged only that way.
- The feed size limit is 4 MB because some feeds embed full content that the
  collector never reads.
- Some publishers' terms restrict reuse (BleepingComputer, for example). Bryan
  accepted applying ADR 0035's aggregator practice to all of them: title,
  bounded summary, attribution and link, never the article itself.
- Skipped for now: Estadão and g1 (the feed "summary" is the whole article or
  missing), Canaltech (advertorials in news paths), Reuters (no public feed),
  VentureBeat (bot wall), The Hacker News (unflagged sponsored webinars). Ars
  Technica, The Verge, The Register, MIT Technology Review, Olhar Digital and
  Folha wait for a second phase.
- Collection dates now also accept RFC 822 two-digit years, which CISA uses.

## Consequences

- The feed can cover security incidents, business and labor-market news and
  Brazilian technology from the first run; verification (ADR 0036) still
  decides what is published.
- A publisher may object; removing a source from the registry stops collection
  and the existing withdrawal flow handles published items.
- Feed paths and categories drift; the `filtered_by_source` count makes a
  broken filter visible.

## Revisit when

- A publisher objects or changes its feed or terms.
- Verified coverage of a topic stays empty.
- A second-phase source resolves its sponsored-content or terms concern.
