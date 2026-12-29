#!/bin/bash
# Versions label a deployed commit (#206).
#   check:   VERSION is vMAJOR.MINOR.PATCH, not combined with a rollback
#            (REQUESTED) and not an existing tag.
#   publish: tag SHA as VERSION and create its GitHub Release. The tag is
#            created atomically for SHA; if it already exists it must resolve
#            to SHA, so a Release never lands on another commit.
# Needs gh with GH_TOKEN and GH_REPO.
set -euo pipefail

valid() {
  # [[ =~ ]] matches the whole value, newlines included, unlike grep's
  # per-line anchors.
  [[ $VERSION =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]
}

tag_commit() {
  # The commit the tag resolves to, annotated or lightweight; empty if absent.
  # A lookup failure also reads as absent: publish still refuses a conflict.
  local ref
  ref=$(gh api "repos/$GH_REPO/git/ref/tags/$VERSION" --jq '.object.type + " " + .object.sha' 2>/dev/null) || return 0
  case "$ref" in
    "commit "*) echo "${ref#commit }" ;;
    "tag "*) gh api "repos/$GH_REPO/git/tags/${ref#tag }" --jq .object.sha 2>/dev/null || true ;;
  esac
}

case "${1:-}" in
  check)
    if [ -n "${REQUESTED:-}" ]; then
      echo "version cannot be combined with a rollback release" >&2
      exit 1
    fi
    if ! valid; then
      echo "version must look like v1.2.3" >&2
      exit 1
    fi
    if [ -n "$(tag_commit)" ]; then
      echo "version $VERSION already exists" >&2
      exit 1
    fi
    ;;
  publish)
    valid || { echo "version must look like v1.2.3" >&2; exit 1; }
    if ! gh api -X POST "repos/$GH_REPO/git/refs" -f "ref=refs/tags/$VERSION" -f "sha=$SHA" >/dev/null; then
      tagged=$(tag_commit)
      if [ "$tagged" != "$SHA" ]; then
        echo "tag $VERSION points to ${tagged:-nothing}, not the deployed $SHA" >&2
        exit 1
      fi
      echo "::notice::tag $VERSION already points to $SHA; publishing its Release"
    fi
    # A rerun after a create whose answer was lost finds the Release
    # published; a draft still needs attention.
    case "$(gh release view "$VERSION" --json isDraft --jq .isDraft 2>/dev/null || true)" in
      false) echo "::notice::release $VERSION is already published"; exit 0 ;;
      true) echo "release $VERSION exists as a draft; publish or delete it" >&2; exit 1 ;;
    esac
    gh release create "$VERSION" --verify-tag --title "$VERSION" --generate-notes
    ;;
  *)
    echo "usage: release-version.sh check|publish" >&2
    exit 2
    ;;
esac
