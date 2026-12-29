#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.
"""Collect exact Ubuntu source packages for every bundled system component."""

import argparse
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile
import urllib.request


GSTREAMER_BUILD_URL = "https://launchpad.net/~ubuntu-security-proposed/+archive/ubuntu/ppa/+build/34628686"
GSTREAMER_BUILDLOG_URL = GSTREAMER_BUILD_URL + "/+files/buildlog_ubuntu-noble-amd64.gstreamer1.0_1.24.2-1ubuntu0.3_BUILDING.txt.gz"
GSTREAMER_BUILDINFO_URL = GSTREAMER_BUILD_URL + "/+files/gstreamer1.0_1.24.2-1ubuntu0.3_amd64.buildinfo"
GSTREAMER_BUILDLOG_SHA256 = "a33c133c2e3d449638011eae19c8221e9007c6b744df736fc956a898d773c42f"
GSTREAMER_BUILDINFO_SHA256 = "28f9737cedc191b232e95d6ff100383fb1b4d6f2756ba195a33fabdc2f335f7b"
GSTREAMER_BISON_PACKAGE_VERSION = "2:3.8.2+dfsg-1ubuntu0.24.04.1"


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


def download(url: str) -> bytes:
    with urllib.request.urlopen(url, timeout=60) as response:
        return response.read()


