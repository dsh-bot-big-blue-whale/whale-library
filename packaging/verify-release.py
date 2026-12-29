#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

"""Verify unpacked deb/AppImage contents without scanning compressed bytes."""

from __future__ import annotations

import argparse
import configparser
import hashlib
import json
import os
from pathlib import Path
from pathlib import PurePosixPath
import shutil
import stat
import subprocess
import tempfile
import tarfile
import xml.etree.ElementTree as ET


PRIVATE_MARKERS = (
    b"/" + b"home" + b"/",
    b"/" + b"root" + b"/",
    b"/" + b"Users" + b"/",
    b"\\" + b"Users" + b"\\",
    b"192." + b"168.",
)
LEGACY_LICENSE_MARKERS = (
    b"Perry" + b"Link",
    b"G" + b"PLNC",
    b"No " + b"Claude",
)
FORBIDDEN_SUFFIXES = {
    ".sqlite",
    ".sqlite3",
    ".db",
    ".tsv",
    ".list",
    ".epub",
    ".pdf",
    ".mobi",
    ".azw",
    ".azw3",
    ".cbz",
    ".png",
    ".jpg",
    ".jpeg",
    ".webp",
    ".gif",
}
RELEASE_ICON_PATHS = {
    "whale-library.png",
    "usr/share/icons/hicolor/256x256/apps/whale-library.png",
}
PUBLIC_ICON_PREFIXES = ("usr/share/icons/Adwaita/", "usr/share/icons/hicolor/")

# Public examples embedded by upstream GTK/GNOME, not release-host paths.
# Each exception is limited to its exact public file and context string.
PUBLIC_THIRD_PARTY_MARKERS = {
    "usr/lib/libgtk-3.so.0": (
        b"/" + b"home" + b"/sam/dev/RESOURCES/",
        b"/" + b"home" + b"/jimmac/Projects/gtk/",
        b"192." + b"168.0.1",
    ),
    "usr/share/glib-2.0/schemas/org.gnome.system.proxy.gschema.xml": (
        b"192." + b"168.0.0/24",
    ),
}


def private_markers() -> tuple[bytes, ...]:
    markers = list(PRIVATE_MARKERS)
    filename = os.environ.get("WHALE_PRIVATE_MARKERS_FILE")
    if filename:
        values = json.loads(Path(filename).read_text(encoding="utf-8"))
        if not isinstance(values, list) or any(not isinstance(value, str) or not value for value in values):
            raise ValueError("private markers file must contain a JSON list of nonempty strings")
        markers.extend(value.encode("utf-8") for value in values)
    return tuple(markers)


def add_error(errors: list[str], label: str, message: str) -> None:
    errors.append(f"{label}: {message}")


def executable(path: Path) -> bool:
    return path.is_file() and bool(path.stat().st_mode & stat.S_IXUSR)


def scan_tree(root: Path, label: str, errors: list[str]) -> int:
    count = 0
    for path in sorted(root.rglob("*")):
        relative = path.relative_to(root)
        display = str(relative)
        if path.is_symlink():
            target = os.readlink(path)
            if os.path.isabs(target):
                add_error(errors, label, f"absolute symlink: {display} -> {target}")
                continue
            resolved = (path.parent / target).resolve()
            if resolved != root.resolve() and root.resolve() not in resolved.parents:
                add_error(errors, label, f"symlink escapes package: {display} -> {target}")
            continue
        if not path.is_file():
            if not path.is_dir():
                add_error(errors, label, f"unexpected special file: {display}")
            continue
        count += 1
        allowed_icon = display in RELEASE_ICON_PATHS or display.startswith(PUBLIC_ICON_PREFIXES)
        if path.suffix.lower() in FORBIDDEN_SUFFIXES and not allowed_icon:
            add_error(errors, label, f"forbidden data/screenshot file: {display}")
        if path.name == "settings.json":
            add_error(errors, label, f"personal configuration filename: {display}")
        data = path.read_bytes()
        if not data.startswith(b"\x7fELF"):
            if data.startswith(b"SQLite format 3\x00"):
                add_error(errors, label, f"SQLite database header: {display}")
            if data.startswith(b"\x89PNG\r\n\x1a\n") and not allowed_icon:
                add_error(errors, label, f"PNG image header: {display}")
        for marker in LEGACY_LICENSE_MARKERS:
            if marker in data:
                add_error(errors, label, f"legacy license marker in {display}")
        for marker in private_markers():
            start = 0
            while True:
                offset = data.find(marker, start)
                if offset < 0:
                    break
                if not any(data.startswith(public, offset) for public in PUBLIC_THIRD_PARTY_MARKERS.get(display, ())):
                    context = data[max(0, offset - 36) : offset + len(marker) + 72]
                    add_error(errors, label, f"private marker {marker!r} in {display}: {context!r}")
                start = offset + len(marker)
    return count


