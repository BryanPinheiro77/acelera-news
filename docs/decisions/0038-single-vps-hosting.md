# 0038 — Single VPS hosting with Compose and manual releases

- Status: Accepted and implemented. The Hostinger VPS runs production since 2026-12-22 at `https://aceleranews.com.br`. [ADR 0051](0051-automatic-deploy-with-approval.md) adds approval in `production` to every deployment; Bryan keeps `AUTO_DEPLOY` unset, so each release is still dispatched by hand.
- Date: 2026-12-14
- Tracking: [#20](https://github.com/BryanPinheiro77/acelera-news/issues/20), [#21](https://github.com/BryanPinheiro77/acelera-news/issues/21), [#56](https://github.com/BryanPinheiro77/acelera-news/issues/56)

## Context and constraints

The beta needs the Next.js reader, the Go API, the Go worker (ADR 0031) and
PostgreSQL running together, with secrets kept on the server, migrations before
each release, health checks and a recoverable database. Kubernetes is not an
accepted dependency. The realistic options were a VPS with Compose, a platform
with managed PostgreSQL, or Vercel for Next.js plus a platform for Go.

## Decision

Bryan chose a Hostinger VPS (KVM 1: 1 vCPU, 4 GB) running Docker Compose.

- **Stack** (`deploy/compose.yaml`): Caddy is the only service with public
  ports (80/443) and proxies to Next.js. The API, worker, PostgreSQL and the
  backup job stay on an internal network; Next.js reaches the API at
  `http://api:8080`. A one-shot `migrate` service runs before the API and worker
  of each release start.
- **Images:** one Go image holds `api`, `worker` and `migrate` (distroless,
  non-root); the web image is the Next.js standalone server. GitHub Actions
  builds and pushes both to GHCR for every change on `main`, tagged with the
  commit SHA (the mutable `main` tag was dropped by ADR 0051). Building in Actions keeps the small VPS free of
  compilation load.
- **Releases are manual:** running the Release workflow with `deploy` checked
  copies the stack files over SSH and runs `deploy/rollout.sh <sha>`: pull,
  start with `--wait`, then probe Next.js directly; only a successful release
  is recorded in `.env`. The `production` environment can require approval.
  Rolling back redeploys an earlier SHA's images without building; migrations
  stay forward-only, so a release must keep working with the previous schema.
  The deploy user is in the docker group, which is root-equivalent on the VPS,
  so the GitHub deploy key must be treated as a root credential.
- **Secrets** live only in `/opt/acelera-news/.env` on the VPS (mode 600):
  database password and URL, provider key and worker gates, all off by default.
  Each container receives only what it uses; the provider key reaches the
  worker alone.
  GitHub holds only the SSH deploy key, the VPS address and its host key.
- **Domain:** `aceleranews.com.br` since 2026-12-22, registered at Registro.br.
  Until then `SITE_ADDRESS=:80` served HTTP by IP. With the domain set, Caddy
  obtains and renews HTTPS certificates automatically.
- **Backups:** Hostinger snapshots of the whole VPS, plus a daily `pg_dump`
  kept for seven days on the VPS for database-only restores. Both live with the
  same provider; an off-site copy was declined for the beta.
  [ADR 0068](0068-backup-retention-and-restore-checks.md) records the
  objectives, retention and restore check.

## Consequences

- Cheap and simple to operate; everything is one `docker compose` project.
- One machine is a single point of failure, and a provider-wide loss would take
  the backups with it.
- No edge rate limit yet: the API's process-local read cap (ADR 0030) still
  applies, but per-client limiting at Caddy needs a plugin or another proxy and
  remains open in #56.
- Open-tab release continuity (#20's reader concern) is unchanged: a release
  restarts Next.js, and readers keep their loaded pages.

## Revisit when

- Traffic or memory use outgrows 4 GB, or downtime during releases matters.
- The beta stores data that must survive a provider-level failure.
- Abuse requires edge rate limiting.
