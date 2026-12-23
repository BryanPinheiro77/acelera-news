# 0058 — AI-written article bodies

- Status: Accepted and implemented.
- Date: 2026-12-23
- Amends: [ADR 0035](0035-provider-submission-follows-display-rights.md) (the
  story page may now go to the provider for writing) and
  [ADR 0012](0012-internal-summary-reading.md) (the reader shows more than the
  admitted summary for news).

## Context and constraints

`/articles/{id}` showed only the title and the short summary from each
source's RSS feed. Bryan wants a complete reading in Portuguese, English and
Spanish, so the platform is useful without leaving it.

Copying a publisher's article, even with attribution, reproduces protected text
(Brazilian Lei 9.610/98 allows only short quotations). A takedown or a blocked
feed would hurt the product more than a shorter page does. Facts are not
protected; the wording is.

The check already reads the story page, for its links only, and fetches up to
eight registry pages about the same story. Their text is transient and never
stored (evidence excerpt policy).

## Options

1. **Copy the original text** with attribution. Most complete, but it is
   republication. Rejected.
2. **AI retelling in its own words** from the story page or, when that page is
   unreadable, from the pages the check confirmed. Store only the written prose
   and the URLs. Chosen.
3. **Keep summary and link only.** Safest, but the page stays thin.

## Decision

Bryan chose option 2, including the fallback to confirmed pages for paywalled or
blocked stories.

- A worker stage (`WORKER_ARTICLE_BODY_ENABLED`) writes bodies for published news.
  It covers only RSS sources, never papers or KEV records. It runs every five
  minutes, takes at most two stories per round and goes newest first.
- **Material.**
  - The story page comes first. It is fetched with the verification direct
    fetcher: HTTPS, no redirects, 2 MiB, UTF-8 text. The fetcher prefers the
    `<article>` or `<main>` element and keeps at most 12,000 characters.
  - A page with fewer than 1,200 readable characters counts as blocked.
  - Blocked stories use up to three registry pages that the confirming check
    cited (from `references_manifest`).
  - Stories published from a primary source or credited to their outlet have
    no such pages, so they get a body only when the story page is readable.
  - The material sent per request is capped at 24,000 bytes.
- **Writing.**
  - Each language (pt-BR, en, es) is a separate `write` call to the provider,
    with prompt version `article-body-v1`.
  - The model must use its own words and only facts in the material. It may
    not add background facts, and may use at most one short attributed quote.
  - It returns 3 to 8 paragraphs, or `insufficient` when the material does not
    cover the story.
  - Go rejects malformed output. It also rejects any body that repeats 12
    consecutive words of the material (`copied_text`).
  - Writing each language from the material avoids a second translation
    pipeline for long text.
- **Storage.**
  - `article_bodies` keeps the paragraphs, the source URLs with their roles,
    the prompt version and the model, keyed by story, content version and
    language.
  - `article_body_attempts` bounds retries: three tries per language, 30
    minutes apart. `insufficient` is final.
  - Fetched page text, prompts and raw responses are never stored.
  - A body is saved only if the story is still published with the same content
    hash. A source edit invalidates the story, and its next publication gets a
    new body.
- **Reading.**
  - The reader shows the body in the displayed language's locale, labeled
    "Texto gerado por IA a partir de" with a link to every source page. The
    original source link stays prominent.
  - Without a body, or if loading it fails, the page shows the summary as
    before.
- **Budget.**
  - `write` shares the run, day and month limits.
  - The stage skips a round once the day has used 60% of its attempts or
    dollars, so checking and translation keep priority.
  - A budget refusal ends the round.
- **Takedown.** `NoArticleBody` on a source stops both new bodies and the
  display of stored ones for that source.

## Consequences

- **Reading.** News pages read as complete stories in three languages, with
  every source credited.
- **Cost.** Each story costs up to three extra model calls. Estimated at about
  $0.003 per call from typical sizes (12,000 characters in, 800 words out); this
  is an estimate, not an invoice. Bodies cover the backlog gradually because of
  the 60% yield.
- **Accuracy.** Bodies are model prose. The prompt and the copy guard reduce
  invented facts and copying but cannot prove accuracy or originality. The
  label, the source links and the "about this reading" note say so.
- **Legal.** A retelling may still be contested by a publisher. This ADR is a
  product decision, not legal advice. Objections are handled with
  `NoArticleBody` and recorded here.
- **Pages the fetcher cannot read** keep the summary: JavaScript-only pages,
  query-string URLs, non-UTF-8 pages, and redirects.

## Revisit when

- A publisher objects, or a source's terms forbid automated processing.
- Bodies show invented facts or copied text in review.
- The budget yield keeps the backlog from draining, or bodies crowd out checking.
- Papers or advisories need longer reading.
