#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

"""Tests for the explicit, local AppImage update tool."""

from __future__ import annotations

import importlib.util
import configparser
from contextlib import redirect_stdout
import hashlib
from http.server import BaseHTTPRequestHandler
from http.server import ThreadingHTTPServer
import io
import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys
import tempfile
import threading
import unittest


sys.dont_write_bytecode = True
MODULE_PATH = Path(__file__).with_name("update-local.py")
SPEC = importlib.util.spec_from_file_location("update_local", MODULE_PATH)
assert SPEC is not None and SPEC.loader is not None
update_local = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = update_local
SPEC.loader.exec_module(update_local)


class VersionTests(unittest.TestCase):
    def test_version_010_is_newer_than_09(self) -> None:
        self.assertGreater(
            update_local.version_key(update_local.parse_version("0.10.0")),
            update_local.version_key(update_local.parse_version("0.9.0")),
        )

    def test_api_host_is_not_an_appimage_download_host(self) -> None:
        with self.assertRaises(update_local.UpdateError):
            update_local.validate_url("https://api.github.com/some/asset", None)

    def test_atomic_publish_never_overwrites_existing_target(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            source = Path(directory) / "download.part"
            target = Path(directory) / "release.AppImage"
            source.write_bytes(b"downloaded")
            target.write_bytes(b"existing")
            with self.assertRaises(update_local.UpdateError):
                update_local.publish_noreplace(source, target)
            self.assertEqual(target.read_bytes(), b"existing")
            self.assertEqual(source.read_bytes(), b"downloaded")


class FixtureServer(ThreadingHTTPServer):
    routes: dict[str, tuple[int, dict[str, str], bytes]]
    requests: list[str]


class FixtureHandler(BaseHTTPRequestHandler):
    def do_GET(self) -> None:
        self.server.requests.append(self.path)
        if self.server.before_response is not None:
            self.server.before_response(self.path)
        route = self.server.routes.get(self.path)
        if route is None:
            self.send_error(404, "fixture route not found")
            return
        status, headers, body = route
        self.send_response(status)
        for name, value in headers.items():
            self.send_header(name, value)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, format: str, *args: object) -> None:
        pass


