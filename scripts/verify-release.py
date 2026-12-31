"""Compare a GitHub draft's assets, checksums and updater manifest before publishing."""

import base64
import binascii
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys

repo = "shqingda/versta"
if len(sys.argv) != 2 or not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", sys.argv[1]):
    raise SystemExit("Expected one vX.Y.Z release tag")
tag = sys.argv[1]
version = tag.removeprefix("v")
manifest = "update-darwin-arm64.json"
archive = f"versta-{version}-darwin-arm64.tar.gz"


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def gh(*args):
    return subprocess.check_output(["gh", "release", *args, "--repo", repo])


release = json.loads(gh("view", tag, "--json", "tagName,isDraft,isPrerelease,body,assets"))
require(release["isDraft"] and not release["isPrerelease"] and release["tagName"] == tag,
        f"Expected a draft for {tag}")
assets = {a["name"]: a for a in release["assets"]}
require(len(assets) == len(release["assets"]), "Duplicate release asset")
for asset in assets.values():
    require(asset["state"] == "uploaded" and type(asset["size"]) is int and asset["size"] > 0
            and re.fullmatch(r"sha256:[0-9a-f]{64}", asset.get("digest") or ""),
            "Incomplete upload or missing asset digest")


def download(name):
    require(name in assets, f"Missing release file {name}")
    data = gh("download", tag, "--pattern", name, "--output", "-")
    require(len(data) == assets[name]["size"] and assets[name]["digest"] == "sha256:" + hashlib.sha256(data).hexdigest(),
            f"Digest mismatch for {name}")
    return data


update = json.loads(download(manifest))
notes = Path("CHANGELOG.md").read_text().split(f"## {version}\n", 1)[1].split("\n## ", 1)[0].strip()
require(notes and notes == update["notes"].strip() == release["body"].strip(),
        "Release notes do not match CHANGELOG.md")
require(update["version"] == version, "Wrong updater version")
files = {archive, f"versta-{version}-arm64.dmg", "install.sh"}
base = f"https://github.com/{repo}/releases/download/{tag}/"


def check_update(item, name):
    require(name in assets and item["url"] == base + name and type(item["size"]) is int
            and item["size"] == assets[name]["size"], f"Invalid update entry for {name}")
    # Only the shape here. MyGo verifies signatures when installing.
    for field in ("signature", "signature2"):
        try:
            raw = base64.b64decode(item.get(field, ""), validate=True)
        except (binascii.Error, TypeError, ValueError):
            raw = b""
        require(len(raw) == 64, f"Malformed {field} for {name}")


check_update(update, archive)
for delta in update.get("deltas", []):
    previous = delta["from"]
    require(re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", previous)
            and tuple(map(int, previous.split("."))) < tuple(map(int, version.split("."))),
            "Invalid previous version")
    name = f"versta-{delta['from']}-to-{version}-darwin-arm64.delta"
    require(name not in files, "Duplicate delta")
    check_update(delta, name)
    files.add(name)

require(set(assets) == files | {manifest, "SHA256SUMS"}, "Unexpected or missing release files")
checksums = {}
for line in download("SHA256SUMS").decode().splitlines():
    digest, name = line.split()
    require(name not in checksums, "Duplicate checksum")
    checksums[name] = "sha256:" + digest
require(checksums == {name: assets[name]["digest"] for name in files},
        "GitHub asset digests do not match SHA256SUMS")
print(f"{tag}: checked {len(assets)} assets, update manifest and release notes")
