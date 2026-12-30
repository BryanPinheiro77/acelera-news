#!/bin/sh
# Runs restore-check.sh against synthetic dumps with real Docker: a healthy
# dump passes; a NOT VALID constraint, a corrupt dump and a failing migrate
# each fail. Every run must leave no container, network or volume behind.
# migrate is a stub image, so no release image is pulled.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
work=$(mktemp -d)
src=acelera-restore-test-src-$$
stub=acelera-restore-test-migrate:$$
cleanup() {
  docker rm -f -v "$src" >/dev/null 2>&1 || true
  docker image rm -f "$stub" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

mkdir -p "$work/backups"
cp "$here/restore-check.sh" "$work/"
echo synthetic > "$work/RELEASE"

# The stub migrate only reads the restored registry through the check network.
docker build -q -t "$stub" - >/dev/null <<'DOCKERFILE'
FROM postgres:18-alpine
RUN printf '#!/bin/sh\nexec psql -q "$DATABASE_URL" -c "SELECT count(*) FROM schema_migrations"\n' > /usr/local/bin/migrate && chmod +x /usr/local/bin/migrate
DOCKERFILE

docker run -d --name "$src" --network none -e POSTGRES_HOST_AUTH_METHOD=trust postgres:18-alpine >/dev/null
until docker exec "$src" pg_isready -q -h 127.0.0.1 -U postgres; do sleep 1; done
sql() { docker exec -i "$src" psql -q -X -v ON_ERROR_STOP=1 -U postgres -d postgres; }
dump() { docker exec "$src" pg_dump -U postgres -d postgres --format=custom > "$work/backups/$1"; }
sql <<'SQL'
CREATE TABLE schema_migrations (name text PRIMARY KEY, checksum bytea NOT NULL);
INSERT INTO schema_migrations VALUES ('migrations/001_synthetic.sql', '\x00');
CREATE TABLE synthetic_items (id int PRIMARY KEY, n int CHECK (n >= 0));
INSERT INTO synthetic_items VALUES (1, 1), (2, 2);
SQL
dump healthy.dump
sql <<'SQL'
INSERT INTO synthetic_items VALUES (3, 0);
ALTER TABLE synthetic_items ADD CONSTRAINT synthetic_positive CHECK (n > 0) NOT VALID;
SQL
dump invalid.dump
size=$(wc -c < "$work/backups/healthy.dump")
head -c $((size / 2)) "$work/backups/healthy.dump" > "$work/backups/corrupt.dump"

leftovers() {
  docker ps -aq --filter name=acelera-restore-check- | wc -l | tr -d ' '
  docker network ls -q --filter name=acelera-restore-check- | wc -l | tr -d ' '
}
volumes_before=$(docker volume ls -q | wc -l | tr -d ' ')
run() { # run <name> <dump> <expected exit: 0, or 1 for any failure> [expected output]
  set +e
  out=$(RESTORE_CHECK_IMAGE="$stub" sh "$work/restore-check.sh" "$work/backups/$2" 2>&1)
  code=$?
  set -e
  if [ "$3" = 0 ] && [ "$code" != 0 ]; then echo "FAIL $1: exit $code"; echo "$out"; exit 1; fi
  if [ "$3" != 0 ] && [ "$code" = 0 ]; then echo "FAIL $1: passed"; echo "$out"; exit 1; fi
  if [ "$3" != 0 ] && echo "$out" | grep -q "restore check passed"; then echo "FAIL $1: printed pass"; exit 1; fi
  if [ "$(leftovers | tr '\n' ' ')" != "0 0 " ] || [ "$(docker volume ls -q | wc -l | tr -d ' ')" != "$volumes_before" ]; then
    echo "FAIL $1: left containers, networks or volumes behind"; exit 1
  fi
  if [ -n "${4:-}" ] && ! echo "$out" | grep -q "$4"; then echo "FAIL $1: expected \"$4\""; echo "$out"; exit 1; fi
  echo "ok $1"
}
run healthy healthy.dump 0
out_healthy=$out
echo "$out_healthy" | grep -qx "synthetic_items: 2" || { echo "FAIL healthy: row counts missing"; exit 1; }
run invalid-constraint invalid.dump 1 "restore check failed: invalid constraints"
run corrupt-dump corrupt.dump 1 "pg_restore: error"
# A failing migrate: replace the stub with one that exits 1.
docker build -q -t "$stub" - >/dev/null <<'DOCKERFILE'
FROM postgres:18-alpine
RUN printf '#!/bin/sh\nexit 1\n' > /usr/local/bin/migrate && chmod +x /usr/local/bin/migrate
DOCKERFILE
run failing-migrate healthy.dump 1 "restore: "
