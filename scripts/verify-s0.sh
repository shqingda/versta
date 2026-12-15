#!/bin/sh
set -eu

echo "=== S0 Gate 1: mygo generate consistency ==="
go tool mygo generate
git diff --quiet -- locales/catalog_gen.go web/src/locales.ts web/src/mygo.ts
echo "OK: generated files up to date"

ISOHOME=$(mktemp -d /tmp/versta-s0-gate.XXXXXX)
trap 'rm -rf "$ISOHOME"' EXIT
GOMODCACHE_VAL="$(go env GOMODCACHE)"
GOCACHE_VAL="$(go env GOCACHE)"

echo "=== S0 Gate 2: A0 isolated security & redaction tests ==="
GOMODCACHE="$GOMODCACHE_VAL" GOCACHE="$GOCACHE_VAL" HOME="$ISOHOME" \
  go test -race -timeout 60s ./view -run 'TestA0|TestBrowserAction|TestExecuteAuthorizedBrowserAction'
GOMODCACHE="$GOMODCACHE_VAL" GOCACHE="$GOCACHE_VAL" HOME="$ISOHOME" \
  go test -race -timeout 60s ./ogma -run 'TestA0|TestFallbackModelsAlwaysDisabled|TestS2'
GOMODCACHE="$GOMODCACHE_VAL" GOCACHE="$GOCACHE_VAL" HOME="$ISOHOME" \
  go test -race -timeout 60s ./host -run 'TestRedactSecrets|TestS4'

echo "=== S0 Gate 3: Full offline Go -race test suite & vet ==="
go vet ./...
GOMODCACHE="$GOMODCACHE_VAL" GOCACHE="$GOCACHE_VAL" HOME="$ISOHOME" \
  go test -race -timeout 120s ./...

echo "=== S0 Gate 4: Frontend typecheck, unit tests & production build ==="
bun run typecheck
bun run test
bun run build:web

echo "=== S0 Gate 5: Desktop binary build ==="
GOMODCACHE="$GOMODCACHE_VAL" GOCACHE="$GOCACHE_VAL" HOME="$ISOHOME" \
  go build -o "$ISOHOME/versta" ./cmd/versta

echo "=== S0 Gate 6: S5 offline coding harness ==="
node scripts/ogma-coding-harness.mjs

echo "=== ALL S0 GATES PASSED ==="
