#!/bin/sh
# Usage: scripts/measure.sh [path/to/Versta.app]
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
export VERSTA_E2E_OGMA="${VERSTA_E2E_OGMA:-$HOME/Projects/ogma/dist/ogma.mjs}"
if [ "$#" -gt 0 ]; then
 app=$(cd "$1" && pwd)
 export VERSTA_E2E_OGMA="$app/Contents/Resources/ogma/ogma"
 export VERSTA_BUNDLED=1
 python3 - "$app" <<'PY'
from pathlib import Path
import sys
app=Path(sys.argv[1])
for item in [app,app/'Contents/Resources/ogma/ogma',*app.parent.glob('*.dmg'),*app.parent.glob('*.zip')]:
    paths=item.rglob('*') if item.is_dir() else [item]
    print(item.name,round(sum(p.stat().st_size for p in paths if p.is_file() and not p.is_symlink())/1048576,2),'MiB')
PY
fi
cd "$root"
test -f "$VERSTA_E2E_OGMA"
echo "Ogma: $VERSTA_E2E_OGMA"
VERSTA_MEASURE=1 go test -count=3 -v -run '^Test(StartupSample|LongSession)$' ./ogma
