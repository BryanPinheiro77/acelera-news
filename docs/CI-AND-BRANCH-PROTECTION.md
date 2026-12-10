# CI coverage and proposed main protection

Issue #7 covers the workflow increment and a concrete protection proposal. The
workflow is code-reviewed through a PR; the repository settings below are **not
applied** and require separate agreement with Bryan. No deployment is configured.

## Workflow change

The CI workflow keeps the existing Go checks and Frontend checks, and adds a
parallel PostgreSQL checks job on a GitHub-hosted Ubuntu runner. It starts a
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

All checkout steps disable credential persistence. Actions remain pinned to full
commit SHAs; the workflow token has contents:read only. Fork contributions execute
in pull_request jobs on hosted runners. Do not move contributor-code execution to
pull_request_target or a privileged workflow_run job, inject live credentials, add
self-hosted runners, or turn test artifacts into executable deployment inputs.
Package downloads and ordinary build/test network access are not an egress sandbox.
GitHub's approval policy for first-time external contributors may still require a
maintainer to allow a workflow run; do not bypass it automatically.

Workflow triggers remain main pushes, pull requests and workflow_dispatch, with
per-ref cancellation and ten-minute job limits. No path filters hide a required
job. PostgreSQL checks is a distinct stable check name for future protection.

## Proposed settings — pending Bryan's approval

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

## Validation and boundaries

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
deployment setting is changed here. Applying the proposed controls is a separate
explicit action after agreement; closing the planning issue does not imply they
are enforced.

References: [GitHub PostgreSQL service containers](https://docs.github.com/en/actions/tutorials/use-containerized-services/create-postgresql-service-containers),
[secure workflow use](https://docs.github.com/en/actions/reference/security/secure-use),
and [protected branch settings](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches).
