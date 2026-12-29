#!/bin/sh
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

set -eu
cd "$(dirname "$0")"
GO=${GO:-go}
"$GO" test ./...
"$GO" test -tags 'desktop webkit2_41' ./...
"$GO" build -buildvcs=false -trimpath -o bin/whale-library-web ./cmd/library
"$GO" build -buildvcs=false -trimpath -tags 'desktop production webkit2_41' -o bin/whale-library ./cmd/library
