#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

"""Regression tests for complete corresponding-source collection."""

from __future__ import annotations

import importlib.util
from pathlib import Path
import sys
import unittest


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


if __name__ == "__main__":
    unittest.main()
