#!/usr/bin/env bash
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

set -euo pipefail

umask 022

PACKAGING_DIR=$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
PROJECT_ROOT=$(CDPATH= cd -- "$PACKAGING_DIR/.." && pwd)
DIST_DIR=${DIST_DIR:-"$PACKAGING_DIR/dist"}
WORK_DIR=${WORK_DIR:-"$PACKAGING_DIR/work"}
APP_DIR="$WORK_DIR/AppDir"
DEB_DIR="$WORK_DIR/deb"
NOTICE_DIR="$WORK_DIR/third-party"
SYSTEM_SOURCE_CACHE=${SYSTEM_SOURCE_CACHE:-"$WORK_DIR/system-source-cache"}
VERSION=${VERSION:-1.0.0}
DEBIAN_REVISION=${DEBIAN_REVISION:-1}
MAINTAINER=${MAINTAINER:-Whale Library Contributors}
SKIP_BUILD=${SKIP_BUILD:-0}
DESKTOP_TAGS='desktop production webkit2_41'
LINUXDEPLOY=${LINUXDEPLOY:-}
LINUXDEPLOY_GTK_PLUGIN=${LINUXDEPLOY_GTK_PLUGIN:-}

if [[ -z "${GO:-}" ]]; then
    echo "error: set GO to a Go 1.26.12 executable (for example: GO=go1.26.12)" >&2
    exit 2
fi
if [[ "$SKIP_BUILD" != 0 && "$SKIP_BUILD" != 1 ]]; then
    echo "error: SKIP_BUILD must be 0 or 1" >&2
    exit 2
fi
if [[ ! "$DEBIAN_REVISION" =~ ^[0-9A-Za-z][0-9A-Za-z.+~-]*$ ]]; then
    echo "error: DEBIAN_REVISION contains unsupported characters: $DEBIAN_REVISION" >&2
    exit 2
fi
if [[ "$MAINTAINER" == *$'\n'* || "$MAINTAINER" == *$'\r'* ]]; then
    echo "error: MAINTAINER must be one line" >&2
    exit 2
fi
if [[ $(uname -s) != Linux || $(uname -m) != x86_64 ]]; then
    echo "error: packaging must run on Linux amd64" >&2
    exit 2
fi
if [[ -n "${APPIMAGETOOL:-}" && "$EUID" -ne 0 ]]; then
    echo "error: full AppImage packaging must run in the documented root Ubuntu 24.04 build container (APT source indexes are required)" >&2
    exit 2
fi
if [[ ! -f "$PROJECT_ROOT/go.mod" || ! -f "$PROJECT_ROOT/cmd/library/main.go" ]]; then
    echo "error: packaging directory is not directly below the whale-library source root" >&2
    exit 2
fi

for command_name in python3 dpkg-deb dpkg-shlibdeps file readelf; do
    if ! command -v "$command_name" >/dev/null 2>&1; then
        echo "error: required command not found: $command_name" >&2
        exit 2
    fi
done
if ! command -v "$GO" >/dev/null 2>&1; then
    echo "error: GO is not executable or is absent from PATH: $GO" >&2
    exit 2
fi
GO_VERSION_OUTPUT=$(env -u LD_LIBRARY_PATH "$GO" version)
if [[ ! "$GO_VERSION_OUTPUT" =~ ^go[[:space:]]version[[:space:]]go1\.26\.12([[:space:]]|$) ]]; then
    echo "error: Go 1.26.12 is required; GO reports: $GO_VERSION_OUTPUT" >&2
    exit 2
