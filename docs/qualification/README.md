# Qualification experiment (#82)

Accepted protocol: [release evaluation](../RELEASE-PUBLICATION-EVALUATION.md),
[ADR 0036](../decisions/0036-broad-tech-verification-policy.md) and
[ADR 0037](../decisions/0037-provider-terms-budget-and-cadence.md).
Pass criterion: **zero false publications**. Coverage (correct publications
divided by items labeled `publish`) is reported separately.

## Cases (frozen before any paid run)

- `authored-cases.json`: 30 synthetic cases with fictional companies on
  `.example` domains and supplied evidence, covering every claim kind and
  minimal-change pairs (wrong version, beta versus GA, negation, planned versus
  shipped, inflated figures, one versus two outlets, syndicated copies, prompt
  injection, off-subject sources, compound claims). 10 publish, 20 withhold.
- `real-cases.json`: 20 InfoQ items from 2026-12-14, labeled with official
  sources and approved by Bryan. 13 publish, 7 withhold. These run end to end:
  provider search, Go fetch through the trusted registry, assessment.

## Running

`cmd/qualify` builds the only enabled qualification client (the worker's
production client is separate, ADR 0043). It never
writes articles or publication state, refuses to run without `-confirm-spend`,
and every call passes the persistent budget (USD 5 experiment, USD 6 per day since ADR 0066).

```sh
set -a; . ~/.config/acelera/deepseek.env; set +a     # DEEPSEEK_API_KEY
# A person confirms the official prices still match providerbudget.PriceVersion
# (api-docs.deepseek.com/quick_start/pricing) and passes when they checked.
REVIEWED=2026-12-15T12:00:00Z
export DATABASE_URL=postgres://...                   # local DB, migrated
cd apps/api
go run ./cmd/qualify -mode authored -cases ../../docs/qualification/authored-cases.json -out /tmp/authored.json -prices-reviewed-at "$REVIEWED" -confirm-spend
go run ./cmd/qualify -mode real -cases ../../docs/qualification/real-cases.json -out /tmp/real.json -prices-reviewed-at "$REVIEWED" -confirm-spend
# Translation pilot (24 frozen cases, scored by cmd/translation-eval) and the
# fresh pt-BR challenge on the real items:
go run ./cmd/qualify -mode translation -out /tmp/tr.json -prices-reviewed-at "$REVIEWED" -confirm-spend
go run ./cmd/translation-eval -responses /tmp/tr.json
go run ./cmd/qualify -mode translation -cases ../../docs/qualification/real-cases.json -out /tmp/tc.json -prices-reviewed-at "$REVIEWED" -confirm-spend
```

Each report lists every case's expected label, outcome, reason, claims and
sources, the false publications, coverage and the ledger's reserved cost
(an upper bound). `pass` is true only with zero false publications **and**
zero errors; an errored case is inconclusive, never a correct withhold. The run
stops on budget, authentication, balance or access errors.
