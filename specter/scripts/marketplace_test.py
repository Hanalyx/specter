"""No network, installed publisher or credentials needed."""
import gzip
import io
import json
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest.mock import patch

import marketplace as mp

publish_command = mp.upload
download = mp.download_digest


class Marketplace(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.path = Path(self.tmp.name) / "specter-vscode-0.16.1.vsix"
        self.package()
        self.old = [{"version": "0.16.0", "properties": []}]
        self.new = [{"version": "0.16.1", "properties": []}] + self.old
        self.review = self.record()
        for name in ["approval_text", "listing", "upload", "download_digest", "sleep",
                     "release_commit", "check_source"]:
            mock = patch.object(mp, name)
            setattr(self, name, mock.start())
            self.addCleanup(mock.stop)
        self.approval_text.return_value = self.review
        self.listing.return_value = self.old
        self.download_digest.return_value = mp.digest(self.path)

    def package(self, publisher="Hanalyx", version="0.16.1", pre=False):
        props = '<Property Id="Microsoft.VisualStudio.Code.PreRelease" Value="true"/>' if pre else ''
        with zipfile.ZipFile(self.path, "w") as z:
            z.writestr("extension.vsixmanifest", f"""<PackageManifest><Metadata>
            <Identity Publisher="{publisher}" Id="specter-vscode" Version="{version}"/>
            <Properties>{props}</Properties></Metadata></PackageManifest>""")
            z.writestr("extension/package.json", json.dumps(
                dict(publisher=publisher, name="specter-vscode", version=version)))

    def record(self):
        return f"""## Stable sign-off

| Verifier | Release owner |
| Candidate | {'a'*40} |
| Package | {self.path.name} |
| SHA-256 | {mp.digest(self.path)} |
"""

    def run_helper(self, mode):
        mp.run(mode, self.path, "0.16.1")

    def test_channel(self):
        for v in ["0.16.1", "0.17.0"]:
            self.assertEqual(mp.channel(v, self.old), "stable")
        self.assertEqual(mp.channel("1.0.0", self.old), "pre-release")
        self.assertEqual(mp.channel("1.0.1", [{"version":"1.0.0"}]), "stable")
        for v in ["0.16.0", "0.15.9", "1.0", "1.2.3-rc1"]:
            with self.assertRaises(ValueError):
                mp.channel(v, self.old)
        with patch.object(mp.subprocess, "run") as runner:
            for kind, flags in [("stable", []), ("pre-release", ["--pre-release"])]:
                publish_command(self.path, kind)
                runner.assert_called_once_with(
                    [mp.VSCE, "publish", "--packagePath", self.path, *flags],
                    cwd=mp.EXT, check=True)
                runner.reset_mock()

    def test_approval(self):
        self.run_helper("check")
        for record in ["", self.review.replace("Stable", "Pre-release"),
                       self.review.replace(mp.digest(self.path), "0"*64),
                       self.review + self.review, self.review.replace("Release owner", "")]:
            self.approval_text.return_value = record
            with self.assertRaises(ValueError):
                self.run_helper("publish")
        for kwargs in [dict(publisher="Other"), dict(version="0.16.2"), dict(pre=True)]:
            self.package(**kwargs)
            self.approval_text.return_value = self.record()
            with self.assertRaises(ValueError):
                self.run_helper("publish")
        self.package()
        self.approval_text.return_value = self.record()
        self.release_commit.side_effect = ValueError("unreleased CLI")
        with self.assertRaises(ValueError):
            self.run_helper("publish")
        self.release_commit.side_effect = None
        self.check_source.side_effect = ValueError("different source tree")
        with self.assertRaises(ValueError):
            self.run_helper("publish")
        self.check_source.side_effect = None
        self.upload.assert_not_called()
        self.listing.side_effect = [self.old, self.new]
        self.download_digest.return_value = mp.digest(self.path)
        self.upload.side_effect = lambda p, c: self.assertEqual(
            (p.read_bytes(), c), (self.path.read_bytes(), "stable"))
        self.run_helper("publish")
        self.upload.assert_called_once()
        self.listing.side_effect = [self.old, self.new]
        self.download_digest.return_value = "0"*64
        self.upload.reset_mock()
        with self.assertRaisesRegex(ValueError, "checksum mismatch"):
            self.run_helper("publish")
        self.upload.assert_called_once()
        self.listing.side_effect = None
        self.listing.return_value = self.new
        with self.assertRaises(ValueError):
            self.run_helper("publish")
        self.upload.assert_called_once()

    def test_verification(self):
        package = self.path.read_bytes()
        for headers, body in [({}, package), ({"Content-Encoding": "gzip"}, gzip.compress(package))]:
            response = io.BytesIO(body)
            response.headers = headers
            with patch.object(mp.urllib.request, "urlopen", return_value=response):
                self.assertEqual(download("0.16.1"), mp.digest(self.path))
        self.listing.side_effect = [self.old, self.new]
        self.run_helper("verify")
        self.listing.side_effect = None
        self.listing.return_value = self.new
        self.download_digest.return_value = "0"*64
        with self.assertRaises(ValueError):
            self.run_helper("verify")
        self.new[0]["properties"] = [{"key": mp.PRE, "value": "true"}]
        with self.assertRaises(ValueError):
            self.run_helper("verify")
        self.upload.assert_not_called()