fi
if [[ -n "$APPIMAGETOOL" && "$APPIMAGETOOL" != "skip" ]]; then
    if ! command -v bison >/dev/null 2>&1; then
        echo "error: AppImage source evidence requires Ubuntu Bison 3.8.2" >&2
        exit 2
    fi
    BISON_VERSION_OUTPUT=$(bison --version 2>/dev/null || true)
    BISON_PACKAGE_VERSION=$(dpkg-query -W -f='${Version}' bison 2>/dev/null || true)
    if [[ "$BISON_VERSION_OUTPUT" != "bison (GNU Bison) 3.8.2"* || "$BISON_PACKAGE_VERSION" != "2:3.8.2+dfsg-1ubuntu0.24.04.1" ]]; then
        echo "error: AppImage source evidence requires Ubuntu bison 2:3.8.2+dfsg-1ubuntu0.24.04.1" >&2
        exit 2
    fi
fi
if [[ "$SKIP_BUILD" == 0 ]]; then
    if ! command -v pkg-config >/dev/null 2>&1 || ! pkg-config --exists gtk+-3.0 webkit2gtk-4.1; then
        echo "error: install pkg-config, GTK3, and WebKit2GTK 4.1 development packages" >&2
        exit 2
    fi
fi

mkdir -p -- "$DIST_DIR" "$WORK_DIR"
rm -rf -- "$APP_DIR" "$DEB_DIR" "$NOTICE_DIR"
rm -f -- "$WORK_DIR/modules.json" "$WORK_DIR/buildinfo-whale-library.txt" \
    "$WORK_DIR/buildinfo-whale-library-web.txt" "$WORK_DIR/buildinfo-whale-library-update.txt"

GO_ENV=(env -u LD_LIBRARY_PATH GOENV=off GOTOOLCHAIN=local GOOS=linux GOARCH=amd64 CGO_ENABLED=1 GOWORK=off GOFLAGS=)

install -Dm755 "$PACKAGING_DIR/AppRun" "$APP_DIR/AppRun"
install -Dm644 "$PACKAGING_DIR/whale-library.desktop" "$APP_DIR/whale-library.desktop"
install -Dm644 "$PACKAGING_DIR/whale-library.desktop" "$APP_DIR/usr/share/applications/whale-library.desktop"
install -Dm644 "$PACKAGING_DIR/whale-library.svg" "$APP_DIR/whale-library.svg"
install -Dm644 "$PACKAGING_DIR/whale-library.png" "$APP_DIR/whale-library.png"
install -Dm644 "$PACKAGING_DIR/whale-library.svg" "$APP_DIR/usr/share/icons/hicolor/scalable/apps/whale-library.svg"
install -Dm644 "$PACKAGING_DIR/whale-library.png" "$APP_DIR/usr/share/icons/hicolor/256x256/apps/whale-library.png"
ln -s whale-library.png "$APP_DIR/.DirIcon"
install -Dm644 "$PACKAGING_DIR/whale-library.desktop" "$DEB_DIR/usr/share/applications/whale-library.desktop"
install -Dm644 "$PACKAGING_DIR/whale-library-web.desktop" "$DEB_DIR/usr/share/applications/whale-library-web.desktop"
install -Dm644 "$PACKAGING_DIR/whale-library.svg" "$DEB_DIR/usr/share/icons/hicolor/scalable/apps/whale-library.svg"

cd "$PROJECT_ROOT"
if [[ "$SKIP_BUILD" == 1 ]]; then
    for name in whale-library whale-library-web whale-library-update; do
        if [[ ! -f "$PROJECT_ROOT/bin/$name" || ! -x "$PROJECT_ROOT/bin/$name" ]]; then
            echo "error: prebuilt executable is missing: bin/$name" >&2
            exit 2
        fi
        install -Dm755 "$PROJECT_ROOT/bin/$name" "$APP_DIR/usr/bin/$name"
    done
else
    "${GO_ENV[@]}" "$GO" build -mod=readonly -buildvcs=false -trimpath -tags= \
        -ldflags='-s -w' -o "$APP_DIR/usr/bin/whale-library-web" ./cmd/library
    "${GO_ENV[@]}" "$GO" build -mod=readonly -buildvcs=false -trimpath -tags "$DESKTOP_TAGS" \
        -ldflags='-s -w' -o "$APP_DIR/usr/bin/whale-library" ./cmd/library
    "${GO_ENV[@]}" CGO_ENABLED=0 "$GO" build -mod=readonly -buildvcs=false -trimpath \
        -ldflags='-s -w' -o "$APP_DIR/usr/bin/whale-library-update" ./cmd/updater