def check_elf(path: Path, label: str, errors: list[str]) -> None:
    with path.open("rb") as binary:
        header = binary.read(20)
    if len(header) < 20 or not header.startswith(b"\x7fELF"):
        add_error(errors, label, f"not an ELF binary: {path.name}")
        return
    if header[4] != 2 or header[5] != 1 or int.from_bytes(header[18:20], "little") != 62:
        add_error(errors, label, f"not a little-endian Linux amd64 ELF binary: {path.name}")


def check_desktop(path: Path, expected_exec: str, terminal: bool, label: str, errors: list[str]) -> None:
    parser = configparser.ConfigParser(interpolation=None)
    parser.optionxform = str
    try:
        with path.open(encoding="utf-8") as desktop:
            parser.read_file(desktop)
        section = parser["Desktop Entry"]
        actual_exec = section.get("Exec", "")
        actual_terminal = section.get("Terminal", "")
        if actual_exec != expected_exec:
            add_error(errors, label, f"{path.name}: Exec={actual_exec!r}, expected {expected_exec!r}")
        if actual_terminal != str(terminal).lower():
            add_error(errors, label, f"{path.name}: Terminal must be {str(terminal).lower()}")
        if section.get("Icon", "") != "whale-library":
            add_error(errors, label, f"{path.name}: unexpected icon name")
    except (KeyError, configparser.Error) as error:
        add_error(errors, label, f"{path.name}: invalid desktop file: {error}")
    validator = shutil.which("desktop-file-validate")
    if validator:
        result = subprocess.run([validator, str(path)], text=True, capture_output=True)
        if result.returncode:
            add_error(errors, label, f"desktop-file-validate {path.name}: {result.stdout}{result.stderr}")


def check_svg(path: Path, label: str, errors: list[str]) -> None:
    try:
        root = ET.parse(path).getroot()
        if root.tag.rsplit("}", 1)[-1] != "svg":
            raise ValueError("root element is not svg")
        for element in root.iter():
            name = element.tag.rsplit("}", 1)[-1]
            if name in {"script", "image", "foreignObject"}:
                raise ValueError(f"active or embedded external content: {name}")
            for attribute, value in element.attrib.items():
                if attribute.rsplit("}", 1)[-1] == "href" and not value.startswith("#"):
                    raise ValueError(f"external SVG reference: {value}")
    except (ET.ParseError, OSError, ValueError) as error:
        add_error(errors, label, f"invalid standalone SVG: {error}")


