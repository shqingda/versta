# Sourced only by verify-a12.sh with A12_LAB=1. Never modify the app or module cache.
offline go build -trimpath -ldflags=-w -o "$home/probe" ./cmd/versta
offline go tool nm -size "$home/probe" > "$home/nm"
awk '$3=="T" {
  split($4,p,"/"); group=p[1]
  if (index($4,"/")==0) sub(/\..*/, "", group)
  if (group=="github.com" || group=="modernc.org") group=group "/" p[2]
  total[group]+=$2
} END {for (g in total) print total[g],g}' "$home/nm" | sort -rn | head -15 > "$out/text.txt"
offline env GODEBUG=inittrace=1 "$home/probe" --help 2>"$home/init" >/dev/null
sort -nrk8 "$home/init" | head -12 > "$out/init.txt"

# Counterfactual only. Leave the three XML lexers used in Go init functions.
# The resulting daemon lacks the full registry and must never be distributed.
sourcefile=$(offline go list -f '{{.Dir}}' github.com/alecthomas/chroma/v2/lexers)/lexers.go
cp -R "${sourcefile%/lexers/lexers.go}" "$home/chroma"
chmod -R u+w "$home/chroma"
cp go.mod "$home/lab.mod"
cp go.sum "$home/lab.sum"
offline go mod edit -modfile="$home/lab.mod" -replace="github.com/alecthomas/chroma/v2=$home/chroma"
python3 - "$sourcefile" "$home" <<'PY'
from pathlib import Path
import hashlib, sys
src, home = map(Path, sys.argv[1:])
data = src.read_bytes()
if hashlib.sha256(data).hexdigest() != 'c77fe8ccf12a296451235e9f1e78adfcf2432268d31ad2b25c80bd1c05b4bf9e':
    sys.exit('Chroma changed, review the experimental patch')
target = home / 'chroma/lexers/lexers.go'
target.write_text(data.decode().replace('"embed"', '"embed"\n\t"os"').replace(
    'reg.Register(chroma.MustNewXMLLexer', '''
    if len(os.Args)>1 && os.Args[1]=="--daemon" {
        switch path {
        case "embedded/dns.xml", "embedded/mysql.xml", "embedded/zed.xml":
        default: continue
        }
    }
    reg.Register(chroma.MustNewXMLLexer'''))
PY
offline go build -trimpath -ldflags='-s -w' -o "$home/current" ./cmd/versta
offline go build -trimpath -ldflags='-s -w' -modfile="$home/lab.mod" -o "$home/lean" ./cmd/versta
offline go test -c -o "$home/perf" ./internal/iteration
(
  cd internal/iteration
  for sample in current-1 lean-1 lean-2 current-2 current-3 lean-3; do
    offline env S7_DESKTOP="$home/${sample%-*}" "$home/perf" -test.run '^TestS7Daemon$' -test.v > "$out/$sample.log"
    grep 'daemon=' "$out/$sample.log"
  done
)
# Keep signing changes separate from strip savings.
mkdir "$home/resigned" "$home/stripped"
for variant in resigned stripped; do
  bin="$home/$variant/bun"
  cp "$home/runtime/bin/bun" "$bin"
  if [ "$variant" = stripped ]; then strip -x "$bin"; fi
  codesign --force --sign - "$bin"
  codesign --verify --strict "$bin"
done
for variant in runtime/bin resigned stripped; do
  bin="$home/$variant/bun"
  echo "$variant $(stat -f %z "$bin")"
  offline "$bin" --version
  otool -l "$bin" | grep -A3 'cmd LC_CODE_SIGNATURE'
done > "$out/bun.txt"
sed -i '' 's|runtime/bin/bun|stripped/bun|' "$home/agent"
offline go test -count=3 -v -run '^Test(StartupSample|LongSession|OgmaCrashDuringRunAndApproval)$' ./ogma > "$out/stripped.log"
tail -2 "$out/stripped.log"
test "$(grep -c '^--- PASS: Test' "$out/stripped.log")" -eq 9
