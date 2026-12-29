#!/bin/sh
# One-screen health check of the production stack, run on the VPS:
#   ssh vps /opt/acelera-news/status.sh
# Read-only: it prints counts and resource use, never addresses, secrets or
# message content.
set -eu
cd "$(dirname "$0")"

# A failed query prints a fixed notice, never the database error, and the
# other sections still run.
sql() {
  docker compose exec -T postgres sh -c 'psql -X -q -A -t -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' 2>/dev/null ||
    echo "(section unavailable: query failed)"
}

echo "== Acelera News — $(date -u '+%Y-%m-%d %H:%M UTC')"
echo "release: $(grep -E '^RELEASE=' .env | cut -c9-15)   site: $(grep -E '^SITE_URL=' .env | cut -d= -f2-)"
echo
echo "== Host"
uptime | sed 's/^ *//'
free -m | awk 'NR==2 {printf "memory: %d MB used of %d MB (%d MB available)\n", $3, $2, $7}'
df -h / | awk 'NR==2 {printf "disk: %s used of %s (%s)\n", $3, $2, $5}'
echo
echo "== Containers"
docker stats --no-stream --format '{{.Name}}: cpu {{.CPUPerc}}, memory {{.MemUsage}}' | sed 's/acelera-news-//; s/-1:/:/'
# Every service with its state and health; never infer health from silence.
if services="$(docker compose ps -a --format '{{.Service}}: {{.State}} ({{.Status}})' 2>/dev/null)"; then
  if [ -n "$services" ]; then echo "$services"; else echo "no containers found"; fi
else
  echo "could not list containers"
fi
echo
echo "== Content (published / total)"
sql <<'SQL'
SELECT kind || ': ' || published || ' / ' || total FROM (
  SELECT coalesce(d.content_type, 'unclassified') AS kind,
    count(*) FILTER (WHERE a.publication_status = 'published') AS published, count(*) AS total
  FROM articles a LEFT JOIN article_discovery d ON d.article_id = a.id GROUP BY 1) t ORDER BY kind;
SELECT 'published today (UTC): ' || count(*) FROM publication_events
WHERE to_status = 'published' AND occurred_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';
SQL
echo
echo "== DeepSeek spend (estimated)"
sql <<'SQL'
SELECT 'today: US$ ' || to_char(coalesce((SELECT usd_nanos FROM provider_budget_days WHERE day = (now() AT TIME ZONE 'UTC')::date), 0) / 1e9, 'FM990.0000') || ' of 2.00';
SELECT 'month: US$ ' || to_char(coalesce((SELECT usd_nanos FROM provider_budget_months WHERE month = date_trunc('month', now() AT TIME ZONE 'UTC')::date), 0) / 1e9, 'FM990.0000') || ' of 30.00';
SQL
echo
echo "== Newsletter"
sql <<'SQL'
SELECT 'subscribers: ' || count(*) FILTER (WHERE state = 'active') || ' active, ' || count(*) FILTER (WHERE state = 'pending') || ' pending confirmation'
FROM newsletter_subscriptions;
SELECT 'last edition: ' || coalesce(max(cutoff)::text, 'none yet') FROM newsletter_editions;
SQL
echo
echo "== Worker (last pass of each stage)"
docker compose logs --no-log-prefix --since 24h worker 2>/dev/null | grep '"msg":"worker stage"' |
  sed -E 's/.*"time":"([^".]*)[^"]*".*"stage":"([^"]*)","outcome":"([^"]*)".*/\2 \3 \1/' |
  awk '{last[$1] = $2 " at " $3} END {for (s in last) print s ": " last[s]}' | sort