def check_notices(root: Path, label: str, errors: list[str]) -> None:
    document_root = root / "usr/share/doc/whale-library"
    manifest_path = document_root / "third-party/MANIFEST.json"
    try:
        entries = json.loads(manifest_path.read_text(encoding="utf-8"))
        if not isinstance(entries, list):
            raise ValueError("MANIFEST.json is not a list")
        modules = set()
        for entry in entries:
            module = entry["module"]
            directory = Path(entry["notice_directory"])
            files = entry["notice_files"]
            modules.add(module)
            if directory.is_absolute() or ".." in directory.parts or not files:
                raise ValueError(f"unsafe or empty notice entry for {module}")
            for filename in files:
                notice = document_root / "third-party" / directory / filename
                if not notice.is_file() or Path(filename).name != filename:
                    raise ValueError(f"missing notice for {module}: {filename}")
        for required in ("github.com/wailsapp/wails/v2", "modernc.org/sqlite", "modernc.org/libc", "Go runtime"):
            if required not in modules:
                add_error(errors, label, f"third-party notices missing {required}")
        wails = next((entry for entry in entries if entry.get("module") == "github.com/wailsapp/wails/v2"), None)
        if wails:
            text = "\n".join(
                (document_root / "third-party" / wails["notice_directory"] / name).read_text(
                    encoding="utf-8", errors="replace"
                )
                for name in wails["notice_files"]
            )
            if "Permission is hereby granted" not in text or "MIT" not in text:
                add_error(errors, label, "Wails notice does not contain the expected MIT license text")
    except (OSError, ValueError, KeyError, TypeError, json.JSONDecodeError) as error:
        add_error(errors, label, f"invalid third-party notices: {error}")


def check_project_legal(root: Path, label: str, errors: list[str]) -> None:
    document_root = root / "usr/share/doc/whale-library"
    source_root = Path(__file__).resolve().parent.parent
    documents = {
        "LICENSE": "LICENSE",
        "NOTICE": "NOTICE",
        "SOURCE.txt": "packaging/SOURCE.txt",
        "README.packaging.md": "packaging/README.md",
        "copyright": "packaging/copyright",
    }
    for name, canonical_name in documents.items():
        installed = document_root / name
        canonical = source_root / canonical_name
        if not canonical.is_file():
            add_error(errors, label, f"canonical source document missing: {name} ({canonical_name})")
        elif not installed.is_file():
            add_error(errors, label, f"installed canonical document missing: {name}")
        elif installed.read_bytes() != canonical.read_bytes():
            add_error(errors, label, f"canonical MITNC document mismatch: {name}")


def check_web_version(command: list[str], sandbox: Path, label: str, errors: list[str]) -> None:
    home = sandbox / "home"
    config = sandbox / "config"
    cache = sandbox / "cache"
    for directory in (home, config, cache):
        directory.mkdir(parents=True, exist_ok=True)
    environment = os.environ.copy()
    environment.pop("LD_LIBRARY_PATH", None)
    environment.update(HOME=str(home), XDG_CONFIG_HOME=str(config), XDG_CACHE_HOME=str(cache))
    try:
        result = subprocess.run(
            command + ["--version"],
            text=True,
            capture_output=True,
            timeout=15,
            env=environment,
        )
        output = result.stdout + result.stderr
        if result.returncode or "whale-library-web" not in output or "go1.26.12" not in output:
            add_error(errors, label, f"web --version check failed: rc={result.returncode}, output={output!r}")
    except (OSError, subprocess.SubprocessError) as error:
        add_error(errors, label, f"cannot execute web --version: {error}")


