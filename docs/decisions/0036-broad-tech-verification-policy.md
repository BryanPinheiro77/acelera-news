# 0036 — Broad technology verification policy and model-led evidence search

- Status: Accepted. Supersedes the initial eligibility scope of ADR 0022 (`official-release-evidence-v1`) and the trusted per-document excerpt approval as the runtime retrieval path. Implemented offline in PRs #90–#93 (claim kinds, trusted registry, web retrieval and the gated checking stage); the round cadence and size were later changed by ADR 0037. Not qualified live or activated (#82).
- Date: 2026-12-14
- Tracking: [#81](https://github.com/BryanPinheiro77/acelera-news/issues/81), [#82](https://github.com/BryanPinheiro77/acelera-news/issues/82)

## Context and constraints

ADR 0022 started with one claim type: a project's statement about its own
release, checked against that project's official documents (Go, PostgreSQL,
Kubernetes). Retrieval required hand-written extractors and a trusted approval
bound to the SHA-256 of each entire HTML page. Only Go has extractors, and a new
or changed page never has an approval, so nothing could pass at runtime.

That scope would publish only releases of three projects. The product is a
technology feed covering general tech, AI, security and research from the start.
The integrity rule stays: nothing is published without verification.

The verification contract already rejects invented quotes
(`invalid_evidence_reference`), and evidence documents already carry
backend-set `Admitted` and `Primary` flags that a model cannot set.

## Options

1. **Keep the release-only scope and per-page approvals.** Lowest risk, but
   publishes almost nothing and cannot run unattended.
2. **Broad technology scope with model-led search and Go validation.** The
   model finds and reads evidence. Go accepts it only from trusted domains and
   only when the cited text exists on a page Go fetched itself.
3. **Publish attributed summaries without checking.** Broadest, but breaks the
   integrity rule.

## Decision

Bryan chose option 2.

### Who does what

1. **Search (DeepSeek).** For each claim, the model searches the web and
   proposes evidence URLs through the dormant Search & Fetch adapter (ADR 0027
   bounds apply).
2. **Fetch and validate (Go).** Go fetches each proposed URL itself through the
   #50 provenance boundary (final origin, redirects, size, freshness). It
   accepts a document only when its registrable domain is in the trusted
   evidence registry for the claim's kind, and it sets `Admitted` and `Primary`
   from that registry, never from the model.
3. **Assess (DeepSeek).** The model judges whether each document supports,
   contradicts or does not cover each claim, quoting exact text.
4. **Decide (Go).** Every quote must appear in the fetched text. Go applies the
   rules below and publishes or withholds.

The quote check does not prove a claim true. Step 3 catches false or
exaggerated claims; step 4 makes sure that judgement rests on real text from a
trusted source, not a quote the model invented.

### Evidence rules by claim kind

Extraction labels each claim with a kind. Every claim in the title and summary
must be satisfied; any contradiction withholds.

| Kind | Example | Satisfied by |
| --- | --- | --- |
| `subject_fact` | "Go 1.27 was released", "Company X launched model Y" | Primary source of the subject (its official site, blog, docs, repository or press release) |
| `security` | "Critical flaw in OpenSSL" | Official advisory: CISA, NVD, or the affected vendor |
| `research` | "Study shows X" | The paper itself (for example arXiv), stated as what the study reports |
| `general_fact` | "Company X raised $100M" | A primary source, or two supporting trusted outlets on distinct registrable domains |
| `attributed` | "Person X argues that Y", "Vendor reports benchmark Z" | The attributed party's own statement; only the attribution is checked |

Broad comparisons, causation and "fastest/best" claims are satisfied only in
their attributed form. Opinion and analysis are published as attributed
statements; any factual proposition inside them still needs its own support.

For a `subject_fact`, the model names the subject and Go checks that the
evidence domain is registered as that subject's primary domain. Copies of the
same text on several sites count once.

The model chooses each claim's kind, so Go constrains it deterministically: the
subject must appear in the displayed text, and research or security authorities
count only when the claim text uses a research or security term. Relabelling an
ordinary claim as `research` or `security` cannot reach a weaker rule.

### Trusted evidence registry

A versioned Go registry maps registrable domains to tiers: `primary` (bound to
a named subject), `security_authority`, `research` and `trusted_outlet`. It
starts broad (major vendors and projects, standards bodies, CISA/NVD, arXiv,
established technology outlets) and grows through reviewed changes. A domain
outside the registry never counts as support.

### Candidates and cadence (worker, ADR 0031)

- Local, no-cost prefilter: skip only items outside the technology scope of
  their source. Every admitted source is already a technology source, so the
  filter starts permissive.
- Newest first, among candidates collected in the last 7 days, at most 8
  articles per hourly round (within the 32-call run budget of ADR 0008).
  ADR 0037 changed this to at most 3 articles every 15 minutes.
- Transient failures (provider, budget, retrieval, canceled) get at most 2 new
  attempts, in later rounds. Terminal outcomes (insufficient or contradictory
  evidence, invalid output) are not retried until the content changes. A
  possibly dispatched call is never resent.
- Run IDs are `check-<UTC hour>-<random>`; attempt IDs are
  `<run>-a<article>-v<version>`. The stage advisory lock establishes that the
  previous owner stopped before a new attempt starts.
- Evidence fetched by Go is valid for 30 minutes before the publication
  decision.

The policy version is `broad-tech-evidence-v1`. Migration 005's CHECK on
`policy_version` must accept it.

## Consequences

- The feed can cover general technology, AI, security and research from the
  first real run.
- More scope means more ways to be wrong. Qualification in #82 must include
  each claim kind and keep the zero-false-publication threshold before any
  public activation.
- The registry becomes the main trust lever and needs review discipline.
- Hand-written extractors and per-page approvals remain only for offline tests.
- Search and fetch calls count against the shared budget; each check costs
  more than extraction plus assessment.

## Revisit when

- Qualification shows false publications for a claim kind.
- The registry grows past what review can sustain.
- Provider search quality or terms change.
