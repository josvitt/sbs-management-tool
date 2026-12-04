#!/usr/bin/env bash
# The version a merge to main is released as, for .github/workflows/release.yml.
#
#   bash scripts/release-version.sh <owner/repo>     print the tag, e.g. v2.33.0
#   bash scripts/release-version.sh --apply <tag>    make HEAD say that version
#
# The tag is package.json's version when no release has it yet. A merge that
# did not bump it (a Dependabot update, say) is released as the next patch
# number after the newest release tag; --apply then commits package.json and
# package-lock.json set to that number (the in-app updater refuses a download
# whose package.json disagrees with the release). With the version already
# right, --apply changes nothing. Both release jobs run --apply on the same
# commit, so they arrive at the same files (the same git tree).
# Needs jq, and gh with GH_TOKEN for the first form.
set -euo pipefail

if [ "${1:-}" = "--apply" ]; then
  tag="${2:?usage: release-version.sh --apply <tag>}"
  new="${tag#v}"
  [ "$(jq -r .version package.json)" = "$new" ] && exit 0
  jq --arg v "$new" '.version = $v' package.json > package.json.tmp
  mv package.json.tmp package.json
  jq --arg v "$new" '.version = $v | .packages[""].version = $v' package-lock.json > package-lock.json.tmp
  mv package-lock.json.tmp package-lock.json
  git commit -q -m "Release $tag" package.json package-lock.json
  echo "::notice::package.json said another version; releasing as $tag" >&2
  exit 0
fi

repo="${1:?usage: release-version.sh <owner/repo>}"
tag="v$(jq -r .version package.json)"
if gh release view "$tag" --repo "$repo" >/dev/null 2>&1; then
  latest=$(gh release list --repo "$repo" --limit 100 --json tagName --jq '.[].tagName' \
    | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1)
  IFS=. read -r major minor patch <<< "${latest#v}"
  tag="v$major.$minor.$((patch + 1))"
fi
echo "$tag"