def check_common(root: Path, sandbox: Path, label: str, errors: list[str]) -> int:
    required = (
        "usr/bin/whale-library",
        "usr/bin/whale-library-web",
        "usr/share/icons/hicolor/scalable/apps/whale-library.svg",
        "usr/share/doc/whale-library/copyright",
        "usr/share/doc/whale-library/LICENSE",
        "usr/share/doc/whale-library/NOTICE",
        "usr/share/doc/whale-library/SOURCE.txt",
        "usr/share/doc/whale-library/README.packaging.md",
        "usr/share/doc/whale-library/third-party/MANIFEST.json",
    )
    missing = False
    for name in required:
        if not (root / name).is_file():
            add_error(errors, label, f"missing required file: {name}")
            missing = True
    if missing:
        return scan_tree(root, label, errors)

    for name in ("whale-library", "whale-library-web"):
        binary = root / "usr/bin" / name
        if not executable(binary):
            add_error(errors, label, f"binary is not executable: {name}")
        check_elf(binary, label, errors)
    check_notices(root, label, errors)
    check_project_legal(root, label, errors)
    check_svg(root / "usr/share/icons/hicolor/scalable/apps/whale-library.svg", label, errors)
    check_web_version([str(root / "usr/bin/whale-library-web")], sandbox, label, errors)

    for daemon_path in (
        "etc/systemd",
        "usr/lib/systemd",
        "lib/systemd",
        "etc/init",
        "etc/init.d",
    ):
        if (root / daemon_path).exists():
            add_error(errors, label, f"daemon registration is forbidden: {daemon_path}")
    return scan_tree(root, label, errors)


def check_deb(deb: Path, temporary: Path, errors: list[str]) -> None:
    label = deb.name
    data = temporary / "data"
    control = temporary / "control"
    data.mkdir()
    control.mkdir()
    for arguments in (["dpkg-deb", "-x", str(deb), str(data)], ["dpkg-deb", "-e", str(deb), str(control)]):
        result = subprocess.run(arguments, text=True, capture_output=True)
        if result.returncode:
            raise ValueError(f"dpkg-deb extraction failed: {result.stdout}{result.stderr}")
    count = check_common(data, temporary / "sandbox", label, errors)
    count += scan_tree(control, label + " control", errors)

    check_desktop(data / "usr/share/applications/whale-library.desktop", "whale-library", False, label, errors)
    check_desktop(data / "usr/share/applications/whale-library-web.desktop", "whale-library-web", True, label, errors)

    control_files = {path.name for path in control.iterdir() if path.is_file()}
    if control_files != {"control"}:
        add_error(errors, label, f"unexpected maintainer scripts: {sorted(control_files - {'control'})}")
    fields = {}
    for line in (control / "control").read_text(encoding="utf-8").splitlines():
        if line and not line[0].isspace() and ":" in line:
            key, value = line.split(":", 1)
            fields[key] = value.strip()
    if fields.get("Package") != "whale-library" or fields.get("Architecture") != "amd64":
        add_error(errors, label, "deb Package/Architecture is incorrect")
    depends = fields.get("Depends", "")
    if "libwebkit2gtk-4.1-0" not in depends or "libgtk-3-0" not in depends:
        add_error(errors, label, f"deb Depends lacks GTK3/WebKit2GTK 4.1: {depends}")
    print(f"unpacked {label}: {count} files checked")


