#!/bin/sh
# Builds minified, code-split Ogma JS + bundled Bun runtime + native helpers +
# stripped ripgrep into resources/darwin-arm64/ogma/ so Versta.app runs with
# zero external dependencies on any Mac while reusing system bun when present.
# Pass --no-runtime to omit bin/bun (~42 MiB .app / ~12 MiB DMG).
set -e

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OGMA_DIR="${OGMA_DIR:-$(cd "$ROOT/../ogma" && pwd)}"
OUT="$ROOT/resources/darwin-arm64/ogma"
RG_BIN="${RG_BIN:-$(command -v rg)}"
BUN_BIN="${BUN_BIN:-$(command -v bun)}"
INCLUDE_RUNTIME=1
if [ "${1:-}" = "--no-runtime" ]; then
  INCLUDE_RUNTIME=0
fi

if [ ! -d "$OGMA_DIR" ]; then
  echo "Ogma repo not found at $OGMA_DIR (set OGMA_DIR)" >&2
  exit 1
fi
if [ -z "$RG_BIN" ] || [ ! -x "$RG_BIN" ]; then
  echo "rg not found in PATH (set RG_BIN)" >&2
  exit 1
fi
if [ -z "$BUN_BIN" ] || [ ! -x "$BUN_BIN" ]; then
  echo "bun not found in PATH (set BUN_BIN)" >&2
  exit 1
fi

echo "Building Ogma in $OGMA_DIR..."
(cd "$OGMA_DIR" && pnpm build)

rm -rf "$OUT"
mkdir -p "$OUT/bin"

echo "Bundling minified code-split Ogma JS..."
(cd "$OGMA_DIR" && "$BUN_BIN" build --target=bun --minify --splitting \
  --entry-naming='[name].mjs' \
  --external=node-pty \
  --external=playwright \
  --external=playwright-core \
  dist/ogma.mjs dist/worker.mjs dist/codemode-worker.mjs \
  --outdir "$OUT")

"$BUN_BIN" "$ROOT/scripts/provider-catalog.ts" "$(cd "$OGMA_DIR" && pwd)" > "$OUT/providers.json"
cp "$OGMA_DIR/dist/models.json" "$OUT/models.json"
cp "$OGMA_DIR/dist/secure-file-helper" "$OUT/secure-file-helper"
cp "$OGMA_DIR/dist/process-snapshot-helper" "$OUT/process-snapshot-helper"
cp "$(realpath "$RG_BIN")" "$OUT/bin/rg"
chmod 755 "$OUT/secure-file-helper" "$OUT/process-snapshot-helper" "$OUT/bin/rg"
strip -x "$OUT/bin/rg" 2>/dev/null || true
codesign -f -s - "$OUT/bin/rg" >/dev/null 2>&1 || true

if [ "$INCLUDE_RUNTIME" -eq 1 ]; then
  cp "$(realpath "$BUN_BIN")" "$OUT/bin/bun"
  chmod 755 "$OUT/bin/bun"
  du -sh "$OUT" "$OUT/bin/bun" "$OUT/bin/rg"
else
  du -sh "$OUT" "$OUT/bin/rg"
fi
