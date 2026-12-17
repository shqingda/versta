#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
home=$(mktemp -d /tmp/vs4.XXXXXX)
trap 'rm -rf "$home"' EXIT
env -i HOME="$home" TMPDIR="$home/" LANG=en_US.UTF-8 SHELL=/bin/sh \
  PATH="/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin" \
  GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)" \
  GOPROXY=off GOTOOLCHAIN=local GIT_CONFIG_NOSYSTEM=1 OGMA_OFFLINE=1 \
  S4_PROJECT="${1:-$PWD/iteration.json}" \
  go test -timeout 15m -count=1 -v ./internal/iteration -run '^TestOfflineIteration$'