fi
ACTUAL_VERSION=$("$APP_DIR/usr/bin/whale-library-update" --check-version)
if [[ "$ACTUAL_VERSION" != "$VERSION" ]]; then
    echo "error: updater version $ACTUAL_VERSION does not match release $VERSION" >&2
    exit 1
fi
APP_VERSION_OUTPUT=$("$APP_DIR/usr/bin/whale-library-web" --version)
if [[ "$APP_VERSION_OUTPUT" != "whale-library-web $VERSION ("* ]]; then
    echo "error: application version output does not match release $VERSION: $APP_VERSION_OUTPUT" >&2
    exit 1
fi
chmod 0755 "$APP_DIR/usr/bin/whale-library" "$APP_DIR/usr/bin/whale-library-web" "$APP_DIR/usr/bin/whale-library-update"
install -Dm755 "$APP_DIR/usr/bin/whale-library" "$DEB_DIR/usr/bin/whale-library"
install -Dm755 "$APP_DIR/usr/bin/whale-library-web" "$DEB_DIR/usr/bin/whale-library-web"
install -Dm755 "$APP_DIR/usr/bin/whale-library-update" "$DEB_DIR/usr/bin/whale-library-update"

if [[ -n "${APPIMAGETOOL:-}" ]]; then
    if [[ -z "$LINUXDEPLOY" || ! -x "$LINUXDEPLOY" || -z "$LINUXDEPLOY_GTK_PLUGIN" || ! -f "$LINUXDEPLOY_GTK_PLUGIN" ]]; then
        echo "error: set executable LINUXDEPLOY and LINUXDEPLOY_GTK_PLUGIN for the self-contained AppImage" >&2
        exit 2
    fi
    if [[ "$(dirname -- "$LINUXDEPLOY")" != "$(dirname -- "$LINUXDEPLOY_GTK_PLUGIN")" ]]; then
        echo "error: linuxdeploy and linuxdeploy-plugin-gtk.sh must be in the same directory" >&2
        exit 2
    fi
    printf '%s  %s\n' '36afdc02a991409fc418c110ecc23b1d0e89b792b437551d64a165c585efb0a1' "$LINUXDEPLOY" | sha256sum -c -
    printf '%s  %s\n' '2e5ca25dd35816e963f37f4e98479c928eea841dc75aed1314cb6cccee136207' "$LINUXDEPLOY_GTK_PLUGIN" | sha256sum -c -
    WEBKIT_HELPER=$(dpkg-query -L libwebkit2gtk-4.1-0 | awk '/\/WebKitWebProcess$/ {print; exit}')
    if [[ -z "$WEBKIT_HELPER" || ! -x "$WEBKIT_HELPER" ]]; then
        echo "error: cannot locate the WebKitGTK helper processes" >&2
        exit 2
    fi
    WEBKIT_HELPER_DIR=$(dirname -- "$WEBKIT_HELPER")
    BWRAP_PATH=$(command -v bwrap || true)
    XDG_DBUS_PROXY_PATH=$(command -v xdg-dbus-proxy || true)
    if [[ -z "$BWRAP_PATH" || -z "$XDG_DBUS_PROXY_PATH" ]]; then
        echo "error: bubblewrap and xdg-dbus-proxy are required for WebKit's sandbox" >&2
        exit 2
    fi
    install -d -m755 "$APP_DIR/usr/lib"
    cp -a "$WEBKIT_HELPER_DIR" "$APP_DIR/usr/lib/"
    install -Dm644 /usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc "$APP_DIR/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc"
    install -Dm644 /usr/share/doc/fonts-noto-cjk/copyright "$APP_DIR/usr/share/doc/fonts-noto-cjk/copyright"
    install -Dm644 "$PACKAGING_DIR/fonts.conf" "$APP_DIR/etc/fonts/fonts.conf"
    MESA_GALLIUM=$(find /usr/lib/x86_64-linux-gnu -maxdepth 1 -type f -name 'libgallium-*.so' -print -quit)
    if [[ -z "$MESA_GALLIUM" || ! -f "$MESA_GALLIUM" ]]; then
        echo "error: cannot locate the Mesa Gallium runtime" >&2
        exit 2
    fi
    install -Dm644 "$MESA_GALLIUM" "$APP_DIR/usr/lib/$(basename -- "$MESA_GALLIUM")"
    cp -a /usr/lib/x86_64-linux-gnu/dri "$APP_DIR/usr/lib/"
    install -Dm644 /usr/share/glvnd/egl_vendor.d/50_mesa.json "$APP_DIR/usr/share/glvnd/egl_vendor.d/50_mesa.json"
    cp -a /usr/share/icons/Adwaita "$APP_DIR/usr/share/icons/"
    cp -a /usr/share/icons/hicolor "$APP_DIR/usr/share/icons/"
    cp -a /usr/share/mime "$APP_DIR/usr/share/"
    install -Dm644 /usr/share/doc/adwaita-icon-theme/copyright "$APP_DIR/usr/share/doc/adwaita-icon-theme/copyright"
    install -Dm644 /usr/share/doc/hicolor-icon-theme/copyright "$APP_DIR/usr/share/doc/hicolor-icon-theme/copyright"
    install -Dm644 /usr/share/doc/shared-mime-info/copyright "$APP_DIR/usr/share/doc/shared-mime-info/copyright"
    for runtime_library in libEGL_mesa.so.0 libGLX_mesa.so.0 libGLESv2.so.2 libGLESv1_CM.so.1 libOpenGL.so.0 libglapi.so.0 libxcb-dri3.so.0; do
        if [[ -f "/usr/lib/x86_64-linux-gnu/$runtime_library" ]]; then
            install -Dm644 "/usr/lib/x86_64-linux-gnu/$runtime_library" "$APP_DIR/usr/lib/$runtime_library"
        fi
    done
    DEPLOY_COMMAND=(env -u LD_LIBRARY_PATH DEPLOY_GTK_VERSION=3 "$LINUXDEPLOY" --appimage-extract-and-run
        --appdir "$APP_DIR"
        --executable "$APP_DIR/usr/bin/whale-library"
        --executable "$APP_DIR/usr/bin/whale-library-web"
        --executable "$BWRAP_PATH"
        --executable "$XDG_DBUS_PROXY_PATH")
    for helper_name in WebKitWebProcess WebKitNetworkProcess WebKitGPUProcess; do
        DEPLOY_COMMAND+=(--executable "$APP_DIR/usr/lib/$(basename -- "$WEBKIT_HELPER_DIR")/$helper_name")
    done
    DEPLOY_COMMAND+=(--plugin gtk --custom-apprun "$PACKAGING_DIR/AppRun")
    "${DEPLOY_COMMAND[@]}"
    chmod 0755 "$APP_DIR/usr/bin/bwrap" "$APP_DIR/usr/bin/xdg-dbus-proxy"
    python3 "$PACKAGING_DIR/relocate-webkit.py" --appdir "$APP_DIR" --helper-dir "$WEBKIT_HELPER_DIR"
    # linuxdeploy/patchelf rewrites the main ELF headers, which Go's buildinfo
    # reader cannot consume. AppRun supplies LD_LIBRARY_PATH, so restore the
    # pristine Go executables while retaining every deployed dependency.
    install -Dm755 "$DEB_DIR/usr/bin/whale-library" "$APP_DIR/usr/bin/whale-library"
    install -Dm755 "$DEB_DIR/usr/bin/whale-library-web" "$APP_DIR/usr/bin/whale-library-web"
    RUNTIME_ROOTS=(--root "$DEB_DIR/usr/bin/whale-library" --root "$DEB_DIR/usr/bin/whale-library-web"
        --root "$APP_DIR/usr/bin/bwrap" --root "$APP_DIR/usr/bin/xdg-dbus-proxy")
    for helper_name in WebKitWebProcess WebKitNetworkProcess WebKitGPUProcess; do
        RUNTIME_ROOTS+=(--root "$APP_DIR/usr/lib/$(basename -- "$WEBKIT_HELPER_DIR")/$helper_name")
    done
    RUNTIME_ROOTS+=(--root "$APP_DIR/usr/lib/$(basename -- "$MESA_GALLIUM")" --root "$APP_DIR/usr/lib/dri/libdril_dri.so")
    for runtime_library in libEGL_mesa.so.0 libGLX_mesa.so.0 libGLESv2.so.2 libGLESv1_CM.so.1 libOpenGL.so.0 libglapi.so.0 libxcb-dri3.so.0; do
        if [[ -f "$APP_DIR/usr/lib/$runtime_library" ]]; then
            RUNTIME_ROOTS+=(--root "$APP_DIR/usr/lib/$runtime_library")
        fi
    done
    python3 "$PACKAGING_DIR/collect-runtime.py" --appdir "$APP_DIR" "${RUNTIME_ROOTS[@]}"
