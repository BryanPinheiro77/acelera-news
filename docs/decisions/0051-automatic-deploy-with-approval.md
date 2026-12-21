# 0051 — Automatic deploy requests with approval

- Status: Accepted. Workflow implemented; the switch stays off until the VPS, its secrets and the production reviewer exist.
- Date: 2026-12-21
- Tracking: [#20](https://github.com/BryanPinheiro77/acelera-news/issues/20); supersedes the manual-only release in [ADR 0038](0038-single-vps-hosting.md)

## Context and constraints

ADR 0038 builds images for each change on `main`, but someone has to remember
to run the Release workflow to deploy. Bryan wants merges to reach the VPS
without that step while keeping a human check while the beta is new. Images
must come only from commits whose CI passed, a release must never move the site
back to an older commit, and rollback must stay available.

## Options

1. Deploy every merge automatically after CI: no friction, but a mistake that
   passes CI goes live at once.
2. Request deployment after CI and wait for approval in the `production`
   environment: one click per release; unapproved merges wait.
3. Keep manual dispatch: full control, but releases are easy to forget.

## Decision

Bryan chose option 2.

- **Trigger:** Release runs on `workflow_run` after CI completes on `main`.
  It continues only for a successful run of a push to this repository and
  builds that run's `head_sha` (under `workflow_run`, `GITHUB_SHA` is the
  latest `main` commit, not necessarily the one CI checked).
- **Release paths:** images are built only when `apps/`, `deploy/` or
  `release.yml` changed since the newest earlier `main` commit whose CI
  passed. This covers rebase merges that push several commits and CI runs that
  were cancelled by a newer push. Without such a commit, it builds.
- **Approval:** when the repository variable `AUTO_DEPLOY` is `true`, the
  deploy job requests approval in `production`, which must have Bryan as a
  required reviewer. Without the variable only images are built, so merges
  before the VPS exists do not fail.
- **Superseded requests:** each merge creates its own request. A release whose
  release paths differ from current `main` does not request approval, and after
  approval the job checks again and skips the rollout with a notice. Approving
  the newest request deploys every merge accumulated before it. Docs-only
  merges do not create requests and do not make an earlier request stale.
- **No GitHub queues:** neither builds nor deploys use a concurrency group.
  GitHub keeps one pending job per group and cancels the previous one, and it
  does not guarantee the order runs join, so an older run could cancel the
  newest release. Every request stays until approved, rejected or expired.
- **Ordering on the VPS:** the deploy job passes the commit's position on
  `main`'s first-parent history. `rollout.sh` takes a lock (`flock`, waiting up
  to ten minutes), skips a release below the live position recorded in
  `GENERATION`, and installs the stack files staged for its own run attempt
  (`incoming/<run>-<attempt>`, so reruns of one SHA never share files) only
  while holding the lock. This covers `main` advancing between the checks and the
  rollout. `deploy/test-rollout.sh` checks it in CI with a stub `docker`.
- **Images** are tagged only with the commit SHA; the unused mutable `main`
  tag was dropped because an older run could move it back.
- **Manual runs stay:** dispatch with `deploy` checked builds and deploys
  current `main` (with the same staleness check); a `release` SHA redeploys
  existing images as a rollback, without the check or a position; the live
  position stays, so later normal releases still cannot go below it.

## Consequences

- No more forgotten releases; Bryan approves each deployment in GitHub.
- Several merges can ship as one release. If it breaks, finding the cause is
  harder and rollback reverts all of them together.
- Unapproved requests accumulate as waiting runs; they can be rejected or left
  to expire.
- If a CI-passing commit's image build fails, a later docs-only merge does not
  retry it; run the workflow manually.
- Both checks fetch `main` without credentials, which relies on the repository
  being public.
- The workflow was validated with actionlint, the checks against real and
  synthetic Git history and `rollout.sh` in an Ubuntu 24.04 container, not by a
  hosted run; the first hosted runs are the remaining check.
- Without a required reviewer in `production`, `AUTO_DEPLOY=true` would deploy
  without approval. Configure the reviewer first.

## Revisit when

- Approvals become routine noise and automatic deployment (option 1) is
  acceptable, ideally with a post-deploy smoke test and automatic rollback.
- A staging environment exists to deploy to first.
