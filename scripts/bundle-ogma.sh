#!/bin/sh
# Compiles Ogma ahead of time into one executable, resources/darwin-arm64/ogma/ogma,
# next to its native helpers and a stripped ripgrep, so that Versta.app needs
# nothing else on the Mac. The Bun it is compiled with is the one package.json
# pins, whatever version is installed on the machine.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OGMA_DIR="${OGMA_DIR:-$(cd "$ROOT/../ogma" && pwd)}"
OUT="$ROOT/resources/darwin-arm64/ogma"
BUN="$ROOT/node_modules/@oven/bun-darwin-aarch64/bin/bun"

if [ ! -d "$OGMA_DIR" ]; then
  echo "Ogma repo not found at $OGMA_DIR (set OGMA_DIR)" >&2
  exit 1
fi
if [ -z "${RG_BIN:-}" ]; then
  # PATH can resolve to another app's private copy, or to a Homebrew build
  # that will look for libpcre2 under /opt/homebrew on the user's machine.
  rg_dir=$(mktemp -d)
  trap 'rm -r "$rg_dir"' EXIT
  name=ripgrep-16.0.0-aarch64-apple-darwin
  sha=5a145656d5067144001bfce6648767fd3254599aa736f1ffdb7fb907760b8ca1
  (cd "$rg_dir" &&
    curl -fsSL --proto '=https' --retry 2 --max-time 90 \
      "https://github.com/BurntSushi/ripgrep/releases/download/16.0.0/$name.tar.gz" -o rg.tar.gz &&
    echo "$sha  rg.tar.gz" | shasum -a 256 -c - &&
    tar xzf rg.tar.gz "$name/rg")
  RG_BIN="$rg_dir/$name/rg"
fi
if [ ! -x "$RG_BIN" ] || ! lipo "$RG_BIN" -verify_arch arm64; then
  echo "RG_BIN must be an executable for macOS arm64" >&2
  exit 1
fi
libs=$(otool -arch arm64 -L "$RG_BIN")
if printf '%s\n' "$libs" | tail -n +2 | grep -Ev '^[[:space:]]+(/usr/lib/|/System/Library/)' >&2; then
  echo "RG_BIN has non-system dependencies. Unset RG_BIN to bundle standalone ripgrep." >&2
  exit 1
fi
if [ ! -x "$BUN" ]; then
  echo "the pinned Bun is not installed: run bun install" >&2
  exit 1
fi

# The helpers are compiled for the oldest macOS that the app runs on.
export MACOSX_DEPLOYMENT_TARGET=13.0
echo "Building Ogma in $OGMA_DIR..."
# Releases bundle the commit in ogma.ref; a build here takes what is checked out.
pinned=$(cat "$ROOT/scripts/ogma.ref")
if [ "$(git -C "$OGMA_DIR" rev-parse HEAD 2>/dev/null)" != "$pinned" ]; then
  echo "note: this is not the Ogma that releases bundle ($pinned)" >&2
fi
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

# codemode reads QuickJS from a file beside its module. The path is relative,
# as the executable keeps it.
quickjs=$(cd "$OGMA_DIR" && ls -d node_modules/.pnpm/@jitl+quickjs-wasmfile-release-sync@*/node_modules/@jitl/quickjs-wasmfile-release-sync/dist/emscripten-module.wasm)
if [ "$(echo "$quickjs" | wc -l)" -ne 1 ]; then
  echo "found several versions of QuickJS: run pnpm install in $OGMA_DIR" >&2
  exit 1
fi

echo "Compiling Ogma with Bun $("$BUN" --version)..."
# Plugins are loaded from disk at run time. Nothing reads a function's source
# with toString, and leaving it out makes the executable 5 MB smaller.
# shellcheck disable=SC2086
(cd "$OGMA_DIR" && "$BUN" compile --minify --aot-allow-code-from-disk --no-compile-function-source \
  --external=node-pty \
  --external=playwright \
  --external=playwright-core \
  --asset="$quickjs" \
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
# Each built-in tool runs once: some load files that the compiler may miss.
(cd "$ROOT" && PATH="$OUT/bin:$PATH" VERSTA_BUNDLED=1 VERSTA_E2E_OGMA="$OUT/ogma" \
  go test -count=1 -run '^TestBuiltInTools$' ./ogma)
# Resolve the release modules before running the offline inventory. Only the
# notices go in the app. The inventory contains local build paths.
(cd "$ROOT" && go list -mod=readonly -deps -tags mygo_updates ./cmd/versta >/dev/null &&
  RG_BIN="$OUT/bin/rg" OGMA_DIR="$OGMA_DIR" python3 -B scripts/license-inventory.py --bundle)
cp "$ROOT/build/licenses/NOTICES.txt" "$OUT/NOTICES.txt"
du -sh "$OUT" "$OUT/ogma" "$OUT/bin/rg"
