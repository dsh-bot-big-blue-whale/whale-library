#!/bin/sh
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

set -eu
cd "$(dirname "$0")"
GO=${GO:-go}
"$GO" test ./...
"$GO" test -tags 'desktop webkit2_41' ./...
"$GO" build -buildvcs=false -trimpath -o bin/whale-library-web ./cmd/library
"$GO" build -buildvcs=false -trimpath -tags 'desktop production webkit2_41' -o bin/whale-library ./cmd/library
