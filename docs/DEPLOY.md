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
usermod -aG docker deploy
install -d -o deploy -g deploy -m 750 /opt/acelera-news /opt/acelera-news/backups
ufw allow OpenSSH && ufw allow 80/tcp && ufw allow 443 && ufw --force enable
```

Turn on Hostinger's automatic snapshots/backups for the VPS in its panel.

## 2. Deploy key and GitHub settings (once)

On your computer:

```sh
ssh-keygen -t ed25519 -N "" -C acelera-deploy -f acelera-deploy
ssh-copy-id -i acelera-deploy.pub deploy@VPS_IP
ssh-keyscan -t ed25519 VPS_IP          # value for VPS_KNOWN_HOSTS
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
to `http://VPS_IP`. Every worker stage stays `false` until it is approved.

## 4. Release

GitHub → Actions → Release → **Run workflow** on `main` with **deploy**
checked. The job copies `compose.yaml` and `Caddyfile`, pulls the commit's
images, runs migrations, starts the stack and checks that the site answers. The
deployed commit is written to `/opt/acelera-news/RELEASE`.

**Rollback:** run the workflow from an earlier commit. Migrations are
forward-only, so each release must still work with the previous schema.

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
