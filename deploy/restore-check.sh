#!/bin/sh
# Restore drill (#21, ADR 0068). Restores a dump into a throwaway PostgreSQL
# that shares no network or volume with production, lets the live release's
# migrate command verify every applied migration checksum, prints counts only
# (never row contents) and removes everything it created.
#
#   deploy/restore-check.sh                        # newest dump in backups/
#   deploy/restore-check.sh backups/acelera-X.dump # a specific dump
#
# Run as deploy from /opt/acelera-news. The production database is not read.
set -eu
cd "$(dirname "$0")"

dump=${1:-$(ls -1 backups/acelera-*.dump 2>/dev/null | tail -n 1)}
[ -n "$dump" ] && [ -r "$dump" ] || { echo "no readable dump found" >&2; exit 1; }
release=$(cat RELEASE)
[ -n "$release" ] || { echo "RELEASE is empty" >&2; exit 1; }
# Tests substitute a stub; production uses the live release's image.
image=${RESTORE_CHECK_IMAGE:-ghcr.io/bryanpinheiro77/acelera-news-api:$release}

name=acelera-restore-check-$$
cleanup() {
  docker rm -f -v "$name" >/dev/null 2>&1 || true
  docker network rm "$name" >/dev/null 2>&1 || true
}
trap cleanup EXIT
trap 'exit 130' INT TERM

# --internal: no route out, and production containers are not on it.
docker network create --internal "$name" >/dev/null
docker run -d --name "$name" --network "$name" --log-driver=none \
  --memory 768m -v /var/lib/postgresql \
  -e POSTGRES_USER=check -e POSTGRES_DB=restore \
  -e POSTGRES_HOST_AUTH_METHOD=trust \
  postgres:18-alpine -c shared_buffers=64MB >/dev/null

# TCP, not the socket: the image's temporary init server answers on the socket.
attempt=0
until docker exec "$name" pg_isready -q -h 127.0.0.1 -U check -d restore; do
  attempt=$((attempt + 1))
  [ "$attempt" -lt 60 ] || { echo "throwaway PostgreSQL did not start" >&2; exit 1; }
  sleep 1
done

psql() { docker exec -i "$name" psql -q -X -v ON_ERROR_STOP=1 -U check -d restore -tA "$@"; }

echo "dump: $dump ($(du -h "$dump" | cut -f1))"
start=$(date +%s)
# One transaction: any failed object or constraint aborts the whole restore.
docker exec -i "$name" pg_restore --exit-on-error --single-transaction \
  --no-owner --no-privileges -U check -d restore < "$dump"
echo "restore: $(($(date +%s) - start))s"

before=$(psql -c 'SELECT count(*) FROM schema_migrations')
# The release's own runner rejects a modified applied migration and applies
# any that are newer than the dump, as a real restore followed by a deploy would.
docker run --rm --network "$name" --log-driver=none \
  -e DATABASE_URL="postgres://check@$name:5432/restore?sslmode=disable" \
  --entrypoint /usr/local/bin/migrate "$image" >/dev/null
after=$(psql -c 'SELECT count(*) FROM schema_migrations')
echo "migrations: $before in dump, $after after migrate ($release)"

invalid=$(psql <<'SQL'
SELECT (SELECT count(*) FROM pg_constraint
          WHERE connamespace = 'public'::regnamespace AND NOT convalidated)
     + (SELECT count(*) FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
          WHERE c.relnamespace = 'public'::regnamespace AND NOT i.indisvalid);
SQL
)
echo "invalid constraints and indexes: $invalid"
# Migrations create none; a NOT VALID constraint or a failed index build means the
# copy is not the database it claims to be.
[ "$invalid" = 0 ] || { echo "restore check failed: invalid constraints or indexes" >&2; exit 1; }
echo "tables: $(psql -c "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'")"

# Row counts only. The query text is built inside PostgreSQL from table names.
psql <<'SQL'
SELECT format('SELECT %L || '': '' || count(*) FROM public.%I;', tablename, tablename)
  FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename
\gexec
SQL
echo "restore check passed"