class UpdateTests(unittest.TestCase):
    def setUp(self) -> None:
        self.temporary = tempfile.TemporaryDirectory()
        self.dist = Path(self.temporary.name) / "dist"
        self.dist.mkdir()
        self.server = FixtureServer(("127.0.0.1", 0), FixtureHandler)
        self.server.routes = {}
        self.server.requests = []
        self.server.before_response = None
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        self.base_url = f"http://127.0.0.1:{self.server.server_port}"
        self.repository = self.base_url + "/repos/test/repo"

    def tearDown(self) -> None:
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=5)
        self.temporary.cleanup()

    def add_route(self, path: str, body: bytes, status: int = 200) -> None:
        self.server.routes[path] = (status, {}, body)

    def set_release(
        self,
        version: str = "1.0.0",
        body: bytes = b"verified appimage bytes",
        asset_name: str | None = None,
        sums: bytes | None = None,
        asset_url: str | None = None,
        appimage_size: int | None = None,
    ) -> str:
        asset_name = asset_name or f"whale-library-{version}-x86_64.AppImage"
        digest = hashlib.sha256(body).hexdigest()
        sums = sums if sums is not None else f"{digest}  {asset_name}\n".encode()
        self.add_route("/download/appimage", body)
        self.add_route("/download/sums", sums)
        metadata = {
            "tag_name": f"v{version}",
            "assets": [
                {
                    "name": "SHA256SUMS",
                    "size": len(sums),
                    "browser_download_url": self.base_url + "/download/sums",
                },
                {
                    "name": asset_name,
                    "size": len(body) if appimage_size is None else appimage_size,
                    "browser_download_url": asset_url or self.base_url + "/download/appimage",
                },
            ],
        }
        encoded = json.dumps(metadata).encode()
        self.add_route("/repos/test/repo/releases/latest", encoded)
        return asset_name

    def run_update(self) -> Path | None:
        with redirect_stdout(io.StringIO()):
            return update_local.run_update(self.dist, self.repository, timeout=5)

    def assert_no_partial_files(self) -> None:
        self.assertEqual(list(self.dist.glob("*.part")), [])

    def test_download_installs_verified_appimage_and_preserves_old_version(self) -> None:
        asset_name = self.set_release("0.10.0")
        old = self.dist / "whale-library-0.9.0-x86_64.AppImage"
        old.write_bytes(b"old version")

        installed = self.run_update()

        target = self.dist / asset_name
        self.assertEqual(installed, target)
        self.assertEqual(target.read_bytes(), b"verified appimage bytes")
        self.assertEqual(stat.S_IMODE(target.stat().st_mode), 0o755)
        self.assertEqual(old.read_bytes(), b"old version")
        self.assert_no_partial_files()

    def test_hash_mismatch_leaves_no_partial_file(self) -> None:
        asset_name = self.set_release(sums=f"{'0' * 64}  whale-library-1.0.0-x86_64.AppImage\n".encode())

        with self.assertRaisesRegex(update_local.UpdateError, "SHA-256 mismatch"):
            self.run_update()

        self.assertFalse((self.dist / asset_name).exists())
        self.assert_no_partial_files()

    def test_malformed_sha256sums_is_rejected(self) -> None:
        self.set_release(sums=b"this is not a checksum manifest\n")

        with self.assertRaisesRegex(update_local.UpdateError, "malformed SHA256SUMS"):
            self.run_update()

        self.assert_no_partial_files()

    def test_wrong_appimage_asset_name_is_rejected(self) -> None:
        self.set_release(asset_name="whale-library-1.0.0-x86_64.AppImage.evil")

        with self.assertRaisesRegex(update_local.UpdateError, "exactly one"):
            self.run_update()

        self.assertEqual(list(self.dist.iterdir()), [])

    def test_malicious_asset_urls_are_rejected(self) -> None:
        urls = (
            "file:///etc/passwd",
            "https://example.com/whale-library-1.0.0-x86_64.AppImage",
            self.base_url + "/download/%252e%252e/secret",
        )
        for url in urls:
            with self.subTest(url=url):
                self.set_release(asset_url=url)
                with self.assertRaises(update_local.UpdateError):
                    self.run_update()
                self.assert_no_partial_files()

    def test_redirect_to_non_http_url_is_rejected(self) -> None:
        self.set_release()
        self.server.routes["/download/appimage"] = (302, {"Location": "file:///etc/passwd"}, b"")

        with self.assertRaises(update_local.UpdateError):
            self.run_update()

        self.assert_no_partial_files()

    def test_http_error_leaves_dist_unchanged(self) -> None:
        self.add_route("/repos/test/repo/releases/latest", b"server error", status=500)

        with self.assertRaises(update_local.UpdateError):
            self.run_update()

        self.assertEqual(list(self.dist.iterdir()), [])

    def test_wrong_appimage_size_is_rejected(self) -> None:
        asset_name = self.set_release(appimage_size=999)

        with self.assertRaisesRegex(update_local.UpdateError, "Content-Length"):
            self.run_update()

        self.assertFalse((self.dist / asset_name).exists())
        self.assert_no_partial_files()

    def test_existing_different_file_is_not_overwritten(self) -> None:
        asset_name = self.set_release()
        target = self.dist / asset_name

        def create_conflicting_file(path: str) -> None:
            if path == "/download/appimage":
                target.write_bytes(b"different existing content")

        self.server.before_response = create_conflicting_file
        with self.assertRaisesRegex(update_local.UpdateError, "different content"):
            self.run_update()

        self.assertEqual(target.read_bytes(), b"different existing content")
        self.assert_no_partial_files()

    def test_no_new_version_reports_latest_without_downloading(self) -> None:
        asset_name = self.set_release("0.10.0")
        existing = self.dist / asset_name
        existing.write_bytes(b"existing installation")

        output = io.StringIO()
        with redirect_stdout(output):
            result = update_local.run_update(self.dist, self.repository, timeout=5)

        self.assertIsNone(result)
        self.assertIn("已是最新版本", output.getvalue())
        self.assertEqual(existing.read_bytes(), b"existing installation")
        self.assertEqual(self.server.requests, ["/repos/test/repo/releases/latest"])

    def test_cli_accepts_dist_dir_and_repository(self) -> None:
        asset_name = self.set_release("2.3.4")

        result = subprocess.run(
            [
                sys.executable,
                str(MODULE_PATH),
                "--dist-dir",
                str(self.dist),
                "--repository",
                self.repository,
            ],
            text=True,
            capture_output=True,
            timeout=10,
            check=False,
        )

        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.dist / asset_name).read_bytes(), b"verified appimage bytes")
        self.assertIn("更新完成", result.stdout)


