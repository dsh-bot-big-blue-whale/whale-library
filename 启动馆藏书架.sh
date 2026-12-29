#!/bin/sh
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
APPIMAGE=
if [ -f "$ROOT/packaging/update-local.py" ] && command -v python3 >/dev/null 2>&1; then
    APPIMAGE=$(python3 - "$ROOT/packaging" <<'PY'
import importlib.util
from pathlib import Path
import sys

sys.dont_write_bytecode = True
packaging = Path(sys.argv[1])
spec = importlib.util.spec_from_file_location("whale_library_update", packaging / "update-local.py")
if spec is None or spec.loader is None:
    raise RuntimeError("cannot load update-local.py")
module = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = module
spec.loader.exec_module(module)
installed = module.installed_appimages(packaging / "dist")
if installed:
    print(max(installed, key=lambda item: (module.version_key(item[0]), item[1].name))[1])
PY
)
fi

if [ -n "$APPIMAGE" ]; then
    if [ -n "${WHALE_LIBRARY_ROOT:-}" ]; then
        exec "$APPIMAGE" -library "$WHALE_LIBRARY_ROOT" "$@"
    fi
    exec "$APPIMAGE" "$@"
fi

if [ -x "$ROOT/bin/whale-library" ]; then
    if [ -n "${WHALE_LIBRARY_ROOT:-}" ]; then
        exec "$ROOT/bin/whale-library" -library "$WHALE_LIBRARY_ROOT" "$@"
    fi
    exec "$ROOT/bin/whale-library" "$@"
fi

printf '%s\n' '错误：packaging/dist 中没有 AppImage，bin/whale-library 也不存在。' >&2
exit 1
