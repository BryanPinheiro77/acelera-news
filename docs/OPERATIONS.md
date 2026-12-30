# Incident playbook

What to do when something goes wrong in production. Setup, releases, rollback
and backups are in the [deploy runbook](DEPLOY.md); this page assumes that
stack. Run the commands as `deploy` on the VPS from `/opt/acelera-news`.
Never paste `.env` contents, keys or passwords into issues, chats or logs.

## First look

The admin panel (`/admin`) shows the same host and per-container figures
(issue #205); `systemctl status acelera-metrics.timer` checks the sampler.

`status.sh` prints a one-screen summary. It is read-only and shows no
addresses or secrets. It covers:
- release and host load, memory and disk;
- per-container CPU and memory;
- published content by type;
- estimated DeepSeek spend today and this month;
- newsletter subscribers;
- the last pass of each worker stage.

Releases install it with the stack files. From a Mac with the `vps` SSH alias,
add `alias vps-status='ssh vps sh /opt/acelera-news/status.sh'` to the shell
profile. Then dig in:

```sh
cd /opt/acelera-news
docker compose ps                                  # anything restarting or unhealthy?
docker compose logs --since 30m --tail=200 web api worker caddy
cat RELEASE GENERATION                             # live release and its position on main
df -h / && docker system df                        # disk
free -m                                            # memory
```

Logs go to the host journal (issue #202), so they survive deploys that
recreate containers. `docker compose logs` shows the current container; the
journal also has earlier ones. Retention follows the host's journald
settings (now at most 7 days within 1 GB, shared with every host service and
subject to rotation), not a guarantee. Reading the system journal needs root
or membership in `systemd-journal`/`adm`; the docker group alone is not
enough. `ssh vps` logs in as root:

```sh
journalctl -t acelera-news-worker-1 --since "2 days ago" -o cat | grep '"level":"WARN"'
journalctl -t acelera-news-api-1 --since today -o cat
```

One-off `docker compose run` containers have their own names. Never print a
secret from one: it would stay in the journal.

Probe the services from inside the network (the Go images have no shell):

```sh
docker compose exec -T web node -e "fetch('http://api:8080/readyz').then(r=>r.text()).then(console.log)"
docker compose exec -T web node -e "fetch('http://worker:8081/readyz').then(r=>r.text()).then(console.log)"
```

`/healthz` answers while the process runs; `/readyz` also checks the database.

Pipeline activity for the last hours (read-only database queries, no network
calls; see [pipeline observability](PIPELINE-OBSERVABILITY.md)):

```sh
docker compose run --rm --no-deps --entrypoint /usr/local/bin/pipeline-report api -hours 24
```

## Site down or showing errors

1. `docker compose ps`. If a service is stopped or restarting, read its logs.
2. Only Caddy publishes ports. If Caddy is up but pages fail, check `web`, then
   the API's `/readyz`, then `postgres`.
3. A container that crashed on its own usually comes back with
   `docker compose up -d` (it keeps the release in `.env`).
4. If the problem started with a release, roll back (below).
5. If the VPS itself does not answer (no SSH), use the Hostinger panel: console,
   reboot, or restore a snapshot as a last resort.

## A release failed or broke the site

`rollout.sh` records a release only after Next.js answers, so a failed rollout
leaves `RELEASE` at the last good one. Read the failed Release run's log in
GitHub Actions and `docker compose logs --tail=200 migrate web api worker`.

- **Migration failed:** all pending migrations run in one transaction, so the
  schema is unchanged. Fix forward with a new commit; editing an applied
  migration is not allowed.
- **Roll back:** run the Release workflow with **deploy** checked and
  **release** set to the SHA in `/opt/acelera-news/RELEASE` (or an earlier
  good one), then approve it. Later normal releases still cannot go below the
  live position in `GENERATION`.
- **SSH "Connection timed out" before the rollout:** the runner could not
  reach the VPS after three attempts (up to about a minute) and nothing
  changed. Check that the VPS answers (`ssh deploy@VPS_IP`), then re-run the
  failed job and approve it again; a re-run gets another runner. Add the log's
  "Runner address" line to
  [#125](https://github.com/BryanPinheiro77/acelera-news/issues/125), where
  the first two deploys hit this before the cause was known.
- **A deploy waits for the lock:** another rollout is running; the second one
  waits up to ten minutes and then fails without changing anything.

## Wrong or harmful content published

Take the article down with `withdraw` (see the deploy runbook): the reasons are
`source_withdrawn`, `correction_pending` and `source_not_admitted`. Withdrawal
handles content already published; stopping collection only prevents new items.

If a whole source misbehaves, stop collecting it. An empty
`WORKER_COLLECTION_SOURCES` means every admitted source, so removing the last
ID or leaving the default empty value does not exclude anything. Instead set it
to the explicit list of the sources that should keep running (IDs in the
[source registry](SOURCES.md)) and run `docker compose up -d worker`. To pause
all collection, set `WORKER_COLLECTION_ENABLED=false` and leave
`WORKER_COLLECTION_SOURCES` empty (the worker refuses a list while collection
is off).

## Unexpected AI spending

The worker stops itself at USD 0.25 per round, USD 6 per day (ADR 0066) and USD 30 per
month ([provider budget](PROVIDER-BUDGET.md)). Estimated charges are not the
provider's invoice; compare with the DeepSeek console.

1. Stop paid stages now: set `WORKER_VERIFICATION_ENABLED=false` and
   `WORKER_TRANSLATION_ENABLED=false` in `.env`, then
   `docker compose up -d worker`. Collection keeps running.
2. Inspect the provider section of `pipeline-report`.
3. If the key may be misused, revoke it in the DeepSeek console (below).

## Leaked or suspected secrets

Rotate the secret, then look for misuse. Each item is independent.

- **DeepSeek key:** revoke it in the DeepSeek console, create a new one, put it
  in `DEEPSEEK_API_KEY` and run `docker compose up -d worker`.
- **Database password:** `docker compose exec postgres psql -U acelera acelera_news`,
  then `\password acelera` (keeps the password out of shell history). Update
  `POSTGRES_PASSWORD` and the password in `DATABASE_URL`, then
  `docker compose up -d`. Changing `.env` alone does not change an existing
  database's password.
- **Deploy SSH key** (root-equivalent through the docker group): create a new
  key pair, replace `/home/deploy/.ssh/authorized_keys`, update the
  `VPS_SSH_KEY` secret in the `production` environment, and check
  `/var/log/auth.log` for unknown logins.
- **GitHub account:** revoke sessions and tokens, and review recent workflow
  runs, environment secrets and the `AUTO_DEPLOY` variable.

## Disk full

```sh
df -h / && docker system df && du -sh backups static
docker image prune -a      # removes images no container uses, running or stopped
```

Old release images can be pulled again from GHCR for a rollback. Dumps in
`backups/` keep seven days; do not delete the newest. Release assets in
`static/` older than 14 days are removed by each release.

## HTTPS certificate problems (once a domain exists)

Caddy renews certificates automatically. If browsers report an expired or
invalid certificate, check `docker compose logs caddy | grep -i -E "certificate|acme|error"`.
The usual causes are the domain's `A` record no longer pointing at the VPS or
ports 80/443 blocked by `ufw`. After fixing, `docker compose restart caddy`.

## Database lost or corrupted

Restore the newest dump (deploy runbook, section 6). The runbook turns the
newsletter off until erasures made after the dump are dealt with (ADR 0068,
#229). If the
whole VPS is lost, restore a Hostinger snapshot; dumps live on the same machine
and provider (ADR 0038).

## After an incident

Write down what happened, the impact, the timeline and what changes, in the
related issue. Keep secrets and personal data out of it.