fi

validate_binary() {
    local name=$1
    local flavor=$2
    local binary="$APP_DIR/usr/bin/$name"
    local metadata first_line file_info needed expected_cgo=1
    file_info=$(file -b "$binary")
    if [[ "$file_info" != *"ELF 64-bit LSB"* || "$file_info" != *"x86-64"* ]]; then
        echo "error: $name is not a Linux amd64 ELF: $file_info" >&2
        exit 1
    fi
    if ! metadata=$(env -u LD_LIBRARY_PATH "$GO" version -m "$binary"); then
        echo "error: go version -m cannot read $name" >&2
        exit 1
    fi
    printf '%s\n' "$metadata" > "$WORK_DIR/buildinfo-$name.txt"
    first_line=${metadata%%$'\n'*}
    if [[ ! "$first_line" =~ :[[:space:]]go1\.26\.12([[:space:]]|$) ]]; then
        echo "error: $name was not built by Go 1.26.12: $first_line" >&2
        exit 1
    fi
    if [[ "$flavor" == updater ]]; then
        expected_cgo=0
    fi
    for setting in '-trimpath=true' "CGO_ENABLED=$expected_cgo" 'GOARCH=amd64' 'GOOS=linux'; do
        if [[ "$metadata" != *"$setting"* ]]; then
            echo "error: $name build info lacks $setting" >&2
            exit 1
        fi
    done
    needed=$(readelf -d "$binary" 2>/dev/null || true)
    if [[ "$flavor" == desktop ]]; then
        for library in 'libwebkit2gtk-4.1.so.0' 'libgtk-3.so.0'; do
            if [[ "$needed" != *"$library"* ]]; then
                echo "error: native binary lacks DT_NEEDED $library" >&2
                exit 1
            fi
        done
    elif [[ "$needed" == *'libwebkit2gtk'* || "$needed" == *'libgtk-3'* ]]; then
        echo "error: web binary unexpectedly links GTK/WebKit" >&2
        exit 1
    fi
}
validate_binary whale-library desktop
validate_binary whale-library-web web
validate_binary whale-library-update updater

