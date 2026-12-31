"""Offline checks for verify-release.py. No repository, updater key or gh required."""

import base64
import hashlib
import json
from pathlib import Path
import runpy
import sys
import unittest
from unittest.mock import patch


class DraftTest(unittest.TestCase):
    def setUp(self):
        self.archive = "versta-1.1.0-darwin-arm64.tar.gz"
        self.delta = "versta-1.0.0-to-1.1.0-darwin-arm64.delta"
        self.files = {
            self.archive: b"archive", self.delta: b"patch",
            "versta-1.1.0-arm64.dmg": b"image", "install.sh": b"script",
        }
        self.extra_sums = ""
        self.draft = dict(tagName="v1.1.0", isDraft=True, isPrerelease=False, body="Notes")

        def entry(name):
            url = "https://github.com/shqingda/versta/releases/download/v1.1.0/" + name
            sample = base64.b64encode(b"x" * 64).decode()
            return dict(url=url, size=len(self.files[name]), signature=sample, signature2=sample)

        self.update = dict(version="1.1.0", notes="Notes", deltas=[{"from": "1.0.0", **entry(self.delta)}],
                           **entry(self.archive))

    def verify(self, *, duplicate=False, truncated=False):
        def digest(data):
            return hashlib.sha256(data).hexdigest()

        sums = "".join(f"{digest(data)}  {name}\n" for name, data in self.files.items())
        blobs = {**self.files, "SHA256SUMS": (sums + self.extra_sums).encode(),
                 "update-darwin-arm64.json": json.dumps(self.update).encode()}
        assets = [dict(name=name, size=len(data), state="uploaded", digest="sha256:" + digest(data))
                  for name, data in blobs.items()]
        if duplicate:
            assets.append(assets[0])

        def gh(args):
            self.assertEqual(args[:2], ["gh", "release"])
            if args[2] == "view":
                return json.dumps(dict(self.draft, assets=assets)).encode()
            self.assertEqual(args[2], "download")
            data = blobs[args[args.index("--pattern") + 1]]
            return data[:-1] if truncated else data

        with patch("subprocess.check_output", side_effect=gh), patch.object(sys, "argv", ["verify", "v1.1.0"]), \
                patch.object(Path, "read_text", return_value="## 1.1.0\nNotes\n## 1.0.0\nEarlier\n"):
            runpy.run_path(str(Path(__file__).with_name("verify-release.py")))

    def test_complete_draft(self):
        self.verify()

    def test_rejects_ambiguous_files(self):
        with self.assertRaisesRegex(SystemExit, "Duplicate release asset"):
            self.verify(duplicate=True)
        self.extra_sums = f"{hashlib.sha256(self.files[self.archive]).hexdigest()}  {self.archive}\n"
        with self.assertRaisesRegex(SystemExit, "Duplicate checksum"):
            self.verify()

    def test_rejects_incomplete_download(self):
        with self.assertRaisesRegex(SystemExit, "Digest mismatch"):
            self.verify(truncated=True)

    def test_rejects_invalid_updater_entries(self):
        self.update["signature2"] = "broken"
        with self.assertRaisesRegex(SystemExit, "Malformed signature2"):
            self.verify()
        self.update["signature2"] = self.update["signature"]
        self.update["deltas"][0]["from"] = "1.1.0"
        with self.assertRaisesRegex(SystemExit, "Invalid previous"):
            self.verify()

    def test_rejects_duplicate_delta(self):
        self.update["deltas"] *= 2
        with self.assertRaisesRegex(SystemExit, "Duplicate delta"):
            self.verify()


if __name__ == "__main__":
    unittest.main()
