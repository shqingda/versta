"""Compare a GitHub draft's assets, checksums and updater manifest before publishing."""

import hashlib
import json
from pathlib import Path
import subprocess
import sys

repo = "shqingda/versta"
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


def download(name):
    data = gh("download", tag, "--pattern", name, "--output", "-")
    require(assets[name]["digest"] == "sha256:" + hashlib.sha256(data).hexdigest(),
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
    require(item["url"] == base + name and item["size"] == assets[name]["size"]
            and item["signature"] and item["signature2"], f"Invalid update entry for {name}")


check_update(update, archive)
for delta in update.get("deltas", []):
    name = f"versta-{delta['from']}-to-{version}-darwin-arm64.delta"
    check_update(delta, name)
    files.add(name)

require(set(assets) == files | {manifest, "SHA256SUMS"}, "Unexpected or missing release files")
for name, asset in assets.items():
    require(asset["state"] == "uploaded" and asset["size"] > 0, f"Incomplete upload of {name}")
checksums = {}
for line in download("SHA256SUMS").decode().splitlines():
    digest, name = line.split()
    checksums[name] = "sha256:" + digest
require(checksums == {name: assets[name]["digest"] for name in files},
        "GitHub asset digests do not match SHA256SUMS")
print(f"{tag}: checked {len(assets)} assets, update manifest and release notes")