"${GO_ENV[@]}" "$GO" list -mod=readonly -m -json all > "$WORK_DIR/modules.json"
python3 "$PACKAGING_DIR/collect-notices.py" \
    --modules-json "$WORK_DIR/modules.json" \
    --buildinfo "$WORK_DIR/buildinfo-whale-library.txt" \
    --buildinfo "$WORK_DIR/buildinfo-whale-library-web.txt" \
    --module-cache "$("${GO_ENV[@]}" "$GO" env GOMODCACHE)" \
    --go-root "$("${GO_ENV[@]}" "$GO" env GOROOT)" \
    --output "$NOTICE_DIR"

for doc_root in "$APP_DIR/usr/share/doc/whale-library" "$DEB_DIR/usr/share/doc/whale-library"; do
    install -Dm644 "$PACKAGING_DIR/copyright" "$doc_root/copyright"
    install -Dm644 "$PROJECT_ROOT/LICENSE" "$doc_root/LICENSE"
    install -Dm644 "$PROJECT_ROOT/NOTICE" "$doc_root/NOTICE"
    install -Dm644 "$PACKAGING_DIR/SOURCE.txt" "$doc_root/SOURCE.txt"
    install -Dm644 "$PACKAGING_DIR/README.md" "$doc_root/README.packaging.md"
    install -d -m755 "$doc_root/third-party"
    cp -a "$NOTICE_DIR/." "$doc_root/third-party/"
