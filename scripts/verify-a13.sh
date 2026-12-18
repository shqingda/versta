#!/bin/sh
# Two offline, in-kernel edits to a disposable Versta checkout. No GUI or push.
set -eu
cd "$(dirname "$0")/.."
root=$(mktemp -d /tmp/v13.XXXXXX)
trap 'rm -r "$root"' EXIT
mkdir "$root/home" "$root/tmp" "$root/versta"
rev=$(git rev-parse --verify HEAD)
echo "A13 source $rev"
git archive "$rev" > "$root/tree.tar"
tar -xf "$root/tree.tar" -C "$root/versta"
python3 scripts/guard-preview.py "$root" "$root/versta"
runtime="$PWD/resources/darwin-arm64/ogma"
test -x "$runtime/bin/bun" && test -f "$runtime/ogma.mjs" || { echo "Missing local Ogma bundle"; exit 1; }
ln -s "$runtime" "$root/runtime"
sandbox-exec -p '(version 1)(allow default)(deny network-outbound (remote ip "*:*"))' \
  env -i HOME="$root/home" TMPDIR="$root/tmp/" SHELL=/bin/sh PATH="$PATH" LANG=en_US.UTF-8 \
  GOPROXY=off GOTOOLCHAIN=local GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)" \
  OGMA_OFFLINE=1 A13_ROOT="$root" go test -count=1 -timeout 5m -v ./internal/iteration -run '^TestA13OfflineIterations$'
