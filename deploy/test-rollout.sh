#!/bin/sh
# Checks rollout.sh ordering with a stub docker: the lock serializes rollouts,
# a release older than the live one is skipped, a rollback is allowed and
# each attempt installs its own staged stack files, even for the same SHA
# (ADR 0051). Needs flock (Linux).
set -eu
script="$(cd "$(dirname "$0")" && pwd)/rollout.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/stack"
cat > "$work/bin/docker" <<'STUB'
#!/bin/sh
case "$1 ${2:-}" in
  "create "*) echo stub ;;
  "cp "*) mkdir -p "$3" ;;
  "compose up") sleep "${STUB_SLOW:-0}" ;;
esac
STUB
chmod +x "$work/bin/docker"
PATH="$work/bin:$PATH"
export PATH
export ROLLOUT_DIR="$work/stack"
cd "$ROLLOUT_DIR"
printf 'RELEASE=\nSITE_URL=http://stub\n' > .env

sha() { printf "%040d" 0 | tr 0 "$1"; }
a=$(sha a) b=$(sha b) c=$(sha c) d=$(sha d) e=$(sha e)
# stage <attempt> <marker>: what the workflow uploads for one run attempt.
stage() {
  mkdir -p "incoming/$1"
  echo "$2" > "incoming/$1/compose.yaml"
  echo "$2" > "incoming/$1/Caddyfile"
  cp "$script" "incoming/$1/rollout.sh"
}
expect() {
  live=$(cat RELEASE)
  if [ "$live" != "$1" ] || [ "$(cat GENERATION)" != "$2" ] || [ "$(cat compose.yaml)" != "$3" ] ||
    ! grep -qx "RELEASE=$1" .env; then
    echo "FAIL $4: live $live generation $(cat GENERATION)" >&2
    exit 1
  fi
  echo "ok $4"
}

stage 1-1 "$c"; echo unit > incoming/1-1/acelera-metrics.service; echo unit > incoming/1-1/acelera-metrics.timer
sh incoming/1-1/rollout.sh "$c" 7 >/dev/null
expect "$c" 7 "$c" "deploys and installs staged files"
[ -d metrics ] && [ -f systemd/acelera-metrics.service ] && [ -f systemd/acelera-metrics.timer ] ||
  { echo "FAIL metrics directory or timer units missing" >&2; exit 1; }
[ -z "$(ls incoming)" ] || { echo "FAIL staged files left" >&2; exit 1; }

stage 2-1 "$a"; sh incoming/2-1/rollout.sh "$a" 5 >/dev/null
expect "$c" 7 "$c" "skips a release older than the live one"

sh "$script" "$a" >/dev/null
expect "$a" 7 "$c" "rollback without a generation"

stage 3-1 "$d"; stage 4-1 "$b"
STUB_SLOW=2 sh incoming/3-1/rollout.sh "$d" 9 >/dev/null &
sleep 1
sh incoming/4-1/rollout.sh "$b" 8 >/dev/null
wait
expect "$d" 9 "$d" "an older rollout waiting on a newer one is skipped"

stage 5-1 "$b"; stage 6-1 "$c"
STUB_SLOW=2 sh incoming/5-1/rollout.sh "$b" 10 >/dev/null &
sleep 1
sh incoming/6-1/rollout.sh "$c" 11 >/dev/null
wait
expect "$c" 11 "$c" "a newer rollout waits and then replaces an older one"

# Two attempts of one SHA (a rerun) upload while a rollout holds the lock;
# each must keep and install its own files.
stage 7-1 "$d"
STUB_SLOW=2 sh incoming/7-1/rollout.sh "$d" 11 >/dev/null &
sleep 1
stage 8-1 first; stage 8-2 second
sh incoming/8-1/rollout.sh "$e" 12 >/dev/null & first=$!
sleep 0.2
sh incoming/8-2/rollout.sh "$e" 12 >/dev/null & second=$!
wait "$first" || { echo "FAIL first attempt of one SHA" >&2; exit 1; }
wait "$second" || { echo "FAIL second attempt of one SHA" >&2; exit 1; }
wait
case "$(cat compose.yaml)" in
  first | second) expect "$e" 12 "$(cat compose.yaml)" "two attempts of one SHA keep their own files" ;;
  *) echo "FAIL installed foreign stack files: $(cat compose.yaml)" >&2; exit 1 ;;
esac
[ -z "$(ls incoming)" ] || { echo "FAIL staged files left: $(ls incoming)" >&2; exit 1; }

if sh "$script" "$c" x1 2>/dev/null; then
  echo "FAIL accepted a non-numeric generation" >&2
  exit 1
fi
echo "ok rejects a non-numeric generation"
