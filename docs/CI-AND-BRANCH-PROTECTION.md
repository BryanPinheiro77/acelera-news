# CI coverage and main protection

Issue #7 covers the workflow increment and the original protection proposal.
Main protection was applied with Bryan's approval. Deployment after CI, with
approval, is described in [ADR 0051](decisions/0051-automatic-deploy-with-approval.md).

## Workflow

| Job | Checks on each pull request |
| --- | --- |
| Go checks | Go formatting and vet, Staticcheck correctness and unused code rules, Go vulnerability analysis, race tests, coverage report, and build. Also validates workflow definitions with actionlint and checks rollout ordering with `deploy/test-rollout.sh`. |
| PostgreSQL checks | Integration suites against a disposable PostgreSQL 18 service. |
| Frontend checks | ESLint with Next.js and TypeScript rules, TypeScript and production build, Node behavior tests with coverage for imported library code, and npm audit at high severity or above. |
| Browser E2E | Playwright Chromium, Firefox, and WebKit against a production Next.js build, the real Go HTTP handler, and a separate disposable PostgreSQL 18 service. |

Go uses a minimum of 1.26.12 to include the standard-library security fixes
identified during validation. The Go advisory database and npm registry can
report new findings without changes to the repository. Coverage appears in the
job logs. The frontend report covers the library modules loaded by the Node
tests. Use those reports to identify missing cases before setting thresholds.

The browser suite exercises feed pagination with a withheld candidate and an
end-to-end topic-to-paper reading journey with original attribution. The
reading view also runs axe checks for selected WCAG 2.0/2.1 rules at mobile
width. The runs use fictional fixtures, with failure traces and screenshots
retained for seven days. Accessibility checks cover the exercised state and
complement manual validation tracked by #23. Playwright WebKit is an engine
test, separate from validation in Safari on a physical device.

### Run the browser suite locally

Use Node.js 24 and the Go version from `apps/api/go.mod`. Start Docker or Colima
and run from the repository root:

```sh
docker run --rm -d --name acelera-local-e2e --tmpfs /var/lib/postgresql \
  -p 127.0.0.1:55439:5432 -e POSTGRES_DB=acelera_ci \
  -e POSTGRES_USER=synthetic_ci -e POSTGRES_PASSWORD=synthetic-ci-only postgres:18-alpine
docker exec acelera-local-e2e pg_isready -U synthetic_ci -d acelera_ci
```

Wait for PostgreSQL readiness before running the test. Use ports 8082 and 3100
for the automatically started fixture and web server, respectively.

```sh
(
  cd apps/web
  npm ci
  npx --no-install playwright install chromium firefox webkit
  npm run build
  TEST_DATABASE_URL='postgres://synthetic_ci:synthetic-ci-only@127.0.0.1:55439/acelera_ci?sslmode=disable' \
    npm run test:e2e
)
docker stop acelera-local-e2e
```

