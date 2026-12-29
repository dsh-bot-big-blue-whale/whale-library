#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.
"""Collect exact Ubuntu source packages for every bundled system component."""

import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def dsc_contents(dsc: Path) -> tuple[str, str, dict[str, str]]:
    source = version = ""
    checksums = {}
    section = ""
    for line in dsc.read_text(encoding="utf-8").splitlines():
        if line and not line[0].isspace():
            key, _, value = line.partition(":")
            section = key.strip()
            if section == "Source":
                source = value.strip()
            elif section == "Version":
                version = value.strip()
            continue
        if section == "Checksums-Sha256" and line.strip():
            fields = line.split()
            if len(fields) != 3:
                raise ValueError(f"invalid Checksums-Sha256 line in {dsc}: {line}")
            checksum, _, filename = fields
            if Path(filename).name != filename:
                raise ValueError(f"unsafe filename in {dsc}: {filename}")
            checksums[filename] = checksum
    if not source or not version or not checksums:
        raise ValueError(f"incomplete source descriptor: {dsc}")
    return source, version, checksums


def validate_source_directory(directory: Path) -> tuple[str, str, dict[str, str]]:
    descriptors = list(directory.glob("*.dsc"))
    if len(descriptors) != 1:
        raise ValueError(f"expected one .dsc in {directory}, found {len(descriptors)}")
    dsc = descriptors[0]
    source, version, checksums = dsc_contents(dsc)
    for filename, expected in checksums.items():
        path = directory / filename
        if not path.is_file() or sha256(path) != expected:
            raise ValueError(f"source checksum mismatch: {path}")
    checksums[dsc.name] = sha256(dsc)
    return source, version, checksums


def package_set(appdir: Path) -> dict[tuple[str, str], list[str]]:
    grouped = {}
    for copyright_path in sorted((appdir / "usr" / "share" / "doc").glob("*/copyright")):
        binary = copyright_path.parent.name.split(":", 1)[0]
        if binary == "whale-library":
            continue
        result = subprocess.run(
            ["dpkg-query", "-W", "-f=${Source}\t${Package}\t${Version}\n", binary],
            text=True, capture_output=True, check=True,
        )
        source, package, version = result.stdout.rstrip("\n").split("\t")
        if not source:
            source = package
        if " (" in source:
            source = source.split(" (", 1)[0]
        grouped.setdefault((source, version), []).append(package)
    return grouped


def fetch_sources(cache: Path, source: str, version: str) -> Path:
    cache.mkdir(parents=True, exist_ok=True)
    directory = cache / re.sub(r"[^A-Za-z0-9_.+-]", "_", source + "-" + version)
    directory.mkdir(mode=0o755, exist_ok=True)
    try:
        validate_source_directory(directory)
    except ValueError:
        directory.chmod(0o755)
        try:
            subprocess.run(
                ["apt-get", "source", "--download-only", f"{source}={version}"],
                cwd=directory, check=True,
            )
        except subprocess.CalledProcessError:
            if ":" not in version:
                raise
            # A few binary packages carry an epoch that the source index omits.
            # The .dsc itself is validated below and both versions are recorded.
            subprocess.run(
                ["apt-get", "source", "--download-only", f"{source}={version.split(':', 1)[1]}"],
                cwd=directory, check=True,
            )
    return directory


def add_archive_file(archive: tarfile.TarFile, path: Path, name: str) -> None:
    data = path.read_bytes()
    info = tarfile.TarInfo(name)
    info.size = len(data)
    info.mode = 0o644
    info.mtime = 0
    info.uid = info.gid = 0
    info.uname = info.gname = "root"
    archive.addfile(info, io.BytesIO(data))


def collect(appdir: Path, cache: Path, output: Path, version: str) -> int:
    packages = package_set(appdir)
    if not packages:
        raise ValueError("no bundled system packages found")
    manifest = []
    source_files = []
    for (source, source_version), binaries in sorted(packages.items()):
        directory = fetch_sources(cache, source, source_version)
        actual_source, actual_version, checksums = validate_source_directory(directory)
        expected_source_version = source_version.split(":", 1)[-1]
        if actual_source != source or actual_version not in {source_version, expected_source_version}:
            raise ValueError(f"source version mismatch: requested {source}={source_version}, found {actual_source}={actual_version}")
        manifest.append({
            "source": source,
            "version": actual_version,
            "binary_version": source_version,
            "binary_packages": sorted(binaries),
            "files": checksums,
        })
        source_files.append((directory, source, actual_version, checksums))
    output.parent.mkdir(parents=True, exist_ok=True)
    prefix = f"whale-library-{version}-system-third-party"
    with tarfile.open(output, "w:xz", format=tarfile.PAX_FORMAT) as archive:
        manifest_path = cache / "MANIFEST.json"
        manifest_path.write_text(json.dumps(manifest, ensure_ascii=False, indent=2, sort_keys=True) + "\n", encoding="utf-8")
        add_archive_file(archive, manifest_path, f"{prefix}/MANIFEST.json")
        readme_path = cache / "README.txt"
        readme_path.write_text(
            "Corresponding system-library sources for Whale Library\n"
            "======================================================\n\n"
            "This archive contains the exact Ubuntu source packages for the binary\n"
            "packages recorded in MANIFEST.json. It is the corresponding source\n"
            "delivery itself, not merely an offer to download source later.\n\n"
            "For each packages/<source>/<version>/ directory, extract the .dsc\n"
            "with `dpkg-source -x <file.dsc> <build-directory>`. Install that\n"
            "source package's build dependencies with `apt-get build-dep\n"
            "<source>=<version>` on an Ubuntu system with deb-src enabled, then\n"
            "run `dpkg-buildpackage -us -uc -b` in the extracted source tree.\n"
            "The original component licenses are preserved; none of these\n"
            "third-party sources is relicensed under the application's GPLNC.\n",
            encoding="utf-8",
        )
        add_archive_file(archive, readme_path, f"{prefix}/README.txt")
        for directory, source, source_version, checksums in source_files:
            for filename in sorted(checksums):
                add_archive_file(archive, directory / filename, f"{prefix}/packages/{source}/{source_version}/{filename}")
    return len(manifest)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--appdir", type=Path, required=True)
    parser.add_argument("--cache", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--version", required=True)
    args = parser.parse_args()
    count = collect(args.appdir, args.cache, args.output, args.version)
    print(f"collected exact sources for {count} system source packages")


if __name__ == "__main__":
    main()
