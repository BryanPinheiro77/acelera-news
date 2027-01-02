#!/bin/sh
# Rolls the stack in /opt/acelera-news out to one image release (a commit SHA).
# The release is recorded in .env only after the site answers, so a later
# manual `docker compose up` keeps the last good release (ADR 0038).
#
# Usage: rollout.sh <sha> [generation]. The generation is the commit's position
# on main; a release below the live one is skipped, so an older approved
# deploy cannot take the site back. A rollback passes none (ADR 0051).
#
# The Release workflow runs this script from incoming/<run>-<attempt>/ with the
# stack files of that attempt beside it; they are installed only under the
# lock, and only that directory is removed.
set -eu
release="${1:-}"
generation="${2:-}"
case "$release" in
  "" | *[!0-9a-f]*) echo "release must be a lowercase commit SHA" >&2; exit 2 ;;
esac
case "$generation" in
  *[!0-9]*) echo "generation must be a number" >&2; exit 2 ;;
esac
script_dir=$(cd "$(dirname "$0")" && pwd)
# ROLLOUT_DIR exists for deploy/test-rollout.sh.
cd "${ROLLOUT_DIR:-/opt/acelera-news}"
staged=""
case "$script_dir" in
  "$(pwd)/incoming/"*) staged="$script_dir" ;;
esac
# One rollout at a time, waiting for a running one.
exec 9>.rollout.lock
if ! flock -w 600 9; then
  echo "another rollout is still running" >&2
  exit 1
fi
if [ -n "$generation" ] && [ -f GENERATION ] && [ "$generation" -lt "$(cat GENERATION)" ]; then
  [ -z "$staged" ] || rm -rf "$staged"
  echo "release $release is older than the live release; skipped"
  exit 0
fi
if [ -n "$staged" ]; then
  cp "$staged/compose.yaml" "$staged/Caddyfile" "$staged/rollout.sh" .
  # Absent from a release staged before status.sh existed.
  [ ! -f "$staged/status.sh" ] || cp "$staged/status.sh" .
  [ ! -f "$staged/restore-check.sh" ] || cp "$staged/restore-check.sh" .
  [ ! -f "$staged/erasure-replay.sh" ] || cp "$staged/erasure-replay.sh" .
  # Host timer units (#205), kept for the one-time install in DEPLOY.md.
  if [ -f "$staged/acelera-metrics.timer" ]; then
    mkdir -p systemd
    cp "$staged/acelera-metrics.service" "$staged/acelera-metrics.timer" systemd/
  fi
  rm -rf "$staged"
fi
export RELEASE="$release"
docker compose pull --quiet
# Keep this release's hashed assets beside earlier ones so open tabs on an
# older release still load their chunks (ADR 0046). Names are content hashes,
# so releases never overwrite each other. Files older than 14 days go; Caddy
# falls back to the live server for anything missing.
mkdir -p static metrics
assets=$(docker create "ghcr.io/bryanpinheiro77/acelera-news-web:$release")
docker cp "$assets:/app/.next/static/." static/.tmp-assets
docker rm "$assets" >/dev/null
mkdir -p static/_next/static
cp -R static/.tmp-assets/. static/_next/static/
rm -rf static/.tmp-assets
find static/_next/static -type f -mtime +14 -delete
find static/_next/static -type d -empty -delete
docker compose up -d --remove-orphans --wait --wait-timeout 180 postgres caddy web api worker backup
docker compose ps
# Probe Next.js itself: Caddy may redirect to HTTPS once a domain is set.
probe="fetch('http://127.0.0.1:3000/').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"
attempt=0
until docker compose exec -T web node -e "$probe"; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 30 ]; then
    echo "web did not answer for release $release" >&2
    exit 1
  fi
  sleep 2
done
# Rewrite in place with cat so .env keeps its owner and 600 mode.
{ grep -v '^RELEASE=' .env; echo "RELEASE=$release"; } > .env.next
cat .env.next > .env
rm -f .env.next
echo "$release" > RELEASE
if [ -n "$generation" ]; then
  echo "$generation" > GENERATION
fi
echo "release $release is live"
