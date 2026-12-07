#!/usr/bin/env bash
# Builds the release bundle: the app at the current commit with its
# production dependencies already installed, so an update on the PC only
# downloads, checks and swaps it (updater.js) and never runs npm there.
#
#   bash scripts/build-bundle.sh <out-dir>      (npm run bundle -> dist/)
#
# Writes into <out-dir>:
#   sbs-management-tool-v<version>.tar.gz          what the updater installs
#   sbs-management-tool-v<version>.tar.gz.sha256   its SHA-256 ("<hex>  <name>")
#   sbs-management-tool.exe, -linux-amd64, -linux-arm64
#                                                  the single program, for a
#                                                  first install by hand
#
# Since 2.79.0 there is no .zip of the folder: a first install is the single
# program, and the bundle is only what installed copies update from.
#
# The files are `git archive` of the paths the PC needs at HEAD (ship below)
# plus node_modules
# from `npm ci --omit=dev --ignore-scripts`: since 2.68.0 only node-windows
# (the Windows service wrapper, an optional dependency) and what it needs.
# Install scripts are skipped on purpose: the bundle is built on Linux and
# runs on Windows too, so nothing may be compiled for the build machine.
#
# Needs git, node/npm, Go (go/go.mod's version), GNU tar, gzip and
# sha256sum. The archive is reproducible: sorted names, no owners, every file
# dated at the commit's time.
set -euo pipefail

out="${1:?usage: build-bundle.sh <out-dir>}"
root="$(git rev-parse --show-toplevel)"
version="$(node -p "require('$root/package.json').version")"
name="sbs-management-tool-v$version"
stamp="$(git -C "$root" log -1 --format=%ct HEAD)"

mkdir -p "$out"
out="$(cd "$out" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# What the PC runs: the launcher and its files (Node runs only these), the
# page, the rules and the docs. go/ is the Go server's source; the release
# carries it built (below). The Node server, its tests and the lab tooling
# stay in the repository (docs/UPDATE-PROTOCOL.md section 6).
ship=(server.js launcher.js service-location.js rotate.js
  install-service.bat uninstall-service.bat
  start.bat open-ui.bat sbs-management-tool.service package.json package-lock.json
  README.md PRODUCT.md .gitattributes .gitignore public rules docs api release-notes
  scripts/self-check.js scripts/start-check.js scripts/build-app.js scripts/build-server.js)
git -C "$root" archive --format=tar --prefix="$name/" HEAD -- "${ship[@]}" | tar -x -C "$work"
app="$work/$name"
if [ "$(node -p "require('$app/package.json').version")" != "$version" ]; then
  echo "package.json at HEAD does not say $version (commit the version first)" >&2
  exit 1
fi

# The Go server (docs/GO-PILOT.md "Go in front"), built from go/ at HEAD for
# each machine the app is installed on; the launcher starts the one for its
# machine (launcher.js program).
# Pure Go (no cgo), so it cross-compiles here; -trimpath and an empty build
# id keep the build reproducible.
src="$work/go-src"
# Each one carries the page and the rules, and its version (the "bundled"
# tag, go/internal/appfiles), so it also runs alone: the single-file
# downloads below are these programs.
mkdir -p "$src" "$app/bin"
git -C "$root" archive --format=tar HEAD go | tar -x -C "$src"
mkdir -p "$src/go/internal/appfiles/files"
cp -R "$app/public" "$app/rules" "$src/go/internal/appfiles/files/"
# The Windows program is a windowed one (-H windowsgui): Windows opens no
# command window for it, and it shows an icon by the clock instead
# (go/internal/desktop). Its icon and manifest are in cmd/sbs-server's .syso.
for t in windows/amd64 linux/amd64 linux/arm64; do
  os="${t%/*}"; cpu="${t#*/}"; ext=""; gui=""
  [ "$os" = windows ] && ext=".exe" && gui="-H windowsgui "
  (cd "$src/go" && CGO_ENABLED=0 GOOS="$os" GOARCH="$cpu" GOFLAGS=-mod=readonly \
    go build -trimpath -tags bundled \
      -ldflags="${gui}-s -w -buildid= -X github.com/josvitt/sbs-management-tool/go/internal/appfiles.Version=$version" \
      -o "$app/bin/sbs-server-$os-$cpu$ext" ./cmd/sbs-server)
done
rm -rf "$src"

(cd "$app" && npm ci --omit=dev --ignore-scripts --no-audit --no-fund --loglevel=error)
# Links do not survive the trip (targz.js skips them) and nothing needs them.
rm -rf "$app/node_modules/.bin"
if [ -n "$(find "$app" -type l -print -quit)" ]; then
  echo "the bundle holds a symbolic link; the updater cannot unpack one:" >&2
  find "$app" -type l >&2
  exit 1
fi
if [ ! -f "$app/node_modules/node-windows/lib/wrapper.js" ]; then
  echo "node-windows is missing from the bundle" >&2
  exit 1
fi

# The single-file downloads: the whole app in one program per machine
# (sbs-management-tool.exe for Windows), for a first install by hand.
rm -f "$out/sbs-management-tool.exe" "$out/sbs-management-tool-linux-amd64" "$out/sbs-management-tool-linux-arm64"
cp "$app/bin/sbs-server-windows-amd64.exe" "$out/sbs-management-tool.exe"
cp "$app/bin/sbs-server-linux-amd64" "$out/sbs-management-tool-linux-amd64"
cp "$app/bin/sbs-server-linux-arm64" "$out/sbs-management-tool-linux-arm64"
touch -d "@$stamp" "$out/sbs-management-tool.exe" "$out/sbs-management-tool-linux-amd64" "$out/sbs-management-tool-linux-arm64"

rm -f "$out/$name.tar.gz" "$out/$name.tar.gz.sha256" "$out/$name.zip"
find "$work" -exec touch -h -d "@$stamp" {} +
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$stamp" \
  --format=pax --pax-option=delete=atime,delete=ctime \
  -C "$work" -cf - "$name" | gzip -9n > "$out/$name.tar.gz"
(cd "$out" && sha256sum "$name.tar.gz" > "$name.tar.gz.sha256")

echo "Built $out/$name.tar.gz ($(du -h "$out/$name.tar.gz" | cut -f1)) and sbs-management-tool.exe ($(du -h "$out/sbs-management-tool.exe" | cut -f1))"
