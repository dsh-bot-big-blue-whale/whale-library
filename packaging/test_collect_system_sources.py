#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

import hashlib
import importlib.util
from pathlib import Path
import tempfile
import unittest


SPEC = importlib.util.spec_from_file_location("collect_system_sources", Path(__file__).with_name("collect-system-sources.py"))
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class SourceDescriptorTests(unittest.TestCase):
    def test_dsc_checksums_are_validated(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            payload = b"public upstream source\n"
            (root / "source.tar.xz").write_bytes(payload)
            checksum = hashlib.sha256(payload).hexdigest()
            (root / "package.dsc").write_text(
                "Source: public-package\nVersion: 1.0\nChecksums-Sha256:\n"
                f" {checksum} {len(payload)} source.tar.xz\n",
                encoding="utf-8",
            )
            source, version, files = MODULE.validate_source_directory(root)
            self.assertEqual((source, version), ("public-package", "1.0"))
            self.assertEqual(files["source.tar.xz"], checksum)
            self.assertIn("package.dsc", files)
            (root / "source.tar.xz").write_bytes(b"changed")
            with self.assertRaises(ValueError):
                MODULE.validate_source_directory(root)


if __name__ == "__main__":
    unittest.main()
