#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

import importlib.util
from pathlib import Path
import tempfile
import unittest


SPEC = importlib.util.spec_from_file_location("relocate_webkit", Path(__file__).with_name("relocate-webkit.py"))
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class RelocateTests(unittest.TestCase):
    def test_only_nul_terminated_helper_path_is_rewritten(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            appdir = root / "AppDir"
            libdir = appdir / "usr" / "lib"
            libdir.mkdir(parents=True)
            helper = root / "usr" / "lib" / "x86_64-linux-gnu" / "webkit2gtk-4.1"
            helper.mkdir(parents=True)
            (helper / "WebKitWebProcess").write_bytes(b"helper")
            absolute = str(helper).encode()
            injected = absolute + b"/injected-bundle/"
            library = libdir / "libwebkit2gtk-4.1.so.0"
            library.write_bytes(b"prefix\0" + absolute + b"\0middle\0" + injected + b"\0")
            self.assertEqual(MODULE.relocate(appdir, helper), 1)
            data = library.read_bytes()
            self.assertEqual(len(data), len(b"prefix\0" + absolute + b"\0middle\0" + injected + b"\0"))
            self.assertIn(b"././webkit2gtk-4.1/\0", data)
            self.assertNotIn(absolute + b"\0", data)
            self.assertIn(injected + b"\0", data)
            self.assertTrue((libdir / "webkit2gtk-4.1" / "WebKitWebProcess").is_file())


if __name__ == "__main__":
    unittest.main()
