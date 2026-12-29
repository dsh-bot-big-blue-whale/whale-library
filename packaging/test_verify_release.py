#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

import importlib.util
import io
import json
import os
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path
from unittest import mock

_spec = importlib.util.spec_from_file_location("verify_release", Path(__file__).with_name("verify-release.py"))
verify_release = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(verify_release)
scan_tree = verify_release.scan_tree


def write_tar(path, files):
    with tarfile.open(path, "w:xz") as archive:
        for name, data in files.items():
            member = tarfile.TarInfo(name)
            member.size = len(data)
            member.mtime = 0
            archive.addfile(member, io.BytesIO(data))


def valid_source_files():
    required = (
        "LICENSE",
        "NOTICE",
        "README.md",
        "go.mod",
        "go.sum",
        "cmd/library/main.go",
        "cmd/library/web/app.js",
        "cmd/library/web/license.txt",
        "dsh-plugin/LICENSE",
        "dsh-plugin/NOTICE",
        "dsh-plugin/package.json",
        "dsh-plugin/package-lock.json",
        "packaging/build-release.sh",
        "packaging/build-source.py",
        "packaging/SOURCE.txt",
        "packaging/README.md",
        "packaging/copyright",
    )
    files = {name: b"fixture\n" for name in required}
    files["LICENSE"] = b"MITNC license fixture\n"
    files["cmd/library/web/license.txt"] = files["LICENSE"]
    files["dsh-plugin/LICENSE"] = files["LICENSE"]
    files["dsh-plugin/NOTICE"] = files["NOTICE"]
    files["dsh-plugin/package.json"] = json.dumps({"license": "SEE LICENSE IN LICENSE"}).encode()
    files["dsh-plugin/package-lock.json"] = json.dumps(
        {"packages": {"": {"license": "SEE LICENSE IN LICENSE"}}}
    ).encode()
    return files


def write_source_tar(path, files):
    write_tar(path, {"whale-library-test/" + name: data for name, data in files.items()})


def valid_system_manifest():
    packages = (
        "libwebkit2gtk-4.1-0",
        "libgtk-3-0t64",
        "fonts-noto-cjk",
        "libjbig0",
        "hicolor-icon-theme",
    )
    return [
        {"source": "source-" + str(index), "version": "1", "binary_packages": [package], "files": {}}
        for index, package in enumerate(packages)
    ]


def write_system_source_tar(path, manifest):
    write_tar(path, {"whale-library-test/MANIFEST.json": json.dumps(manifest).encode()})


