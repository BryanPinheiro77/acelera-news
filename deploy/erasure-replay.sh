#!/bin/sh
# Redoes, after a dump restore, the erasures the API logged since the dump
# (#229, ADR 0070). Fails closed: it exits non-zero, and the caller keeps the
# app stopped, when the dump time cannot be read, the app is running, the
# journal does not reach back to the dump, journald reports dropped lines, the
# journal cannot be read, or erasure-replay fails its dry run or its apply.
# It never starts the app. Prints counts only.
#
#   sudo ./erasure-replay.sh backups/acelera-YYYYMMDDTHHMMSSZ.dump
#
# Run as root (the container journal is not readable by deploy) from
# /opt/acelera-news, right after pg_restore, with web, api and worker stopped.
set -eu
cd "$(dirname "$0")"
# Tests substitute stubs for both.
journal=${ERASURE_JOURNALCTL:-journalctl}
compose=${ERASURE_COMPOSE:-docker compose}
fail() { echo "erasure-replay: $*; keep the app stopped and tell Bryan" >&2; exit 1; }

dump=${1:-}
[ -n "$dump" ] || fail "usage: $0 backups/acelera-YYYYMMDDTHHMMSSZ.dump"
# The file name is set just before pg_dump starts, so it is no later than the
# snapshot: every erasure after the snapshot is logged after this time.
since=$(basename "$dump" | sed -nE 's/^acelera-([0-9]{4})([0-9]{2})([0-9]{2})T([0-9]{2})([0-9]{2})([0-9]{2})Z\.dump$/\1-\2-\3 \4:\5:\6 UTC/p')
[ -n "$since" ] || fail "cannot read the dump time from $dump"

running=$($compose ps --status running --services) || fail "cannot list running services"
for service in web api worker; do
  if printf '%s\n' "$running" | grep -qx "$service"; then fail "$service is running"; fi
done

# Coverage: the journal (shared by the whole machine) must hold an entry from
# before the dump, and journald must not have dropped Docker's lines since.
# This shows the window is covered; it cannot prove that no line was lost.
older=$($journal --until "$since" -n 1 -q --no-pager -o short-unix) || fail "cannot read the journal"
[ -n "$older" ] || fail "the journal does not reach back to $since"
dropped=$($journal --since "$since" -q --no-pager -o cat -u systemd-journald.service) || fail "cannot read journald's own log"
if printf '%s\n' "$dropped" | grep -i 'suppressed' | grep -qi 'docker'; then
  fail "journald suppressed Docker log lines since $since"
fi

log=$(mktemp)
trap 'rm -f "$log"' EXIT
chmod 600 "$log"
$journal -t acelera-news-api-1 --since "$since" -q --no-pager -o cat > "$log" || fail "cannot read the API journal"

replay() {
  $compose run --rm -T --no-deps "$@" --entrypoint /usr/local/bin/erasure-replay api < "$log"
}
echo "Erasures logged since $since:"
replay || fail "the dry run failed"
replay -e ERASURE_REPLAY_APPLY=1 || fail "the replay failed; it is safe to run again"
echo "Erasures redone. The app can start (newsletter still off)."
