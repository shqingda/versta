#!/bin/sh
# System-level A0 zero-egress, zero-credential, zero-auto-fallback audit.
# Enforces OS-level external IP blocking via macOS sandbox-exec while running
# A0 security tests and a real offline Versta daemon lifecycle check.
set -eu

ROOT=$(cd "$(dirname "$0")/.." && pwd)
ISOHOME=$(mktemp -d /tmp/versta-a0-audit.XXXXXX)
trap 'rm -rf "$ISOHOME"' EXIT

GOMODCACHE_VAL="$(go env GOMODCACHE)"
GOCACHE_VAL="$(go env GOCACHE)"
OGMA_DIR=${OGMA_DIR:-$(cd "$ROOT/.." && pwd)/ogma}
VERSTA_E2E_OGMA=${VERSTA_E2E_OGMA:-$OGMA_DIR/dist/ogma.mjs}
test -f "$VERSTA_E2E_OGMA"

# Sentinel protected CLIs: if anything executes them, they write a marker and fail the audit.
SENTINEL_BIN="$ISOHOME/sentinel-bin"
SENTINEL_LOG="$ISOHOME/sentinel.log"
mkdir -p "$SENTINEL_BIN"
for cli in claude agy antigravity; do
  cat > "$SENTINEL_BIN/$cli" <<EOF
#!/bin/sh
echo "EXECUTED:$cli:\$*" >> "$SENTINEL_LOG"
exit 99
EOF
  chmod 755 "$SENTINEL_BIN/$cli"
done

# Seatbelt profile: allow local IPC/loopback, deny ALL non-loopback network outbound.
SB_PROFILE="$ISOHOME/no-egress.sb"
cat > "$SB_PROFILE" <<'SB'
(version 1)
(allow default)
(deny network-outbound (remote ip "*:*"))
(allow network-outbound (remote ip "localhost:*"))
SB

run_sandboxed() {
  sandbox-exec -f "$SB_PROFILE" \
    env -i PATH="$SENTINEL_BIN:$PATH" HOME="$ISOHOME" TMPDIR="$ISOHOME/" \
      LANG=en_US.UTF-8 SHELL=/bin/sh \
      GOMODCACHE="$GOMODCACHE_VAL" GOCACHE="$GOCACHE_VAL" \
      GOPROXY=off GOTOOLCHAIN=local OGMA_OFFLINE=1 \
      VERSTA_E2E_OGMA="$VERSTA_E2E_OGMA" "$@"
}

cd "$ROOT"

echo "=== A0 Audit 1: Kernel-enforced no-egress A0 unit & integration tests ==="
run_sandboxed go test -race -count=1 -timeout 90s ./view -run 'TestA0|TestBrowserAction|TestExecuteAuthorizedBrowserAction'
run_sandboxed go test -race -count=1 -timeout 90s ./ogma -run 'TestA0|TestOfflineDemo|TestFallbackModelsAlwaysDisabled'
run_sandboxed go test -race -count=1 -timeout 90s ./host ./host/mcp -run 'TestA0|TestRedactSecrets'

echo "=== A0 Audit 2: Kernel-enforced no-egress daemon, startup, reconnect & automations ==="
run_sandboxed go test -race -count=1 -timeout 90s ./daemon
run_sandboxed go test -count=1 -timeout 90s ./ogma -run 'TestLongSession|TestACPCompat|TestS2|TestRecover'
run_sandboxed go test -race -count=1 -timeout 90s ./view -run 'TestAutomations|TestReconnect|TestSettings'

echo "=== A0 Audit 3: Verify zero protected CLI executions ==="
if [ -s "$SENTINEL_LOG" ]; then
  echo "FAIL: protected CLI was executed during A0 audit:" >&2
  cat "$SENTINEL_LOG" >&2
  exit 1
fi
echo "OK: zero external egress (kernel Seatbelt enforced) and zero protected CLI executions"
