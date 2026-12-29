#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

"""Build a reproducible corresponding-source archive without local artifacts."""

from __future__ import annotations

import argparse
import io
from pathlib import Path, PurePosixPath
import tarfile


EXCLUDED_PARTS = {".git", "__pycache__", "bin", "dist", "work"}
SOURCE_SUFFIXES = {".go", ".js", ".mjs", ".cjs", ".css", ".html", ".txt", ".md", ".json", ".mod", ".sum", ".py", ".sh", ".svg", ".desktop", ".in", ".yml", ".yaml", ".conf"}
EXACT_FILES = {"LICENSE", "NOTICE", "go.mod", "go.sum", "README.md", ".gitignore", "packaging/AppRun", "packaging/copyright"}
LEGACY_LICENSE_MARKERS = (b"Perry" + b"Link", b"G" + b"PLNC", b"No " + b"Claude")
REQUIRED_FILES = (
    "LICENSE",
    "NOTICE",
    "go.mod",
    "go.sum",
    "cmd/library/main.go",
    "cmd/library/web/license.txt",
    "dsh-plugin/LICENSE",
    "dsh-plugin/NOTICE",
    "dsh-plugin/package.json",
    "dsh-plugin/package-lock.json",
    "packaging/SOURCE.txt",
    "packaging/README.md",
    "packaging/copyright",
)


def included(path: Path, root: Path) -> bool:
    relative = path.relative_to(root)
    if not path.is_file() or path.is_symlink() or any(part in EXCLUDED_PARTS for part in relative.parts):
        return False
    if relative.as_posix() in EXACT_FILES:
        return True
    if path.name in {"LICENSE", "NOTICE"}:
        return True
    if path.suffix == ".png":
        return relative.as_posix() == "packaging/whale-library.png"
    return path.suffix.lower() in SOURCE_SUFFIXES and not path.name.endswith("~")


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--source-root", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--version", required=True)
    args = parser.parse_args()
    root = args.source_root.resolve()
    output = args.output.resolve()
    if not args.version or any(character not in "0123456789.-" for character in args.version):
        raise SystemExit("unsupported version")
    if output == root or (root in output.parents and "dist" not in output.relative_to(root).parts):
        raise SystemExit("source archive must be outside the source tree or in its dist directory")
    output.parent.mkdir(parents=True, exist_ok=True)
    files = sorted(path for path in root.rglob("*") if included(path, root))
    missing = [name for name in REQUIRED_FILES if not (root / name).is_file()]
    if missing:
        raise SystemExit(f"incomplete source root; missing: {', '.join(missing)}")
    legal_copies = {
        "cmd/library/web/license.txt": "LICENSE",
        "dsh-plugin/LICENSE": "LICENSE",
        "dsh-plugin/NOTICE": "NOTICE",
    }
    mismatched = [name for name, canonical in legal_copies.items() if (root / name).read_bytes() != (root / canonical).read_bytes()]
    if mismatched:
        raise SystemExit(f"legal document mismatch: {', '.join(mismatched)}")
    legacy = [
        path.relative_to(root).as_posix()
        for path in files
        if any(marker in path.read_bytes() for marker in LEGACY_LICENSE_MARKERS)
    ]
    if legacy:
        raise SystemExit(f"legacy license marker in source: {', '.join(legacy)}")
    prefix = PurePosixPath(f"whale-library-{args.version}")
    with tarfile.open(output, "w:xz", format=tarfile.PAX_FORMAT) as archive:
        for path in files:
            data = path.read_bytes()
            name = str(prefix / PurePosixPath(path.relative_to(root).as_posix()))
            info = tarfile.TarInfo(name)
            info.size = len(data)
            info.mode = 0o755 if path.suffix in {".py", ".sh"} else 0o644
            info.mtime = 0
            info.uid = info.gid = 0
            info.uname = info.gname = "root"
            archive.addfile(info, io.BytesIO(data))
    print(f"source archive: {output} ({len(files)} files)")


if __name__ == "__main__":
    main()
