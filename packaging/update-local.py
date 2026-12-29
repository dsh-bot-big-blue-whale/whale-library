#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (C) 2026 Whale Library contributors
# SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
# See LICENSE and NOTICE for full terms.

"""Explicitly download and install the latest verified x86-64 AppImage."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import hashlib
from http.client import HTTPException
import ipaddress
import json
import os
from pathlib import Path
import re
import sys
import tempfile
from urllib.error import HTTPError
from urllib.error import URLError
from urllib.parse import unquote
from urllib.parse import urljoin
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler
from urllib.request import ProxyHandler
from urllib.request import Request
from urllib.request import build_opener


DEFAULT_REPOSITORY = "dsh-bot-big-blue-whale/whale-library"
MAX_METADATA_BYTES = 4 * 1024 * 1024
MAX_CHECKSUM_BYTES = 1024 * 1024
GITHUB_DOWNLOAD_HOSTS = {
    "github.com",
    "objects.githubusercontent.com",
    "release-assets.githubusercontent.com",
}
REPOSITORY_PATTERN = re.compile(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+")
ASSET_PATTERN = re.compile(r"whale-library-(?P<version>.+)-x86_64\.AppImage")


SEMVER_PATTERN = re.compile(
    r"(?P<major>0|[1-9][0-9]*)\."
    r"(?P<minor>0|[1-9][0-9]*)\."
    r"(?P<patch>0|[1-9][0-9]*)"
    r"(?:-(?P<prerelease>"
    r"(?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)"
    r"(?:\.(?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*"
    r"))?"
    r"(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?"
)


@dataclass(frozen=True)
class Version:
    major: int
    minor: int
    patch: int
    prerelease: tuple[str, ...] = ()


def parse_version(text: str) -> Version:
    match = SEMVER_PATTERN.fullmatch(text)
    if match is None:
        raise ValueError(f"invalid semantic version: {text!r}")
    return Version(
        int(match.group("major")),
        int(match.group("minor")),
        int(match.group("patch")),
        tuple((match.group("prerelease") or "").split(".")) if match.group("prerelease") else (),
    )


def prerelease_key(identifier: str) -> tuple[int, int | str]:
    if identifier.isascii() and identifier.isdigit():
        return (0, int(identifier))
    return (1, identifier)


def version_key(version: Version) -> tuple[object, ...]:
    return (
        version.major,
        version.minor,
        version.patch,
        0 if version.prerelease else 1,
        tuple(prerelease_key(identifier) for identifier in version.prerelease),
    )


class UpdateError(RuntimeError):
    """A network, release metadata, integrity, or installation failure."""


@dataclass(frozen=True)
class ReleaseAsset:
    name: str
    size: int
    url: str


@dataclass(frozen=True)
class Release:
    version: Version
    version_text: str
    appimage: ReleaseAsset
    checksums: ReleaseAsset


def loopback_host(hostname: str | None) -> bool:
    if hostname == "localhost":
        return True
    try:
        return ipaddress.ip_address(hostname or "").is_loopback
    except ValueError:
        return False


def safe_url_path(path: str) -> bool:
    decoded = path
    for _ in range(16):
        try:
            expanded = unquote(decoded, errors="strict")
        except (UnicodeDecodeError, ValueError):
            return False
        if expanded == decoded:
            break
        decoded = expanded
    else:
        return False
    return "\x00" not in decoded and "\\" not in decoded and not any(
        segment in {".", ".."} for segment in decoded.split("/")
    )


def validate_url(url: str, local_origin: str | None, allow_api: bool = False) -> None:
    try:
        parsed = urlsplit(url)
        port = parsed.port
    except ValueError as error:
        raise UpdateError(f"invalid URL: {url!r}") from error
    del port
    if parsed.username is not None or parsed.password is not None or parsed.fragment:
        raise UpdateError(f"unsafe URL: {url!r}")
    if not safe_url_path(parsed.path):
        raise UpdateError(f"unsafe URL path: {url!r}")
    origin = f"{parsed.scheme}://{parsed.netloc}"
    if local_origin is not None and origin == local_origin:
        if parsed.scheme != "http" or not loopback_host(parsed.hostname):
            raise UpdateError(f"invalid local test URL: {url!r}")
        return
    allowed_hosts = GITHUB_DOWNLOAD_HOSTS | ({"api.github.com"} if allow_api else set())
    if parsed.scheme != "https" or parsed.hostname not in allowed_hosts:
        raise UpdateError(f"download URL is not an approved GitHub HTTPS URL: {url!r}")


def release_api_url(repository: str) -> tuple[str, str | None]:
    if REPOSITORY_PATTERN.fullmatch(repository):
        return f"https://api.github.com/repos/{repository}/releases/latest", None
    try:
        parsed = urlsplit(repository)
        parsed.port
    except ValueError as error:
        raise UpdateError("invalid repository URL") from error
    origin = f"{parsed.scheme}://{parsed.netloc}"
    if (
        parsed.scheme == "http"
        and loopback_host(parsed.hostname)
        and parsed.username is None
        and parsed.password is None
        and not parsed.query
        and not parsed.fragment
        and parsed.path
        and safe_url_path(parsed.path)
    ):
        return repository.rstrip("/") + "/releases/latest", origin
    raise UpdateError("repository must be owner/name or an explicit loopback HTTP fixture URL")


class SafeRedirectHandler(HTTPRedirectHandler):
    def __init__(self, local_origin: str | None, allow_api: bool) -> None:
        self.local_origin = local_origin
        self.allow_api = allow_api

    def redirect_request(self, req: Request, fp: object, code: int, msg: str, headers: object, newurl: str) -> Request | None:
        newurl = urljoin(req.full_url, newurl)
        try:
            validate_url(newurl, self.local_origin, self.allow_api)
            if urlsplit(newurl).scheme not in {"http", "https"}:
                raise UpdateError(f"redirected to a non-HTTP(S) URL: {newurl!r}")
            return super().redirect_request(req, fp, code, msg, headers, newurl)
        except Exception:
            close = getattr(fp, "close", None)
            if close is not None:
                close()
            raise


def open_url(url: str, local_origin: str | None, timeout: float, allow_api: bool = False):
    validate_url(url, local_origin, allow_api)
    opener = build_opener(ProxyHandler({}), SafeRedirectHandler(local_origin, allow_api))
    request = Request(url, headers={"Accept": "application/vnd.github+json", "User-Agent": "whale-library-update"})
    try:
        response = opener.open(request, timeout=timeout)
    except HTTPError as error:
        error.close()
        raise
    try:
        validate_url(response.geturl(), local_origin, allow_api)
    except Exception:
        response.close()
        raise
    return response


def read_response(response, maximum: int, expected_size: int | None = None) -> bytes:
    length = response.headers.get("Content-Length")
    if expected_size is not None and (length is None or not length.isdigit() or int(length) != expected_size):
        raise UpdateError("response Content-Length does not match release metadata")
    data = bytearray()
    while True:
        chunk = response.read(min(65536, maximum - len(data) + 1))
        if not chunk:
            break
        data.extend(chunk)
        if len(data) > maximum or (expected_size is not None and len(data) > expected_size):
            raise UpdateError("response is larger than expected")
    if expected_size is not None and len(data) != expected_size:
        raise UpdateError("response size does not match release metadata")
    return bytes(data)


def release_asset(metadata: dict[str, object], name: str) -> ReleaseAsset:
    matches = [asset for asset in metadata["assets"] if isinstance(asset, dict) and asset.get("name") == name]
    if len(matches) != 1:
        raise UpdateError(f"release must contain exactly one {name!r} asset")
    asset = matches[0]
    size = asset.get("size")
    url = asset.get("browser_download_url")
    if type(size) is not int or size <= 0 or not isinstance(url, str):
        raise UpdateError(f"invalid release metadata for {name!r}")
    return ReleaseAsset(name, size, url)


def fetch_release(repository: str, timeout: float) -> tuple[Release, str | None]:
    api_url, local_origin = release_api_url(repository)
    with open_url(api_url, local_origin, timeout, allow_api=True) as response:
        payload = read_response(response, MAX_METADATA_BYTES)
    try:
        metadata = json.loads(payload)
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise UpdateError("release metadata is not valid JSON") from error
    if not isinstance(metadata, dict) or not isinstance(metadata.get("assets"), list):
        raise UpdateError("release metadata has an invalid structure")
    tag = metadata.get("tag_name")
    if not isinstance(tag, str):
        raise UpdateError("release tag_name is missing")
    version_text = tag[1:] if tag.startswith("v") else tag
    try:
        version = parse_version(version_text)
    except ValueError as error:
        raise UpdateError(str(error)) from error
    appimage_name = f"whale-library-{version_text}-x86_64.AppImage"
    release = Release(
        version,
        version_text,
        release_asset(metadata, appimage_name),
        release_asset(metadata, "SHA256SUMS"),
    )
    for asset in (release.appimage, release.checksums):
        validate_url(asset.url, local_origin)
    if release.checksums.size > MAX_CHECKSUM_BYTES:
        raise UpdateError("SHA256SUMS is unreasonably large")
    return release, local_origin


def parse_sha256sums(data: bytes, expected_name: str) -> str:
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError as error:
        raise UpdateError("SHA256SUMS is not UTF-8") from error
    entries: dict[str, str] = {}
    for line in text.splitlines():
        match = re.fullmatch(r"([0-9A-Fa-f]{64}) ([ *])([^/\\\x00]+)", line)
        if match is None or match.group(3) in {".", ".."}:
            raise UpdateError(f"malformed SHA256SUMS line: {line!r}")
        name = match.group(3)
        if name in entries:
            raise UpdateError(f"duplicate SHA256SUMS entry: {name!r}")
        entries[name] = match.group(1).lower()
    if expected_name not in entries:
        raise UpdateError(f"SHA256SUMS has no entry for {expected_name!r}")
    return entries[expected_name]


def installed_appimages(dist_dir: Path) -> list[tuple[Version, Path]]:
    versions = []
    if not dist_dir.is_dir():
        return versions
    for path in dist_dir.iterdir():
        match = ASSET_PATTERN.fullmatch(path.name)
        if match is None or path.is_symlink() or not path.is_file():
            continue
        try:
            version = parse_version(match.group("version"))
        except ValueError:
            continue
        versions.append((version, path))
    return versions


def file_digest(path: Path) -> tuple[int, str]:
    digest = hashlib.sha256()
    size = 0
    with path.open("rb") as source:
        while chunk := source.read(1024 * 1024):
            size += len(chunk)
            digest.update(chunk)
    return size, digest.hexdigest()


def publish_noreplace(source: Path, target: Path) -> None:
    """Atomically publish a completed download without replacing a racing file."""
    try:
        os.link(source, target)
    except FileExistsError as error:
        raise UpdateError(f"existing file appeared during installation: {target}") from error
    os.unlink(source)


def run_update(dist_dir: Path, repository: str = DEFAULT_REPOSITORY, timeout: float = 30) -> Path | None:
    temporary_name: str | None = None
    try:
        dist_dir.mkdir(parents=True, exist_ok=True)
        release, local_origin = fetch_release(repository, timeout)
        installed = installed_appimages(dist_dir)
        if installed:
            newest_version, newest_path = max(installed, key=lambda item: (version_key(item[0]), item[1].name))
            if version_key(release.version) <= version_key(newest_version):
                print(f"已是最新版本：{newest_path.name}")
                return None
        with open_url(release.checksums.url, local_origin, timeout) as response:
            checksum_data = read_response(response, MAX_CHECKSUM_BYTES, release.checksums.size)
        expected_digest = parse_sha256sums(checksum_data, release.appimage.name)
        target = dist_dir / release.appimage.name
        if target.is_symlink():
            raise UpdateError(f"refusing to replace symbolic link: {target}")
        if target.exists():
            if not target.is_file() or file_digest(target) != (release.appimage.size, expected_digest):
                raise UpdateError(f"existing file has different content: {target}")
            print(f"已安装并校验：{target.name}")
            return None
        with open_url(release.appimage.url, local_origin, timeout) as response:
            length = response.headers.get("Content-Length")
            if length is None or not length.isdigit() or int(length) != release.appimage.size:
                raise UpdateError("AppImage Content-Length does not match release metadata")
            digest = hashlib.sha256()
            remaining = release.appimage.size
            with tempfile.NamedTemporaryFile(
                mode="wb", prefix=f".{target.name}.", suffix=".part", dir=dist_dir, delete=False
            ) as output:
                temporary_name = output.name
                while remaining:
                    chunk = response.read(min(1024 * 1024, remaining + 1))
                    if not chunk:
                        raise UpdateError("AppImage ended before the expected size")
                    output.write(chunk)
                    digest.update(chunk)
                    remaining -= len(chunk)
                    if remaining < 0:
                        raise UpdateError("AppImage is larger than release metadata")
                if response.read(1):
                    raise UpdateError("AppImage has trailing data")
                output.flush()
                os.fchmod(output.fileno(), 0o755)
                os.fsync(output.fileno())
        if digest.hexdigest() != expected_digest:
            raise UpdateError("AppImage SHA-256 mismatch")
        if target.is_symlink():
            raise UpdateError(f"refusing to replace symbolic link: {target}")
        if target.exists():
            if not target.is_file() or file_digest(target) != (release.appimage.size, expected_digest):
                raise UpdateError(f"existing file has different content: {target}")
            os.unlink(temporary_name)
            temporary_name = None
            print(f"已安装并校验：{target.name}")
            return None
        publish_noreplace(Path(temporary_name), target)
        temporary_name = None
        print(f"更新完成：{target}")
        return target
    except UpdateError:
        raise
    except (HTTPError, URLError, HTTPException, TimeoutError, OSError) as error:
        raise UpdateError(f"update failed: {error}") from error
    finally:
        if temporary_name is not None:
            try:
                os.unlink(temporary_name)
            except FileNotFoundError:
                pass


def main(argv: list[str] | None = None) -> int:
    source_root = Path(__file__).resolve().parent.parent
    parser = argparse.ArgumentParser(description="显式下载、校验并安装最新的 Whale Library AppImage")
    parser.add_argument("--dist-dir", type=Path, default=source_root / "packaging" / "dist")
    parser.add_argument("--repository", default=DEFAULT_REPOSITORY, help="owner/name，或本地 HTTP 测试仓库 API 根 URL")
    arguments = parser.parse_args(argv)
    try:
        run_update(arguments.dist_dir, arguments.repository)
    except UpdateError as error:
        print(f"更新失败：{error}", file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        print("更新已取消。", file=sys.stderr)
        return 130
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
