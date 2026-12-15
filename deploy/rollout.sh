#!/bin/sh
# Rolls the stack in /opt/acelera-news out to one image release (a commit SHA).
# The release is recorded in .env only after the site answers, so a later
# manual `docker compose up` keeps the last good release (ADR 0038).
set -eu
release="${1:-}"
case "$release" in
  "" | *[!0-9a-f]*) echo "release must be a lowercase commit SHA" >&2; exit 2 ;;
esac
cd /opt/acelera-news
export RELEASE="$release"
docker compose pull --quiet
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
echo "release $release is live"