def check_appimage(appimage: Path, temporary: Path, errors: list[str]) -> None:
    label = appimage.name
    if not executable(appimage):
        raise ValueError("AppImage is not executable; cannot request --appimage-extract")
    environment = os.environ.copy()
    environment.pop("LD_LIBRARY_PATH", None)
    result = subprocess.run(
        [str(appimage), "--appimage-extract"],
        cwd=temporary,
        text=True,
        capture_output=True,
        timeout=120,
        env=environment,
    )
    if result.returncode:
        raise ValueError(f"--appimage-extract failed: {result.stdout}{result.stderr}")
    root = temporary / "squashfs-root"
    if not root.is_dir():
        raise ValueError("AppImage extraction did not create squashfs-root")
    count = check_common(root, temporary / "sandbox", label, errors)

    apprun = root / "AppRun"
    if not executable(apprun):
        add_error(errors, label, "AppRun is missing or not executable")
    else:
        text = apprun.read_text(encoding="utf-8")
        wrapped = root / "AppRun.wrapped"
        if wrapped.is_file():
            text += "\n" + wrapped.read_text(encoding="utf-8")
        if '"--web"' not in text or 'usr/bin/whale-library-web' not in text:
            add_error(errors, label, "AppRun lacks the explicit --web branch")
        if 'exec "$APPDIR/usr/bin/whale-library" "$@"' not in text and 'exec "$usr/bin/whale-library" "$@"' not in text:
            add_error(errors, label, "AppRun default does not exec the native binary")
        for required_text in ("WEBKIT_INJECTED_BUNDLE_PATH", "FONTCONFIG_FILE", 'cd "$usr/lib"', "LD_LIBRARY_PATH"):
            if required_text not in text:
                add_error(errors, label, f"AppRun lacks offline runtime setup: {required_text}")
        check_web_version([str(apprun), "--web"], temporary / "sandbox-apprun", label, errors)
    for name in ("whale-library.desktop", "whale-library.svg", ".DirIcon"):
        if not (root / name).exists():
            add_error(errors, label, f"missing AppImage root entry: {name}")
    for name in (
        "usr/lib/libwebkit2gtk-4.1.so.0",
        "usr/lib/webkit2gtk-4.1/WebKitWebProcess",
        "usr/lib/webkit2gtk-4.1/WebKitNetworkProcess",
        "usr/lib/webkit2gtk-4.1/WebKitGPUProcess",
        "usr/lib/webkit2gtk-4.1/injected-bundle/libwebkit2gtkinjectedbundle.so",
        "usr/lib/libEGL_mesa.so.0",
        "usr/lib/libGLX_mesa.so.0",
        "usr/lib/dri/libdril_dri.so",
        "usr/share/glvnd/egl_vendor.d/50_mesa.json",
        "usr/bin/bwrap",
        "usr/bin/xdg-dbus-proxy",
        "usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
        "usr/share/doc/fonts-noto-cjk/copyright",
        "etc/fonts/fonts.conf",
    ):
        if not (root / name).is_file():
            add_error(errors, label, f"offline AppImage is missing {name}")
    webkit = root / "usr/lib/libwebkit2gtk-4.1.so.0"
    if webkit.is_file():
        data = webkit.read_bytes()
        if b"././webkit2gtk-4.1/\x00" not in data:
            add_error(errors, label, "WebKit helper path was not relocated")
        if b"/usr/lib/x86_64-linux-gnu/webkit2gtk-4.1\x00" in data:
            add_error(errors, label, "WebKit still references the build-host helper directory")
    if not list((root / "usr/lib").glob("libgallium-*.so")):
        add_error(errors, label, "Mesa Gallium runtime is missing")
    for directory in ("usr/share/icons/Adwaita", "usr/share/icons/hicolor", "usr/share/mime"):
        if not (root / directory).is_dir():
            add_error(errors, label, f"GTK icon/MIME resources are missing: {directory}")
    check_desktop(root / "whale-library.desktop", "whale-library", False, label, errors)
    check_svg(root / "whale-library.svg", label, errors)
    print(f"unpacked {label}: {count} files checked")


