#!/usr/bin/env python3
"""Verify the six plugin-store packages and write a release SHA-256 manifest."""
import hashlib
from pathlib import Path, PurePosixPath
import re
import sys
import zipfile

directory = Path(sys.argv[1])
tag = sys.argv[2]
if not re.fullmatch(r"v[0-9]+(?:\.[0-9]+)+", tag):
    sys.exit(f"Invalid release tag: {tag}")

extensions = {"darwin": "dylib", "linux": "so", "windows": "dll"}
expected = {
    f"client-usage_{tag[1:]}_{os}_{arch}.zip": f"client-usage.{extension}"
    for os, extension in extensions.items()
    for arch in ("amd64", "arm64")
}
actual = {path.name for path in directory.glob("*.zip")}
if actual != expected.keys():
    sys.exit(f"Missing ZIPs: {sorted(expected.keys() - actual)}; unexpected ZIPs: {sorted(actual - expected.keys())}")

manifest = []
for name, library in sorted(expected.items()):
    package = directory / name
    digest = hashlib.sha256(package.read_bytes()).hexdigest()
    entry = f"{digest}  {name}"
    if (directory / f"{name}.sha256").read_text().strip() != entry:
        sys.exit(f"{name}: package checksum does not match")
    with zipfile.ZipFile(package) as archive:
        if archive.testzip() is not None:
            sys.exit(f"{name}: corrupt ZIP member")
        paths = archive.namelist()
        for path in paths:
            parsed = PurePosixPath(path)
            if parsed.is_absolute() or ".." in parsed.parts or "\\" in path or ":" in path:
                sys.exit(f"{name}: invalid ZIP path {path!r}")
        libraries = [path for path in paths if PurePosixPath(path).suffix.lower() in {".so", ".dylib", ".dll"}]
        if libraries != [library] or archive.getinfo(library).file_size == 0:
            sys.exit(f"{name}: expected only {library} at the ZIP root, found {libraries}")
    manifest.append(entry)

for name in ("management-client-usage.html", "cpamc-client-usage.patch", "UPGRADE.md"):
    asset = directory / name
    if not asset.is_file() or asset.stat().st_size == 0:
        sys.exit(f"Missing companion panel asset: {name}")
    manifest.append(f"{hashlib.sha256(asset.read_bytes()).hexdigest()}  {name}")

(directory / "checksums.txt").write_text("\n".join(manifest) + "\n")
print(f"Verified {len(expected)} packages and 3 companion panel files for {tag}")
