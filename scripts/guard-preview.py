"""Pin a disposable Versta source copy to its offline preview directory."""
import json
from pathlib import Path
import sys

root, dest = (Path(arg).resolve(strict=True) for arg in sys.argv[1:])
if root.parent != Path("/tmp").resolve() or not root.name.startswith(("v10.", "v13.")):
    sys.exit("expected a disposable staging root")
entry = dest / "cmd/versta/main.go"
if not entry.resolve(strict=True).is_relative_to(root) or entry.is_symlink():
    sys.exit("refusing to patch outside staging")
source = entry.read_text()
if source.count("func main() {") != 1 or "requirePreview()" in source:
    sys.exit("review preview entry point")
# The check must run even when Launch Services starts the app without the
# launcher's environment. It is not part of normal development or releases.
guard = r'''package main

import (
    "os"
    "path/filepath"
    "strings"
)

func requirePreview() {
    const root = ROOT_PATH
    resolve := func(path string) string {
        p, err := filepath.EvalSymlinks(path)
        if err != nil || !filepath.IsAbs(p) { return "" }
        return p
    }
    home := resolve(os.Getenv("HOME"))
    if os.Getenv("MYGO_GENERATE") != "" && home == filepath.Join(root, "home") {
        return
    }
    demo := resolve(os.Getenv("VERSTA_DEMO"))
    if !strings.HasPrefix(demo, root + "/") || home != filepath.Join(demo, "home") ||
        os.Getenv("VERSTA_DEMO_MODE") != "offline" || os.Getenv("OGMA_OFFLINE") != "1" ||
        !strings.HasPrefix(os.Getenv("VERSTA_PREVIEW_APP_ID"), "com.versta.preview.") {
        os.Exit(78)
    }
}
'''
with (entry.parent / "preview_guard.go").open("x") as f:
    f.write(guard.replace("ROOT_PATH", json.dumps(str(root))))
entry.write_text(source.replace("func main() {", "func main() {\n\trequirePreview()"))
