# 0058 — AI-written article bodies

- Status: Accepted and implemented.
- Date: 2026-12-23
- Amended by: [ADR 0064](0064-paper-and-advisory-explanations.md) (papers and
  advisories get explanations; outlet reports classified as advisories get
  bodies)
- Amends: [ADR 0035](0035-provider-submission-follows-display-rights.md) (the
  story page may now go to the provider for writing) and
  [ADR 0012](0012-internal-summary-reading.md) (the reader shows more than the
  admitted summary for news).

## Context and constraints

`/articles/{id}` showed only the title and the short summary from each
source's RSS feed. Bryan wants a complete reading in Portuguese, English and
Spanish, so the platform is useful without leaving it.

Copying a publisher's article, even with attribution, republishes its text.
Copyright protects the expression, not the facts. Brazilian law
([Lei 9.610/98](https://www.planalto.gov.br/ccivil_03/leis/l9610.htm), arts.
46 and 47) lists specific limits, such as quotation and paraphrase, each with
its own conditions. They do not grant a general right to republish articles.
The sources' own terms cover their summaries with a link back, for example the
[InfoQ copyright statement](https://www.infoq.com/guidelines/#InfoQ-copyright-statement).
They do not cover this new processing. A takedown or a blocked feed would hurt
the product more than a shorter page does.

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

- A worker stage (`WORKER_ARTICLE_BODY_ENABLED`) writes bodies for published
  news stories. It runs every five minutes, takes three stories per round
  (one until 2026-12-23) and goes newest first.
- Only stories from RSS news sources qualify, and only when their current
  classification is `news` or `unknown` (not yet classified). Papers, advisories, arXiv,
  SBC and KEV records keep their own reading.
- **Material.**
  - The story page comes first. It is fetched with the verification direct
    fetcher: HTTPS, no redirects, 2 MiB, UTF-8 text. The fetcher prefers the
    `<article>` or `<main>` element and keeps at most 12,000 characters.
  - A page with fewer than 1,200 readable characters counts as blocked.
  - Blocked stories use up to three registry pages that the confirming check
    cited as supporting a claim. These come from `references_manifest`:
    evidence entries joined to their `supports` citations. Pages that were
    retrieved but not cited, or cited only as contradicting, are never used.
    A story with no such page keeps its summary.
  - Stories published from a primary source or credited to their outlet have
    no such pages, so they get a body only when the story page is readable.
  - The material sent per request is capped at 24,000 bytes.
- **Writing.**
  - Each language (pt-BR, en, es) is a separate `write` call to the provider,
    with prompt version `article-body-v2`.
  - The model must use its own words and only facts in the material. It may
    not add background facts, and uses no direct quotes (statements are
    reported in its own words and attributed).
  - It returns 3 to 8 paragraphs, or `insufficient` when the material does not
    cover the story.
  - Go rejects malformed output. It also rejects any body that repeats 25
    consecutive words of the material (`copied_text`); the guard was 12
    words until 2026-12-23 (see the later amendment).
  - Writing each language from the material avoids a second translation
    pipeline for long text.
- **Storage.**
  - `article_bodies` keeps the paragraphs, the source URLs with their roles,
    the prompt version and the model, keyed by story, content version and
    language.
  - `article_body_attempts` bounds retries: three tries per language, 30
    minutes apart. `insufficient` is final.
  - A budget refusal known to precede sending (busy ledger, limits, pricing) is
    recorded as `deferred`. It waits the same 30 minutes but does not count
    toward the three tries. An uncertain send always counts. A provider account
    refusal (exhausted balance or rejected key, issue #224) is likewise
    `deferred` and ends the round.
  - While the provider gate is closed, for example after the price review
    expires in a running worker, a round records nothing. Stories become
    eligible again as soon as prices are reviewed.
  - Fetched page text, prompts and raw responses are never stored.
  - A body is saved only if the story is still published with the same content
    hash. A source edit invalidates the story, and its next publication gets a
    new body.
- **Reading.**
  - The reader shows the body in the displayed language's locale, labeled
    "Texto gerado por IA a partir de" with a link to every source page. The
    original source link stays prominent.
  - A translated title gets its own label ("Título traduzido …"), because the
    body is written in that language rather than translated.
  - The body does not wait for the title/summary translation (amended
    2026-12-23): while that translation is queued, pending or failed, the
    body in the target language reads under the original title, labeled
    "Título no idioma original", provided the original is admitted.
  - Without a body, or if loading it fails, the page shows the summary as
    before.
- **Budget.**
  - `write` shares the run, day and month limits.
  - The stage skips a round once the day has used 60% of its attempts or
    dollars, so checking and translation keep priority.
  - A budget refusal ends the round.
- **Takedown.** `NoArticleBody` on a source stops both new bodies and the
  display of stored ones for that source.

- **Cadence (amended 2026-12-23 after the first production rounds).**
  - Writing holds the one-at-a-time provider ledger for tens of seconds. That
    is longer than checking waits, so with all stages on the same tick, two
    checking rounds in a row checked nothing.
  - The stage then ran half a tick (2.5 minutes) after checking and
    translation, and takes one story per round. This separates phases. It is
    not a priority queue: a long round can still overlap, and then the busy
    wait and the deferred handling apply. If checking still stalls, the
    ledger's consumers need admission coordination that favors checking.
  - Checking stalled again after that change, this time behind translation:
    eight back-to-back translation calls (about 20 seconds) left a waiting
    check no gap, and from 05:24 to 05:34 UTC every checking round checked
    nothing. Translation now runs 2 minutes into each tick and writing 3.5
    minutes in, after checking (about a minute). This is still phase
    separation; admission coordination remains the follow-up if rounds keep
    overlapping.
  - 4 of the first 11 tries were rejected as `copied_text`. The responses
    were not stored, so their cause is unexamined. Version 1 of the prompt
    allowed a 25-word quote, which conflicted with the 12-word copy guard
    then in force.
    Version 2 asks for attributed paraphrase instead of quotes.
  - With version 2, every `copied_text` failure in production (12 of 12 by
    2026-12-23) was in the story's own language (English bodies of English
    stories, Portuguese bodies of Portuguese ones); the other languages all
    passed. Version 3, approved by Bryan, writes the other languages first
    and translates the own-language body from one of them (role
    `retelling`, the only material), so the model never rewrites the page in
    its own language. The copy guard still compares the result with the
    fetched pages, and the stored credits are those of the body translated.
    Without another body, the page is used as before. Stories that already
    used their three attempts in their own language stay without that body.
  - The guard needs the pages read in the same round. A stored body is
    translated only when every page it credits was read again; otherwise the
    page is used. When no page is readable, nothing is translated and the
    language is recorded `unavailable`, as before. A failed read of the
    stored body skips the language until a later round instead of rewriting
    the page. An `insufficient` answer from the pages marks the other
    page-written languages without calls, but not the own language when it
    is translated from a body.
  - The attempt does not record which body it was translated from.
  - On 2026-12-23 Bryan raised the round to three stories. Three one-story
    samples took 8 to 16 seconds, so three stories are projected, not
    guaranteed, to finish in the 90 seconds before the next checking round;
    nothing bounds a round's duration, so watch for checking rounds that
    check nothing. Story pages may follow at most two
    redirects (Bryan, 2026-12-23), only to the story's own host, its
    source's article hosts and hosts the source declares for the same
    publisher (`RedirectHosts`: Google DeepMind posts moving to
    `blog.google`). Each hop uses the same fetch rules, and after a
    redirect the page's title, `og:title` or first `<h1>` must contain at
    least 60% of the story title's words, and every title token containing
    a digit (GPT-5.1, CVE-2026-1234) must appear exactly, so a neighbouring
    model or version does not pass. This deterministic check, not the
    writing model, decides whether the page is the story. Evidence search
    excludes all of the publisher's domains, including redirect hosts, so a
    `blog.google` copy of a DeepMind post is not counted as independent or
    primary corroboration. The writer can
    still answer `insufficient`. Gzip responses sent despite
    `Accept-Encoding: identity` (DeepMind does) are read, with the 2 MiB
    limit applied to the decompressed text; cancellation while waiting for the
    gzip header is reported as cancellation. Pages behind bot challenges (InfoQ's AWS WAF,
    for example) stay unreadable: the stage does not try to pass them.
  - On 2026-12-23 Bryan loosened the copy guard from 12 to 25 consecutive
    words. Under the 12-word guard 86 tries were rejected as `copied_text`,
    concentrated in the story's own language (see above), and 21 story languages had used
    their three tries. Migration 032 relabels those rejections
    `copied_text_strict`, which no longer counts toward the three tries, so
    those stories are written again (at most three more calls each). Runs of
    25 words or more are still rejected and still count. The prompt is
    unchanged: it still asks for no more than eight words in a row.
  - Before story pages followed publisher redirects and read gzip, 75
    no-readable-material tries were recorded (54 of them Google DeepMind) and
    18 DeepMind story languages had used their three tries. Migration 033
    relabels every earlier `no_readable_material` as
    `unreadable_before_redirects`, which no longer counts toward the three
    tries (Bryan, 2026-12-23). An unreadable page costs no model call, so
    pages that stay unreadable (InfoQ's bot challenge) cost only fetches.

- **Rewrite after a copy (issue #175, Bryan, 2026-12-23).** When the copy
  guard rejects a text, the model is asked once more in the same attempt
  (prompt version 4, and `explainer-v1` for ADR 0064). The request names the
  copied run of 25 words in the `avoid` field, lowercased and without
  punctuation, and asks for clearly different wording. A rewrite that passes
  is saved; a second copy fails as `copied_text`, as before. The rewrite costs
  one extra call, only when the guard fires. A refusal before the first call
  is still recorded `deferred`. A refusal before the rewrite, after the first
  call was charged, fails the attempt as `rewrite_refused`, which counts
  toward the three attempts, and ends the round.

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
- **Legal.** A retelling may still be contested by a publisher. The 25-word
  copy guard is a technical heuristic, not a legal threshold. This ADR is a
  product decision, not legal advice or a legal conclusion about any use.
  Objections are handled with `NoArticleBody` and recorded here.
- **Pages the fetcher cannot read** keep the summary: JavaScript-only pages,
  query-string URLs, non-UTF-8 pages, and redirects outside the publisher
  or beyond two hops.

## Revisit when

- A publisher objects, or a source's terms forbid automated processing.
- Bodies show invented facts or copied text in review.
- The budget yield keeps the backlog from draining, or bodies crowd out checking.
- Papers or advisories need longer reading.
