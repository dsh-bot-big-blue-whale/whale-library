#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

"""Tests for the shell launchers and desktop update entry."""

from __future__ import annotations

import configparser
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parent.parent


def executable(path: Path, body: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("#!/bin/sh\n" + body, encoding="utf-8")
    path.chmod(0o755)


class LauncherTests(unittest.TestCase):
    def setUp(self) -> None:
        self.temporary = tempfile.TemporaryDirectory()
        self.root = Path(self.temporary.name)
        self.dist = self.root / "packaging" / "dist"
        self.dist.mkdir(parents=True)
        self.binary_dir = self.root / "bin"
        self.binary_dir.mkdir()
        self.script = self.root / "启动馆藏书架.sh"
        shutil.copy2(ROOT / self.script.name, self.script)
        self.result_file = self.root / "invocation"
        executable(
            self.binary_dir / "whale-library-update",
            'test "$1" = --newest-installed || exit 9\ntest "$2" = "$ROOT/packaging/dist" || exit 8\nprintf "%s" "$NEWEST_APPIMAGE"\n',
        )
        executable(
            self.binary_dir / "whale-library",
            'printf "%s\\n" "$0" "$@" > "$RESULT_FILE"\n',
        )

    def tearDown(self) -> None:
        self.temporary.cleanup()

    def launch(self, newest: Path | None = None, library_root: str | None = None) -> list[str]:
        environment = os.environ.copy()
        environment["RESULT_FILE"] = str(self.result_file)
        environment["ROOT"] = str(self.root)
        environment["NEWEST_APPIMAGE"] = str(newest) if newest else ""
        environment.pop("WHALE_LIBRARY_ROOT", None)
        if library_root is not None:
            environment["WHALE_LIBRARY_ROOT"] = library_root
        result = subprocess.run(
            [str(self.script), "example", "two words"],
            text=True,
            capture_output=True,
            env=environment,
            timeout=10,
            check=False,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        return self.result_file.read_text(encoding="utf-8").splitlines()

    def test_launcher_uses_go_updater_selection_and_library_override(self) -> None:
        newest = self.dist / "whale-library-0.10.0-x86_64.AppImage"
        executable(newest, 'printf "%s\\n" "$0" "$@" > "$RESULT_FILE"\n')
        invocation = self.launch(newest, "/chosen library")
        self.assertEqual(invocation[0], str(newest))
        self.assertEqual(invocation[1:], ["-library", "/chosen library", "example", "two words"])

    def test_launcher_falls_back_to_binary(self) -> None:
        invocation = self.launch()
        self.assertEqual(invocation[0], str(self.binary_dir / "whale-library"))
        self.assertEqual(invocation[1:], ["example", "two words"])


class WrapperTests(unittest.TestCase):
    def test_update_wrapper_uses_go_binary_and_preserves_status(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            script = root / "更新馆藏书架.sh"
            shutil.copy2(ROOT / script.name, script)
            result_file = root / "arguments"
            executable(
                root / "bin" / "whale-library-update",
                'printf "%s\\n" "$@" > "$RESULT_FILE"\nexit 7\n',
            )
            result = subprocess.run(
                [str(script), "--repository", "owner/repo"],
                text=True,
                capture_output=True,
                env=dict(os.environ, RESULT_FILE=str(result_file)),
                timeout=10,
                check=False,
            )
            self.assertEqual(result.returncode, 7)
            self.assertEqual(
                result_file.read_text(encoding="utf-8").splitlines(),
                ["--dist-dir", str(root / "packaging" / "dist"), "--repository", "owner/repo"],
            )

    def test_update_wrapper_reports_missing_go_binary(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            script = root / "更新馆藏书架.sh"
            shutil.copy2(ROOT / script.name, script)
            result = subprocess.run([str(script)], text=True, capture_output=True, timeout=10, check=False)
            self.assertEqual(result.returncode, 1)
            self.assertIn("go build -o bin/whale-library-update ./cmd/updater", result.stderr)

    def test_desktop_template_contains_no_machine_specific_path(self) -> None:
        content = (ROOT / "更新馆藏书架.desktop.in").read_text(encoding="utf-8")
        self.assertNotIn(str(ROOT), content)
        self.assertIn('Exec="@PROJECT_ROOT@/更新馆藏书架.sh"', content)
        self.assertIn("Path=@PROJECT_ROOT@", content)
        self.assertIn("Icon=@PROJECT_ROOT@/packaging/whale-library.png", content)

    def test_desktop_installer_generates_local_entry(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            desktop = Path(directory) / "desktop"
            subprocess.run([str(ROOT / "安装更新入口.sh")], env=dict(os.environ, XDG_DESKTOP_DIR=str(desktop)), check=True)
            parser = configparser.ConfigParser(interpolation=None)
            parser.optionxform = str
            with (desktop / "更新馆藏书架.desktop").open(encoding="utf-8") as source:
                parser.read_file(source)
            entry = parser["Desktop Entry"]
            self.assertEqual(entry["Name"], "更新馆藏书架")
            self.assertEqual(entry["Terminal"], "true")
            self.assertEqual(entry["Path"], str(ROOT))
            self.assertEqual(entry["Exec"], f'"{ROOT / "更新馆藏书架.sh"}"')
            self.assertEqual(entry["Icon"], str(ROOT / "packaging" / "whale-library.png"))


class ReleaseScriptTests(unittest.TestCase):
    def test_manifest_uses_only_products_from_current_build(self) -> None:
        source = (ROOT / "packaging" / "build-release.sh").read_text(encoding="utf-8")
        self.assertIn('if [[ "$built_appimage" == true ]]; then\n    checksum_files+=("$APPIMAGE_PATH")', source)
        self.assertIn('if [[ "$built_system_source" == true ]]; then\n    checksum_files+=("$SYSTEM_SOURCE_PATH")', source)
        self.assertNotIn('if [[ -f "$APPIMAGE_PATH" ]]; then\n    checksum_files+=', source)
        self.assertNotIn('if [[ -f "$SYSTEM_SOURCE_PATH" ]]; then\n    checksum_files+=', source)

    def test_updater_version_must_match_release(self) -> None:
        source = (ROOT / "packaging" / "build-release.sh").read_text(encoding="utf-8")
        self.assertIn('if [[ "$ACTUAL_VERSION" != "$VERSION" ]]; then', source)
        self.assertIn('does not match release', source)

    def test_full_appimage_requires_container_before_compiling(self) -> None:
        source = (ROOT / "packaging" / "build-release.sh").read_text(encoding="utf-8")
        self.assertIn('if [[ -n "${APPIMAGETOOL:-}" && "$EUID" -ne 0 ]]; then', source)
        self.assertLess(source.index('full AppImage packaging must run'), source.index('if [[ "$SKIP_BUILD" == 1 ]]; then'))


if __name__ == "__main__":
    unittest.main()
