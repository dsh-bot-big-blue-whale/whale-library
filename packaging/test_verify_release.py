#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

import importlib.util
import json
import os
import tempfile
import unittest
from pathlib import Path

_spec = importlib.util.spec_from_file_location("verify_release", Path(__file__).with_name("verify-release.py"))
verify_release = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(verify_release)
scan_tree = verify_release.scan_tree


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


if __name__ == "__main__":
    unittest.main()