class LauncherTests(unittest.TestCase):
    def setUp(self) -> None:
        self.temporary = tempfile.TemporaryDirectory()
        self.root = Path(self.temporary.name)
        self.dist = self.root / "packaging" / "dist"
        self.dist.mkdir(parents=True)
        shutil.copy2(MODULE_PATH, self.root / "packaging" / MODULE_PATH.name)
        binary_dir = self.root / "bin"
        binary_dir.mkdir()
        self.script = self.root / "启动馆藏书架.sh"
        shutil.copy2(MODULE_PATH.parent.parent / self.script.name, self.script)
        self.result_file = self.root / "invocation"
        self.make_executable(binary_dir / "whale-library")

    def tearDown(self) -> None:
        self.temporary.cleanup()

    def make_executable(self, path: Path) -> None:
        path.write_text('#!/bin/sh\nprintf "%s\\n" "$0" "$@" > "$RESULT_FILE"\n', encoding="utf-8")
        path.chmod(0o755)

    def launch(self, library_root: str | None = None) -> list[str]:
        environment = os.environ.copy()
        environment["RESULT_FILE"] = str(self.result_file)
        environment.pop("WHALE_LIBRARY_ROOT", None)
        if library_root is not None:
            environment["WHALE_LIBRARY_ROOT"] = library_root
        result = subprocess.run(
            [str(self.script), "example", "two words"],
            text=True,
            capture_output=True,
            env=environment,
            timeout=10,
            check=False,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        return self.result_file.read_text(encoding="utf-8").splitlines()

    def test_launcher_selects_highest_semantic_appimage(self) -> None:
        self.make_executable(self.dist / "whale-library-0.9.0-x86_64.AppImage")
        newest = self.dist / "whale-library-0.10.0-x86_64.AppImage"
        self.make_executable(newest)

        invocation = self.launch("/chosen library")

        self.assertEqual(invocation[0], str(newest))
        self.assertEqual(invocation[1:], ["-library", "/chosen library", "example", "two words"])

    def test_launcher_falls_back_to_binary_without_library_override(self) -> None:
        invocation = self.launch()

        self.assertEqual(invocation[0], str(self.root / "bin" / "whale-library"))
        self.assertEqual(invocation[1:], ["example", "two words"])


class WrapperTests(unittest.TestCase):
    def test_update_wrapper_locates_updater_and_preserves_status(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            packaging = root / "packaging"
            packaging.mkdir()
            script = root / "更新馆藏书架.sh"
            shutil.copy2(MODULE_PATH.parent.parent / script.name, script)
            result_file = root / "arguments"
            (packaging / "update-local.py").write_text(
                "import os, pathlib, sys\n"
                "pathlib.Path(os.environ['RESULT_FILE']).write_text('\\n'.join(sys.argv[1:]))\n"
                "raise SystemExit(7)\n",
                encoding="utf-8",
            )
            environment = os.environ.copy()
            environment["RESULT_FILE"] = str(result_file)

            result = subprocess.run(
                [str(script), "--repository", "owner/repo"],
                text=True,
                capture_output=True,
                env=environment,
                timeout=10,
                check=False,
            )

            self.assertEqual(result.returncode, 7)
            self.assertEqual(
                result_file.read_text(encoding="utf-8").splitlines(),
                ["--dist-dir", str(packaging / "dist"), "--repository", "owner/repo"],
            )

    def test_desktop_template_contains_no_machine_specific_path(self) -> None:
        root = MODULE_PATH.parent.parent
        content = (root / "更新馆藏书架.desktop.in").read_text(encoding="utf-8")
        self.assertNotIn(str(root), content)
        self.assertIn('Exec="@PROJECT_ROOT@/更新馆藏书架.sh"', content)
        self.assertIn("Path=@PROJECT_ROOT@", content)
        self.assertIn("Icon=@PROJECT_ROOT@/packaging/whale-library.png", content)

    def test_desktop_installer_generates_local_entry(self) -> None:
        root = MODULE_PATH.parent.parent
        with tempfile.TemporaryDirectory() as directory:
            desktop = Path(directory) / "desktop"
            environment = dict(os.environ, XDG_DESKTOP_DIR=str(desktop))
            subprocess.run([str(root / "安装更新入口.sh")], env=environment, check=True)
            parser = configparser.ConfigParser(interpolation=None)
            parser.optionxform = str
            with (desktop / "更新馆藏书架.desktop").open(encoding="utf-8") as source:
                parser.read_file(source)
            entry = parser["Desktop Entry"]
            self.assertEqual(entry["Name"], "更新馆藏书架")
            self.assertEqual(entry["Terminal"], "true")
            self.assertEqual(entry["Path"], str(root))
            self.assertEqual(entry["Exec"], f'"{root / "更新馆藏书架.sh"}"')
            self.assertEqual(entry["Icon"], str(root / "packaging" / "whale-library.png"))


if __name__ == "__main__":
    unittest.main()
