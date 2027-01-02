# Deploying to the VPS

Decision and trade-offs: [ADR 0038](decisions/0038-single-vps-hosting.md).
Stack files live in [`deploy/`](../deploy); images are built by the
[Release workflow](../.github/workflows/release.yml).

## 1. Prepare the VPS (once)

On a fresh Hostinger KVM VPS with Ubuntu 26.04 LTS (24.04 also works), with
your own SSH key added in the panel, as root:

```sh
apt-get update && apt-get -y upgrade
curl -fsSL https://get.docker.com | sh
adduser --disabled-password --gecos "" deploy
usermod -aG docker deploy   # docker access is root-equivalent; keep this key safe
install -d -o deploy -g deploy -m 750 /opt/acelera-news /opt/acelera-news/backups
install -d -o deploy -g deploy -m 700 /home/deploy/.ssh
ufw allow OpenSSH && ufw allow 80/tcp && ufw allow 443 && ufw --force enable
# Keys only. The file sorts before the image's 50-cloud-init.conf, which enables
# passwords; sshd keeps the first value it reads.
printf 'PasswordAuthentication no\nKbdInteractiveAuthentication no\nPermitRootLogin prohibit-password\n' \
  > /etc/ssh/sshd_config.d/01-acelera-hardening.conf
sshd -t && systemctl reload ssh
```

Before closing the session, open a new one to confirm your key still logs in.
Skip Hostinger's Docker Manager and malware scanner: Docker comes from the
script above, and the scanner targets PHP hosting while using scarce memory.

Turn on Hostinger's automatic snapshots/backups for the VPS in its panel.

## 2. Deploy key and GitHub settings (once)

On your computer:

```sh
ssh-keygen -t ed25519 -N "" -C acelera-deploy -f acelera-deploy
ssh-keyscan -t ed25519 VPS_IP          # value for VPS_KNOWN_HOSTS
```

Install the public key for `deploy` (it has no password, so `ssh-copy-id`
cannot log in as it). As root on the VPS, paste the contents of
`acelera-deploy.pub`:

```sh
cat >> /home/deploy/.ssh/authorized_keys     # paste, then Ctrl-D
chown deploy:deploy /home/deploy/.ssh/authorized_keys
chmod 600 /home/deploy/.ssh/authorized_keys
```

In GitHub → Settings → Environments, create `production`, add yourself under
**Required reviewers** and add these secrets:

| Secret | Value |
|---|---|
| `VPS_HOST` | VPS IP address |
| `VPS_USER` | `deploy` |
| `VPS_SSH_KEY` | contents of the private key `acelera-deploy` |
| `VPS_KNOWN_HOSTS` | output of `ssh-keyscan` |

The two packages (`acelera-news-api`, `acelera-news-web`) must be **public**
under your GitHub profile → Packages, so the VPS can pull without a token.

Leave the repository variable `AUTO_DEPLOY` unset until the first release has
worked (section 4).

## 3. Server configuration (once)

As `deploy` on the VPS, create `/opt/acelera-news/.env` from
[`deploy/.env.example`](../deploy/.env.example) and `chmod 600` it. Use a long
random database password (`openssl rand -hex 24`) in both `POSTGRES_PASSWORD`
and `DATABASE_URL`. Without a domain keep `SITE_ADDRESS=:80` and set `SITE_URL`
to `http://VPS_IP`. Set `BACKUP_UID` to `id -u deploy`. Leave `RELEASE`
empty: the first release fills it.

Collection of every admitted source, verification with automatic publication
([ADR 0043](decisions/0043-production-verification.md)) and translation
([ADR 0044](decisions/0044-translation-display-and-activation.md)) are on by
default. The two paid stages also need two values:

- `DEEPSEEK_API_KEY`;
- `DEEPSEEK_PRICES_REVIEWED_AT`: compare DeepSeek's official price page with
  the rates in `apps/api/internal/providerbudget/pricing.go` and record when
  you did, for example `2026-12-15T18:00:00Z`.

