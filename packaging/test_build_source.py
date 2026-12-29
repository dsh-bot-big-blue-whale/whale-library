#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

"""Regression tests for complete corresponding-source collection."""

from __future__ import annotations

import hashlib
import importlib.util
from pathlib import Path
import sys
import tarfile
import tempfile
import unittest
from unittest import mock


sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parent.parent
SPEC = importlib.util.spec_from_file_location("build_source", ROOT / "packaging" / "build-source.py")
assert SPEC is not None and SPEC.loader is not None
build_source = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = build_source
SPEC.loader.exec_module(build_source)


class SourceInventoryTests(unittest.TestCase):
    def test_every_runtime_and_plugin_input_is_included(self) -> None:
        required = {
            ".gitignore",
            "cmd/library/web/check-i18n.cjs",
            "dsh-plugin/index.mjs",
            "dsh-plugin/lib/launch.mjs",
            "dsh-plugin/lib/launch.test.mjs",
            "dsh-plugin/cordis.patch.yml",
            "dsh-plugin/LICENSE",
            "dsh-plugin/NOTICE",
            "packaging/AppRun",
            "packaging/copyright",
            "packaging/fonts.conf",
            "packaging/whale-library.desktop",
            "packaging/whale-library-web.desktop",
            "packaging/whale-library.png",
            "packaging/whale-library.svg",
            "更新馆藏书架.desktop.in",
            "taxonomy.example.json",
        }
        missing = [name for name in sorted(required) if not (ROOT / name).is_file()]
        self.assertEqual(missing, [])
        excluded = [name for name in sorted(required) if not build_source.included(ROOT / name, ROOT)]
        self.assertEqual(excluded, [])

    def make_legal_source_tree(self, root: Path) -> None:
        files = {
            "LICENSE": b"MITNC test license\n",
            "NOTICE": b"BGV test notice\n",
            "go.mod": b"module whale/library\n",
            "go.sum": b"",
            "cmd/library/main.go": b"package main\n",
            "cmd/library/web/license.txt": b"MITNC test license\n",
            "dsh-plugin/LICENSE": b"MITNC test license\n",
            "dsh-plugin/NOTICE": b"BGV test notice\n",
            "dsh-plugin/package.json": b'{"license":"SEE LICENSE IN LICENSE"}\n',
            "dsh-plugin/package-lock.json": b'{"packages":{"":{"license":"SEE LICENSE IN LICENSE"}}}\n',
            "packaging/SOURCE.txt": b"MITNC source instructions\n",
            "packaging/README.md": b"MITNC packaging guide\n",
            "packaging/copyright": b"MITNC copyright\n",
        }
        for name, data in files.items():
            path = root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)

    def test_missing_plugin_notice_aborts_archive(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            base = Path(directory)
            root = base / "source"
            root.mkdir()
            self.make_legal_source_tree(root)
            (root / "dsh-plugin/NOTICE").unlink()
            output = base / "source.tar.xz"
            arguments = ["build-source.py", "--source-root", str(root), "--output", str(output), "--version", "0.0.0"]
            with mock.patch.object(sys, "argv", arguments):
                with self.assertRaises(SystemExit) as raised:
                    build_source.main()
            self.assertIn("dsh-plugin/NOTICE", str(raised.exception))
            self.assertFalse(output.exists())

    def test_mismatched_web_license_aborts_archive(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            base = Path(directory)
            root = base / "source"
            root.mkdir()
            self.make_legal_source_tree(root)
            (root / "cmd/library/web/license.txt").write_bytes(b"different license\n")
            output = base / "source.tar.xz"
            arguments = ["build-source.py", "--source-root", str(root), "--output", str(output), "--version", "0.0.0"]
            with mock.patch.object(sys, "argv", arguments):
                with self.assertRaises(SystemExit) as raised:
                    build_source.main()
            self.assertIn("cmd/library/web/license.txt", str(raised.exception))
            self.assertFalse(output.exists())

    def test_legacy_license_marker_aborts_archive(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            base = Path(directory)
            root = base / "source"
            root.mkdir()
            self.make_legal_source_tree(root)
            (root / "packaging/README.md").write_bytes(b"legacy " + b"G" + b"PLNC text\n")
            output = base / "source.tar.xz"
            arguments = ["build-source.py", "--source-root", str(root), "--output", str(output), "--version", "0.0.0"]
            with mock.patch.object(sys, "argv", arguments):
                with self.assertRaises(SystemExit) as raised:
                    build_source.main()
            self.assertIn("packaging/README.md", str(raised.exception))
            self.assertFalse(output.exists())

    def test_real_source_tree_builds_archive(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "source.tar.xz"
            arguments = [
                "build-source.py", "--source-root", str(ROOT),
                "--output", str(output), "--version", "1.0.0",
            ]
            with mock.patch.object(sys, "argv", arguments):
                build_source.main()
            self.assertTrue(output.is_file())
            with tarfile.open(output, "r:xz") as archive:
                names = set(archive.getnames())
            self.assertIn("whale-library-1.0.0/packaging/build-source.py", names)
            self.assertIn("whale-library-1.0.0/LICENSE", names)

    def test_archive_preserves_legal_file_bytes_and_hashes(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            base = Path(directory)
            root = base / "source"
            root.mkdir()
            self.make_legal_source_tree(root)
            output = base / "source.tar.xz"
            arguments = ["build-source.py", "--source-root", str(root), "--output", str(output), "--version", "0.0.0"]
            with mock.patch.object(sys, "argv", arguments):
                build_source.main()
            with tarfile.open(output, "r:xz") as archive:
                members = {
                    member.name.split("/", 1)[1]: archive.extractfile(member).read()
                    for member in archive
                    if member.isfile()
                }
            for name in build_source.REQUIRED_FILES:
                self.assertIn(name, members)
                self.assertEqual(members[name], (root / name).read_bytes())
                self.assertEqual(
                    hashlib.sha256(members[name]).hexdigest(),
                    hashlib.sha256((root / name).read_bytes()).hexdigest(),
                )


if __name__ == "__main__":
    unittest.main()
