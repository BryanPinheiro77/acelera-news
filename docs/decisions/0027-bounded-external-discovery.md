# 0027 — Bounded external discovery

- Status: Accepted for an offline diagnostic batch; live execution pending
- Date: 2026-12-13
- Tracking: [#15](https://github.com/BryanPinheiro77/acelera-news/issues/15)

## Context and constraints

RSS remains the admitted collection path. External discovery can surface useful
URLs outside that catalog, but finding a URL grants no source trust, content
rights, evidence applicability or publication eligibility. Go owns the workflow.
The dormant DeepSeek adapter and shared PostgreSQL budgets already exist.
No live research experiment, paid call or schedule is authorized.

## Options

| Option | Tradeoff |
| --- | --- |
| Fixed general Portuguese/English queries | Small repeatable diagnostic sample covering broader discovery. Coarse queries can return old, irrelevant or overlapping results. |
| Only official Go/PostgreSQL/Kubernetes release queries | Aligns with the initial evidence policy but does not explore broader news discovery. |
| Topic queries with bounded automatic expansion | Can improve coverage, but adds adaptive decisions and makes cost and sample comparisons harder. |

## Decision

Bryan selected fixed general queries, then explicitly approved the exact queries,
diagnostic metrics and batch bounds below on 2026-12-13. This accepts offline
implementation with local fixtures, not live provider configuration.

Use the `general-discovery-v1` plan in this order:

1. `inteligência artificial pesquisa`
2. `artificial intelligence research`
3. `segurança cibernética software`
4. `cybersecurity software`
5. `tecnologia empresas Brasil`
6. `Brazil technology companies`

At most six search invocations and five results each: at most 30 raw observations
per explicit batch. No recursive search, Fetch, extraction, assessment, retries,
scheduler or article writes belong to this batch. Stop on the first collaborator
error or cancellation; retain an explicitly partial report. Query results never
create new queries. The accepted hourly analysis cadence does not schedule this
batch or promise six calls every hour.

Any future live search must use the existing Go adapter and shared persistent
attempt/dollar ledger from [ADR 0008](0008-persistent-provider-limits.md). Six is
an additional discovery cap, not a separate allowance: other operations share
32/run, 512/UTC day and the accepted dollar limits. Current price and billing
bounds, actual model/tool configuration, source/search metadata rights and a
concrete spending experiment require separate agreement before live wiring.

Keep three separate concepts:

- **Discovered candidate:** an original returned URL with query/rank provenance,
  plan version and local batch start time. Deduplicate fragment-normalized URLs
  across the batch, keeping every observation. Related coverage remains distinct.
- **Admitted source/location:** a separate source policy decision with explicit
  scope and rights. A matching evidence registry location admits neither a news
  publisher nor the claims on that page. New-source research is tracked in #1/#46;
  it changes versioned rules only after the applicable decision and checks.
- **Publishable article:** admitted content that separately completes the current
  evidence/history/publication workflow for its exact version, rights and policy.
  Candidate output has no article ID, evidence verdict or publication capability.

Report relevance among unique valid URLs using explicitly authored labels;
report annotation coverage separately. Report URL novelty relative to an explicitly
supplied RSS catalog, and publication-date/language metadata coverage among unique
URLs. These are diagnostics with integer numerators/denominators, without a
minimum passing score in the first sample. Unknown labels and absent baselines
stay unknown. Old dates stay old; discovery time never replaces publication time.
Search scores and snippets are not factual assessments.

## Consequences

The offline Go module can exercise bounds, provenance, deduplication, error handling
and metric arithmetic without credentials or database writes. Only tests call it;
there is no runtime adapter, CLI, scheduler, persistence migration or public route.
This avoids selecting durable candidate storage or a new queue before runtime needs
are agreed. Reports hold synthetic metadata in memory only. Real metadata retention
and provider-submission rights remain pre-activation work.

The diagnostic sample is neither representative recall measurement nor evidence
that the queries find useful current news. Broad general queries may miss important
topics and languages. A high relevance or novelty count cannot admit a source or
publish an article. Source admission review is source-policy work, not a routine
manual editorial queue for individual news items. Publication remains automatic
after its separately accepted checks.

See the [workflow and verification record](../BOUNDED-DISCOVERY.md) for metric
definitions, local cases and limitations.

## Revisit when

- An authorized representative sample shows excessive overlap, poor relevance or
  insufficient Brazil/international coverage.
- Candidate persistence, recurring volume, new languages, automatic expansion or
  consumption by the evidence/publication pipeline is proposed.
- A concrete live experiment has approved rights, provenance, configuration,
  pricing/billing bounds and shared remaining budget.