def rebuild_gstreamer_bison_evidence(
    directory: Path,
    version: str,
    *,
    bison_executable: Path = Path("bison"),
    bison_package_version: str | None = None,
    fetcher=download,
) -> list[tuple[Path, str]]:
    if version != "1.24.2-1ubuntu0.3":
        raise ValueError(f"no pinned GStreamer/Bison evidence recipe for {version}")
    source, _, checksums = validate_source_directory(directory)
    if source != "gstreamer1.0":
        raise ValueError(f"unexpected GStreamer evidence source: {source}")
    originals = [name for name in checksums if name.endswith(".orig.tar.xz")]
    if len(originals) != 1:
        raise ValueError("expected exactly one GStreamer original source tarball")
    version_output = subprocess.run(
        [str(bison_executable), "--version"], text=True, capture_output=True, check=True,
    ).stdout
    if not version_output.startswith("bison (GNU Bison) 3.8.2\n"):
        raise ValueError("GStreamer parser rebuild requires GNU Bison 3.8.2")
    if bison_package_version is None:
        bison_package_version = subprocess.run(
            ["dpkg-query", "-W", "-f=${Version}", "bison"],
            text=True, capture_output=True, check=True,
        ).stdout.strip()
    if bison_package_version != GSTREAMER_BISON_PACKAGE_VERSION:
        raise ValueError(
            f"GStreamer parser rebuild requires Ubuntu bison {GSTREAMER_BISON_PACKAGE_VERSION}"
        )

    buildinfo = fetcher(GSTREAMER_BUILDINFO_URL)
    buildlog = fetcher(GSTREAMER_BUILDLOG_URL)
    if hashlib.sha256(buildinfo).hexdigest() != GSTREAMER_BUILDINFO_SHA256:
        raise ValueError("official GStreamer buildinfo checksum mismatch")
    if hashlib.sha256(buildlog).hexdigest() != GSTREAMER_BUILDLOG_SHA256:
        raise ValueError("official GStreamer buildlog checksum mismatch")
    buildinfo_text = buildinfo.decode("utf-8")
    if f"Source: gstreamer1.0\n" not in buildinfo_text or f"Version: {version}\n" not in buildinfo_text:
        raise ValueError("official GStreamer buildinfo does not match the source package")
    if f"bison (= {GSTREAMER_BISON_PACKAGE_VERSION})" not in buildinfo_text:
        raise ValueError("official GStreamer buildinfo lacks the pinned Bison package version")
    try:
        buildlog_text = gzip.decompress(buildlog).decode("utf-8")
    except (OSError, UnicodeDecodeError) as error:
        raise ValueError("official GStreamer buildlog is not valid gzip-compressed text") from error
    if "bison version 3.8.2" not in buildlog_text or "gen_grammar.py" not in buildlog_text:
        raise ValueError("official GStreamer buildlog lacks Bison parser-generation evidence")

    destination = directory / "bison-evidence"
    if destination.exists():
        raise ValueError(f"GStreamer/Bison evidence destination already exists: {destination}")
    with tempfile.TemporaryDirectory(prefix="gstreamer-bison-") as temporary:
        work = Path(temporary)
        with tarfile.open(directory / originals[0], "r:xz") as archive:
            for member_name, output_name in (
                ("gstreamer-1.24.2/gst/parse/gen_grammar.py.in", "gen_grammar.py.in"),
                ("gstreamer-1.24.2/gst/parse/grammar.y.in", "grammar.y.in"),
            ):
                member = archive.getmember(member_name)
                contents = archive.extractfile(member)
                if contents is None:
                    raise ValueError(f"cannot read GStreamer parser input: {member_name}")
                (work / output_name).write_bytes(contents.read())
        gen_grammar = (work / "gen_grammar.py.in").read_text(encoding="utf-8")
        gen_grammar = gen_grammar.replace("@BISON@", "bison").replace("@BISON_ARGS@", "")
        (work / "gen_grammar.py").write_text(gen_grammar, encoding="utf-8")
        grammar = (work / "grammar.y.in").read_text(encoding="utf-8")
        grammar = grammar.replace("@BISON_PURE_PARSER@", "%define api.pure full")
        (work / "grammar.y").write_text(grammar, encoding="utf-8")
        environment = os.environ.copy()
        executable = bison_executable.resolve() if bison_executable.is_file() else Path(shutil.which("bison") or "bison")
        if executable.parent.is_dir():
            environment["PATH"] = str(executable.parent) + os.pathsep + environment.get("PATH", "")
        subprocess.run(
            ["python3", "gen_grammar.py", "grammar.tab.c", "grammar.tab.h", "grammar.y"],
            cwd=work, env=environment, check=True,
        )
        for name in ("grammar.tab.c", "grammar.tab.h"):
            if not (work / name).is_file():
                raise ValueError(f"Bison did not generate required GStreamer evidence: {name}")

        evidence = work / "evidence"
        payloads = {
            "rebuilt/gen_grammar.py": (work / "gen_grammar.py").read_bytes(),
            "rebuilt/grammar.y": (work / "grammar.y").read_bytes(),
            "rebuilt/grammar.tab.c": (work / "grammar.tab.c").read_bytes(),
            "rebuilt/grammar.tab.h": (work / "grammar.tab.h").read_bytes(),
            f"official/{Path(GSTREAMER_BUILDINFO_URL).name}": buildinfo,
            f"official/{Path(GSTREAMER_BUILDLOG_URL).name}": buildlog,
        }
        if (work / "grammar.output").is_file():
            payloads["rebuilt/grammar.output"] = (work / "grammar.output").read_bytes()
        payloads["README.txt"] = (
            "GStreamer/Bison generated-parser evidence\n"
            "===========================================\n\n"
            "The files under rebuilt/ were generated in an isolated temporary directory\n"
            "from the exact gstreamer1.0 1.24.2 source package with GNU Bison 3.8.2\n"
            f"from Ubuntu package bison {GSTREAMER_BISON_PACKAGE_VERSION}.\n"
            "They are rebuilt evidence, not Ubuntu build-directory originals.\n"
            "Launchpad publishes the official buildinfo and buildlog under official/,\n"
            "but not the original generated grammar.tab.c and grammar.tab.h files.\n\n"
            "Rebuild command (run in the directory containing the reconstructed inputs):\n"
            "  python3 gen_grammar.py grammar.tab.c grammar.tab.h grammar.y\n"
            "The reconstructed gen_grammar.py invokes:\n"
            "  bison -d -v -ppriv_gst_parse_yy grammar.y -o grammar.tab.c\n\n"
            f"Official Ubuntu build: {GSTREAMER_BUILD_URL}\n"
            "The official buildlog records generation and compilation of grammar.tab.c\n"
            "into libgstreamer. The Bison exception does not relicense all of GStreamer.\n"
        ).encode("utf-8")
        for name, data in payloads.items():
            path = evidence / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
        provenance = {
            "source": "gstreamer1.0",
            "version": version,
            "generated_files": {
                "origin": "rebuilt-not-ubuntu-build-directory-originals",
                "bison_version": "3.8.2",
                "bison_package_version": bison_package_version,
                "command": "python3 gen_grammar.py grammar.tab.c grammar.tab.h grammar.y",
                "bison_command": "bison -d -v -ppriv_gst_parse_yy grammar.y -o grammar.tab.c",
            },
            "official_build": {
                "url": GSTREAMER_BUILD_URL,
                "buildinfo_url": GSTREAMER_BUILDINFO_URL,
                "buildinfo_sha256": GSTREAMER_BUILDINFO_SHA256,
                "buildlog_url": GSTREAMER_BUILDLOG_URL,
                "buildlog_sha256": GSTREAMER_BUILDLOG_SHA256,
            },
            "files": {
                name: hashlib.sha256(data).hexdigest()
                for name, data in sorted(payloads.items())
            },
        }
        (evidence / "PROVENANCE.json").write_text(
            json.dumps(provenance, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
            encoding="utf-8",
        )
        shutil.copytree(evidence, destination)
    return validate_gstreamer_bison_evidence(directory, version)


def validate_gstreamer_bison_evidence(directory: Path, version: str) -> list[tuple[Path, str]]:
    root = directory / "bison-evidence"
    provenance_path = root / "PROVENANCE.json"
    if not provenance_path.is_file():
        raise ValueError(f"missing GStreamer/Bison evidence: {provenance_path}")
    provenance = json.loads(provenance_path.read_text(encoding="utf-8"))
    if provenance.get("source") != "gstreamer1.0" or provenance.get("version") != version:
        raise ValueError("GStreamer/Bison evidence source version mismatch")
    generated = provenance.get("generated_files", {})
    if generated.get("origin") != "rebuilt-not-ubuntu-build-directory-originals":
        raise ValueError("GStreamer/Bison generated-file origin is missing or unsupported")
    expected_generated = {
        "bison_version": "3.8.2",
        "bison_package_version": GSTREAMER_BISON_PACKAGE_VERSION,
        "command": "python3 gen_grammar.py grammar.tab.c grammar.tab.h grammar.y",
        "bison_command": "bison -d -v -ppriv_gst_parse_yy grammar.y -o grammar.tab.c",
    }
    if any(generated.get(key) != value for key, value in expected_generated.items()):
        raise ValueError("exact GStreamer/Bison rebuild metadata is required")
    files = provenance.get("files")
    if not isinstance(files, dict):
        raise ValueError("GStreamer/Bison evidence has no file checksums")
    official = provenance.get("official_build", {})
    buildinfo_name = f"official/{Path(GSTREAMER_BUILDINFO_URL).name}"
    buildlog_name = f"official/{Path(GSTREAMER_BUILDLOG_URL).name}"
    if (
        official.get("url") != GSTREAMER_BUILD_URL
        or official.get("buildinfo_url") != GSTREAMER_BUILDINFO_URL
        or official.get("buildlog_url") != GSTREAMER_BUILDLOG_URL
        or official.get("buildinfo_sha256") != files.get(buildinfo_name)
        or official.get("buildlog_sha256") != files.get(buildlog_name)
    ):
        raise ValueError("official GStreamer build metadata mismatch")
    required = {
        "README.txt",
        "rebuilt/gen_grammar.py",
        "rebuilt/grammar.y",
        "rebuilt/grammar.tab.c",
        "rebuilt/grammar.tab.h",
        buildinfo_name,
        buildlog_name,
    }
    required.update(files)
    evidence = []
    for name in sorted(required):
        relative = Path(name)
        if (
            not isinstance(name, str)
            or not name
            or name == "PROVENANCE.json"
            or relative.is_absolute()
            or relative.as_posix() != name
            or "\\" in name
            or any(part in {".", ".."} for part in relative.parts)
        ):
            raise ValueError(f"unsafe GStreamer/Bison evidence path: {name}")
        path = root / name
        if path.is_symlink() or not path.is_file():
            raise ValueError(f"missing GStreamer/Bison evidence file: {path}")
        if name in files and sha256(path) != files[name]:
            raise ValueError(f"GStreamer/Bison evidence checksum mismatch: {path}")
        evidence.append((path, name))
    evidence.append((provenance_path, "PROVENANCE.json"))
    private_path = re.compile(rb"/(?:home|root|tmp|Users)/")
    local_anchors = {str(directory.resolve()).encode(), str(Path.home().resolve()).encode()}
    for path, name in evidence:
        data = path.read_bytes()
        if (not name.startswith("official/") and private_path.search(data)) or any(
            anchor and anchor in data for anchor in local_anchors
        ):
            raise ValueError(f"GStreamer/Bison evidence contains a private path: {name}")
    return evidence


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
        evidence = []
        if source == "gstreamer1.0":
            if not (directory / "bison-evidence" / "PROVENANCE.json").is_file():
                rebuild_gstreamer_bison_evidence(directory, actual_version)
            evidence = validate_gstreamer_bison_evidence(directory, actual_version)
        manifest.append({
            "source": source,
            "version": actual_version,
            "binary_version": source_version,
            "binary_packages": sorted(binaries),
            "files": checksums,
        })
        source_files.append((directory, source, actual_version, checksums, evidence))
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
            "third-party sources is relicensed under the application's MITNC.\n",
            encoding="utf-8",
        )
        add_archive_file(archive, readme_path, f"{prefix}/README.txt")
        for directory, source, source_version, checksums, evidence in source_files:
            for filename in sorted(checksums):
                add_archive_file(archive, directory / filename, f"{prefix}/packages/{source}/{source_version}/{filename}")
            for path, name in evidence:
                add_archive_file(
                    archive, path,
                    f"{prefix}/packages/{source}/{source_version}/bison-evidence/{name}",
                )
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
