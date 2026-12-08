#!/usr/bin/env bash
# Builds what a release carries: the program for each machine, and the
# bundle the in-app updater installs from.
#
#   bash scripts/build-bundle.sh <out-dir>
#
# Writes into <out-dir>:
#   sbs-management-tool.exe, -linux-amd64, -linux-arm64
#                                                  the single program, the
#                                                  first install by hand
#   sbs-management-tool-v<version>.tar.gz          what the updater installs
#   sbs-management-tool-v<version>.tar.gz.sha256   its SHA-256 ("<hex>  <name>")
#
# The bundle holds package.json (the version, which the updater checks: made
# here from VERSION, the repository's own version file) and
# bin/sbs-server-<os>-<cpu>[.exe], the same programs: the updater keeps the
# one for its machine (docs/UPDATE-PROTOCOL.md section 1). It also holds an
# empty node_modules/.package-lock.json, only because the updater of 2.79.0
# and earlier refuses a bundle without one; nothing reads it otherwise.
#
# Each program carries the page and the rules (go/internal/appfiles, the
# "bundled" tag) and its version, so it runs alone. Pure Go (no cgo), so it
# cross-compiles here; -trimpath and an empty build id keep the build
# reproducible, and the archive is too: sorted names, no owners, every file
# dated at the commit's time.
#
# Needs git, Go (go/go.mod's version), GNU tar, gzip and sha256sum.
set -euo pipefail

out="${1:?usage: build-bundle.sh <out-dir>}"
root="$(git rev-parse --show-toplevel)"
version="$(git -C "$root" show HEAD:VERSION | tr -d '[:space:]')"
name="sbs-management-tool-v$version"
stamp="$(git -C "$root" log -1 --format=%ct HEAD)"

mkdir -p "$out"
out="$(cd "$out" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

app="$work/$name"
src="$work/go-src"
mkdir -p "$app/bin" "$app/node_modules" "$src"
printf '{\n  "name": "sbs-management-tool",\n  "version": "%s",\n  "private": true\n}\n' "$version" > "$app/package.json"
printf '{\n  "name": "sbs-management-tool",\n  "version": "%s",\n  "lockfileVersion": 3,\n  "packages": {}\n}\n' "$version" \
  > "$app/node_modules/.package-lock.json"

# The Go source, the page and the rules at HEAD (not the working tree).
git -C "$root" archive --format=tar HEAD go public rules | tar -x -C "$src"
mkdir -p "$src/go/internal/appfiles/files"
mv "$src/public" "$src/rules" "$src/go/internal/appfiles/files/"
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

# The single-file downloads, for a first install by hand.
rm -f "$out/sbs-management-tool.exe" "$out/sbs-management-tool-linux-amd64" "$out/sbs-management-tool-linux-arm64"
cp "$app/bin/sbs-server-windows-amd64.exe" "$out/sbs-management-tool.exe"
cp "$app/bin/sbs-server-linux-amd64" "$out/sbs-management-tool-linux-amd64"
cp "$app/bin/sbs-server-linux-arm64" "$out/sbs-management-tool-linux-arm64"
touch -d "@$stamp" "$out/sbs-management-tool.exe" "$out/sbs-management-tool-linux-amd64" "$out/sbs-management-tool-linux-arm64"

rm -f "$out/$name.tar.gz" "$out/$name.tar.gz.sha256"
find "$app" -exec touch -h -d "@$stamp" {} +
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$stamp" \
  --format=pax --pax-option=delete=atime,delete=ctime \
  -C "$work" -cf - "$name" | gzip -9n > "$out/$name.tar.gz"
(cd "$out" && sha256sum "$name.tar.gz" > "$name.tar.gz.sha256")

echo "Built $out/$name.tar.gz ($(du -h "$out/$name.tar.gz" | cut -f1)) and sbs-management-tool.exe ($(du -h "$out/sbs-management-tool.exe" | cut -f1))"
