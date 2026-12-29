#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.
"""Complete the non-glibc ELF dependency closure omitted by linuxdeploy."""

import argparse
import os
from pathlib import Path
import re
import shutil
import subprocess


SYSTEM_RUNTIME = {
    "libc.so.6", "libm.so.6", "libdl.so.2", "libpthread.so.0", "librt.so.1",
    "libresolv.so.2", "libutil.so.1", "ld-linux-x86-64.so.2", "ld-linux-aarch64.so.1",
}


def ldd_libraries(executable: Path) -> set[Path]:
    result = subprocess.run(["ldd", str(executable)], text=True, capture_output=True, check=True)
    libraries = set()
    for line in result.stdout.splitlines():
        match = re.search(r"=>\s+(/\S+)", line)
        if match:
            candidate = Path(match.group(1))
            if candidate.name not in SYSTEM_RUNTIME:
                libraries.add(candidate)
    return libraries


def package_copyright(library: Path, appdir: Path) -> None:
    result = subprocess.run(["dpkg-query", "-S", str(library)], text=True, capture_output=True)
    if result.returncode:
        result = subprocess.run(["dpkg-query", "-S", "/usr" + str(library)], text=True, capture_output=True)
    if result.returncode or ": " not in result.stdout:
        raise RuntimeError(f"cannot identify copyright owner for {library}: {result.stderr.strip()}")
    package = result.stdout.split(": ", 1)[0].split(",")[0].split(":", 1)[0]
    copyright_path = Path("/usr/share/doc") / package / "copyright"
    if not copyright_path.is_file():
        raise RuntimeError(f"missing copyright file for {package}: {copyright_path}")
    destination = appdir / "usr" / "share" / "doc" / package / "copyright"
    destination.parent.mkdir(parents=True, exist_ok=True)
    if not destination.exists():
        shutil.copy2(copyright_path, destination)


def original_library(library: Path, appdir: Path) -> Path:
    try:
        library.relative_to(appdir)
    except ValueError:
        return library
    triplet = "x86_64-linux-gnu" if os.uname().machine == "x86_64" else "aarch64-linux-gnu"
    for directory in (Path("/usr/lib") / triplet, Path("/lib") / triplet, Path("/usr/lib"), Path("/lib")):
        candidate = directory / library.name
        if candidate.exists():
            return candidate
    raise RuntimeError(f"cannot map bundled library back to its Ubuntu source: {library}")


def collect(appdir: Path, roots: list[Path]) -> int:
    libdir = appdir / "usr" / "lib"
    libdir.mkdir(parents=True, exist_ok=True)
    queue = [root.resolve() for root in roots]
    visited = set()
    copied = 0
    while queue:
        executable = queue.pop(0)
        if executable in visited:
            continue
        visited.add(executable)
        for library in sorted(ldd_libraries(executable)):
            library = original_library(library, appdir)
            destination = libdir / library.name
            if not destination.exists() and not destination.is_symlink():
                shutil.copy2(library, destination)
                copied += 1
            package_copyright(library, appdir)
            if library not in visited:
                queue.append(library)
    return copied


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--appdir", type=Path, required=True)
    parser.add_argument("--root", type=Path, action="append", required=True)
    args = parser.parse_args()
    copied = collect(args.appdir, args.root)
    print(f"completed runtime closure with {copied} additional libraries")


if __name__ == "__main__":
    main()
