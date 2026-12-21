# Local pipeline observability

From `apps/api`, use the dedicated project's exported `DATABASE_URL` after
applying its migrations. The report takes one read-only PostgreSQL snapshot.

```sh
go run ./cmd/pipeline-report
go run ./cmd/pipeline-report -hours 48
go run ./cmd/pipeline-report -hours 24 -run synthetic-round
```

On the VPS the production image includes the command; see the
[incident playbook](OPERATIONS.md#first-look).

The default window is 24 hours, with a range of 1 to 168 hours. PostgreSQL sets
the UTC end of the window. The optional run selector returns that run's
allowance without echoing the identifier. An unavailable report exits with a
controlled error and no synthesized totals. The report does not fetch sources,
start jobs, recover provider attempts or make network calls other than its
database queries.

## Reading the report

- Collection groups recorded runs by their stored start timestamp. An operation
  that ends before a run row is written appears only in logs, if it reaches the
  logging boundary.
- Verification and translation attempts are grouped by capture or creation
  timestamp. Their outcomes are the ones known at report time. An incomplete
  attempt is not necessarily active. Budget denials are also counted within
  failures. Translation intents are counted by
  enqueue time. Publication aggregates count committed events by event time,
  so replaying a historical event contributes no new event.
- Provider operations are grouped by reservation creation time. A possibly sent
  value counts unresolved dispatched, unknown or abandoned-unknown operations.
  Usage totals include recorded normal token usage and are null when none was
  reported. Attempts with late telemetry are counted separately. Token and
  historical estimated charge totals use decimal strings for precision.
- Estimated charges and remaining application USD allowances use billionths of
  a dollar. Counts for the optional selected run and UTC day use attempt units.
  The day, month and experiment allowances are ledger snapshots as of report
  time, independent of the report's historical window. A halt can prevent
  dispatch even when an allowance shows positive remaining capacity.

## Structured operation events

Go emits a `pipeline operation` event with `stage`, `outcome` and
`duration_ms` at the operation boundary. Stages distinguish collection,
verification, publication, translation, budget reservation and provider
completion. Verification measures its full invocation, including application
when reached. Publication also emits its own narrower event. Durations are
elapsed invocation times and event counts can include retries or replays.
A process that stops before returning may not produce an event. Event labels
are finite and payloads, identifiers, credentials and raw errors are omitted.

Tests use synthetic records and verify refused operations, uncertain sends,
bounded labels, redaction and read-only reporting. Publication and translation
workers remain disabled in runtime. Runtime retention, time-series export,
dashboards and alerting remain separate decisions. See
[ADR 0028](decisions/0028-pipeline-observability.md).
