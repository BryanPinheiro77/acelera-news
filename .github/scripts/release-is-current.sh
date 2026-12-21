#!/bin/sh
# Writes current=true to $GITHUB_OUTPUT when the checked-out release ($SHA)
# has the same release paths as main, so deploying it cannot take the site
# back to an older application (ADR 0051).
set -eu
git fetch --no-tags --depth=1 origin main
# shellcheck disable=SC2086 # RELEASE_PATHS is a list of paths
if git diff --quiet HEAD FETCH_HEAD -- $RELEASE_PATHS; then
  echo "current=true" >> "$GITHUB_OUTPUT"
else
  echo "current=false" >> "$GITHUB_OUTPUT"
  echo "::notice::Release $SHA was superseded by a later change on main; approve the newest request instead."
fi
