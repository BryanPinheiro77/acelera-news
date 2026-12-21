#!/bin/sh
# Checks rollout.sh ordering with a stub docker: the lock serializes rollouts,
# a release older than the live one is skipped, a rollback is allowed and
# staged stack files are installed (ADR 0051). Needs flock (Linux).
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
a=$(sha a) b=$(sha b) c=$(sha c) d=$(sha d)
stage() {
  mkdir -p "incoming/$1"
  echo "$1" > "incoming/$1/compose.yaml"
  echo "$1" > "incoming/$1/Caddyfile"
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

stage "$c"; sh "incoming/$c/rollout.sh" "$c" 7 >/dev/null
expect "$c" 7 "$c" "deploys and installs staged files"
[ -z "$(ls incoming)" ] || { echo "FAIL staged files left" >&2; exit 1; }

stage "$a"; sh "incoming/$a/rollout.sh" "$a" 5 >/dev/null
expect "$c" 7 "$c" "skips a release older than the live one"

sh "$script" "$a" >/dev/null
expect "$a" 7 "$c" "rollback without a generation"

stage "$d"; stage "$b"
STUB_SLOW=2 sh "incoming/$d/rollout.sh" "$d" 9 >/dev/null &
sleep 1
sh "incoming/$b/rollout.sh" "$b" 8 >/dev/null
wait
expect "$d" 9 "$d" "an older rollout waiting on a newer one is skipped"

stage "$b"; stage "$c"
STUB_SLOW=2 sh "incoming/$b/rollout.sh" "$b" 10 >/dev/null &
sleep 1
sh "incoming/$c/rollout.sh" "$c" 11 >/dev/null
wait
expect "$c" 11 "$c" "a newer rollout waits and then replaces an older one"

if sh "$script" "$c" x1 2>/dev/null; then
  echo "FAIL accepted a non-numeric generation" >&2
  exit 1
fi
echo "ok rejects a non-numeric generation"
