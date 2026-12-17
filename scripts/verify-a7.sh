#!/bin/sh
# Crash only a child launched by the test. No desktop, network or real profile.
set -eu
cd "$(dirname "$0")/.."
app="$PWD/build/darwin-arm64/Versta.app"
test -x "$app/Contents/MacOS/Versta"
home=$(mktemp -d /tmp/v7.XXXXXX)
trap 'rm -r "$home"' EXIT
ln -s "$app/Contents/Resources/ogma" "$home/runtime"
test -x "$home/runtime/bin/bun"
sandbox-exec -p '(version 1)(allow default)(deny network-outbound (remote ip "*:*"))' \
 env -i HOME="$home" TMPDIR="$home/" LANG=en_US.UTF-8 SHELL=/bin/sh PATH="$PATH" \
 GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)" GOPROXY=off GOTOOLCHAIN=local \
 OGMA_OFFLINE=1 A7_BINARY="$app/Contents/MacOS/Versta" VERSTA_E2E_OGMA="$home/runtime/ogma.mjs" \
 VERSTA_E2E_RUNTIME="$home/runtime/bin/bun" \
 go test -race -v -count=1 -timeout 120s ./internal/iteration ./host ./host/store ./ogma ./client ./view \
 -run '^Test(A7PackagedRecovery|SearchMigration|SearchMigrationRollback|DecodeElectronBackupWithFiles|ElectronOnlyCompletedHistorySeedsNextTurn|RestoreSessionBackup|ElectronBackup|OgmaCrashKeepsPartialReply|OgmaCrashDuringRunAndApproval|QueueSurvivesStopAndCrash|DisconnectThenReceipts|ReconnectAfterEOF)$'
