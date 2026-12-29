#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

"""Build a reproducible corresponding-source archive without local artifacts."""

from __future__ import annotations

import argparse
import io
from pathlib import Path, PurePosixPath
import tarfile


EXCLUDED_PARTS = {".git", "__pycache__", "bin", "dist", "work"}
SOURCE_SUFFIXES = {".go", ".js", ".mjs", ".cjs", ".css", ".html", ".txt", ".md", ".json", ".mod", ".sum", ".py", ".sh", ".svg", ".desktop", ".in", ".yml", ".yaml", ".conf"}
EXACT_FILES = {"LICENSE", "NOTICE", "go.mod", "go.sum", "README.md", ".gitignore", "packaging/AppRun", "packaging/copyright"}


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
    required = [root / "LICENSE", root / "NOTICE", root / "go.mod", root / "go.sum", root / "cmd/library/main.go"]
    if any(not path.is_file() for path in required):
        raise SystemExit("incomplete source root")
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