done

mkdir -p "$WORK_DIR/debian"
cat >"$WORK_DIR/debian/control" <<'EOF_SCAN_CONTROL'
Source: whale-library
Section: utils
Priority: optional
Maintainer: Whale Library maintainers
Standards-Version: 4.6.2

Package: whale-library
Architecture: amd64
Description: Local ebook library browser
EOF_SCAN_CONTROL
SHLIBS_OUTPUT=$(cd "$WORK_DIR" && env -u LD_LIBRARY_PATH dpkg-shlibdeps -O \
    -e"$DEB_DIR/usr/bin/whale-library" \
    -e"$DEB_DIR/usr/bin/whale-library-web" \
    -e"$DEB_DIR/usr/bin/whale-library-update")
DEPENDS=${SHLIBS_OUTPUT#shlibs:Depends=}
if [[ -z "$DEPENDS" || "$DEPENDS" == "$SHLIBS_OUTPUT" ]]; then
    echo "error: dpkg-shlibdeps did not return shlibs:Depends" >&2
    exit 1
fi

install -d -m755 "$DEB_DIR/DEBIAN"
cat > "$DEB_DIR/DEBIAN/control" <<EOF_CONTROL
Package: whale-library
Version: ${VERSION}-${DEBIAN_REVISION}
Section: utils
Priority: optional
Architecture: amd64
Maintainer: ${MAINTAINER}
Depends: ${DEPENDS}
Recommends: fonts-noto-cjk
Description: Local library catalog and document exporter
 Whale Library provides a native desktop window and a loopback-only web UI.
 Library files, catalog TSV files, SQLite indexes, screenshots, and personal
 configuration are not included. The user selects or supplies library data.
EOF_CONTROL
chmod 0644 "$DEB_DIR/DEBIAN/control"

DEB_PATH="$DIST_DIR/whale-library_${VERSION}-${DEBIAN_REVISION}_amd64.deb"
APPIMAGE_PATH="$DIST_DIR/whale-library-${VERSION}-x86_64.AppImage"
SOURCE_PATH="$DIST_DIR/whale-library-${VERSION}-source.tar.xz"
SYSTEM_SOURCE_PATH="$DIST_DIR/whale-library-${VERSION}-system-third-party.tar.xz"
CHECKSUMS_PATH="$DIST_DIR/SHA256SUMS"
RELEASE_TEMP=$(mktemp -d "$DIST_DIR/.release-tmp.XXXXXX")
cleanup_release_temp() {
    if [[ -n "${RELEASE_TEMP:-}" && -d "$RELEASE_TEMP" && "$RELEASE_TEMP" == "$DIST_DIR"/.release-tmp.* ]]; then
        rm -rf -- "$RELEASE_TEMP"
    fi
}
trap cleanup_release_temp EXIT
dpkg-deb --build --root-owner-group --uniform-compression -Zxz "$DEB_DIR" "$RELEASE_TEMP/package.deb"

if [[ -n "${APPIMAGETOOL:-}" ]]; then
    if ! command -v "$APPIMAGETOOL" >/dev/null 2>&1; then
        echo "error: APPIMAGETOOL is not executable or is absent from PATH: $APPIMAGETOOL" >&2
        exit 2
    fi
    if [[ -z "${APPIMAGE_RUNTIME:-}" || ! -f "$APPIMAGE_RUNTIME" ]]; then
        echo "error: set APPIMAGE_RUNTIME to the pinned official runtime-x86_64 file" >&2
        exit 2
    fi
    printf '%s  %s\n' '617aa77314d57c8b8e4fae9c3f0b35af7b30d5529cb69e98f64f92510ed98a46' "$APPIMAGE_RUNTIME" | sha256sum -c -
    env -u LD_LIBRARY_PATH ARCH=x86_64 "$APPIMAGETOOL" --runtime-file "$APPIMAGE_RUNTIME" "$APP_DIR" "$RELEASE_TEMP/app.AppImage"
    chmod 0755 "$RELEASE_TEMP/app.AppImage"
else
    echo "AppImage not generated: set APPIMAGETOOL to an appimagetool executable and rebuild."
    echo "The AppDir remains available at $APP_DIR"
fi

python3 "$PACKAGING_DIR/build-source.py" --source-root "$PROJECT_ROOT" --output "$RELEASE_TEMP/source.tar.xz" --version "$VERSION"
if [[ -f "$RELEASE_TEMP/app.AppImage" ]]; then
    # The release image intentionally drops APT indexes; source retrieval
    # needs current deb-src indexes even when every binary package is cached.
    apt-get update
    python3 "$PACKAGING_DIR/collect-system-sources.py" --appdir "$APP_DIR" --cache "$SYSTEM_SOURCE_CACHE" --output "$RELEASE_TEMP/system-third-party.tar.xz" --version "$VERSION"
fi
built_appimage=false
built_system_source=false
if [[ -f "$RELEASE_TEMP/app.AppImage" ]]; then
    built_appimage=true
fi
if [[ -f "$RELEASE_TEMP/system-third-party.tar.xz" ]]; then
    built_system_source=true
fi
mv -f -- "$RELEASE_TEMP/package.deb" "$DEB_PATH"
if [[ "$built_appimage" == true ]]; then
    mv -f -- "$RELEASE_TEMP/app.AppImage" "$APPIMAGE_PATH"
fi
mv -f -- "$RELEASE_TEMP/source.tar.xz" "$SOURCE_PATH"
if [[ "$built_system_source" == true ]]; then
    mv -f -- "$RELEASE_TEMP/system-third-party.tar.xz" "$SYSTEM_SOURCE_PATH"
fi
checksum_files=("$DEB_PATH" "$SOURCE_PATH")
if [[ "$built_appimage" == true ]]; then
    checksum_files+=("$APPIMAGE_PATH")
fi
if [[ "$built_system_source" == true ]]; then
    checksum_files+=("$SYSTEM_SOURCE_PATH")
fi
(
    cd "$DIST_DIR"
    sha256sum -- "${checksum_files[@]##*/}" > "$RELEASE_TEMP/SHA256SUMS"
)
mv -f -- "$RELEASE_TEMP/SHA256SUMS" "$CHECKSUMS_PATH"
cleanup_release_temp
trap - EXIT

printf '\nBuilt:\n  %s\n' "$DEB_PATH"
if [[ "$built_appimage" == true ]]; then
    printf '  %s\n' "$APPIMAGE_PATH"
fi
printf 'Staging:\n  %s\n  %s\n' "$APP_DIR" "$DEB_DIR"
printf '  %s\n' "$SOURCE_PATH"
if [[ "$built_system_source" == true ]]; then
    printf '  %s\n' "$SYSTEM_SOURCE_PATH"
fi
printf '  %s\n' "$CHECKSUMS_PATH"
