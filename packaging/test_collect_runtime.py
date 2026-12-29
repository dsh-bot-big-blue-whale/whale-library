#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

import importlib.util
from pathlib import Path
import unittest
from unittest.mock import patch


SPEC = importlib.util.spec_from_file_location("collect_runtime", Path(__file__).with_name("collect-runtime.py"))
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class RuntimeTests(unittest.TestCase):
    @patch("subprocess.run")
    def test_ldd_parser_excludes_only_glibc_family(self, run):
        class Result:
            stdout = "libc.so.6 => /lib/libc.so.6\nlibharfbuzz.so.0 => /lib/libharfbuzz.so.0\nlinux-vdso.so.1\n"
        run.return_value = Result()
        libraries = MODULE.ldd_libraries(Path("/bin/example"))
        self.assertEqual(libraries, {Path("/lib/libharfbuzz.so.0")})


if __name__ == "__main__":
    unittest.main()
