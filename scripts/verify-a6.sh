#!/bin/sh
# macOS only. Run a private packaged daemon and a windowless AppKit client.
set -eu
cd "$(dirname "$0")/.."
app="$PWD/build/darwin-arm64/Versta.app"
test -x "$app/Contents/MacOS/Versta"
root=$(mktemp -d /tmp/versta-a6.XXXXXX)
trap 'rm -r "$root"' EXIT
mkdir "$root/home" "$root/tmp" "$root/demo" "$root/bin"
for cli in claude agy antigravity; do
  printf '#!/bin/sh\ntouch "%s/forbidden"\nexit 99\n' "$root" > "$root/bin/$cli"
  chmod 755 "$root/bin/$cli"
done
env -i HOME="$root/home" PATH="$PATH" TMPDIR="$root/tmp/" GOPROXY=off GOTOOLCHAIN=local \
  GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" \
  go test -c -tags versta_a6 -o "$root/probe" ./cmd/versta
bun="$app/Contents/Resources/ogma/bin/bun"
test -x "$bun"
ln -s "$app/Contents/Resources/ogma" "$root/runtime"
sandbox-exec -p '(version 1)(allow default)(deny network-outbound (remote ip "*:*"))' \
  env -i PATH="$root/bin:/usr/bin:/bin:/usr/sbin:/sbin" HOME="$root/home" TMPDIR="$root/tmp/" \
  SHELL=/bin/sh LANG=en_US.UTF-8 OGMA_OFFLINE=1 VERSTA_DEMO="$root/demo" VERSTA_DEMO_MODE=offline \
  VERSTA_PREVIEW_APP_ID="$(basename "$root")" VERSTA_DEMO_FIXTURE="$PWD/ogma/testdata/fixture.mjs" \
  VERSTA_OGMA_CMD="$root/runtime/bin/bun --smol $root/runtime/ogma.mjs" \
  A6_BINARY="$app/Contents/MacOS/Versta" "$root/probe" -test.run '^TestA6' -test.v -test.timeout 75s
test ! -e "$root/forbidden"
