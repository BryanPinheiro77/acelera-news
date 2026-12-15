# Offline evidence-verification contract

Implemented on 2026-12-10 in `apps/api/internal/verification`. Bryan accepted Go
orchestrating DeepSeek Search & Fetch and model assessment, starting with contracts
and local tests without API spending. This module has no provider client, network
request, scheduler, database migration, or publication write. Existing candidates
remain withheld. This is not a completed fact-checking service.

## Boundaries

The future sequence is: snapshot displayed title/summary -> extract a claim
manifest -> retrieve evidence under backend control -> model assessment -> Go
contract checks and policy evaluation. A separate dormant Search & Fetch adapter is now implemented with local TLS
tests; see docs/DEEPSEEK-ADAPTER.md. Live provider wiring, claim extraction,
retrieval orchestration, source-admission rules, quality evaluation and production
publication remain unimplemented. No API key is required for this increment.

`Request` contains an article ID, content version, title/summary, exact claim spans
and evidence documents. Claim spans are UTF-8 byte offsets in either title or
summary. Every non-whitespace character must be covered by at least one span;
duplicate claim IDs, out-of-range spans and split Unicode characters are rejected.
Overlapping spans are allowed because one passage can contain several claims.
Text coverage cannot prove that extraction found every semantic proposition:
one broad span could still hide an omitted subclaim. Extraction quality needs its
own future evaluation and cannot be established by these structural checks.

Evidence IDs, document text, URL, retrieval time and admission/primary-source flags
come from the backend. They are not fields the model can assign in its output.
Those flags are assertions by the future retrieval policy, not facts established
by this module. A primary source can still be wrong or self-interested.

`SnapshotID` hashes the complete request plus contract version, binding the response
to title, summary, article/version, claim manifest and evidence. It does not
authenticate a remote response or replace a database comparison against the current
article version. The future persistence step must check that version atomically
before publication. A changed evidence packet requires a new assessment.

## Response contract

The provider-neutral JSON Schema is
`apps/api/internal/verification/assessment.schema.json`, embedded as
`verification.AssessmentSchema`. It can be supplied to a future adapter if its API
supports schema enforcement; support has not been tested here. Go remains the
authoritative runtime validator, including cross-field checks absent from schema.

Response fields:

| Field | Meaning |
|---|---|
| contract_version | Must be v1. |
| snapshot_id | Must match the exact request hash. |
| claims[].claim_id | Refers to exactly one claim from the input manifest. |
| claims[].verdict | supported, contradicted, or insufficient. |
| claims[].rationale | Bounded explanation, not hidden reasoning or a confidence score. |
| claims[].citations[].evidence_id | Refers to backend-supplied evidence only. |
| claims[].citations[].quote | Exact nonempty substring of that document's supplied text. |
| claims[].citations[].relation | supports or contradicts. |

`DecodeAssessment` rejects malformed/oversized JSON, duplicate keys, unexpected
fields, unsupported enums, missing/null required values, trailing JSON and excessive
nesting. It accepts at most 64 KiB. Requests allow 1–12 claims, at most 8 evidence
documents of 12,000 Unicode characters each; each claim response has at most 8
citations. These are bounded offline defaults, not operating-cost estimates.

URLs undergo HTTPS/credential/port/fragment syntax checks only. This module does
not fetch them. DNS resolution, private-address denial, redirects, egress controls,
source ownership, permitted reuse and evidence freshness must be enforced by the
future retriever. Never use this URL helper as SSRF protection.

## Broad technology policy

`Evaluate` returns a `Decision` containing policy version, snapshot ID, outcome and
a machine-readable reason. Contract/reference errors fail closed. The policy
`broad-tech-evidence-v1` ([ADR 0036](decisions/0036-broad-tech-verification-policy.md))
behaves as follows:

| Condition | Outcome / reason |
|---|---|
| Invalid request or assessment | withheld / invalid_request or invalid_assessment |
| Old/different input snapshot | withheld / snapshot_mismatch |
| Omitted, duplicate or unknown claim | withheld / incomplete_claims or invalid_claim_reference |
| Unknown evidence or invented quote | withheld / invalid_evidence_reference |
| Contradicted verdict or any contradictory citation | withheld / contradictory_evidence |
| Insufficient verdict, or support that does not meet the claim kind's rule | withheld / insufficient_evidence |
| Every claim supported under its kind's rule, no contradictions | eligible / offline_policy_satisfied (historical reason name) |

Evidence carries `tier`, `domain` and `subject` from the backend trusted
registry; a model never sets them. Admitted means a tier is set and primary
means the `primary` tier, which also names its subject. Rules by claim kind:

| Kind | Satisfied by supporting evidence from |
|---|---|
| `subject_fact`, `attributed` | A primary document whose subject matches the claim subject (case and spacing ignored) |
| `security` | The subject's primary document, or, when the claim text contains a security term, a `security_authority` document or `trusted_outlet` documents on two distinct domains with different text ([ADR 0039](decisions/0039-registry-expansion-and-incident-evidence.md)) |
| `research` | A `research` document, only when the claim text contains a research term |
| `general_fact` | The subject's primary document, or `trusted_outlet` documents on at least two distinct domains with different text |

The model chooses the kind, so Go never lets it pick a weaker rule: research and
security authorities count only when the claim text itself uses a research or
security term (English, Portuguese or Spanish lists in `policy.go`). A claim
subject must appear in the displayed title or summary as whole words. `domain` must equal the
registrable domain (eTLD+1) of the evidence URL, so subdomains of one site count
once. Repeated citations of one document count once, identical outlet text counts
once, and unadmitted documents never count.

Quote existence establishes traceability, not entailment. For example, a vendor
statement can support "the vendor announced benchmark X" without independently
proving "this product is the fastest". Incorrect model interpretation or a missing
contradiction can still produce eligible. No model-quality or factual-accuracy
percentage can be inferred from passing these tests. Evidence documents remain
untrusted data; their text and model rationales are never executed as instructions.

## Tests and files

- `contract.go`: input/output types, request validation, snapshot identity, strict
  response decoding and shared syntax/bounds helpers.
- `assessment.schema.json`: portable provider response shape, with no write/tool
  permission, source-trust or publication fields.
- `policy.go`: deterministic offline decision rules; no database access.
- `contract_test.go`: synthetic request identity/coverage, Unicode spans, malformed
  JSON, required fields, bounds and authority-field injection; decoder fuzz target.
- `policy_test.go`: synthetic supported/insufficient/contradictory results,
  omitted/duplicate claims, fabricated citations, changed snapshots and
  unadmitted/secondary/repeated evidence.
- `extraction.go`, `extraction.schema.json` and `extraction_test.go`: separate
  title/summary claim-manifest contract with strict input binding and UTF-8 spans.
- `evaluation_test.go` and `testdata/synthetic_cases.json`: 22 hand-authored
  extraction/assessment expectations and offline policy regression checks.

Run locally:

```sh
cd apps/api
go test -race ./internal/verification
go test ./internal/verification -run '^$' -fuzz FuzzDecodeAssessment -fuzztime=3s
```

These are policy/contract tests with supplied synthetic assessments, not DeepSeek
evaluations. They are discovered by existing `go test -race ./...` CI. No live API
calls, API-key reads, source fetches or publication writes are performed.

## Next increment to discuss

Define claim extraction and admitted evidence rules, then add an adapter behind an
explicit execution switch with bounded retrieval/model calls and an approved spend
budget. Build representative semantic cases (vendor claims, misleading headlines,
contradictions, syndicated coverage and prompt-injection content) before a paid
experiment. Agree on production eligibility separately from model output. Finally
persist evidence/check history and publish only if the checked article version is
still current. Translation remains independent and must not expand source rights.
