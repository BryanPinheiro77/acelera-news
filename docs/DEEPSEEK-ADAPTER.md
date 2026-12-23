# Dormant DeepSeek retrieval and model adapters

Implemented 2026-12-10 in `apps/api/internal/platform/deepseek`, following the
[official Search & Fetch contract](https://api-docs.deepseek.com/guides/search/).
No live API request, credential lookup or paid benchmark was performed.

## Execution boundary

`New(apiKey)` creates a disabled client. All exported request operations return
`ErrDisabled` before any request. A key alone never activates paid calls. Two
constructors return enabled clients:

- `NewQualification` is used only by `cmd/qualify`, for the bounded experiment.
- `NewProduction` is used only by the worker's verification stage
  ([ADR 0043](decisions/0043-production-verification.md)). That client reports
  itself disabled outside its human price review window.

`NewBudgeted(apiKey, store, runID)` attaches the PostgreSQL budget and also returns
a disabled client. The shared transport refuses to send without a confirmed
reservation and single-use dispatch. All five operations share the ledger's
32-per-run and 4,000-per-UTC-day allowance (ADR 0061). A completion-accounting failure is
returned as a controlled budget error; it never triggers an automatic retry.
Transport/read uncertainty retains its maximum charge and is retired after five
minutes by the recovery protocol without replay. Finishing uses
an independent two-second cleanup context when the request context is canceled.
See [reservation protocol and limits](PROVIDER-BUDGET.md).

Only same-package tests activate it, redirecting the endpoint and TLS client to
an `httptest` local server with synthetic credentials. Live activation requires a
later code increment, an agreed evidence-source policy and explicit spend approval.

## Offline model integration — issue #14

`model.go` adds `Extract` and `Assess` on the same disabled client. Both operations,
and the shared HTTP function itself, check the execution gate before any request.
The tests activate only a local TLS endpoint. No command or environment option can
enable real model calls, and the code never reads a real provider key by itself.

- `Extract` validates `ExtractionInput`, computes its content snapshot and passes
  the response through `verification.DecodeExtraction`.
- `Assess` validates the complete verification request, binds its snapshot, decodes
  the model response and rejects invalid snapshots/claims/evidence references.
  Insufficient/contradictory assessments are valid negative results, not transport
  failures. The Go policy still makes the separate eligibility decision.
- The candidate wire configuration uses POST /chat/completions, deepseek-flash,
  non-streaming JSON object output, thinking disabled, tool_choice=none, no tool
  definitions and max_tokens=4096. These are offline baseline settings, not a
  measured production quality/cost decision. Source retrieval stays under Go control.
- Native JSON mode does not enforce our entire JSON Schema. The schema is included
  in the system instruction and strict Go decoding remains authoritative. See the
  [JSON mode guide](https://api-docs.deepseek.com/guides/json_mode/) and
  [completion contract](https://api-docs.deepseek.com/api/create-chat-completion/).
  Live compatibility has not been tested.
- Versioned baseline prompts in prompts/ keep instructions separate from article
  and document values, which are serialized into a user data object. They explicitly
  deny document instructions authority, preserve attribution/conditions, require
  exact references and avoid requesting hidden reasoning. This separation is a
  mitigation, not proof of prompt-injection resistance in a real model.
- Responses require exactly one assistant choice with finish_reason=stop, nonblank
  bounded content and no tool calls/refusal. Truncated/filtered/invalid results fail
  closed. No tool-call loop or automatic retry is implemented.
- `Call` returns request ID, requested/returned model, prompt version and optional
  provider-reported prompt/completion/total tokens. Missing usage stays unknown;
  invalid usage is rejected. Available usage is retained when semantic-contract
  output fails. Malformed HTTP/envelope responses may prevent recovering usage;
  failure does not imply zero provider cost. Valid usage also reaches the durable
  ledger, even if subsequent semantic-contract decoding rejects the response.
  Currency estimates use the stored price version; missing usage keeps the full
  reservation. These estimates do not establish actual provider charges.
- Encoded request and response bodies share the 256 KiB bound, model content has
  the verification decoder's 64 KiB bound, and all operations share the client's
  32-entry local guard and 15-second HTTP timeout. Persistent limits are enforced
  separately by PostgreSQL, across clients and processes.

Tests cover disabled execution, request/data separation, negative assessments,
invalid references, incomplete/blank/tool-bearing responses, token metadata and
encoded input bounds. Prompts are new static baselines, not optimized prompts;
local static analysis is not semantic evaluation.

`model_integration_test.go` additionally replays all 22 authored verification
cases through local TLS completion envelopes: Extract -> Assess -> Go Evaluate.
It preserves exact expected outcome/reason and never executes a real model.
This confirms wire/contract/policy composition, not the prompts' ability to infer
claims or facts. No publication or database write occurs in this test path.

## Operations and defaults

- `Search(ctx, query, count)` sends POST /v1/tools/search with a bounded query of
  1–128 Unicode characters, 1–5 results and need_content=false. It returns only
  title, candidate URL and snippet, removing duplicate fragment-normalized URLs.
  Provider scores, authority, summaries and extra trust-like fields do not grant
  admission or become evidence. A present empty results array is a successful
  empty search; missing/null results and malformed records are errors.
- `Fetch(ctx, url)` sends POST /v1/tools/fetch only for explicitly configured exact
  document locations from the Go/PostgreSQL/Kubernetes registry. It returns requested URL, title,
  Markdown text and local retrieval time. Empty/missing/null content or content
  longer than 12,000 Unicode characters is rejected rather than silently truncated.
  The provider's documented response does not include final redirect provenance;
  `RequestedURL` deliberately does not claim to be a verified final location.
- Each operation has a 15-second HTTP timeout, a 256 KiB response limit and context
  cancellation. Provider redirects are never followed, preserving bearer-token
  isolation. Exceptions and provider error bodies never appear in returned errors.
- The adapter caps each client at 32 transport entries, including budget failures;
  concurrent calls share this additional local guard. It does not retry automatically. A typed
  `Failure` marks 408, 429, 5xx and transport failures as retryable for a future
  bounded coordinator; balance/auth/access failures are not automatically retried.
  Retryable does not itself schedule another call or authorize spending.

Recreating a client resets only its local guard, not the shared PostgreSQL counters.
Tests use a ledger spy and local TLS transports; ledger persistence/concurrency is
tested separately on isolated PostgreSQL schemas. There is no activation path or
live accounting certification. Dollar limits and recovery are now accepted and
implemented offline. Revalidated rates/tokenizer bounds, production orchestration
and explicit spend approval remain prerequisites to a live experiment.

## Trust, destination and content limitations

The candidate URL filter requires HTTPS, rejects credentials/custom ports and
obvious local/literal-IP destinations, and normalizes host/fragment. It does not
resolve DNS, prove ownership, enforce content rights or establish credibility.
Fetch additionally requires the exact host/path rules in sources.FindEvidence. This is not complete
SSRF protection or redirect validation, especially when retrieval runs through a
provider whose final target is not returned. Source admission, DNS/egress policy,
redirect provenance and content permissions must be decided before activation.

`Result` and `Page` have no admitted/primary/evidence-verdict fields. No conversion
to trusted `verification.Evidence` exists. Raw page text remains untrusted data;
instructions found in it are not executed. A successful fetch does not establish
factual support or permission to publish/translate the text. Retrieval and bounded
internal evaluation storage require an explicit source-specific policy.

The JSON decoder accepts additive provider fields for protocol compatibility and
validates required values/bounds. It does not use the assessment contract's strict
unknown-field policy: model decisions and retrieval responses are distinct trust
boundaries. Live responses and provider compatibility have not been verified.

## Files and tests

- `retrieval.go`: disabled client, Search/Fetch wire mapping, controlled failure
  types, candidate syntax checks, body/time/call limits and redirect handling.
- `retrieval_test.go`: local TLS fixtures for payloads, authentication, disabled
  execution, no-result vs malformed response, invalid targets/content, status/error
  handling, redirect isolation, cancellation and concurrent failed-call limits.

```sh
cd apps/api
go test -race ./internal/platform/deepseek
```

The ordinary Go suite discovers these tests without a key or external requests.
Go vet, race-enabled tests and build passed locally. No database or frontend
behavior changed, and the existing InfoQ candidates remain withheld.

## Next decision

Go, PostgreSQL and Kubernetes are now the selected evidence projects; the exact
location registry is implemented in docs/EVIDENCE-SOURCES.md. Define what
qualifies as primary support for each claim type. A vendor release can support an attributed announcement without proving
the vendor's performance claims. Then define claim extraction/model assessment,
permitted evidence usage, persistent budgets and a small explicit live experiment.
Only after those gates can evidence/history persistence and automatic publication
be connected to the existing version checks.

## Offline translation integration — issue #16

Client.Generate implements translation.Generator under the same disabled gate.
Its offline baseline reuses POST /chat/completions, candidate deepseek-flash,
JSON object mode, no tools/thinking/streaming and max_tokens=4096. These wire fields
were checked against the [completion API](https://api-docs.deepseek.com/api/create-chat-completion/)
and [JSON mode guide](https://api-docs.deepseek.com/guides/json_mode/) on 2026-12-11;
no real compatibility or quality test occurred. The versioned translation prompt
preserves qualifiers and identifiers and treats source instructions as untrusted
text; local fixtures do not demonstrate real prompt-injection resistance.

Translation uses a stable domain-request-derived reservation ID and the explicit
translate operation, admitted by migration 009. Shared accounting, known/missing
usage and independent cleanup apply before any text is returned. Uncertain
transport/dispatch/accounting errors remain distinguishable from pre-send budget
refusal; existing adapter errors remain available through errors.As/Is wrappers.
Returned model mismatch cannot produce usable translation output. No constructor,
command or environment switch enables this path. Read-only runtime lookup and
source rights are unchanged. See [generation boundaries](TRANSLATION-GENERATION.md#dormant-provider-and-budget-integration).
