#!/bin/sh
# Try a local LoomKit checkout in place of the commit pinned in package.json.
# Undo with: rm node_modules/loomkit && bun install
set -eu
cd "$(dirname "$0")/.."
repo=$(cd "${1:-$HOME/Projects/loomkit}" && pwd -P)
test -f "$repo/src/index.ts" && test -f "$repo/prompt.txt" || exit 1
mkdir -p node_modules
rm -rf node_modules/loomkit node_modules/.vitest-cache
ln -s "$repo" node_modules/loomkit
cp "$repo/prompt.txt" ogma/loomkit-prompt.txt
