#!/bin/bash
set -eu
: "${OUT:?}" "${VERSTA_E2E_OGMA:?}"
test "$OGMA_OFFLINE" = 1
# Only disposable benchmark executables. No .app, signing or archives.
go build -trimpath -ldflags="-s -w" -o "$HOME/versta" ./cmd/versta
go test -c -o "$HOME/daemon-test" ./internal/iteration
go test -c -o "$HOME/sample" ./ogma
ogma=$(dirname "$(dirname "$VERSTA_E2E_OGMA")")
mkdir -p "$HOME/ogma-js"
(cd "$ogma" && bun build --target=bun --minify --splitting --entry-naming='[name].mjs' \
  --external=node-pty --external=playwright --external=playwright-core \
  dist/ogma.mjs dist/worker.mjs dist/codemode-worker.mjs \
  --outdir "$HOME/ogma-js") >/dev/null
bun scripts/provider-catalog.ts "$ogma" >"$HOME/ogma-js/providers.json"
cp "$ogma"/dist/{models.json,secure-file-helper,process-snapshot-helper} "$HOME/ogma-js/"
cp "$HOME/ogma-js"/{providers.json,models.json,secure-file-helper,process-snapshot-helper} "$HOME/"
echo "component_versta_bytes=$(stat -f%z "$HOME/versta")"
echo "component_ogma_js_kib=$(du -sk "$HOME/ogma-js" | awk '{print $1}')"
export VERSTA_S7=1 VERSTA_MEASURE=1 S7_DESKTOP="$HOME/versta"
for i in 1 2 3; do
  echo "round $i"
  (cd internal/iteration && S7_AGENT="bun --smol $HOME/ogma-js/ogma.mjs" "$HOME/daemon-test" -test.v -test.run '^TestS7Daemon$')
  (cd ogma && VERSTA_BUNDLED=1 VERSTA_E2E_OGMA="$HOME/ogma-js/ogma.mjs" "$HOME/sample" -test.v -test.run '^Test(StartupSample|LongSession)$')
done
