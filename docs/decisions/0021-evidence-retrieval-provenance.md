# 0021 — Evidence retrieval provenance

- Status: Accepted for the offline contract and direct retrieval direction
- Date: 2026-12-12
- Tracking: [#50](https://github.com/BryanPinheiro77/acelera-news/issues/50)

## Context and constraints

[Evidence admission](../EVIDENCE-SOURCES.md) validates locations for official Go,
PostgreSQL and Kubernetes documentation. It does not observe the request that
served a document. The dormant DeepSeek Fetch adapter carries the requested
address and local receipt time. The [documented Fetch response](https://api-docs.deepseek.com/guides/search/#fetch-api)
contains title and Markdown content. It provides neither a final URL nor a
redirect chain or independently verifiable fetch time. DeepSeek Search returns
candidate URLs. Search rank and authority scores do not grant admission.

The [verification contract](../VERIFICATION-CONTRACT.md) already separates
evidence from an assessment verdict. The history manifest binds the exact
supplied evidence text through its hash. A production caller still needs a
trusted way to supply admission, provenance and freshness before assessment
and to recheck eligibility before publication.

## Options

1. **Go retrieves admitted documents directly.** DeepSeek can discover URLs
   and assess the excerpts supplied by Go. Go owns the full request and can
   record the final address. This requires a constrained HTTP client, parser,
   source permissions and operational limits. It keeps network trust separate
   from the model.
2. **Provider-managed retrieval.** A provider handles acquisition and text
   extraction. This simplifies parsing and transport operations. Evidence
   eligibility requires documented, verifiable final origin, redirect and
   freshness guarantees. The present DeepSeek Fetch contract is insufficient
   for this role.

## Decision

Start with a pure Go provenance and admission contract using synthetic
observations. Direct retrieval is a separate implementation step.
Reject all redirects in the first direct transport. Consider per-hop redirects
only when an admitted source needs them and there is an agreed validation policy.
The first implementation stays offline against local test fixtures.

For each successful observation, record the canonical requested and observed
final URL separately, source project, document kind and registry version.
Record the backend observation time independently from any supplied publication
or modification date. Preserve unknown dates as absent. Bind the exact
permitted text supplied to assessment to a content digest. Preserve the source
URL and version of the processing policy alongside that digest.

A provenance result is eligible for consideration only when the current
registry admits both URLs for the intended project, the transport observed the
destination, the source permits the material supplied to assessment and the
observation is within a bounded lifetime. An authoritative origin does not make
a document primary for every claim. Determine primary-source suitability
separately from retrieval eligibility. Content remains untrusted data.

The offline contract allows reuse within one verification run only, bounded by a
wall-clock expiry checked at assessment and again before publication.
Reacquire on expiry, correction or policy revocation. Agree on the exact
expiry, request and byte limits before enabling any network execution.
An unknown origin, stale observation, refusal, cancellation or exhausted limit
leaves the required evidence unavailable and the candidate withheld. A failure
record may keep a controlled reason and known provenance fields when retention
has been agreed.

## Offline implementation

`internal/evidenceretrieval` accepts observations from a trusted backend caller
and applies the current source registry to both URLs. The canonical targets must
match and the observed redirect count must be zero. The policy supplies the
clock, run identity, maximum age and permission decision for the exact excerpt.
The immutable snapshot records canonical locations, the registry and policy
versions, observation and optional source dates, expiry and SHA-256 digest.
It retains no excerpt body. Revalidation checks the run, original expiry,
current age limit, registry, excerpt identity and permission again.

The excerpt uses the same Unicode character limit as the existing verification
request. Unknown source dates stay absent. Controlled errors describe invalid
input, unavailable provenance, rejected admission, expiry or permission denial.
The contract does not create a verification request or publication decision.
Only synthetic tests call it. Operational limits, persistent provenance,
per-source rights decisions and integration with #51 remain open.

The first direct transport is internal and exercised against local TLS fixtures.
It requires both registry admission and an explicit fetch permission before DNS,
rejects redirects and mixed public/non-public results, and connects to a
validated address with the original hostname verified by TLS. It uses a single
address from the vetted DNS answer, no environment proxy, no retries and no
connection reuse. It accepts bounded UTF-8 HTML, plain text and Markdown.
It retains the response only for in-memory processing. Excerpt selection and
permission to use that excerpt remain separate from permission to fetch.

The code enforces ceilings of 15 seconds per request, 32 KiB of response
headers and 2 MiB of response data. Each caller must choose explicit request
limits within those ceilings. The transport has no runtime caller. Agree on
production limits, source permissions and network egress controls before wiring it.
The address policy conservatively excludes private and special-purpose ranges.
See the [IANA IPv4 registry](https://www.iana.org/assignments/iana-ipv4-special-registry/)
and [IANA IPv6 registry](https://www.iana.org/assignments/iana-ipv6-special-registry/).

## Consequences

Go can distinguish candidate discovery, observed provenance, reuse rights
and factual assessment. The first increment does not grant retention rights,
persist raw documents or select a live provider. Check usage permissions
per source before enabling excerpts or storage.

Tests exercise refused destinations, private DNS answers, the validated connection
address, redirect refusal, bounded response sizes and cancellation. The transport
returns a document without interpreting or executing its text. Production
extraction and publication must preserve that boundary.

## Revisit when

Revisit redirects if official sources require them. Revisit provider-managed
retrieval if its documented origin and freshness contract changes. Design
cross-run evidence reuse only after source rights, retention and expiry are
defined and the publication pipeline can revalidate those controls.
