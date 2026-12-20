#!/bin/sh
# Compiles Ogma ahead of time into one executable, resources/darwin-arm64/ogma/ogma,
# next to its native helpers and a stripped ripgrep, so that Versta.app needs
# nothing else on the Mac. The Bun it is compiled with is the one package.json
# pins, whatever version is installed on the machine.
set -e

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OGMA_DIR="${OGMA_DIR:-$(cd "$ROOT/../ogma" && pwd)}"
OUT="$ROOT/resources/darwin-arm64/ogma"
RG_BIN="${RG_BIN:-$(command -v rg)}"
BUN="$ROOT/node_modules/@oven/bun-darwin-aarch64/bin/bun"

if [ ! -d "$OGMA_DIR" ]; then
  echo "Ogma repo not found at $OGMA_DIR (set OGMA_DIR)" >&2
  exit 1
fi
if [ -z "$RG_BIN" ] || [ ! -x "$RG_BIN" ]; then
  echo "rg not found in PATH (set RG_BIN)" >&2
  exit 1
fi
if [ ! -x "$BUN" ]; then
  echo "the pinned Bun is not installed: run bun install" >&2
  exit 1
fi

echo "Building Ogma in $OGMA_DIR..."
(cd "$OGMA_DIR" && pnpm build)

rm -rf "$OUT"
mkdir -p "$OUT/bin"

# The compiler does not follow the modules Ogma loads by name, such as its
# workers, so each is an entry point of its own.
entries=$(cd "$OGMA_DIR/dist" && cat -- *.mjs |
  grep -oE 'new URL\("\./[^"]+\.mjs", ?import\.meta\.url\)' | cut -d'"' -f2 | sort -u | sed 's|^\./|dist/|')
if [ -z "$entries" ]; then
  echo "found no modules that Ogma loads by name: update this script" >&2
  exit 1
fi

echo "Compiling Ogma with Bun $("$BUN" --version)..."
# Plugins are loaded from disk at run time.
# shellcheck disable=SC2086
(cd "$OGMA_DIR" && "$BUN" compile --minify --aot-allow-code-from-disk \
  --external=node-pty \
  --external=playwright \
  --external=playwright-core \
  dist/ogma.mjs $entries \
  --outfile "$OUT/ogma")

"$BUN" "$ROOT/scripts/provider-catalog.ts" "$(cd "$OGMA_DIR" && pwd)" > "$OUT/providers.json"
cp "$OGMA_DIR/dist/models.json" "$OUT/models.json"
cp "$OGMA_DIR/dist/secure-file-helper" "$OUT/secure-file-helper"
cp "$OGMA_DIR/dist/process-snapshot-helper" "$OUT/process-snapshot-helper"
cp "$(realpath "$RG_BIN")" "$OUT/bin/rg"
chmod 755 "$OUT/ogma" "$OUT/secure-file-helper" "$OUT/process-snapshot-helper" "$OUT/bin/rg"
strip -x "$OUT/bin/rg" 2>/dev/null || true
codesign -f -s - "$OUT/bin/rg" >/dev/null 2>&1 || true

# Commands of the agent run through this.
if [ "$("$OUT/ogma" --sandbox-runner 'echo ok')" != ok ]; then
  echo "the compiled Ogma cannot run a sandboxed command" >&2
  exit 1
fi
du -sh "$OUT" "$OUT/ogma" "$OUT/bin/rg"
