#!/bin/bash
# Compare two committed snapshots with one disposable key and identical local assets.
# No release feed, user configuration, installed app or real signing key is used.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
root=$(mktemp -d /tmp/v12.XXXXXX)
trap 'rm -rf "$root"' EXIT
mkdir "$root"/{home,tmp,helper,keys}
modules=$(go env GOMODCACHE)
cache=$(go env GOCACHE)
offline() {
  sandbox-exec -p '(version 1)(allow default)(deny network-outbound (remote ip "*:*"))' \
    env -i HOME="$root/home" TMPDIR="$root/tmp/" SHELL=/bin/sh LANG=en_US.UTF-8 \
    PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin \
    GOMODCACHE="$modules" GOCACHE="$cache" GOPROXY=off GOTOOLCHAIN=local OGMA_OFFLINE=1 "$@"
}
old=$(git rev-parse --verify 'a0b1cf1^{commit}')
new=$(git rev-parse --verify 'HEAD^{commit}')
flags=
if [ "${A12_NOINLINE:-0}" = 1 ]; then
  old=$new
  flags=-gcflags=all=-l
else
  test "$old" != "$new"
fi
offline go build -o "$root/mygo" github.com/egoist/mygo/cmd/mygo
offline "$root/mygo" keygen -o "$root/keys" >"$root/keygen.log" 2>&1
# MyGo's updater format is internal. Use its exact pinned implementation in
# a throwaway Go module without editing the real module or dependency cache.
cp go.mod go.sum "$root/helper/"
cp scripts/s7/update.go.txt "$root/helper/main.go"
(cd "$root/helper" && offline go mod edit -module github.com/egoist/mygo/a12verify && offline go build -o "$root/check" .)
build() {
  local slot=$1 rev=$2 version=$3 dest="$root/src-$1"
  mkdir "$dest"
  git archive "$rev" | tar -xf - -C "$dest"
  cp -cR node_modules "$dest/"
  mkdir -p "$dest/resources"
  cp -cR resources/darwin-arm64 "$dest/resources/"
  python3 - "$dest" "$root/keys/mygo-update.pub" <<'PY'
from pathlib import Path
import sys,json
p=Path(sys.argv[1])/"mygo.config.ts"
s=p.read_text()
assert s.count("  updates: {")==1 and s.count("com.shqingda.versta")==1
before,after=s.split("  updates: {")
after=after.split("\n  },",1)[1]
config={"publicKey":Path(sys.argv[2]).read_text().strip(),"url":"https://fixture.invalid/updates/","deltas":0}
p.write_text(before.replace("com.shqingda.versta","com.versta.preview.a12size")+"  updates: "+json.dumps(config)+","+after)
PY
  printf '## %s\n\nLocal A12 test.\n' "$version" > "$dest/CHANGELOG.md"
  # No -upload. Generate deltas below from verified local archives, never from the network.
  (cd "$dest" && offline env GOFLAGS="$4" sh -c 'export MYGO_UPDATER_PRIVATE_KEY="$(cat "$1/keys/mygo-update.key")"; exec "$1/mygo" build -platform darwin/arm64 -version "$2"' sh "$root" "$version") > "$root/$slot.log" 2>&1 || { tail -10 "$root/$slot.log"; return 1; }
  mv "$dest/build/darwin-arm64" "$root/$slot"
  codesign --verify --deep --strict "$root/$slot/Versta.app"
  echo "$slot $rev GOFLAGS=$4"
  python3 - "$root/$slot" <<'PY'
from pathlib import Path
import sys
root=Path(sys.argv[1])
for p in [root/'Versta.app', *root.glob('*.dmg'), *root.glob('*.tar.gz')]:
    n=sum(f.stat().st_size for f in p.rglob('*') if f.is_file() and not f.is_symlink()) if p.is_dir() else p.stat().st_size
    print(p.name,n,round(n/1048576,3),'MiB')
PY
}
build base "$old" 0.1.0 ""
build candidate "$new" 0.1.1 "$flags"
cd "$root"
offline ./check
diff -qr restored.app candidate/Versta.app
codesign --verify --deep --strict restored.app
echo "Restored candidate files and ad-hoc signature verified"
