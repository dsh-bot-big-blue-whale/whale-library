#!/bin/sh
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

set -u
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
UPDATER="$ROOT/bin/whale-library-update"
if [ ! -x "$UPDATER" ]; then
    printf '%s\n' '错误：缺少 bin/whale-library-update；请先运行 go build -o bin/whale-library-update ./cmd/updater。' >&2
    exit 1
fi
"$UPDATER" --dist-dir "$ROOT/packaging/dist" "$@"
STATUS=$?

# A double-clicked desktop terminal would otherwise close before the result can be read.
if [ -t 0 ] && [ -t 1 ]; then
    printf '\n按 Enter 关闭此窗口……'
    read -r RESPONSE || :
fi
exit "$STATUS"
