#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

"""Collect notices for modules actually linked into the two build variants."""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import re
import shutil
import sys


def json_stream(path: Path):
    text = path.read_text(encoding="utf-8")
    decoder = json.JSONDecoder()
    offset = 0
    while True:
        while offset < len(text) and text[offset].isspace():
            offset += 1
        if offset == len(text):
            return
        value, offset = decoder.raw_decode(text, offset)
        if not isinstance(value, dict):
            raise ValueError(f"{path}: expected a JSON object")
        yield value


def buildinfo_modules(paths: list[Path]) -> set[tuple[str, str]]:
    used: set[tuple[str, str]] = set()
    for path in paths:
        for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
            if "=>" in line:
                raise ValueError(f"{path}:{number}: module replacements are not allowed")
            fields = line.split("\t")
            if len(fields) < 4 or fields[0] or fields[1] != "dep":
                continue
            module_path, version = fields[2], fields[3]
            if not module_path or not version:
                raise ValueError(f"{path}:{number}: invalid dep build-info line")
            used.add((module_path, version))
    return used


def safe_name(module_path: str) -> str:
    return re.sub(r"[^A-Za-z0-9._-]+", "_", module_path).strip(".") or "module"


def notice_files(module_dir: Path) -> list[Path]:
    prefixes = ("LICENSE", "LICENCE", "COPYING", "NOTICE")
    return sorted(
        (
            entry
            for entry in module_dir.iterdir()
            if entry.is_file() and entry.name.upper().startswith(prefixes)
        ),
        key=lambda entry: entry.name,
    )


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--modules-json", type=Path, required=True)
    parser.add_argument("--buildinfo", type=Path, action="append", required=True)
    parser.add_argument("--module-cache", type=Path, required=True)
    parser.add_argument("--go-root", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()

    if args.output.exists() and any(args.output.iterdir()):
        raise ValueError(f"notice output is not empty: {args.output}")
    args.output.mkdir(parents=True, exist_ok=True)

    cache = args.module_cache.resolve()
    modules = {}
    replacements = []
    for module in json_stream(args.modules_json):
        if module.get("Main"):
            continue
        key = (module.get("Path", ""), module.get("Version", ""))
        if not all(key):
            continue
        modules[key] = module
        if module.get("Replace"):
            replacements.append(module["Path"])
    if replacements:
        raise ValueError(
            "module replacements are not allowed in a public release: "
            + ", ".join(sorted(replacements))
        )

    rows = []
    for key in sorted(buildinfo_modules(args.buildinfo)):
        module = modules.get(key)
        if module is None:
            raise ValueError(f"used module is absent from go list -m -json all: {key[0]}@{key[1]}")
        module_dir = Path(module.get("Dir", "")).resolve()
        try:
            module_dir.relative_to(cache)
        except ValueError as error:
            raise ValueError(f"module is outside the module cache: {key[0]}@{key[1]}") from error
        if not module_dir.is_dir():
            raise ValueError(f"module directory is unavailable: {key[0]}@{key[1]}")
        notices = notice_files(module_dir)
        if not notices:
            raise ValueError(f"no LICENSE/COPYING/NOTICE found for {key[0]}@{key[1]}")

        directory = safe_name(key[0])
        destination = args.output / directory
        destination.mkdir()
        copied = []
        for notice in notices:
            shutil.copyfile(notice, destination / notice.name)
            (destination / notice.name).chmod(0o644)
            copied.append(notice.name)
        rows.append((key[0], key[1], directory, ",".join(copied)))

    go_license = args.go_root / "LICENSE"
    if not go_license.is_file():
        raise ValueError("Go runtime LICENSE is missing from GOROOT")
    go_destination = args.output / "go-runtime"
    go_destination.mkdir()
    runtime_notices = []
    for name in ("LICENSE", "PATENTS"):
        source = args.go_root / name
        if source.is_file():
            shutil.copyfile(source, go_destination / name)
            (go_destination / name).chmod(0o644)
            runtime_notices.append(name)
    rows.append(("Go runtime", "go1.26.12", "go-runtime", ",".join(runtime_notices)))

    manifest_rows = [
        {
            "module": module,
            "version": version,
            "notice_directory": directory,
            "notice_files": files.split(",") if files else [],
        }
        for module, version, directory, files in rows
    ]
    manifest_path = args.output / "MANIFEST.json"
    manifest_path.write_text(
        json.dumps(manifest_rows, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    manifest_path.chmod(0o644)
    print(f"Collected notices for {len(rows) - 1} third-party Go modules plus the Go runtime.")
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, ValueError, json.JSONDecodeError) as error:
        print(f"collect-notices: {error}", file=sys.stderr)
        raise SystemExit(1)
