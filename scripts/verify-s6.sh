#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
home=$(mktemp -d /tmp/versta-s6.XXXXXX)
trap 'rm -rf "$home"' EXIT
out=${1:-$(mktemp -d /tmp/versta-screens.XXXXXX)}
mkdir -p "$out"
env -i HOME="$home" TMPDIR="$home/" OGMA_OFFLINE=1 LANG=en_US.UTF-8 PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin \
  GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)" GOPROXY=off GOTOOLCHAIN=local S6_LABELS=1 VERSTA_SCENES=1 \
  go test -count=1 ./view -run '^(TestS6OfflineLabels|TestScenes)$'
if [ "${2:-}" = webkit ]; then
  # Run only in a private, offscreen WKWebView. No user profile or desktop bridge.
  clang -fobjc-arc -framework Cocoa -framework WebKit scripts/s6/webkit.m -o "$home/webkit"
  env -i HOME="$home" TMPDIR="$home/" OGMA_OFFLINE=1 LANG=en_US.UTF-8 \
    PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin \
    node scripts/s6/browser.mjs "$out" webkit
  exit
fi
status=0
for batch in 0 8 16 24 32; do
  env -i HOME="$home" TMPDIR="$home/" OGMA_OFFLINE=1 LANG=en_US.UTF-8 \
    PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin \
    node scripts/s6/browser.mjs "$out" "${2:-full}" "$batch" || status=1
done
exit "$status"
