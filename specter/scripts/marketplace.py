#!/usr/bin/env python3
"""Prepare, check, publish or verify one Specter Marketplace package."""
import argparse
import gzip
import hashlib
import json
import re
import shutil
import subprocess
import sys
import tempfile
import urllib.error
import urllib.request
import xml.etree.ElementTree as ET
import zipfile
from pathlib import Path
from time import sleep

ROOT = Path(__file__).resolve().parents[1]
EXT = ROOT / "vscode-extension"
VSCE = EXT / "node_modules/.bin/vsce"
REPO = "Hanalyx/specter"
ID = "Hanalyx.specter-vscode"
PRE = "Microsoft.VisualStudio.Code.PreRelease"


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def output(*args):
    return subprocess.check_output(args, cwd=EXT, text=True, timeout=90).strip()


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def semver(version):
    part = r"(0|[1-9][0-9]*)"
    require(re.fullmatch(r"\.".join([part] * 3), version), "Expected X.Y.Z")
    return tuple(map(int, version.split(".")))


def listing():
    data = json.loads(output(VSCE, "show", ID, "--json"))
    require(data["publisher"]["publisherName"] == "Hanalyx" and
            data["extensionName"] == "specter-vscode", "Unexpected Marketplace identity")
    return data["versions"]


def channel(version, versions):
    target = semver(version)
    latest = max(semver(item["version"]) for item in versions)
    require(target > latest, "Version already published or superseded. Use verify.")
    return "pre-release" if target[0] > latest[0] else "stable"


def filename(version, kind):
    suffix = "-pre" if kind == "pre-release" else ""
    return f"specter-vscode-{version}{suffix}.vsix"


def inspect(path, version):
    with zipfile.ZipFile(path) as archive:
        names = archive.namelist()
        require(len(names) == len(set(names)), "Duplicate VSIX entries")
        manifest = ET.fromstring(archive.read("extension.vsixmanifest"))
        identities = manifest.findall("./{*}Metadata/{*}Identity")
        require(len(identities) == 1, "Expected one VSIX identity")
        ident = identities[0]
        pkg = json.loads(archive.read("extension/package.json"))
        require(ident.get("Publisher") == pkg["publisher"] == "Hanalyx" and
                ident.get("Id") == pkg["name"] == "specter-vscode" and
                ident.get("Version") == pkg["version"] == version,
                "Unexpected VSIX identity or version")
        flags = [p.get("Value") for p in manifest.iterfind("./{*}Metadata/{*}Properties/{*}Property")
                 if p.get("Id") == PRE]
        require(flags in ([], ["true"], ["false"]), "Invalid VSIX channel")
        return "pre-release" if flags == ["true"] else "stable"


def github(endpoint):
    return output("gh", "api", "-H", "Accept: application/vnd.github.raw+json",
                  f"repos/{REPO}/{endpoint}")


def release_commit(version):
    tag = f"v{version}"
    release = json.loads(github(f"releases/tags/{tag}"))
    require(release["tag_name"] == tag and release["published_at"] and
            not release["draft"] and not release["prerelease"], "CLI release unavailable")
    ref = json.loads(github(f"git/ref/tags/{tag}"))["object"]
    require(ref["type"] == "tag", "Expected an annotated release tag")
    target = json.loads(github(f"git/tags/{ref['sha']}"))["object"]
    require(target["type"] == "commit", "Release tag must point to a commit")
    return target["sha"]


def approval_text(version):
    return github(f"contents/specter/docs/release-testing/vscode-{version}.md?ref=main")


def approved(version, kind, path):
    text = approval_text(version)
    heading = f"{kind.capitalize()} sign-off"
    sections = re.split(r"(?m)^## ", text)
    matches = [s for s in sections[1:] if s.split("\n", 1)[0] == heading]
    require(len(matches) == 1, f"Expected one '## {heading}' on main")
    fields = {}
    for key, value in re.findall(r"(?m)^\| ([^|\n]+?) \| ([^|\n]*?) \|$", matches[0]):
        require(key not in fields, f"Duplicate review field: {key}")
        fields[key] = value.strip().strip("`")
    require(fields.get("Verifier", "").lower() not in ("", "pending", "tbd"), "Missing verifier")
    require(fields.get("Package") == path.name, "Package name differs from review")
    require(fields.get("SHA-256") == digest(path), "Package checksum differs from review")
    candidate = fields.get("Candidate", "")
    require(re.fullmatch(r"[0-9a-f]{40}", candidate), "Invalid candidate SHA")
    return candidate


def check_source(candidate, tag_commit):
    def tree(ref):
        return output("git", "rev-parse", f"{ref}:specter/vscode-extension")
    require(tree(candidate) == tree(tag_commit), "Reviewed extension differs from release")
    subprocess.run(["git", "merge-base", "--is-ancestor", candidate, tag_commit],
                   cwd=ROOT, check=True)


