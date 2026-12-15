# Deploying to the VPS

Decision and trade-offs: [ADR 0038](decisions/0038-single-vps-hosting.md).
Stack files live in [`deploy/`](../deploy); images are built by the
[Release workflow](../.github/workflows/release.yml).

## 1. Prepare the VPS (once)

On a fresh Hostinger KVM VPS with Ubuntu 24.04, as root:

```sh
apt-get update && apt-get -y upgrade
curl -fsSL https://get.docker.com | sh
adduser --disabled-password --gecos "" deploy
usermod -aG docker deploy   # docker access is root-equivalent; keep this key safe
install -d -o deploy -g deploy -m 750 /opt/acelera-news /opt/acelera-news/backups
install -d -o deploy -g deploy -m 700 /home/deploy/.ssh
ufw allow OpenSSH && ufw allow 80/tcp && ufw allow 443 && ufw --force enable
```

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

In GitHub → Settings → Environments, create `production` (optionally require
your approval) with these secrets:

| Secret | Value |
|---|---|
| `VPS_HOST` | VPS IP address |
| `VPS_USER` | `deploy` |
| `VPS_SSH_KEY` | contents of the private key `acelera-deploy` |
| `VPS_KNOWN_HOSTS` | output of `ssh-keyscan` |

After the first Release run, open the two packages
(`acelera-news-api`, `acelera-news-web`) under your GitHub profile → Packages
and set their visibility to **public**, so the VPS can pull without a token.

## 3. Server configuration (once)

As `deploy` on the VPS, create `/opt/acelera-news/.env` from
[`deploy/.env.example`](../deploy/.env.example) and `chmod 600` it. Use a long
random database password (`openssl rand -hex 24`) in both `POSTGRES_PASSWORD`
and `DATABASE_URL`. Without a domain keep `SITE_ADDRESS=:80` and set `SITE_URL`
to `http://VPS_IP`. Set `BACKUP_UID` to `id -u deploy`. Leave `RELEASE`
empty: the first release fills it. Every worker stage stays `false` until it
is approved.

To turn on verification ([ADR 0043](decisions/0043-production-verification.md)),
compare DeepSeek's official price page with the rates in
`apps/api/internal/providerbudget/pricing.go`. Then set:

- `DEEPSEEK_API_KEY`;
- `DEEPSEEK_PRICES_REVIEWED_AT` to the time of that review (for example
  `2026-12-15T18:00:00Z`);
- `WORKER_VERIFICATION_ENABLED=true`.

Then run `docker compose up -d worker`. Verified stories are published
automatically. Spending stops at USD 0.25 per round, USD 2 per day and USD 30
per month. After 30 days the review expires and verification stops by itself,
while collection keeps running. To resume, review the prices again, update
`DEEPSEEK_PRICES_REVIEWED_AT` and restart the worker.

To also translate published stories into the reader's language
([ADR 0044](decisions/0044-translation-display-and-activation.md)), set
`WORKER_TRANSLATION_ENABLED=true`. It uses the same key and price review, and
shares the same spending limits.

To take a published article down:

```sh
docker compose run --rm --entrypoint /usr/local/bin/withdraw worker \
  -article 123 -version 1 -reason correction_pending -operation manual-20261215-1
```

The reasons are `source_withdrawn`, `correction_pending` and
`source_not_admitted`. The reader's article URL shows the article ID, and the
database shows the content version.

## 4. Release

GitHub → Actions → Release → **Run workflow** on `main` with **deploy**
checked. The job builds the commit's images, copies `compose.yaml`, `Caddyfile`
and `rollout.sh`, and runs `rollout.sh <sha>` on the VPS: pull, migrations,
start, then a check that Next.js answers. Only then is the SHA written to
`RELEASE` in `.env` (and to `/opt/acelera-news/RELEASE`), so a later manual
`docker compose up -d` keeps the last good release.

**Rollback:** run the workflow on `main` with **deploy** checked and **release**
set to the full SHA of an earlier release; it redeploys those images without
building. Migrations are forward-only, so each release must still work with the
previous schema.

## 5. Domain (later)

Point an `A` record at the VPS IP, then set `SITE_ADDRESS=noticias.example.com`
and `SITE_URL=https://noticias.example.com` in `.env` and run a release. Caddy
obtains and renews the certificate automatically.

## 6. Backups and restore (#21)

- Hostinger snapshots cover the whole machine.
- The `backup` service writes `backups/acelera-<UTC time>.dump` daily and keeps
  seven days.

Restore a dump (stops the app, replaces the database):

```sh
cd /opt/acelera-news
set -a; . ./.env; set +a
docker compose stop web api worker
docker compose exec -T postgres pg_restore --clean --if-exists \
  -U "$POSTGRES_USER" -d "$POSTGRES_DB" < backups/acelera-YYYYMMDDTHHMMSSZ.dump
docker compose up -d
```

Test a restore once before real data matters, and after major upgrades.

## Useful commands

```sh
cd /opt/acelera-news
docker compose ps
docker compose logs -f --tail=100 web api worker
docker compose exec postgres psql -U acelera acelera_news
```
