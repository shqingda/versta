"""Refresh Chroma's native lexers and XML from the Go module pinned in go.mod."""
from pathlib import Path
import re
from subprocess import check_output, run
from tempfile import TemporaryDirectory
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED, ZIP_STORED

root = Path(__file__).resolve().parent
module = "github.com/alecthomas/chroma/v2"
source = Path(check_output(["go", "list", "-m", "-f", "{{.Dir}}", module],
                           cwd=root, text=True).strip())
lexers = source / "lexers"
hooks = {"dns": "initDNS", "mysql": "initMySQL", "zed": "initZed"}
header = b"// Code generated from Chroma by generate.py; DO NOT EDIT.\n"

with TemporaryDirectory(dir=root) as directory:
    stage = Path(directory)
    registry = "upstream_lexers.go"
    (stage / registry).write_bytes((root / registry).read_bytes())
    native_xml = set()
    for path in sorted(lexers.glob("*.go")):
        if path.name == "lexers.go" or path.name.endswith("_test.go"):
            continue
        data = path.read_bytes()
        native_xml.update(re.findall(r'"(embedded/[^"]+\.xml)"', data.decode()))
        # These analysers call Get at init. Run them after native registration.
        if hook := hooks.get(path.stem):
            data = data.replace(b"func init()", f"func {hook}()".encode())
        if b"func init()" in data:
            raise ValueError(f"Review new Chroma init hook in {path}")
        (stage / f"upstream_{path.stem}_gen.go").write_bytes(data)

    # Native lexers open a handful of configs at init. Store those verbatim
    # so the daemon doesn't initialize the DEFLATE reader or its buffers.
    with ZipFile(stage / "embedded.zip", "w") as archive:
        for path in sorted((lexers / "embedded").glob("*.xml")):
            name = "embedded/" + path.name
            method = ZIP_STORED if name in native_xml else ZIP_DEFLATED
            archive.writestr(ZipInfo(name), path.read_bytes(), method)

    # Outside Chroma's own module, Rule and Token literals require field names.
    run(["go", "vet", "-composites", "-fix", "."], cwd=stage, check=True)
    run(["go", "vet", "."], cwd=stage, check=True)
    for old in root.glob("upstream_*_gen.go"):
        if not (stage / old.name).exists():
            old.unlink()
    for path in stage.glob("upstream_*_gen.go"):
        (root / path.name).write_bytes(header + path.read_bytes())
    (root / "COPYING").write_bytes((source / "COPYING").read_bytes())
    (stage / "embedded.zip").replace(root / "embedded.zip")
