#!/bin/sh
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
APPIMAGE=
if [ -x "$ROOT/bin/whale-library-update" ]; then
    APPIMAGE=$("$ROOT/bin/whale-library-update" --newest-installed "$ROOT/packaging/dist")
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