Use `npm run test:e2e -- --project chromium` for a targeted iteration. If
Firefox on macOS exits with a profile folder error, run the suite with
`CFFIXED_USER_HOME` set to a fresh temporary directory for the browser process.
See [Playwright issue #42768](https://github.com/microsoft/playwright/issues/42768).
CI also installs the Linux system packages required by the browsers. Local traces are
under `apps/web/test-results/` and can be opened with
`npx --no-install playwright show-trace <path-to-trace.zip>` from `apps/web`.

### PostgreSQL service and workflow permissions

The PostgreSQL integration job runs on a GitHub-hosted Ubuntu runner. It starts a
disposable postgres:18-alpine service with a health check, a loopback port and
public synthetic fixture credentials. There is no connection to the Mac's database,
production data, provider keys or repository environment secrets.

The job runs make check-api-db with TEST_DATABASE_URL set explicitly. The Make
target rejects a missing URL rather than silently skipping integration tests.
The existing suites create/drop random schemas and apply migrations in the service
database. They cover article storage, provider budgets, verification history and
publication transactions. The service is removed with the job; it has no reused
application volume. The image follows the same PostgreSQL 18 patch line as local
development; this is not a production-image or dependency-supply-chain guarantee.

Dependabot (issue #177, enabled 2026-12-23) raises vulnerability alerts,
security-fix PRs and weekly version PRs for Go modules, npm, GitHub Actions and
the Docker base images (`.github/dependabot.yml`), grouping minor and patch
updates. Its PRs go through CI and review like any other change; nothing
auto-merges. Action updates keep the full-SHA pins.

All checkout steps disable credential persistence. Actions remain pinned to full
commit SHAs; the workflow token has contents:read only. Fork contributions execute
in pull_request jobs on hosted runners. Do not move contributor-code execution to
pull_request_target or a privileged workflow_run job, inject live credentials, add
self-hosted runners, or turn test artifacts into executable deployment inputs.
Package downloads and ordinary build/test network access are not an egress sandbox.
GitHub's approval policy for first-time external contributors may still require a
maintainer to allow a workflow run; do not bypass it automatically.

Workflow triggers remain main pushes, pull requests and workflow_dispatch, with
per-ref cancellation and job limits of ten minutes for the existing three jobs
and fifteen for the browser job. All four jobs run without path filters. The
protection proposal below predates the new Browser E2E job. Main protection now
requires all four checks, as approved for #57.

## Original protection proposal (historical)

| Setting for main only | Recommendation | Reason |
| --- | --- | --- |
| Require a pull request | Yes | New implementation should not push directly to main |
| Required checks | Go checks, PostgreSQL checks, Frontend checks | Include actual SQL behavior before merging |
| Branch up to date before merge | Yes | Test changes against the current main |
| Resolve review conversations | Yes | Address discussion before merge |
| Required independent approvals | 0 initially; raise to 1 with a second available maintainer | Bryan cannot approve his own PR; avoid making sole-maintainer work unmergeable |
| Human review discipline | Continue author-side review and disclose it; seek independent review when available | Passing CI is not a review or independent approval |
| Force push to main | Disallow | Preserve published history |
| Delete main | Disallow | Preserve the default branch; merged feature branches can still be deleted |
| Administrator enforcement | Include administrators; no routine bypass | Apply the same PR/check rules to maintainer changes |
| Linear history | Do not require | Preserve coherent commits with a merge commit |
| Merge queue, signed-commit requirement, deployment gates | Defer | These mechanisms are not prerequisites for the current project |

Select either a branch rule or a ruleset when applying the agreed settings; first
inspect existing controls to avoid conflicting enforcement. Do not enable both
blindly. Confirm that the new PostgreSQL check has actually reported on a PR before
making it required. After applying controls, verify the effective rules and check
that a normal maintainer PR can merge with green checks and resolved discussions.
Do not test protection with a destructive push or by deleting main. An emergency
rule change must be explicit and documented, not a permanent bypass for automation.

## Ownership guidance — proposed

BryanPinheiro77 remains the initial maintainer. Contributions touching workflows,
database migrations, source/evidence admission, AI spending and publication should
receive particular maintainer scrutiny. A future CODEOWNERS file can route review
requests for those paths, but no CODEOWNERS file or code-owner approval requirement
is introduced by this increment. Add available maintainers before requiring an
independent reviewer or the latest pusher's independent approval.

## Original increment validation and boundaries (historical)

Local checks for this increment: actionlint v1.7.12 passed, all referenced local
documentation paths and the Make target were checked, action SHA pins and workflow
privilege boundaries were inspected, and git diff --check passed. Colima startup
was delayed; an early local attempt ran before the database was ready and could
not create test schemas. A fresh disposable PostgreSQL service was then created,
its health confirmed before starting tests, and make check-api-db passed for all
four suites (articles, budgets, verification history and publication). The temporary
container was removed afterward. This was a local service equivalent on port 55432,
not a GitHub runner execution; the hosted job still needs its own successful run.

Validate workflow syntax, pinned action references, existing Make targets, service
health and a local equivalent of the service/test command. Record hosted-run status
separately after an approved push; local execution cannot prove that GitHub ran the
job successfully. Checks on a previous workflow revision do not validate this job.

The database uses synthetic data and the provider/publication constructors stay
disabled. No repository protection, secret, account permission, paid service or
deployment setting was changed in the original increment. Main protection was
subsequently applied with Bryan's approval.

References: [GitHub PostgreSQL service containers](https://docs.github.com/en/actions/tutorials/use-containerized-services/create-postgresql-service-containers),
[secure workflow use](https://docs.github.com/en/actions/reference/security/secure-use),
and [protected branch settings](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches).
