#!/bin/bash
set -eu
: "${OUT:?}"
test "$OGMA_OFFLINE" = 1
# Only disposable benchmark executables. No .app, signing or archives.
go build -trimpath -ldflags="-s -w" -o "$HOME/versta" ./cmd/versta
go test -c -o "$HOME/daemon-test" ./internal/iteration
go test -c -o "$HOME/sample" ./ogma
bundle=resources/darwin-arm64/ogma
test -x "$bundle/ogma" || { echo "run scripts/bundle-ogma.sh first"; exit 1; }
cp -R "$bundle" "$HOME/ogma-app"
cp "$HOME/ogma-app"/{providers.json,models.json,secure-file-helper,process-snapshot-helper} "$HOME/"
echo "component_versta_bytes=$(stat -f%z "$HOME/versta")"
echo "component_ogma_kib=$(du -sk "$HOME/ogma-app" | awk '{print $1}')"
export VERSTA_S7=1 VERSTA_MEASURE=1 S7_DESKTOP="$HOME/versta"
for i in 1 2 3; do
  echo "round $i"
  (cd internal/iteration && S7_AGENT="$HOME/ogma-app/ogma" "$HOME/daemon-test" -test.v -test.run '^TestS7Daemon$')
  (cd ogma && VERSTA_BUNDLED=1 VERSTA_E2E_OGMA="$HOME/ogma-app/ogma" "$HOME/sample" -test.v -test.run '^Test(StartupSample|LongSession)$')
done