def check_source_archive(archive_path: Path, errors: list[str]) -> None:
    required = {
        "LICENSE", "NOTICE", "README.md", "go.mod", "go.sum",
        "cmd/library/main.go", "cmd/library/web/app.js",
        "cmd/library/web/license.txt",
        "dsh-plugin/LICENSE", "dsh-plugin/NOTICE",
        "dsh-plugin/package.json", "dsh-plugin/package-lock.json",
        "packaging/build-release.sh", "packaging/build-source.py",
        "packaging/SOURCE.txt", "packaging/README.md", "packaging/copyright",
    }
    seen = set()
    contents = {}
    count = 0
    with tarfile.open(archive_path, "r:xz") as archive:
        for member in archive:
            path = PurePosixPath(member.name)
            if path.is_absolute() or ".." in path.parts or len(path.parts) < 2:
                add_error(errors, archive_path.name, f"unsafe source member: {member.name}")
                continue
            if not (member.isfile() or member.isdir()):
                add_error(errors, archive_path.name, f"unexpected link or special source member: {member.name}")
                continue
            if not member.isfile():
                continue
            relative = PurePosixPath(*path.parts[1:])
            relative_text = relative.as_posix()
            seen.add(relative_text)
            count += 1
            allowed_icon = relative_text == "packaging/whale-library.png"
            if relative.suffix.lower() in FORBIDDEN_SUFFIXES and not allowed_icon:
                add_error(errors, archive_path.name, f"private data or screenshot in source: {relative_text}")
            extracted = archive.extractfile(member)
            if extracted is None:
                add_error(errors, archive_path.name, f"unreadable source member: {member.name}")
                continue
            data = extracted.read()
            contents[relative_text] = data
            if data.startswith(b"SQLite format 3\x00"):
                add_error(errors, archive_path.name, f"SQLite database in source: {relative_text}")
            for marker in LEGACY_LICENSE_MARKERS:
                if marker in data:
                    add_error(errors, archive_path.name, f"legacy license marker in source member: {relative_text}")
            for marker in private_markers():
                if marker in data:
                    add_error(errors, archive_path.name, f"private marker in source member: {relative_text}")
    missing = sorted(required - seen)
    if missing:
        add_error(errors, archive_path.name, f"corresponding source is incomplete: {missing}")
    legal_documents = {
        "cmd/library/web/license.txt": "LICENSE",
        "dsh-plugin/LICENSE": "LICENSE",
        "dsh-plugin/NOTICE": "NOTICE",
    }
    for name, canonical_name in legal_documents.items():
        if name in contents and canonical_name in contents and contents[name] != contents[canonical_name]:
            add_error(errors, archive_path.name, f"source legal mismatch: {name} != {canonical_name}")
    for name in ("dsh-plugin/package.json", "dsh-plugin/package-lock.json"):
        if name not in contents:
            continue
        try:
            document = json.loads(contents[name])
            if name == "dsh-plugin/package.json":
                actual_license = document.get("license")
            else:
                actual_license = document["packages"][""]["license"]
        except (ValueError, KeyError, TypeError, AttributeError):
            actual_license = None
        if actual_license != "SEE LICENSE IN LICENSE":
            add_error(errors, archive_path.name, f"plugin package license mismatch: {name}")
    print(f"source archive {archive_path.name}: {count} files checked")


def check_system_source_archive(
    archive_path: Path, errors: list[str], expected_packages: set[str] | None = None
) -> None:
    count = 0
    with tarfile.open(archive_path, "r:xz") as archive:
        members = {member.name: member for member in archive if member.isfile()}
        manifest_names = [name for name in members if name.endswith("/MANIFEST.json")]
        if len(manifest_names) != 1:
            add_error(errors, archive_path.name, "system source archive must contain one MANIFEST.json")
            return
        try:
            manifest = json.loads(archive.extractfile(members[manifest_names[0]]).read().decode("utf-8"))
            required = {
                "libwebkit2gtk-4.1-0",
                "libgtk-3-0t64",
                "fonts-noto-cjk",
                "libjbig0",
                "hicolor-icon-theme",
            }
            present = {package for entry in manifest for package in entry["binary_packages"]}
            if not required <= present:
                add_error(errors, archive_path.name, f"system source manifest lacks {sorted(required - present)}")
            if expected_packages is not None and present != expected_packages:
                missing_packages = sorted(expected_packages - present)
                extra_packages = sorted(present - expected_packages)
                add_error(
                    errors,
                    archive_path.name,
                    "system source binary package set mismatch: "
                    f"missing={missing_packages}, extra={extra_packages}",
                )
            for entry in manifest:
                prefix = manifest_names[0].rsplit("/", 1)[0]
                for filename, expected in entry["files"].items():
                    name = f"{prefix}/packages/{entry['source']}/{entry['version']}/{filename}"
                    member = members.get(name)
                    if member is None:
                        add_error(errors, archive_path.name, f"missing system source file: {name}")
                        continue
                    data = archive.extractfile(member).read()
                    if hashlib.sha256(data).hexdigest() != expected:
                        add_error(errors, archive_path.name, f"system source checksum mismatch: {name}")
                    count += 1
        except (KeyError, TypeError, ValueError, json.JSONDecodeError) as error:
            add_error(errors, archive_path.name, f"invalid system source manifest: {error}")
    print(f"system source archive {archive_path.name}: {count} files checked")


