# 0028 — Pipeline observability and provider cost reporting

- Status: Accepted for structured operation events and a local read-only report. Prometheus and Grafana are deferred.
- Date: 2026-12-13
- Tracking: [#19](https://github.com/BryanPinheiro77/acelera-news/issues/19)

## Context and constraints

Collection reports and persisted histories give different views of the pipeline.
A failed or interrupted collection can leave no row in `collection_runs`.
Verification and translation distinguish attempts from completed outcomes.
Publication events record committed transitions, including ignored actions, but
do not capture failed transactions or how long the operation took. The
[provider ledger](../PROVIDER-BUDGET.md) owns budgets, estimates and observed
token usage. Operational diagnostics need visibility into all these boundaries
without exposing article content, account information or credentials.

## Options

1. **Structured Go events and a local, read-only report.** Record bounded
   operation outcomes and elapsed time at the call boundary. Derive historical
   figures and budget values from PostgreSQL. This can be exercised before
   choosing hosting and while production workers stay disabled. It does not
   retain service-wide time series or supply a dashboard by itself.
2. **Private Prometheus metrics and a Grafana dashboard now.** Histograms and
   counters support time-series diagnosis. A scrape endpoint, metric
   registration, storage, access controls and dashboard operation need owners.
   Short-lived collection commands also need a way to deliver their metrics
   after exit. Durable accounting still belongs in PostgreSQL.
3. **SQL reporting alone.** Use only existing histories and counters. This is
   sufficient for committed outcomes and current budget estimates. It misses
   failed operations that rolled back or stopped before writing history and
   cannot recover latency where the schemas record only completion.

## Decision

Bryan accepted option 1 and deferred Prometheus and Grafana until continuous operation. Use Go's existing structured logger.
State the duration from the operation boundary in milliseconds and record one
event for each observed invocation. Treat operation-event counts separately
from durable outcomes. Retrying an operation may produce another event even
when PostgreSQL returns the same committed result; interruption before emitting
an event can leave gaps. Keep logs outside transaction and network-critical
sections, and keep the production activation gates as they are.

Use the explicit Go command described in [pipeline observability](../PIPELINE-OBSERVABILITY.md) for durable values. It uses a bounded UTC time window and a fixed aggregate result shape. Report recent pipeline counts separately from the ledger's day/month/experiment allowance views and the optional selected run.
Queries must read named, approved columns and return aggregate values only.
Avoid calling the ledger's recovery or mutation paths from diagnostics. A
report timeout produces a controlled unavailable result without altering work
or representing missing data as zero. Measure query cost against synthetic
data before selecting tighter latency or volume targets.

| Stage | Invocation signals | Durable source and interpretation |
| --- | --- | --- |
| Collection | Completion, cancellation or failure and elapsed time | Run counts and admitted candidate outcomes where a run was written |
| Verification | Completion, refusal, failure or cancellation and elapsed time | Captured, eligible, withheld, failed and incomplete checks; eligibility is an offline decision |
| Publication | Applied, ignored, withdrawn, error or replay and elapsed time | Immutable transitions; replay is an invocation, not a second publication event |
| Translation | Ready, reused, denied, canceled, failed or uncertain and elapsed time | Intent, attempt and result history; queued and active remain distinct from ready |
| Provider budget | Allowed, denied, halted or uncertain at the relevant operation boundary | Attempt state, reported tokens when available, estimated charges and remaining application limits |

## Data and verification boundaries

Use only finite labels such as stage, outcome, approved reasons and provider
operation. Unknown values map to a controlled fallback. No article IDs, URLs,
request IDs, source text, prompts, responses, credentials, headers, account
data or raw database/provider errors belong in the proposed telemetry.
Describe reported token totals and unknown-usage attempts separately. Record
estimated charges and remaining allowance with explicit units; missing usage
is not a measured zero and an application estimate is not an invoice.

Exercise success, cancellation, semantic rejection, accounting refusal,
uncertainty and unavailable storage in synthetic tests. Assert bounded labels
and redaction with hostile-looking text stored in fixture inputs and errors.
Verify that reporting cannot mutate scheduling, history or accounting. Compare
instrumented and baseline costs with the same fixture before making a
performance claim. Retention, deployment access, alert thresholds and any
future exporter require further agreement. Product analytics and administrator
access remain in [#59](https://github.com/BryanPinheiro77/acelera-news/issues/59).

## Revisit when

Consider private metrics export and dashboards when real operations require
continuous latency, failure or queue visibility and the team can own scrape
access, storage and alert routing.