class ReleaseTreeScanTests(unittest.TestCase):
    def test_only_release_icons_are_allowed(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            icon = root / "usr/share/icons/hicolor/256x256/apps/whale-library.png"
            icon.parent.mkdir(parents=True)
            icon.write_bytes(b"\x89PNG\r\n\x1a\nfixture")
            errors = []
            scan_tree(root, "icon", errors)
            self.assertEqual(errors, [])
            (root / "screenshot.png").write_bytes(b"\x89PNG\r\n\x1a\nfixture")
            errors = []
            scan_tree(root, "screenshot", errors)
            self.assertTrue(any("screenshot.png" in error for error in errors))

    def test_private_marker_is_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            generic_home = b"/" + b"home" + b"/"
            (root / "note.txt").write_bytes(b"private " + generic_home + b"example/library")
            errors = []
            scan_tree(root, "private", errors)
            self.assertTrue(any("private marker" in error for error in errors))

    def test_legacy_license_markers_are_rejected(self):
        markers = (b"Perry" + b"Link", b"G" + b"PLNC", b"No " + b"Claude")
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            note = root / "note.txt"
            for marker in markers:
                with self.subTest(marker=marker):
                    note.write_bytes(b"legacy license: " + marker)
                    errors = []
                    scan_tree(root, "legacy", errors)
                    self.assertTrue(any("legacy license marker" in error for error in errors), errors)

    def test_private_markers_can_be_supplied_outside_source(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            markers = root / "markers.json"
            markers.write_text(json.dumps(["private-build-identity"]), encoding="utf-8")
            note = root / "note.txt"
            note.write_text("private-build-identity", encoding="utf-8")
            os.environ["WHALE_PRIVATE_MARKERS_FILE"] = str(markers)
            try:
                errors = []
                scan_tree(root, "external", errors)
                self.assertTrue(any("private marker" in error for error in errors))
            finally:
                os.environ.pop("WHALE_PRIVATE_MARKERS_FILE", None)

    def test_public_upstream_example_does_not_hide_other_paths(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            gtk = root / "usr/lib/libgtk-3.so.0"
            gtk.parent.mkdir(parents=True)
            public = b"/" + b"home" + b"/sam/dev/RESOURCES/"
            gtk.write_bytes(public + b"file.png")
            errors = []
            scan_tree(root, "public", errors)
            self.assertEqual(errors, [])
            gtk.write_bytes(public + b"file.png\0" + b"/" + b"home" + b"/private/file")
            errors = []
            scan_tree(root, "private", errors)
            self.assertTrue(any("private marker" in error for error in errors))


class SourceArchiveTests(unittest.TestCase):
    def test_all_corresponding_source_files_are_required(self):
        added_required = (
            "cmd/library/web/license.txt",
            "dsh-plugin/LICENSE",
            "dsh-plugin/NOTICE",
            "dsh-plugin/package.json",
            "dsh-plugin/package-lock.json",
            "packaging/SOURCE.txt",
            "packaging/README.md",
            "packaging/copyright",
        )
        with tempfile.TemporaryDirectory() as directory:
            archive_path = Path(directory) / "source.tar.xz"
            for missing in added_required:
                with self.subTest(missing=missing):
                    files = valid_source_files()
                    del files[missing]
                    write_source_tar(archive_path, files)
                    errors = []
                    verify_release.check_source_archive(archive_path, errors)
                    self.assertTrue(
                        any("corresponding source is incomplete" in error and missing in error for error in errors),
                        errors,
                    )

    def test_web_and_plugin_legal_documents_match_root_bytes(self):
        compared = ("cmd/library/web/license.txt", "dsh-plugin/LICENSE", "dsh-plugin/NOTICE")
        with tempfile.TemporaryDirectory() as directory:
            archive_path = Path(directory) / "source.tar.xz"
            write_source_tar(archive_path, valid_source_files())
            errors = []
            verify_release.check_source_archive(archive_path, errors)
            self.assertEqual(errors, [])

            for name in compared:
                with self.subTest(name=name):
                    files = valid_source_files()
                    files[name] += b"changed"
                    write_source_tar(archive_path, files)
                    errors = []
                    verify_release.check_source_archive(archive_path, errors)
                    self.assertTrue(any("source legal mismatch" in error and name in error for error in errors), errors)

    def test_plugin_package_metadata_uses_the_project_license(self):
        names = ("dsh-plugin/package.json", "dsh-plugin/package-lock.json")
        with tempfile.TemporaryDirectory() as directory:
            archive_path = Path(directory) / "source.tar.xz"
            for name in names:
                for malformed in (False, True):
                    with self.subTest(name=name, malformed=malformed):
                        files = valid_source_files()
                        if malformed:
                            files[name] = b"not json"
                        else:
                            document = json.loads(files[name])
                            if name.endswith("package.json"):
                                document["license"] = "MIT"
                            else:
                                document["packages"][""]["license"] = "MIT"
                            files[name] = json.dumps(document).encode()
                        write_source_tar(archive_path, files)
                        errors = []
                        verify_release.check_source_archive(archive_path, errors)
                        self.assertTrue(
                            any("plugin package license mismatch" in error and name in error for error in errors),
                            errors,
                        )

    def test_legacy_license_markers_are_rejected(self):
        markers = (b"Perry" + b"Link", b"G" + b"PLNC", b"No " + b"Claude")
        with tempfile.TemporaryDirectory() as directory:
            archive_path = Path(directory) / "source.tar.xz"
            for marker in markers:
                with self.subTest(marker=marker):
                    write_tar(archive_path, {"whale-library-test/note.txt": b"legacy license: " + marker})
                    errors = []
                    verify_release.check_source_archive(archive_path, errors)
                    self.assertTrue(any("legacy license marker" in error for error in errors), errors)


class ProjectLegalTests(unittest.TestCase):
    def test_all_project_legal_files_match_canonical_bytes(self):
        real_source_root = Path(verify_release.__file__).resolve().parent.parent
        pairs = {
            "LICENSE": "LICENSE",
            "NOTICE": "NOTICE",
            "SOURCE.txt": "packaging/SOURCE.txt",
            "README.packaging.md": "packaging/README.md",
            "copyright": "packaging/copyright",
        }
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory)
            source_root = temporary / "source"
            document_root = temporary / "install/usr/share/doc/whale-library"
            for installed_name, canonical_name in pairs.items():
                data = (real_source_root / canonical_name).read_bytes()
                canonical = source_root / canonical_name
                canonical.parent.mkdir(parents=True, exist_ok=True)
                canonical.write_bytes(data)
                installed = document_root / installed_name
                installed.parent.mkdir(parents=True, exist_ok=True)
                installed.write_bytes(data)

            original_script = verify_release.__file__
            verify_release.__file__ = str(source_root / "packaging/verify-release.py")
            try:
                errors = []
                verify_release.check_project_legal(temporary / "install", "legal", errors)
                self.assertEqual(errors, [])

                for installed_name in pairs:
                    installed = document_root / installed_name
                    original = installed.read_bytes()
                    for missing in (False, True):
                        with self.subTest(installed_name=installed_name, missing=missing):
                            try:
                                if missing:
                                    installed.unlink()
                                else:
                                    installed.write_bytes(original + b"changed")
                                errors = []
                                verify_release.check_project_legal(temporary / "install", "legal", errors)
                                self.assertTrue(any(installed_name in error for error in errors), errors)
                            finally:
                                installed.write_bytes(original)

                canonical = source_root / "packaging/README.md"
                canonical.unlink()
                errors = []
                verify_release.check_project_legal(temporary / "install", "legal", errors)
                self.assertTrue(any("README.packaging.md" in error for error in errors), errors)
            finally:
                verify_release.__file__ = original_script


class SystemSourceArchiveTests(unittest.TestCase):
    def test_additional_runtime_source_packages_are_required(self):
        with tempfile.TemporaryDirectory() as directory:
            archive_path = Path(directory) / "system.tar.xz"
            manifest = valid_system_manifest()[:3]
            write_system_source_tar(archive_path, manifest)
            errors = []
            verify_release.check_system_source_archive(archive_path, errors)
            self.assertTrue(
                any(
                    "system source manifest lacks" in error
                    and "libjbig0" in error
                    and "hicolor-icon-theme" in error
                    for error in errors
                ),
                errors,
            )

    def test_expected_binary_packages_require_an_exact_match(self):
        manifest = valid_system_manifest()
        present = {package for entry in manifest for package in entry["binary_packages"]}
        cases = (
            (present | {"app-only-package"}, "app-only-package"),
            (present - {"libjbig0"}, "libjbig0"),
        )
        with tempfile.TemporaryDirectory() as directory:
            archive_path = Path(directory) / "system.tar.xz"
            write_system_source_tar(archive_path, manifest)
            for expected, differing_package in cases:
                with self.subTest(differing_package=differing_package):
                    errors = []
                    verify_release.check_system_source_archive(archive_path, errors, expected)
                    self.assertTrue(
                        any(
                            "system source binary package set mismatch" in error and differing_package in error
                            for error in errors
                        ),
                        errors,
                    )


class AppImagePackageTests(unittest.TestCase):
    def test_binary_packages_come_from_actual_copyright_directories(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for package_directory in ("libexample:amd64", "hicolor-icon-theme", "whale-library:amd64"):
                copyright = root / "usr/share/doc" / package_directory / "copyright"
                copyright.parent.mkdir(parents=True)
                copyright.write_text("fixture", encoding="utf-8")
            ignored = root / "usr/share/doc/without-copyright/README"
            ignored.parent.mkdir(parents=True)
            ignored.write_text("fixture", encoding="utf-8")

            packages = verify_release.collect_appimage_binary_packages(root)
            self.assertEqual(packages, {"libexample", "hicolor-icon-theme"})


class MainPackageSetTests(unittest.TestCase):
    def test_main_passes_appimage_packages_and_disables_set_for_deb_only(self):
        for with_appimage in (True, False):
            with self.subTest(with_appimage=with_appimage), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                release = root / "release"
                release.mkdir()
                (release / "whale-library.deb").write_bytes(b"deb fixture")
                write_source_tar(release / "whale-library-source.tar.xz", valid_source_files())
                write_system_source_tar(release / "whale-library-system-third-party.tar.xz", valid_system_manifest())
                if with_appimage:
                    (release / "whale-library.AppImage").write_bytes(b"AppImage fixture")

                expected_calls = []

                def fake_appimage(_artifact, destination, _errors):
                    for package_directory in ("libexample:amd64", "whale-library"):
                        copyright = destination / "squashfs-root/usr/share/doc" / package_directory / "copyright"
                        copyright.parent.mkdir(parents=True)
                        copyright.write_text("fixture", encoding="utf-8")

                def capture_system_source(_archive, _errors, expected_packages=None):
                    expected_calls.append(expected_packages)

                arguments = [
                    "verify-release.py",
                    str(release),
                    "--work-dir",
                    str(root / "work"),
                ]
                if not with_appimage:
                    arguments.append("--allow-missing-appimage")
                with (
                    mock.patch.object(sys, "argv", arguments),
                    mock.patch.object(verify_release, "check_deb"),
                    mock.patch.object(verify_release, "check_appimage", side_effect=fake_appimage),
                    mock.patch.object(verify_release, "check_source_archive"),
                    mock.patch.object(
                        verify_release, "check_system_source_archive", side_effect=capture_system_source
                    ),
                ):
                    result = verify_release.main()

                self.assertEqual(result, 0)
                self.assertEqual(expected_calls, [{"libexample"}] if with_appimage else [None])


if __name__ == "__main__":
    unittest.main()
