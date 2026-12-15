# Discovery filter contract — issue #11

The accepted [ADR 0017](decisions/0017-topic-and-content-type-filters.md) separates
content type from multiple topics. News and Papers are reading areas, each with
topic filters; vulnerability advisories belong under Security. The original pure
contract is now integrated locally through Go/PostgreSQL, the proxy and dedicated
routes. Real classification/publication execution remains disabled.

## Pure Go behavior

`articles.NewFilter(topics, types)` accepts canonical IDs, rejecting unknown,
empty or localized labels. Inputs are bounded to six raw topic selections and
four raw type selections, including duplicates. These bounds match the initial
catalog, with validation and bounds using the same private catalog definitions.
Valid duplicates are removed and order canonicalized. Input/output slices
cannot change an existing filter. Zero Filter imposes no restriction.

Topics: ai, security, development, science, open-source, web.
Types: news, paper, security-advisory, unknown.

`Matches(Classification)` uses OR within each dimension and AND between them:

| Selection | Meaning |
| --- | --- |
| AI + Security | Any content about AI or Security |
| Papers + AI + Security | A paper about AI or Security |
| News area + Security | A news item or advisory tagged Security |
| Papers alone | Papers on any topic, including non-AI research |
| No filters | All recognized types, including unknown/missing classification |

Missing type is unknown, not news; absent topics never satisfy an explicit topic
filter. Invalid supplied types fail closed. The matcher does not validate or infer
all source classification: ingestion/admission must do that separately. A security
advisory must receive its Security tag through trusted classification; the matcher
does not fabricate it. The future classification writer must enforce
security-advisory => security before saving; that invariant is not implemented
by the pure matcher. A news article can reference a CVE without becoming an advisory.
Paper type does not imply peer review. Original attribution and links are unaffected.

## Original contract boundary (historical)

No endpoint/query parsing, schema, classification writer, collector, topic page,
navbar change, source admission or source/model execution is added. Existing feed
and reading API contracts are unchanged. SQL-backed selection and pagination will
need integration tests covering intersection, duplicates, missing metadata and
empty results while retaining publication visibility and attribution.

The preview currently uses Portuguese labels as topic identities. Integration must
map canonical IDs explicitly to localized display strings, never pass preview
labels as API IDs. Classification topics must also be bounded/deduplicated during
ingestion. Matches allocates no slices, but its scan cost depends on the supplied
metadata length; the filter constructor's limits do not bound item metadata.

The current ID-descending order is preserved for now. Switching filters must start
from the first page; the same cursor cannot stand in for a new selection. HTTP
syntax and explicit cursor/filter binding remain integration decisions, and no
snapshot-stability guarantee across later source reclassification is claimed.

Run `go test -race ./internal/articles` from apps/api for synthetic contract tests.
Tests cover non-AI papers, any-topic matching, topic/type intersection, advisory
placement, unknown metadata, empty results, invalid/bounded selection and immutable
canonical filters. They perform no DB writes and imply no live source validation.

## Integrated local implementation

Migration 011 stores a bounded type/topic array per article version/hash.
SetClassification validates, canonicalizes and locks the current article before
writing; advisories require Security. Discover joins only fresh classification
and filters before ID-descending pagination, preserving publication/evidence
visibility. Missing/stale classification is unknown. No classifier is activated.

Go owns News/Papers mapping and accepts canonical area/topic inputs with explicit
validation errors. Versioned unsigned continuations bind to canonical filters;
they cannot grant publication access or preserve historical membership. The
legacy unfiltered numeric before query remains supported separately. See
[ADR 0018](decisions/0018-discovery-routes-and-continuation.md) and
[integration guide](DISCOVERY-INTEGRATION.md) for exact routes, checks and limits.

## Reader search (issue #110)

`GET /v1/articles?q=...` combines with `area` and `topic`.
- **Words:** the query is split into words of letters and digits. Each word
  must have at least 2 characters; a query may have at most 6 words and 100
  characters.
- **Folding:** case and common accents are folded the same way in Go and SQL,
  so "seguranca" finds "Segurança".
- **Matching:** every word must appear, as a substring, in the displayed title
  or summary (`display_summary`, so text cut from a partial publication is
  never matched) or in the ready translation for the reader's language.
- **Scope:** only published items are searched, newest first.
- **Cursors:** a cursor is bound to the query.
- **Invalid queries:** answer `400 invalid_search`.

Search runs in PostgreSQL with no provider calls, and it is subject to the
public reading limit (ADR 0045). The site keeps the query in the URL (`q`), so
results can be shared and survive a reload.
