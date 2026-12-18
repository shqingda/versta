#!/bin/bash
# Two committed snapshots in a disposable installation. Never launch a GUI.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$(mktemp -d /tmp/v10.XXXXXX)
trap 'rm -r "$root"' EXIT
mkdir "$root/home" "$root/tmp"
modules=$(go env GOMODCACHE)
cache=$(go env GOCACHE)
isolated() {
  env -i HOME="$root/home" TMPDIR="$root/tmp/" SHELL=/bin/sh PATH="$PATH" LANG=en_US.UTF-8 \
    GOMODCACHE="$modules" GOCACHE="$cache" GOPROXY=off GOTOOLCHAIN=local OGMA_OFFLINE=1 "$@"
}
old=$(git rev-parse --verify '04bd3b7^{commit}')
new=$(git rev-parse --verify HEAD)
test "$old" != "$new"
build() {
  local slot=$1 rev=$2 version=$3 dest="$root/$1"
  mkdir "$dest"
  git archive "$rev" | tar -xf - -C "$dest"
  python3 scripts/guard-preview.py "$root" "$dest"
  cp -cR node_modules "$dest/"
  cp -cR resources/darwin-arm64 "$dest/resources/"
  # Only staging copies receive test identifiers and synthetic version numbers.
  sed -i '' -e '/^  updates: {/,/^  },/d' \
    -e "s/com.shqingda.versta/com.versta.preview.$slot/" \
    -e "s/version: \"0.1.0\"/version: \"$version\"/" "$dest/mygo.config.ts"
  local app="$dest/build/darwin-arm64/Versta.app"
  (cd "$dest" && isolated go tool mygo build -platform darwin/arm64) > "$dest/build.log" 2>&1 || { tail -30 "$dest/build.log"; return 1; }
  codesign --verify --deep --strict "$app"
  test "$(plutil -extract CFBundleIdentifier raw "$app/Contents/Info.plist")" = "com.versta.preview.$slot"
  test "$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")" = "$version"
  local rc=0
  env -i HOME="$root/home" "$app/Contents/MacOS/Versta" --help || rc=$?
  test "$rc" = 78 || { echo "unguarded preview: $slot"; return 1; }
  echo "$slot $rev $version"
  shasum -a 256 "$app/Contents/MacOS/Versta"
}
build baseline "$old" 0.1.0
build candidate "$new" 0.1.1
isolated sandbox-exec -p '(version 1)(allow default)(deny network-outbound (remote ip "*:*"))' \
  env A10_ROOT="$root" go test -count=1 -timeout 3m -v ./internal/iteration ./host -run '^Test(A10PackagedSwitch|S4DatabaseAndActivityGates|S4SwitchPrecheckGates|S4IsolatedPreviewStripsCredentialsAndUpdateKeys)$'
