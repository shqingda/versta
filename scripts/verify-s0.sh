#!/bin/sh
set -eu

ISOHOME=$(mktemp -d /tmp/versta-s0-gate.XXXXXX)
trap 'rm -rf "$ISOHOME"' EXIT
GOMODCACHE_VAL="$(go env GOMODCACHE)"
GOCACHE_VAL="$(go env GOCACHE)"

# HOME alone leaves API keys, cloud profiles and login hooks in the process
# environment. Pass only the tools and local artifacts used by the gates.
isolated() {
  env -i PATH="$PATH" HOME="$ISOHOME" TMPDIR="$ISOHOME/" LANG=en_US.UTF-8 SHELL=/bin/sh \
    GOMODCACHE="$GOMODCACHE_VAL" GOCACHE="$GOCACHE_VAL" GOPROXY=off GOTOOLCHAIN=local \
    OGMA_OFFLINE=1 VERSTA_E2E_OGMA="${VERSTA_E2E_OGMA:-}" "$@"
}

echo "=== S0 Gate 1: mygo generate consistency ==="
# Generated files must equal what the generator makes from the sources now,
# committed or not: hash them, regenerate, and compare.
GEN="locales/catalog_gen.go web/src/locales.ts web/src/mygo.ts"
BEFORE=$(shasum $GEN)
isolated go tool mygo generate
if [ "$(shasum $GEN)" != "$BEFORE" ]; then
  echo "FAIL: generated files were stale; mygo generate changed them:" >&2
  git diff --stat -- $GEN >&2
  exit 1
fi
echo "OK: generated files up to date"

# Ogma end-to-end tests skip without VERSTA_E2E_OGMA, so the gate sets it
# and refuses a dist older than Ogma's sources (it would test stale code).
OGMA_DIR=${OGMA_DIR:-$(cd "$(dirname "$0")/../.." && pwd)/ogma}
VERSTA_E2E_OGMA=${VERSTA_E2E_OGMA:-$OGMA_DIR/dist/ogma.mjs}
if [ ! -f "$VERSTA_E2E_OGMA" ]; then
  echo "FAIL: no Ogma build at $VERSTA_E2E_OGMA (cd $OGMA_DIR && node scripts/build.mjs)" >&2
  exit 1
fi
STALE=$(find "$OGMA_DIR/packages" -path '*/node_modules' -prune -o -name '*.ts' -newer "$VERSTA_E2E_OGMA" -print | head -3)
if [ -n "$STALE" ]; then
  echo "FAIL: Ogma sources are newer than $VERSTA_E2E_OGMA:" >&2
  echo "$STALE" >&2
  exit 1
fi
export VERSTA_E2E_OGMA
revision=$(git -C "$OGMA_DIR" rev-parse --short HEAD 2>/dev/null || echo snapshot)
if [ "$revision" != snapshot ] && ! git -C "$OGMA_DIR" diff --quiet; then
  revision="$revision+local changes"
fi
echo "Ogma under test: $VERSTA_E2E_OGMA ($revision)"

echo "=== S0 Gate 2: A0 isolated security & redaction tests ==="
isolated go test -race -timeout 60s ./view -run TestA0
isolated go test -race -timeout 60s ./ogma -run 'TestA0|TestOfflineDemo|TestACPCompat|TestFallbackModelsAlwaysDisabled|TestS2|TestCodex'
isolated go test -race -timeout 60s ./host ./host/mcp -run 'TestA0|TestRedactSecrets|TestS4'

echo "=== S0 Gate 3: Full offline Go -race test suite & vet ==="
isolated go vet ./...
# The timeout covers a whole package. The Ogma package starts a fresh
# process for many cases and takes over two minutes with race detection.
isolated go test -race -timeout 5m ./...

echo "=== S0 Gate 4: Frontend typecheck, unit tests & production build ==="
isolated bun run typecheck
isolated bun run test
isolated bun run build:web

echo "=== S0 Gate 5: Desktop binary build ==="
isolated go build -o "$ISOHOME/versta" ./cmd/versta

echo "=== S0 Gate 6: S5 offline coding harness (Versta -> real Ogma runtime, fixture model) ==="
isolated env S5_REPORT="$ISOHOME/s5-report.json" go test -count=1 -timeout 120s ./ogma -run TestS5OfflineCodingHarness
cat "$ISOHOME/s5-report.json"

echo "=== ALL S0 GATES PASSED ==="
