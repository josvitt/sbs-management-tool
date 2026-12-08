#!/usr/bin/env bash
# The version a merge to main is released as, for .github/workflows/release.yml.
#
#   bash scripts/release-version.sh <owner/repo>     print the tag, e.g. v2.33.0
#   bash scripts/release-version.sh --apply <tag>    make HEAD say that version
#
# The tag is VERSION's number when no release has it yet. A merge that did
# not bump it (a Dependabot update, say) is released as the next patch
# number after the newest release tag; --apply then commits VERSION set to
# that number (the bundle's package.json is made from it, and the in-app
# updater refuses a download whose package.json disagrees with the release).
# With the version already right, --apply changes nothing. Both release jobs
# run --apply on the same commit, so they arrive at the same files (the same
# git tree).
# Needs gh with GH_TOKEN for the first form.
set -euo pipefail

if [ "${1:-}" = "--apply" ]; then
  tag="${2:?usage: release-version.sh --apply <tag>}"
  new="${tag#v}"
  [ "$(tr -d '[:space:]' < VERSION)" = "$new" ] && exit 0
  echo "$new" > VERSION
  git commit -q -m "Release $tag" VERSION
  echo "::notice::VERSION said another version; releasing as $tag" >&2
  exit 0
fi

repo="${1:?usage: release-version.sh <owner/repo>}"
tag="v$(tr -d '[:space:]' < VERSION)"
if gh release view "$tag" --repo "$repo" >/dev/null 2>&1; then
  latest=$(gh release list --repo "$repo" --limit 100 --json tagName --jq '.[].tagName' \
    | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1)
  IFS=. read -r major minor patch <<< "${latest#v}"
  tag="v$major.$minor.$((patch + 1))"
fi
echo "$tag"