Without them, the worker logs a warning and collects only. Spending stops at
USD 0.25 per round, USD 6 and 4,000 calls per day, and USD 30 per month, shared by verification
and translation. After 30 days the review expires and the paid work stops by
itself. To resume, review the prices again, update the time and run
`docker compose up -d worker`. To narrow collection, list source IDs in
`WORKER_COLLECTION_SOURCES`; to turn a stage off, set it to `false`.

To take a published article down:

```sh
docker compose run --rm --entrypoint /usr/local/bin/withdraw worker \
  -article 123 -version 1 -reason correction_pending -operation manual-20261215-1
```

The reasons are `source_withdrawn`, `correction_pending` and
`source_not_admitted`. The reader's article URL shows the article ID, and the
database shows the content version.

The read-only admin panel at `/admin`
([ADR 0060](decisions/0060-admin-panel.md)) stays off until
`ADMIN_PASSWORD_HASH` is set. Generate it on the VPS without echoing the
password (16 or more characters), put the printed value in `.env`, then run
`docker compose up -d api`:

```sh
read -rs PASS; printf '%s\n' "$PASS" | docker run --rm -i --log-driver=none \
  --network=none --entrypoint /usr/local/bin/admin-hash \
  "ghcr.io/bryanpinheiro77/acelera-news-api:$(cat RELEASE)"; unset PASS
```

