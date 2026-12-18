#!/bin/sh
# Sample the packaged arm64 runtime, never a signed-in desktop.
set -eu
cd "$(dirname "$0")/.."
app=${A12_APP:-"$PWD/build/darwin-arm64/Versta.app"}
app=$(cd "$app" && pwd -P)
test -x "$app/Contents/MacOS/Versta"
out=${1:-$(mktemp -d /tmp/versta-perf.XXXXXX)}
mkdir -p "$out"
out=$(cd "$out" && pwd)
echo "$out"
home=$(mktemp -d /tmp/v12.XXXXXX)
trap 'rm -r "$home"' EXIT
ln -s "$app/Contents/Resources/ogma" "$home/runtime"
test -x "$home/runtime/bin/bun"
cat > "$home/agent" <<EOF2
#!/bin/sh
exec "$home/runtime/bin/bun" --smol "$home/runtime/ogma.mjs" "\$@"
EOF2
chmod +x "$home/agent"
# The system ps is setuid and cannot run under Seatbelt. Supply just the
# ps -p PID -o rss= query used by the two existing measurement harnesses.
mkdir "$home/bin"
clang -O2 -x c - -o "$home/bin/ps" <<'C'
#include <libproc.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
int main(int argc, char **argv) {
  struct proc_taskinfo t;
  if (argc!=5 || strcmp(argv[1],"-p") || strcmp(argv[3],"-o") || strcmp(argv[4],"rss=")) return 2;
  if (proc_pidinfo(atoi(argv[2]), PROC_PIDTASKINFO, 0, &t, sizeof(t)) != sizeof(t)) return 1;
  printf("%llu\n", (unsigned long long)t.pti_resident_size/1024);
}
C
modules=$(go env GOMODCACHE)
cache=$(go env GOCACHE)
offline() {
  sandbox-exec -p '(version 1)(allow default)(deny network-outbound (remote ip "*:*"))(allow network-outbound (remote ip "localhost:*"))' \
    env -i PATH="$home/bin:$PATH" HOME="$home" TMPDIR="$home/" SHELL=/bin/sh LANG=en_US.UTF-8 \
    GOPROXY=off GOTOOLCHAIN=local GOMODCACHE="$modules" GOCACHE="$cache" OGMA_OFFLINE=1 \
    VERSTA_BUNDLED=1 VERSTA_E2E_OGMA="$home/agent" VERSTA_PROVIDER_CATALOG="$home/runtime/providers.json" \
    VERSTA_S7=1 VERSTA_MEASURE=1 S7_DESKTOP="$app/Contents/MacOS/Versta" S7_AGENT="$home/agent" "$@"
}
if [ "${A12_LAB:-0}" = 1 ]; then
  . ./scripts/a12-lab.sh
  exit 0
fi
python3 - "$app" > "$out/size.txt" <<'PY'
from pathlib import Path
import sys
app=Path(sys.argv[1])
for p in [app, *app.parent.glob('*.dmg'), *app.parent.glob('*.tar.gz'), *sorted((app/'Contents/MacOS').iterdir()), *sorted((app/'Contents/Resources/ogma/bin').iterdir())]:
    n=sum(f.stat().st_size for f in p.rglob('*') if f.is_file() and not f.is_symlink()) if p.is_dir() else p.stat().st_size
    print(p.name,n,round(n/1048576,3),'MiB')
PY
cat "$out/size.txt"
# Each round uses a new copy of the signed binaries, with separate inodes.
# OS security caches remain in place, as on an ordinary reinstall.
original="$app"
set -- 1 2 3
if [ "${A12_DAEMON_ONLY:-0}" = 1 ]; then set -- 1 2 3 4 5; fi
for i do
  app="$home/$i.app"
  cp -R "$original" "$app"
  codesign --verify --deep --strict "$app"
  ln -sfn "$app/Contents/Resources/ogma" "$home/runtime"
  offline go test -count=1 -v -run '^TestS7Daemon$' ./internal/iteration > "$out/daemon-$i.log"
done
# Enforce the daemon budget on every sample, independent of the child RSS.
if [ "${A12_DAEMON_ONLY:-0}" = 1 ]; then
  python3 - "$out" <<'PYTHON'
from pathlib import Path
import re, statistics, sys
samples = []
for i in range(1, 6):
    log = (Path(sys.argv[1]) / f"daemon-{i}.log").read_text()
    match = re.search(r"\bdaemon=(\d+\.\d+)MiB", log)
    if not match:
        sys.exit(f"Missing daemon RSS in sample {i}")
    samples.append(float(match[1]))
print("Daemon RSS (MiB)", samples, "median", statistics.median(samples))
if max(samples) > 28.5:
    sys.exit("Daemon exceeded 28.5 MiB after 10 seconds idle")
PYTHON
  exit 0
fi
# Optional comparison changes only the JS distribution. Keep the same
# executable, Bun flags, fixture and natural 10-second settling interval.
if [ "${A12_COMPARE:-0}" = 1 ]; then
  test -f "$PWD/../ogma/dist/ogma.mjs"
  ln -s "$PWD/../ogma/dist" "$home/baseline"
  offline env S7_AGENT="$home/runtime/bin/bun --smol $home/baseline/ogma.mjs" \
    go test -count=3 -v -run '^TestS7Daemon$' ./internal/iteration > "$out/baseline.log"
fi
offline go test -count=3 -v -run '^Test(StartupSample|LongSession)$' ./ogma > "$out/startup.log"
offline clang -O2 -fobjc-arc -framework Cocoa -framework WebKit scripts/s7/webkit.m -o "$home/webkit"
offline env A12_VISIBLE="${A12_VISIBLE:-0}" node scripts/s7/render.mjs > "$out/webkit.jsonl" 2>"$out/webkit.err"
python3 - "$out" <<'PY'
import json,sys,math
from pathlib import Path
p=Path(sys.argv[1])
for f in sorted(p.glob("daemon-*.log")):
    print(f.name,*(s.split()[-1] for s in f.read_text().splitlines() if "perf_test.go:" in s))
rows=(p/"webkit.jsonl").read_text().splitlines()
if len(rows)!=3:
    sys.exit("Missing WebKit samples")
for row in rows:
    r=json.loads(row)
    if any(len(r[k])!=n for k,n in [("input",24),("idle",30),("scroll",180),("stream",180)]):
        sys.exit("Incomplete frame series")
    if r["onscreen"] and (r["visibility"]!="visible" or r["visibilityChanges"]):
        sys.exit("Panel was hidden during sampling. Repeat the visible run.")
    print("panel_ms",round(r["panelReadyMs"],1),"input_p95_ms",sorted(r["input"])[math.ceil(.95*len(r["input"]))-1],
          *(f"{k}_slow={sum(v>33 for v in r[k])}/{len(r[k])}" for k in ("scroll","stream")))
PY
