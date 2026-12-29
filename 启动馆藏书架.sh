#!/bin/sh
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

set -eu
cd "$(dirname "$0")"
LIBRARY_ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
exec ./bin/whale-library -library "$LIBRARY_ROOT" "$@"
