# Bounded external discovery — offline workflow

[ADR 0027](decisions/0027-bounded-external-discovery.md) records Bryan's approved
six-query diagnostic plan for issue #15. `apps/api/internal/discovery` implements
only explicit in-memory execution with a supplied `Searcher`; the only caller is
synthetic tests. No real adapter is wired, no environment or credential is read,
and no public route, source grant, queue, database write or publication is added.

## Workflow and provenance

`Run` calls the six fixed queries sequentially, asking for five results each. It
rejects an oversized response, stops without retry on errors or cancellation and
returns the partial report with attempted/completed counts. A response observed
after cancellation does not enter the candidate set. Empty successful queries
remain successful empty results. No query is derived from source text.

Each report records its plan version and local UTC start time. Candidates retain
their normalized URL plus every original returned URL, title, snippet, optional
provider-asserted publication date/language, zero-based query index and one-based
result position. This is search provenance, not verified redirect provenance or
evidence observation. Nothing interprets instructions found in titles/snippets.

URL normalization lowercases the host and removes fragments only. It preserves
path and query differences; it does not assume tracking-parameter equivalence,
redirect targets, trailing-slash equivalence or same-event identity (#12). Basic
HTTPS/host syntax checks reject credentials, explicit ports and obvious local/IP
destinations. This is not DNS validation or SSRF protection and never authorizes
retrieval. Invalid URL/title/snippet records count as invalid, rather than being
silently treated as useful candidates. The bounds match current search metadata
sizes: 4096 URL bytes, 500 title runes and 2000 snippet runes.

The existing DeepSeek Search method does not return publication dates/languages,
and already normalizes/deduplicates URLs inside a response. A future adapter
integration must preserve original URL/rank observations before that normalization
if full provider provenance is required; this module does not claim that wiring
exists. Unknown metadata must not be inferred from query language or snippets.

## Diagnostic metrics

Evaluate only against a supplied RSS snapshot and explicit relevance annotations.
The relevance rubric is whether the described candidate concerns AI/research,
software/security or technology businesses in Brazil or abroad; promotional,
unrelated and unassessable entries must not be labeled relevant merely from rank.
Annotations are local evaluation data, not a runtime publication dependency.

| Metric | Numerator / denominator and limits |
| --- | --- |
| Relevance | Labeled relevant unique URLs / all unique valid URLs. Also report labeled URLs / all unique valid URLs so incomplete labeling is visible. Unlabeled entries are unknown, not known irrelevant. |
| URL novelty | Unique URLs absent from the supplied RSS snapshot / all unique valid URLs. `nil` baseline means unknown; an explicit empty baseline means a known empty catalog. Invalid baseline URLs reject evaluation. Novel URL does not mean a novel event. |
| Date coverage | Unique URLs with at least one nonzero, nonfuture and consistent asserted publication date / all unique valid URLs. An old date counts as present but is never rewritten to the batch time. Conflicting dates count as unknown. No freshness cutoff is approved. |
| Language coverage | Unique URLs with at least one parseable, consistent asserted language whose explicit base is not `und` / all unique valid URLs. `und-Latn` and `und-US` remain unknown; script/region never infer a language. Conflicting labels count as unknown. Presence is not verified language identification. |

`Evaluate` returns counts, not a passing score or a publication flag. For zero
unique URLs, ratios are undefined, not 100%. A report with fewer than six completed
queries is partial, and its diagnostics must be labeled partial. Old, missing or
conflicting metadata does not silently remove a URL from the denominator.

## Source admission and publication

A new URL stays a discovery candidate. The source research process separately
establishes ownership, permitted discovery/collection scope, storage/submission
rights and attribution. It may recommend an existing permitted feed/API rather
than external fetching. Only an explicit versioned registry decision can admit a
new scope. Neither relevance labels nor search scores change those rules.

An evidence-registry match is only a permitted document location under that
registry. Actual retrieval, rights, applicability and freshness must follow
[ADR 0021](decisions/0021-evidence-retrieval-provenance.md). Article eligibility
and atomic visibility changes remain in the separate
[evidence publication flow](decisions/0022-evidence-publication-pipeline.md).
Rejected/inconclusive evidence leaves content withheld; this batch has no call
to either workflow. #34's published-catalog search gains no external fallback.

## Verification and limits

Authored synthetic cases cover:

- The exact immutable six-query plan, five-result requests and 30-observation cap.
- Cross-query and fragment duplicates with original URL/rank retained; distinct
  paths, query strings and related coverage remain separate.
- Invalid destinations, missing titles and oversize result lists.
- An unadmitted source and an admitted official document location remaining
  candidates; instruction-like text has no authority.
- An exact matching synthetic quote plus a supported assessment still withheld
  by the existing offline policy when evidence is unadmitted.
- Injected budget denial, cancellation before execution and cancellation with a
  late response: stop immediately, no retry, no next query, partial report retained.
- Old, absent, future and conflicting metadata, missing relevance labels, unknown
  versus empty RSS baselines and metric counts without fabricated perfect scores.

Independent PR Reviewer request `msg_da44e36c8a8a` covered the full seven-file
diff from `24db976` to `99e550a`. It found the undefined-language variant counting
bug; local regressions reproduced failures for `und-Latn`, `und-US` and
`und-Latn-US` before switching to the tag's explicit raw base. A positive
`sr-Latn` case protects known-language coverage. The bot used no specialists and
ran focused race tests, vet/build and probes in an isolated export. It did not run
the full race suite, PostgreSQL, browser, hosted CI or a live provider. Corrected
diff assessment is tracked by the follow-up Orca request.

Run from `apps/api`: `go test -race ./internal/discovery`.
Full backend checks are `go vet ./...`, `go test -race ./...`, `go build ./...`
and formatting. These tests use no network or database. The injected denial checks
coordinator behavior, not new persistent accounting; actual ledger and dormant
adapter tests remain separate. No PostgreSQL behavior or real publication visibility
is newly certified by these tests. Synthetic assertions measure local mechanics,
not live DeepSeek relevance, recall, factual accuracy, cost or current compatibility.

Live experimentation requires explicit approval, current pricing/tokenizer/tool
billing bounds and the shared [attempt/dollar controls](PROVIDER-BUDGET.md). There
is no separate discovery allowance and no approved recurring search volume.
