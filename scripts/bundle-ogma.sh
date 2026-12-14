#!/bin/sh
# Builds single-file Bun Ogma + native helpers + ripgrep into
# resources/darwin-arm64/ogma/ so `go tool mygo build -platform darwin/arm64`
# bundles them into Versta.app/Contents/Resources/ogma/.
set -e

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OGMA_DIR="${OGMA_DIR:-$(cd "$ROOT/../ogma" && pwd)}"
OUT="$ROOT/resources/darwin-arm64/ogma"
RG_BIN="${RG_BIN:-$(command -v rg)}"

if [ ! -d "$OGMA_DIR" ]; then
  echo "Ogma repo not found at $OGMA_DIR (set OGMA_DIR)" >&2
  exit 1
fi
if [ -z "$RG_BIN" ] || [ ! -x "$RG_BIN" ]; then
  echo "rg not found in PATH (set RG_BIN)" >&2
  exit 1
fi

echo "Building Ogma in $OGMA_DIR..."
(cd "$OGMA_DIR" && pnpm build)

rm -rf "$OUT"
mkdir -p "$OUT/bin"

echo "Compiling single-file Bun Ogma..."
(cd "$OGMA_DIR" && bun build --compile --minify \
  --external=node-pty \
  --external=playwright \
  --external=playwright-core \
  dist/ogma.mjs dist/worker.mjs dist/codemode-worker.mjs \
  --outfile "$OUT/ogma")

bun "$ROOT/scripts/provider-catalog.ts" "$(cd "$OGMA_DIR" && pwd)" > "$OUT/providers.json"
cp "$OGMA_DIR/dist/models.json" "$OUT/models.json"
cp "$OGMA_DIR/dist/secure-file-helper" "$OUT/secure-file-helper"
cp "$OGMA_DIR/dist/process-snapshot-helper" "$OUT/process-snapshot-helper"
cp "$(realpath "$RG_BIN")" "$OUT/bin/rg"
chmod 755 "$OUT/ogma" "$OUT/secure-file-helper" "$OUT/process-snapshot-helper" "$OUT/bin/rg"

du -sh "$OUT" "$OUT/ogma" "$OUT/bin/rg"
