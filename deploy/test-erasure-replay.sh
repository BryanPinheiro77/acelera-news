#!/bin/sh
# Runs erasure-replay.sh against stub journalctl and docker compose commands:
# every way the journal or the replay can fail must exit non-zero before the
# apply (#229 review), and a covered journal runs a dry run and then the apply
# with the API journal on stdin.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp "$here/erasure-replay.sh" "$work/"

cat > "$work/journalctl" <<'STUB'
#!/bin/sh
dir=$(dirname "$0")
case " $* " in
  *" --until "*) cat "$dir/older" ;;
  *" -u systemd-journald.service "*) cat "$dir/journald" ;;
  *" -t acelera-news-api-1 "*) [ ! -e "$dir/api-fails" ] && cat "$dir/api" ;;
  *) exit 2 ;;
esac
STUB
cat > "$work/compose" <<'STUB'
#!/bin/sh
dir=$(dirname "$0")
case "$1" in
  ps) cat "$dir/running" ;;
  run) { echo "run $*"; cat; } >> "$dir/runs"; [ ! -e "$dir/run-fails" ] ;;
  *) exit 2 ;;
esac
STUB
chmod +x "$work/journalctl" "$work/compose"
export ERASURE_JOURNALCTL="$work/journalctl" ERASURE_COMPOSE="$work/compose"

dump=backups/acelera-20270102T030000Z.dump
reset() {
  rm -f "$work/runs" "$work/api-fails" "$work/run-fails"
  printf 'postgres\nbackup\ncaddy\n' > "$work/running"
  echo '1798800000.000000 host systemd[1]: Started something.' > "$work/older"
  : > "$work/journald"
  echo '2027/01/02 04:00:00 INFO erasure recorded kind=account key=synthetic id=1 generation=0' > "$work/api"
}
expect_failure() {
  name=$1; shift
  if "$work/erasure-replay.sh" "$@" >/dev/null 2>&1; then
    echo "FAIL: $name succeeded" >&2; exit 1
  fi
  if grep -q ERASURE_REPLAY_APPLY "$work/runs" 2>/dev/null; then
    echo "FAIL: $name reached the apply" >&2; exit 1
  fi
  echo "ok: $name fails closed"
}

reset; expect_failure "missing dump argument"
reset; expect_failure "unreadable dump name" backups/latest.dump
reset; echo api >> "$work/running"; expect_failure "running API" "$dump"
reset; : > "$work/older"; expect_failure "journal newer than the dump" "$dump"
reset; echo 'Suppressed 812 messages from docker.service' > "$work/journald"; expect_failure "dropped Docker lines" "$dump"
reset; touch "$work/api-fails"; expect_failure "unreadable API journal" "$dump"
reset; touch "$work/run-fails"; expect_failure "failed dry run" "$dump"
if [ "$(grep -c '^run ' "$work/runs")" != 1 ]; then echo "FAIL: the dry run failure did not stop the replay" >&2; exit 1; fi

reset
"$work/erasure-replay.sh" "$dump" >/dev/null
runs=$(grep -c '^run ' "$work/runs")
if [ "$runs" != 2 ] || ! sed -n 3p "$work/runs" | grep -q 'ERASURE_REPLAY_APPLY=1' \
  || [ "$(grep -c 'erasure recorded' "$work/runs")" != 2 ] || sed -n 1p "$work/runs" | grep -q APPLY; then
  echo "FAIL: a covered journal did not run a dry run and then the apply with the log" >&2
  cat "$work/runs" >&2
  exit 1
fi
echo "ok: covered journal runs the dry run, then the apply"
