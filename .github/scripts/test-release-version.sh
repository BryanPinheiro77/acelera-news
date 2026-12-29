#!/bin/bash
# Checks release-version.sh with a stub gh that keeps tags and Releases in
# files (#206): version validation, and that publish never puts a Release on
# a tag of another commit, including a tag created for another commit
# between the check and the publish.
set -euo pipefail
script="$(cd "$(dirname "$0")" && pwd)/release-version.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/tags" "$work/annotated" "$work/releases"
cat > "$work/bin/gh" <<'STUB'
#!/bin/bash
set -eu
state=$STUB_STATE
case "$*" in
  "api repos/$GH_REPO/git/ref/tags/"*)
    name=${2#"repos/$GH_REPO/git/ref/tags/"}
    [ -f "$state/tags/$name" ] || { echo "HTTP 404" >&2; exit 1; }
    cat "$state/tags/$name" ;;
  "api repos/$GH_REPO/git/tags/"*)
    cat "$state/annotated/${2#"repos/$GH_REPO/git/tags/"}" ;;
  "api -X POST repos/$GH_REPO/git/refs "*)
    name=${6#ref=refs/tags/} sha=${8#sha=}
    # A tag for another commit appears just before this request.
    [ -z "${STUB_RACE:-}" ] || echo "commit $STUB_RACE" > "$state/tags/$name"
    [ ! -f "$state/tags/$name" ] || { echo "HTTP 422 Reference already exists" >&2; exit 1; }
    echo "commit $sha" > "$state/tags/$name" ;;
  "release view "*)
    [ -f "$state/releases/$3" ] || { echo "release not found" >&2; exit 1; }
    if grep -qx draft "$state/releases/$3"; then echo true; else echo false; fi ;;
  "release create "*)
    [ -f "$state/tags/$3" ] || exit 1
    [ ! -f "$state/releases/$3" ] || exit 1
    echo "$3" > "$state/releases/$3" ;;
  *) echo "unexpected gh $*" >&2; exit 3 ;;
esac
STUB
chmod +x "$work/bin/gh"
export PATH="$work/bin:$PATH" STUB_STATE="$work" GH_REPO=owner/repo GH_TOKEN=stub
a=$(printf '%040d' 0 | tr 0 a) b=$(printf '%040d' 0 | tr 0 b)

# pass|fail <label> <command...>: the command must succeed or fail.
pass() { local label=$1; shift; if "$@" >/dev/null 2>&1; then echo "ok $label"; else echo "FAIL $label" >&2; exit 1; fi; }
fail() { local label=$1; shift; if "$@" >/dev/null 2>&1; then echo "FAIL $label" >&2; exit 1; else echo "ok $label"; fi; }

pass "accepts v1.0.0" env VERSION=v1.0.0 "$script" check
for bad in v01.0.0 1.0.0 v1.0 v1.0.0-rc1 'v1.0.0;x' $'v1.0.0\njunk' $'junk\nv1.0.0' ''; do
  fail "rejects $(printf '%q' "$bad")" env VERSION="$bad" "$script" check
done
fail "rejects a version with a rollback" env VERSION=v1.0.0 REQUESTED="$a" "$script" check

pass "publishes tag and Release at the deployed commit" env VERSION=v1.0.0 SHA="$a" "$script" publish
[ "$(cat "$work/tags/v1.0.0")" = "commit $a" ] && [ -f "$work/releases/v1.0.0" ] || { echo "FAIL tag or Release missing" >&2; exit 1; }
fail "rejects an existing version" env VERSION=v1.0.0 "$script" check

fail "refuses a tag created for another commit before publish" env VERSION=v1.1.0 SHA="$a" STUB_RACE="$b" "$script" publish
[ ! -f "$work/releases/v1.1.0" ] || { echo "FAIL Release published on another commit's tag" >&2; exit 1; }

echo "commit $a" > "$work/tags/v1.2.0"
pass "resumes with an existing tag of the same commit" env VERSION=v1.2.0 SHA="$a" "$script" publish
echo "tag t1" > "$work/tags/v1.3.0"; echo "$b" > "$work/annotated/t1"
fail "refuses an annotated tag of another commit" env VERSION=v1.3.0 SHA="$a" "$script" publish
pass "resumes with an annotated tag of the same commit" env VERSION=v1.3.0 SHA="$b" "$script" publish
pass "resumes when the Release is already published" env VERSION=v1.0.0 SHA="$a" "$script" publish
echo "commit $a" > "$work/tags/v1.4.0"; echo draft > "$work/releases/v1.4.0"
fail "refuses to treat a draft Release as published" env VERSION=v1.4.0 SHA="$a" "$script" publish
