# Initial source research

> **Admitted sources (2026-12-15):** InfoQ plus TechCrunch, LWN.net, CISA, The
> Record, SecurityWeek, BleepingComputer, The New Stack, Tecnoblog, Convergência
> Digital, Mobile Time, Baguete and NeoFeed. Feeds, filters and the reuse basis
> are in [ADR 0040](decisions/0040-news-source-admission.md) and
> `apps/api/internal/sources/source.go`. The research below is the original
> 2026-12-09 candidate review.

Reviewed 2026-12-09. This is a candidate list, not an enabled source registry.
This research did not itself introduce collection. The subsequent local increment
implements InfoQ collection/persistence with all candidates withheld; no schedule
or AI calls are enabled.
RSS/Atom collection in Go is accepted. Bryan selected InfoQ RSS for the first
implementation; technical collection checks are implemented and evidence/publication
checks are being designed in ADR 0007. Other sources remain disabled.

## Technical observations

One bounded HTTP GET per endpoint returned HTTP 200 and parseable XML. Requests
identified the project and were limited to 20 seconds and 2 MB per response.
No article bodies, pictures, or raw feed dumps were added to Git. Counts below
describe those responses only, not daily volume or reliability guarantees.

| Candidate | Coverage / language | Feed | Observed response | Initial assessment |
|---|---|---|---|---|
| Tecnoblog | Brazilian technology reporting / Portuguese | https://tecnoblog.net/feed/ | RSS, 50 items; date, GUID, author, categories, description and full-content fields present | Strong editorial fit; explicit public-aggregation permission not established in this review. Do not copy full-content fields just because they exist. |
| Olhar Digital | Broad technology/science reporting / Portuguese | https://olhardigital.com.br/feed/ | RSS, 10 items; date, GUID, author, categories and full-content fields present | Useful breadth, but filtering and redistribution scope need review. Not enabled. |
| Agência FAPESP | Brazilian research reporting / Portuguese | https://agencia.fapesp.br/rss/ | RSS, 7 items; sampled item contained title, URL and description, without publication date or author | Useful Brazilian research perspective; missing metadata and licensing conditions make it a less simple first implementation. |
| InfoQ | Software, architecture, cloud and related topics / English | https://feed.infoq.com/ | RSS, 15 items; date, GUID, author, categories and description present | Recommended first engineering/news exercise, with attribution, original link and limited permitted summary. |
| arXiv cs.AI | AI research submissions / mostly English; retain supplied language evidence | https://rss.arxiv.org/atom/cs.AI | Atom, 474 entries; identifier, published/updated, summary, categories, rights and creator present | Recommended second source to exercise Atom and research metadata; process with bounds. Being on arXiv does not prove peer review. |

Source scope is editorial selection, not a classifier guarantee. Research reporting
from FAPESP is different from the underlying paper. arXiv entries may include new
submissions, replacements and cross-listings: preserve identity/version and avoid
turning every update into a new article. Unknown language/dates/review status must
remain unknown instead of being fabricated.

## Permission evidence and remaining checks

- **InfoQ:** its [copyright statement](https://www.infoq.com/guidelines/) permits
  summary plus a link back, and rejects complete reposting. Start with title,
  source, author/date when supplied, original URL, and a permitted summary. Do not
  store/serve the entire article or assume images are covered. Machine-translated
  title and summary, labelled and linked to the original, follow
  [ADR 0044](decisions/0044-translation-display-and-activation.md).
  The displayed fields may be sent to the provider for checking under
  [ADR 0035](decisions/0035-provider-submission-follows-display-rights.md).
  Its [RSS announcement](https://www.infoq.com/news/2014/02/infoq-topics-rss/)
  also documents topic feeds; the general endpoint above was tested directly.
- **arXiv:** the [API terms](https://info.arxiv.org/help/api/tou.html) allow reuse of
  descriptive metadata under CC0; this includes title, abstract, authors,
  identifiers and classifications. Link to the abstract page for the paper.
  PDF/source redistribution has separate rights. Legacy endpoints, including RSS,
  require a single connection and no more than one request per three seconds,
  aggregated across our machines. The [RSS guide](https://info.arxiv.org/help/rss.html)
  documents category/combined feeds and daily updates. Follow the applicable
  acknowledgement and brand guidance before public use.
- **SBC OpenLib:** the [SOL FAQ](https://sol.sbc.org.br/index.php/indice/faq)
  says its documents are CC BY 4.0, while the authorization authors sign says
  CC BY-NC 4.0; records carry no per-paper license. We keep the title, an
  abstract excerpt of at most 1,000 characters, the authors and a link to the
  article page, with credit and no commercial use. Five events are harvested
  over OAI-PMH as peer-reviewed primary sources
  ([ADR 0052](decisions/0052-sbc-proceedings.md)).
- **Agência FAPESP:** the [RSS announcement](https://agencia.fapesp.br/agencia-fapesp-em-rss/3438)
  describes title/excerpt/link syndication. The current
  [republication policy](https://agencia.fapesp.br/politica-de-republicacao-da-agencia-fapesp/30159)
  contains inconsistent CC references (CC-BY-NC-ND in its opening, CC BY-ND 4.0
  later), attribution requirements and an HTML-republication tracking pixel.
  Do not resolve this inconsistency by assumption or embed its pixel. Clarify
  the intended metadata/excerpt scope before enabling; translation is not approved.
- **Tecnoblog:** the [publisher profile](https://tecnoblog.net/sobre-o-tb/) establishes
  its editorial scope. A public feed works, but this review did not establish an
  explicit license for our public aggregation/excerpt use. Keep permission pending.
- **Olhar Digital:** [publisher terms/privacy](https://olhardigital.com.br/termos-de-uso-e-privacidade/)
  and [separate offers-product terms](https://ofertas.olhardigital.com.br/termosdeuso)
  must not be treated as interchangeable licenses. A working feed does not settle
  public redistribution, image reuse, or translation. Keep permission pending.

This evidence supports implementation scoping; it does not replace source-specific
review of the exact fields and intended public use. No publisher was contacted.

## Increment sequence — InfoQ first accepted; later sources proposed

1. InfoQ RSS: manual fetch, normalization, idempotent persistence, read API, feed.
2. arXiv Atom: research identifiers, version/update handling and review-status UI.
3. A Brazilian news source once its metadata/excerpt permission scope is settled.

Do not enable all candidates at once. Start by verifying one complete path, then
reuse the collector with source-specific configuration and explicit permissions.

## Where DeepSeek could add value

RSS follows known publishers reliably within each feed's coverage window; it is
not a web-wide search engine. DeepSeek can search for relevant URLs or sources
outside that set. A hybrid may increase discovery coverage, but search results are
ranked candidates, not a complete stream of all new publications.

The [current web tools](https://api-docs.deepseek.com/guides/web_tools/) offer
server-side search and URL reading with `deepseek-flash`. For a programmatic
pipeline the provider points to [Search & Fetch](https://api-docs.deepseek.com/guides/search/).
Compare RSS only, bounded hybrid discovery, and search-led discovery using
incremental relevant URLs, freshness, duplicates, valid source metadata, latency,
and cost per useful new item. No benchmark has been run or budget approved.