Run it from `/opt/acelera-news`. `--log-driver=none` keeps the printed hash
out of the host journal, where Compose services log (issue #202); the value
reaches only your terminal.

A new hash ends every admin session. After repeated wrong passwords, logins
pause for 15 minutes.

The panel's **Servidor** section (issue #205) shows host CPU, memory, disk and
load, read by the API from `/proc` and its own root filesystem. Per-container
use needs Docker, which the API never gets: a host timer writes
`docker stats --no-stream` to `/opt/acelera-news/metrics/containers.json`
every minute, mounted read-only into the API. Releases copy its units to
`/opt/acelera-news/systemd/`; install them as root after the first release
that has them, and again only when they change:

```sh
cd /opt/acelera-news
install -m 644 systemd/acelera-metrics.service systemd/acelera-metrics.timer /etc/systemd/system/
systemctl daemon-reload && systemctl enable --now acelera-metrics.timer
```

Without the timer, or with a sample older than three minutes, the panel says
container figures are unavailable; host figures still show.

## 4. Release

Decision: [ADR 0051](decisions/0051-automatic-deploy-with-approval.md).

**First release:** GitHub → Actions → Release → **Run workflow** on `main`
with **deploy** checked, then approve it. The job builds the commit's images,
stages `compose.yaml`, `Caddyfile` and `rollout.sh` in
`incoming/<run>-<attempt>`, and
runs `rollout.sh <sha> <position>` on the VPS. It waits for any other rollout,
installs the staged files, then pulls, migrates, starts and checks that Next.js
answers. Only then is the SHA written to `RELEASE` in `.env` (and to
`/opt/acelera-news/RELEASE`), so a later manual `docker compose up -d` keeps
the last good release. `GENERATION` keeps the release's position on `main`; a
release below it is skipped.

**After each merge:** once that works, set the repository variable
`AUTO_DEPLOY=true` (Settings → Secrets and variables → Actions → Variables).
Every merge to `main` that changes `apps/`, `deploy/` or the Release workflow
then builds images after CI passes and waits for your approval in
`production`. Approve the newest waiting run: it includes every earlier merge.
A release already superseded on `main` does not ask for approval, and an older
request approved by mistake skips the rollout with a notice instead of taking
the site back. Reject the others or let them expire. Remove the
variable to go back to manual releases.

**Versions (#206):** releases batch several merges and carry a semantic
version, starting at `v1.0.0` for the public launch (2026-12-24). Bump the
minor version for new features, the patch version for fixes only and the
major version for a change that breaks what readers or links rely on. Run the
workflow on `main` with **deploy** checked and **version** set, such as
`gh workflow run release.yml --ref main -f deploy=true -f version=v1.1.0`. An
invalid or existing version fails before the build and again before the
rollout. Once the VPS reports that commit as live, the `publish` job creates
the tag for exactly that commit, refusing a tag that points elsewhere, and
then a GitHub Release with notes generated from the merged pull requests. A
failed or skipped rollout publishes nothing. Images and `RELEASE` stay
addressed by commit SHA; the version only labels the deployed commit. If
publishing fails after a live rollout, rerun the failed `publish` job: it
resumes when the tag already points to the deployed commit and succeeds if
the Release was already published; a draft Release is left for you to
publish or delete (`.github/scripts/release-version.sh`).

**Rollback:** run the workflow on `main` with **deploy** checked and **release**
set to the full SHA of an earlier release; it redeploys those images without
building. A rollback takes no version. Migrations are forward-only and follow expand/contract
([ADR 0046](decisions/0046-safe-releases-for-open-tabs.md)), so the previous
release always works with the newer schema.

**Readers with the site open** see no error page during a release. Caddy holds
requests while Next.js restarts, and earlier releases' assets stay in
`/opt/acelera-news/static` for 14 days. A hidden tab moves to the new release
by itself and returns to the same reading position.

## 5. Domain

Production serves `https://aceleranews.com.br` since 2026-12-22 (#130). The
domain is registered at Registro.br, whose DNS zone holds:
- the `A` records for the bare domain and `www`;
- the Resend records under `news`;
- a `p=none` DMARC record.

For a domain, point `A` records for it and its `www` name at the VPS IP, then
set these lines in `.env` and run a release:

```sh
SITE_ADDRESS="noticias.example.com, www.noticias.example.com"
SITE_URL=https://noticias.example.com
```

Quote `SITE_ADDRESS`: its space would break the shell that loads `.env` for a
restore (section 6), and Compose strips the quotes. Caddy obtains and renews
both certificates automatically and sends the `www` name to the bare domain.
The site no longer answers by IP. Search engines may index the site only from
then on: `robots.txt` disallows everything while `SITE_URL` is an IP or plain
HTTP.

## 6. Backups and restore (#21, ADR 0068)

- Hostinger snapshots cover the whole machine.
- The `backup` service writes `backups/acelera-<UTC time>.dump` when it starts
  (every release) and then daily, retrying hourly after a failure or a dump
  that runs past 50 minutes. A separate loop in the same service deletes dumps
  older than 6 days and 23 hours every 10 minutes, so none is older than 7
  days while the service runs. Only `deploy` can read the files.

Check that the newest dump restores (monthly, after a PostgreSQL major upgrade
and after a release with a large migration). Production is not touched; the
script prints counts only, fails on invalid constraints or indexes, and
removes its throwaway database:

```sh
cd /opt/acelera-news
./restore-check.sh                       # or ./restore-check.sh backups/<file>.dump
```

Erasures made after a dump are recorded in the API log (ADR 0070), keyed by
`ERASURE_SECRET`. Set it once, on the VPS as `deploy`, without printing it,
and keep it stable (a restore needs the value that wrote the records):

```sh
cd /opt/acelera-news
printf 'ERASURE_SECRET=%s\n' "$(openssl rand -hex 32)" >> .env
docker compose up -d api
docker compose logs --since=2m api | grep ERASURE_SECRET || echo "no warning"
```

Restore a dump (stops the app, replaces the database). Do not load `.env`
into the shell first: an exported `NEWSLETTER_ENABLED` would override the file.

```sh
cd /opt/acelera-news
docker compose stop web api worker
# The dump brings back subscriptions and accounts erased after it was taken:
# send no email (API confirmations or worker editions) until they are redone.
sed -i 's/^NEWSLETTER_ENABLED=.*/NEWSLETTER_ENABLED=false/' .env
unset NEWSLETTER_ENABLED
docker compose config | grep NEWSLETTER_ENABLED   # every line must say false
dump=backups/acelera-YYYYMMDDTHHMMSSZ.dump
docker compose exec -T postgres sh -c 'pg_restore --exit-on-error \
  --single-transaction --clean --if-exists -U "$POSTGRES_USER" -d "$POSTGRES_DB"' \
  < "$dump"
```

If `pg_restore` fails, nothing changed and the app stays stopped: read the
error before retrying. After it succeeds, redo the erasures logged since the
dump, with the app still stopped, and start it only if that succeeds. Reading
the container journal needs root (`deploy` is not in `systemd-journal`):

```sh
sudo ./erasure-replay.sh "$dump" && docker compose up -d
```

The script reads the dump time from its file name, checks that the journal
reaches back to it and that journald dropped no Docker lines since, then runs
`erasure-replay` as a dry run and then for real, printing counts only. Any
failure exits non-zero and leaves the app stopped: tell Bryan before starting
it. Running it again is harmless. The site is then back with the newsletter
off. Decide with Bryan before turning it back on:

```sh
sed -i 's/^NEWSLETTER_ENABLED=.*/NEWSLETTER_ENABLED=true/' .env
unset NEWSLETTER_ENABLED
docker compose config | grep NEWSLETTER_ENABLED   # now true
docker compose up -d api worker
```

## 7. Account email (#234, ADR 0069)

Verification and password reset email use the Resend key that the newsletter
already uses, from an address on the verified `news` domain. On the VPS, as
`deploy`, append the two settings without printing the secret:

```sh
cd /opt/acelera-news
printf 'ACCOUNT_EMAIL_SECRET=%s\n' "$(openssl rand -hex 32)" >> .env
echo 'ACCOUNT_EMAIL_FROM="Acelera News <contas@news.aceleranews.com.br>"' >> .env
docker compose up -d api
docker compose logs --since=2m api | grep -i "account email" || echo "no warning"
```

Keep the secret stable. Changing it voids every code still waiting in the
outbox. This alone does not open registration: the account page also needs
`ACCOUNT_WEB_ORIGIN` on the web service, the launch step below.

### Opening accounts (#238)

Only with Bryan's approval for that launch. Check first that `ERASURE_SECRET`
(section 6) and the account email settings are in `.env` and that the API logs
no warning about them. Then set the exact public origin; the account menu,
the account page and the account section of the privacy policy appear with it:

```sh
cd /opt/acelera-news
echo 'ACCOUNT_WEB_ORIGIN=https://aceleranews.com.br' >> .env
echo 'ACCOUNT_DATA_RETAINED=1' >> .env
docker compose up -d web
```

`ACCOUNT_DATA_RETAINED=1` keeps the account section of the privacy policy, with
a note that sign-up is closed and how to ask for deletion, whenever the page is
off but accounts are still stored. Remove it only once no account remains.

Check in a browser: register with a real address, open the link, sign in, and
confirm that the `__Host-acelera-session` cookie is `Secure`, `HttpOnly` and
`SameSite=Lax`; then change the password and delete the test account (which
also signs you out). `curl -s -o /dev/null -w '%{http_code}\n' https://aceleranews.com.br/v1/accounts/session`
must print 404: Caddy sends every path to the web service, which has no `/v1`
routes (checked 2027-01-02). This is a smoke test only; the API stays private
because Compose publishes no port for it and Caddy is the only public entry
(ADR 0038). To close the page again, remove the `ACCOUNT_WEB_ORIGIN` line, keep
`ACCOUNT_DATA_RETAINED=1`, and run `docker compose up -d web`; existing
accounts stay in the database.

## Useful commands

```sh
cd /opt/acelera-news
docker compose ps
docker compose logs -f --tail=100 web api worker
docker compose exec postgres psql -U acelera acelera_news
docker compose run --rm --no-deps --entrypoint /usr/local/bin/pipeline-report api -hours 24
```

When something goes wrong, follow the [incident playbook](OPERATIONS.md).
