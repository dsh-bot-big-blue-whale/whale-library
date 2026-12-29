#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.
"""Relocate WebKitGTK helper paths using Wails' documented AppImage method.

Algorithm reference: Wails v3.2.0 internal/appimage/webkit.go (MIT).
Only the NUL-terminated helper directory is rewritten. The injected-bundle
path deliberately remains absolute and is redirected by AppRun instead.
"""

import argparse
from pathlib import Path
import shutil


def relocate(appdir: Path, helper: Path) -> int:
    libdir = appdir / "usr" / "lib"
    helper = helper.resolve()
    if not helper.is_dir() or not helper.name.startswith("webkit"):
        raise ValueError(f"invalid WebKit helper directory: {helper}")
    target = libdir / helper.name
    target.parent.mkdir(parents=True, exist_ok=True)
    shutil.copytree(helper, target, symlinks=True, dirs_exist_ok=True)
    absolute = str(helper).encode() + b"\0"
    relative = b"././" + helper.name.encode() + b"/"
    if len(relative) >= len(absolute):
        raise ValueError("WebKit helper path is too short to relocate safely")
    relative += b"\0" * (len(absolute) - len(relative))
    changed = 0
    seen = set()
    for library in libdir.glob("libwebkit*gtk-*.so*"):
        resolved = library.resolve()
        if resolved in seen or not resolved.is_file():
            continue
        seen.add(resolved)
        data = resolved.read_bytes()
        if absolute not in data:
            continue
        patched = data.replace(absolute, relative)
        if len(patched) != len(data):
            raise ValueError("WebKit relocation changed the library size")
        resolved.write_bytes(patched)
        changed += 1
    if not changed:
        raise ValueError(f"no bundled WebKit library references {helper}")
    return changed


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--appdir", type=Path, required=True)
    parser.add_argument("--helper-dir", type=Path, required=True)
    args = parser.parse_args()
    changed = relocate(args.appdir, args.helper_dir)
    print(f"relocated WebKit helpers in {changed} library file(s)")


if __name__ == "__main__":
    main()
