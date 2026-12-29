#!/bin/sh
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
DESKTOP_DIR=${XDG_DESKTOP_DIR:-"$HOME/Desktop"}
TEMPLATE="$ROOT/更新馆藏书架.desktop.in"
OUTPUT="$DESKTOP_DIR/更新馆藏书架.desktop"
case "$ROOT" in
  *'"'*|*'
'*) printf '%s\n' '项目路径不能包含双引号或换行。' >&2; exit 1 ;;
esac
mkdir -p "$DESKTOP_DIR"
ESCAPED=$(printf '%s' "$ROOT" | sed 's/[\\&|]/\\&/g')
TEMP="$OUTPUT.tmp.$$"
trap 'rm -f "$TEMP"' EXIT HUP INT TERM
sed "s|@PROJECT_ROOT@|$ESCAPED|g" "$TEMPLATE" > "$TEMP"
chmod 0644 "$TEMP"
mv -f "$TEMP" "$OUTPUT"
trap - EXIT HUP INT TERM
printf '已安装更新入口：%s\n' "$OUTPUT"
