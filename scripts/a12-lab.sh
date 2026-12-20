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

# Compare the production matcher with upstream's eager registry. Only
# override the view import for the control build, never a module cache file.
python3 - "$home" <<'PYTHON'
from pathlib import Path
import json, sys
src = Path("view/highlight.go").resolve()
control = Path(sys.argv[1]) / "highlight.go"
local = '"github.com/shqingda/versta/internal/lexers"'
data = src.read_text()
if data.count(local) != 1:
    sys.exit("Review the Chroma control build after changes to view/highlight.go")
control.write_text(data.replace(local, '"github.com/alecthomas/chroma/v2/lexers"'))
(control.parent / "control.json").write_text(json.dumps({"Replace": {str(src):str(control)}}))
PYTHON
offline go build -trimpath -ldflags='-s -w' -o "$home/current" ./cmd/versta
offline go build -trimpath -ldflags='-s -w' -overlay="$home/control.json" -o "$home/eager" ./cmd/versta
offline go test -c -o "$home/perf" ./internal/iteration
(
  cd internal/iteration
  for sample in eager-1 current-1 current-2 eager-2 eager-3 current-3; do
    offline env S7_DESKTOP="$home/${sample%-*}" "$home/perf" -test.run '^TestS7Daemon$' -test.v > "$out/$sample.log"
    grep 'daemon=' "$out/$sample.log"
  done
)
