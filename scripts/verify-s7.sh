#!/bin/bash
# Offline S7 performance measurement harness (no formal .app, DMG, signing or upload).
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT=${1:-$(mktemp -d /tmp/versta-s7-report.XXXXXX)}
mkdir -p "$OUT"
ISOHOME=$(mktemp -d /tmp/versta-s7-home.XXXXXX)
trap 'rm -rf "$ISOHOME"' EXIT

GOMODCACHE_VAL="$(go env GOMODCACHE)"
GOCACHE_VAL="$(go env GOCACHE)"
OGMA_DIR=${OGMA_DIR:-$(cd "$ROOT/.." && pwd)/ogma}
VERSTA_E2E_OGMA=${VERSTA_E2E_OGMA:-$OGMA_DIR/dist/ogma.mjs}
test -f "$VERSTA_E2E_OGMA"

isolated() {
  env -i PATH="$PATH" HOME="$ISOHOME" TMPDIR="$ISOHOME/" LANG=en_US.UTF-8 SHELL=/bin/sh \
    GOMODCACHE="$GOMODCACHE_VAL" GOCACHE="$GOCACHE_VAL" GOPROXY=off GOTOOLCHAIN=local \
    OGMA_OFFLINE=1 VERSTA_E2E_OGMA="$VERSTA_E2E_OGMA" OUT="$OUT" "$@"
}

cd "$ROOT"

echo "=== S7 Step 1: Go view patch/marshal benchmarks (3 rounds) ==="
isolated go test -bench=BenchmarkS7 -benchmem -count=3 ./view | tee "$OUT/view-bench.txt"

echo "=== S7 Step 2: Offscreen WebKit 60Hz scroll/stream/input probe (3 rounds) ==="
clang -O2 -fobjc-arc -framework Cocoa -framework WebKit scripts/s7/webkit.m -o "$ISOHOME/webkit"
isolated node scripts/s7/render.mjs > "$OUT/webkit.jsonl" 2> "$OUT/webkit.err"

echo "=== S7 Step 3: Backend startup, daemon, 2500-turn & Ogma RSS (3 rounds) ==="
isolated bash scripts/s7/backend.sh | tee "$OUT/backend.log"

echo "S7 raw results saved to: $OUT"