def upload(path, kind):
    args = [VSCE, "publish", "--packagePath", path]
    if kind == "pre-release":
        args.append("--pre-release")
    subprocess.run(args, cwd=EXT, check=True)


def download_digest(version):
    url = ("https://marketplace.visualstudio.com/_apis/public/gallery/publishers/"
           f"Hanalyx/vsextensions/specter-vscode/{version}/vspackage")
    with urllib.request.urlopen(url, timeout=45) as response:
        encoding = response.headers.get("Content-Encoding", "identity").lower()
        require(encoding in ("identity", "gzip"), "Unsupported Marketplace content encoding")
        # urllib leaves the HTTP gzip wrapper intact. Hash the actual VSIX.
        stream = gzip.GzipFile(fileobj=response, mode="rb") if encoding == "gzip" else response
        checksum = hashlib.sha256()
        with stream:
            for chunk in iter(lambda: stream.read(65536), b""):
                checksum.update(chunk)
        return checksum.hexdigest()


def verify(version, kind, expected):
    for attempt in range(12):
        if attempt:
            sleep(10)
        rows = [row for row in listing() if row["version"] == version]
        if not rows:
            continue
        for row in rows:
            flags = [p["value"] for p in row["properties"] if p["key"] == PRE]
            require(flags in ([], ["true"], ["false"]) and
                    (flags == ["true"]) == (kind == "pre-release"), "Listed channel mismatch")
        try:
            actual = download_digest(version)
        except urllib.error.HTTPError as err:
            if err.code == 404:
                continue
            raise
        require(actual == expected, "Downloaded package checksum mismatch")
        print(f"Verified {ID} {version} {kind} {expected}")
        print(f"https://marketplace.visualstudio.com/items?itemName={ID}")
        return
    raise ValueError("Listing pending. Retry verify without uploading.")


def run(mode, source, version):
    require(mode in ("check", "verify", "publish"), "Unexpected operation")
    semver(version)
    with tempfile.TemporaryDirectory() as tmp:
        # Check and publish the same private copy even if the input file changes.
        path = Path(tmp) / source.name
        shutil.copyfile(source, path)
        kind = inspect(path, version)
        require(path.name == filename(version, kind), "Unexpected VSIX filename")
        expected = digest(path)
        if mode != "verify":
            require(channel(version, listing()) == kind, "Wrong channel for this version")
        candidate = approved(version, kind, path)
        check_source(candidate, release_commit(version))
        print(f"Approved {ID} {version} {kind} {expected}", flush=True)
        if mode == "check":
            return
        if mode == "publish":
            print("If publication is interrupted, run verify before retrying.", flush=True)
            upload(path, kind)
        verify(version, kind, expected)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=["prepare", "check", "publish", "verify"])
    parser.add_argument("vsix", type=Path, nargs="?")
    args = parser.parse_args()
    pkg = json.loads((EXT / "package.json").read_text())
    version = pkg["version"]
    semver(version)
    require(output("node", "--version").startswith("v26."), "Use Node 26")
    require(output(VSCE, "--version") == pkg["devDependencies"]["@vscode/vsce"],
            "Run npm ci in vscode-extension to install the pinned vsce")
    if args.mode == "prepare":
        require(not args.vsix, "prepare takes no file argument")
        kind = channel(version, listing())
        commit = release_commit(version)
        check_source(commit, output("git", "rev-parse", "HEAD"))
        require(not output("git", "status", "--porcelain", "--", "."), "Dirty extension tree")
        target = ROOT / "dist" / filename(version, kind)
        target.parent.mkdir(exist_ok=True)
        require(not target.exists(), "VSIX already exists. Keep the reviewed copy.")
        # vsce invokes vscode:prepublish, which runs the extension build.
        flags = ["--pre-release"] if kind == "pre-release" else []
        subprocess.run([VSCE, "package", *flags, "--out", target], cwd=EXT, check=True)
        require(inspect(target, version) == kind, "Packaged channel mismatch")
        print(f"## {kind.capitalize()} sign-off\n\n| Review detail | Value |\n| --- | --- |")
        print("| Verifier |  |")
        print(f"| Candidate | {commit} |")
        print(f"| Package | {target.name} |\n| SHA-256 | {digest(target)} |")
        print(f"Review {target} in VS Code and record the live results before publishing.")
    else:
        require(args.vsix is not None, "Supply the exact reviewed VSIX")
        run(args.mode, args.vsix, version)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, KeyError, subprocess.SubprocessError, ET.ParseError,
            zipfile.BadZipFile) as err:
        sys.exit(f"Marketplace operation stopped: {err}")