def collect_appimage_binary_packages(root: Path) -> set[str]:
    packages = set()
    for copyright in (root / "usr/share/doc").glob("*/copyright"):
        if not copyright.is_file():
            continue
        package = copyright.parent.name.split(":", 1)[0]
        if package and package != "whale-library":
            packages.add(package)
    return packages


def main() -> int:
    script_directory = Path(__file__).resolve().parent
    parser = argparse.ArgumentParser()
    parser.add_argument("release_dir", nargs="?", type=Path, default=script_directory / "dist")
    parser.add_argument("--work-dir", type=Path, default=script_directory / "work")
    parser.add_argument("--allow-missing-appimage", action="store_true")
    parser.add_argument("--private-markers-file", type=Path)
    args = parser.parse_args()
    release_dir = args.release_dir.resolve()
    if args.private_markers_file:
        os.environ["WHALE_PRIVATE_MARKERS_FILE"] = str(args.private_markers_file.resolve())
        private_markers()
    args.work_dir.mkdir(parents=True, exist_ok=True)
    if shutil.which("dpkg-deb") is None:
        parser.error("dpkg-deb is required to unpack and verify deb files")

    debs = sorted(release_dir.glob("*.deb"))
    appimages = sorted(release_dir.glob("*.AppImage"))
    sources = sorted(release_dir.glob("*-source.tar.xz"))
    system_sources = sorted(release_dir.glob("*-system-third-party.tar.xz"))
    errors: list[str] = []
    if not debs:
        errors.append("no .deb found")
    if not appimages and not args.allow_missing_appimage:
        errors.append("no .AppImage found (use --allow-missing-appimage for a deb-only preflight)")
    if not debs and not appimages:
        errors.append(f"no release artifacts in {release_dir}")
    if len(sources) != 1:
        errors.append(f"expected exactly one corresponding-source tar.xz, found {len(sources)}")
    if appimages and len(system_sources) != 1:
        errors.append(f"expected exactly one system-third-party source tar.xz, found {len(system_sources)}")

    appimage_packages = set() if appimages else None
    with tempfile.TemporaryDirectory(prefix="verify-", dir=args.work_dir) as temporary_name:
        temporary_root = Path(temporary_name)
        for index, artifact in enumerate(debs + appimages):
            destination = temporary_root / f"artifact-{index}"
            destination.mkdir()
            try:
                if artifact.suffix == ".deb":
                    check_deb(artifact.resolve(), destination, errors)
                else:
                    check_appimage(artifact.resolve(), destination, errors)
                    appimage_packages.update(collect_appimage_binary_packages(destination / "squashfs-root"))
            except (OSError, ValueError, subprocess.SubprocessError) as error:
                add_error(errors, artifact.name, str(error))
        if len(sources) == 1:
            try:
                check_source_archive(sources[0].resolve(), errors)
            except (OSError, ValueError, tarfile.TarError) as error:
                add_error(errors, sources[0].name, str(error))
        if len(system_sources) == 1:
            try:
                check_system_source_archive(
                    system_sources[0].resolve(), errors, expected_packages=appimage_packages
                )
            except (OSError, ValueError, tarfile.TarError) as error:
                add_error(errors, system_sources[0].name, str(error))

    for error in errors:
        print(f"ERROR: {error}", file=os.sys.stderr)
    if errors:
        print(f"Release verification failed with {len(errors)} error(s).", file=os.sys.stderr)
        return 1
    print("OK: binaries, application/system corresponding sources, dual entry points, legal notices, privacy scan, and Go version passed.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
