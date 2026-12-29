# Linux amd64 打包说明

`build-release.sh` 生成一个 deb 和一个 AppDir；设置 `APPIMAGETOOL` 后同时生成 AppImage。两个包都包含：

- `usr/bin/whale-library`：Wails 原生窗口，构建标签严格为 `desktop production webkit2_41`。
- `usr/bin/whale-library-web`：仅监听回环地址的网页服务，不使用构建标签。
- 自制 SVG 图标、第三方 LICENSE/COPYING/NOTICE 和本说明。
- deb 另含两个桌面入口，不安装 systemd/OpenRC 服务，不含 maintainer script，不设置开机启动。

包内不含馆藏文件、编目 TSV、SQLite 数据库、截图或用户配置。程序运行时才会在用户选择的馆藏目录读取数据，并在系统用户缓存目录建立索引。

## 固定工具与构建依赖

两个构建变体都必须由 **Go 1.26.12** 编译。`GO` 环境变量必须指向这个版本的 Go 可执行文件；脚本拒绝其他版本，并设置 `GOTOOLCHAIN=local`，避免静默下载其他工具链。

普通本机构建在 Ubuntu 26.04 上需要：

```bash
sudo apt install build-essential pkg-config python3 dpkg-dev binutils file \
  libgtk-3-dev libwebkit2gtk-4.1-dev
```

执行：

```bash
cd <项目根目录>
GO=go1.26.12 ./packaging/build-release.sh
```

脚本对网页构建显式使用 `-tags=`，对原生构建使用 `-tags 'desktop production webkit2_41'`。两者均使用 `-trimpath -buildvcs=false -mod=readonly`，并清除 `LD_LIBRARY_PATH`，避免把宿主的私有库路径带入依赖解析。

## Ubuntu 24.04 容器编译、Ubuntu 26.04 宿主打包

容器内安装 Go 1.26.12、GCC/pkg-config、GTK3 和 WebKit2GTK 4.1 开发包。以项目根目录为当前目录，生成宿主打包脚本约定的两个预编译文件：

```bash
export GO=go1.26.12
export GOOS=linux GOARCH=amd64 CGO_ENABLED=1
export GOTOOLCHAIN=local GOWORK=off GOFLAGS=
unset LD_LIBRARY_PATH

"$GO" build -mod=readonly -buildvcs=false -trimpath -tags= \
  -ldflags='-s -w' -o bin/whale-library-web ./cmd/library
"$GO" build -mod=readonly -buildvcs=false -trimpath \
  -tags 'desktop production webkit2_41' \
  -ldflags='-s -w' -o bin/whale-library ./cmd/library
```

把同样的源码树和 `bin/` 结果带回宿主机后：

```bash
cd <项目根目录>
GO=go1.26.12 SKIP_BUILD=1 ./packaging/build-release.sh
```

`SKIP_BUILD=1` 不调用编译器，也不要求宿主机安装 GTK 开发包，但仍要求：

- `bin/whale-library` 和 `bin/whale-library-web` 已存在且可执行；
- `file` 确认两者是 x86-64 ELF；
- `go version -m` 确认 Go 1.26.12、`-trimpath=true`、`CGO_ENABLED=1`、`GOOS=linux`、`GOARCH=amd64`；
- 原生 ELF 必须直接链接 `libwebkit2gtk-4.1.so.0` 与 `libgtk-3.so.0`，网页 ELF 不得链接 GTK/WebKit；
- NOTICE 直接取两个二进制 `go version -m` 中实际 `dep` 的并集，不拿宿主源码的间接依赖猜测已链接模块。

宿主仍需 Go 1.26.12 来核验构建信息和提供对应 Go runtime LICENSE；仍需 `python3 dpkg-dev binutils file`。`dpkg-shlibdeps` 还需要宿主安装原生运行库，以计算 deb 的 `Depends`。

## AppImage 生成

脚本不下载 appimagetool。完整 AppImage 与系统对应源码的构建必须在文档所述的 **root Ubuntu 24.04 构建容器**中执行，因为脚本需要刷新容器的 APT `deb-src` 索引；普通用户本机执行会在编译前明确退出，不会尝试修改宿主 APT 状态。从 [AppImage 官方发布页](https://github.com/AppImage/appimagetool/releases)准备 Linux x86_64 工具后，在容器内执行：

```bash
GO=go1.26.12 \
  LINUXDEPLOY=/path/to/linuxdeploy-x86_64.AppImage \
  LINUXDEPLOY_GTK_PLUGIN=/path/to/linuxdeploy-plugin-gtk.sh \
  APPIMAGETOOL=/path/to/appimagetool \
  APPIMAGE_RUNTIME=/path/to/runtime-x86_64 \
  ./packaging/build-release.sh
```

同一 root Ubuntu 24.04 容器内的预编译模式可组合：

```bash
GO=go1.26.12 SKIP_BUILD=1 \
  LINUXDEPLOY=/path/to/linuxdeploy-x86_64.AppImage \
  LINUXDEPLOY_GTK_PLUGIN=/path/to/linuxdeploy-plugin-gtk.sh \
  APPIMAGETOOL=/path/to/appimagetool \
  APPIMAGE_RUNTIME=/path/to/runtime-x86_64 \
  ./packaging/build-release.sh
```

若 appimagetool 自身因宿主没有 FUSE 而不能运行，可先官方解包，再把 `APPIMAGETOOL` 指向解包后的 `AppRun`。`APPIMAGETOOL` 是单个可执行文件路径，不是包含参数的 shell 命令。

AppImage runtime 从 [type2-runtime 官方发布页](https://github.com/AppImage/type2-runtime/releases)下载。脚本禁止 appimagetool 在构建时自行下载未固定版本的 runtime，并校验本次发布记录的 SHA-256：

```text
617aa77314d57c8b8e4fae9c3f0b35af7b30d5529cb69e98f64f92510ed98a46  runtime-x86_64
```

未设置 `APPIMAGETOOL` 时，deb 和 `packaging/work/AppDir/` 仍正常生成，脚本明确提示未生成 AppImage。

### 离线原生运行库

完整 AppImage 使用 linuxdeploy 与 GTK 插件收集 GTK3、WebKitGTK、GStreamer、字体与辅助程序，再由 `collect-runtime.py` 补齐 linuxdeploy 默认跳过的非 glibc 依赖。`relocate-webkit.py` 按 Wails v3.2.0 的官方方法，把 WebKit helper 编译期绝对路径等长改写为 `././webkit2gtk-4.1/`；AppRun 在 `usr/lib` 中启动原生程序并设置 `WEBKIT_INJECTED_BUNDLE_PATH`。网页分支不改变工作目录，两个入口都保留调用者的 `OWD` 以解析相对 `-library` 等参数。

构建宿主需要安装 GTK3/WebKitGTK 开发包、`fonts-noto-cjk`、`bubblewrap` 和 `xdg-dbus-proxy`。最终 AppImage 内含这些运行库、`WebKitWebProcess`、`WebKitNetworkProcess`、`WebKitGPUProcess`、injected bundle、沙箱辅助程序和 Noto CJK 字体；目标机器不需要安装它们。不要声称可运行于任意 Linux 发行版：glibc、显示服务、驱动、用户命名空间与 AppArmor 仍由系统提供。

`collect-system-sources.py` 根据 AppDir 中每个系统包的版权文件，下载并验证精确版本的 Ubuntu 源包，生成 `whale-library-1.0.0-system-third-party.tar.xz`。缓存位于 `SYSTEM_SOURCE_CACHE`（默认 `packaging/work/system-source-cache`），相同源码不重复下载。Ubuntu 构建环境需启用 `deb-src`；包内同时提供 Go 模块 NOTICE、系统包版权、应用对应源码和系统对应源码。

GStreamer 的对应源码还包含 Bison 生成解析器证据。构建器必须是 Ubuntu 软件包 `bison 2:3.8.2+dfsg-1ubuntu0.24.04.1`；collector 核验官方 buildinfo/buildlog 的固定 SHA-256，并在隔离目录重建 `grammar.tab.c/h`。归档明确标记这些是重建证据，不冒充 Ubuntu 构建目录原件。`NOTICE` 中的 Bison-exception-2.2 只适用于解析器骨架，不改变整个应用的许可。

deb 不捆绑这些系统库。Ubuntu 26.04 的 deb 原生依赖为：

```bash
sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0
```

其他 Debian/Ubuntu 版本的 GTK3 包可能叫 `libgtk-3-0`，以发行版仓库为准。deb 推荐安装 `fonts-noto-cjk`。直接执行 AppImage 需要系统提供 AppImage runtime 所需的 FUSE；Ubuntu 26.04 对应 `libfuse2t64`，也可用 `--appimage-extract-and-run`，完全不依赖 FUSE。

目标组合是“Ubuntu 24.04 编译与离线运行基线”。必须在没有 GTK、WebKit 和 Noto CJK 系统包的干净 Ubuntu 24.04 上实测原生窗口、WebKit 沙箱、搜索和文件导出；不能由 AppImage 构建成功推断所有宿主都可运行，也不要为绕过失败而关闭 AppArmor 或用户命名空间保护。

## 运行入口

AppImage 默认启动原生窗口：

```bash
./packaging/dist/whale-library-1.0.0-x86_64.AppImage
```

显式启动网页入口，并指定自己的馆藏根目录：

```bash
LIBRARY_DIR=/path/to/your/library
./packaging/dist/whale-library-1.0.0-x86_64.AppImage --web \
  --listen 127.0.0.1:16882 --library "$LIBRARY_DIR"
```

deb 安装后：

```bash
whale-library --library "$LIBRARY_DIR"
whale-library-web --listen 127.0.0.1:16882 --library "$LIBRARY_DIR"
whale-library-update --dist-dir /path/to/updates
```

AppImage 也内置同一 Go 更新器，必须显式给出安装目录：

```bash
./packaging/dist/whale-library-1.0.0-x86_64.AppImage --update \
  --dist-dir /path/to/updates
```

更新器遵循标准 `HTTPS_PROXY` / `NO_PROXY` 环境，只从项目 GitHub Release 下载，核验长度和 SHA-256 后原子发布，不覆盖或删除既有版本。

馆藏根目录由用户在运行时提供，默认读取其中的 `藏书/`、`管理/藏书文件清单.list`、`管理/中图三级.tsv` 和 `管理/中图三级增量.tsv`。原生窗口也可通过目录选择框配置。网页程序只打印访问地址，不自动打开浏览器；网页桌面入口因此使用 `Terminal=true`，默认监听随机回环端口，访问地址显示在终端里。Ctrl+C 或 SIGTERM 会关闭服务，不留下 daemon。

## deb 安装与依赖

输出文件名默认为：

```text
packaging/dist/whale-library_1.0.0-1_amd64.deb
packaging/dist/whale-library-1.0.0-x86_64.AppImage
packaging/dist/whale-library-1.0.0-source.tar.xz
packaging/dist/whale-library-1.0.0-system-third-party.tar.xz
```

`dist` 只放当前这一套制品；旧版本保留在私有 `packaging/history/`，不进入源码包或新发布。`verify-release.py` 会拒绝同一发布目录里混入多套对应源码包。

安装 deb 时让 apt 解析 `dpkg-shlibdeps` 生成的实际依赖：

```bash
sudo apt install ./packaging/dist/whale-library_1.0.0-1_amd64.deb
```

版本与公开维护者可覆盖：

```bash
GO=go1.26.12 VERSION=1.0.0 DEBIAN_REVISION=1 \
  MAINTAINER='Public Name <public@example.org>' \
  DIST_DIR=/path/to/output ./packaging/build-release.sh
```

`packaging/work/AppDir/` 和 `packaging/work/deb/` 是默认暂存树；可用 `WORK_DIR=/path/to/work` 隔离并行构建。`DIST_DIR` 只影响最终产物位置。deb、AppImage 和源码包先在 `DIST_DIR` 内的随机临时目录中生成，三者全部成功后才逐一原子替换正式文件；构建失败不会把正在使用或已验收的旧包直接覆盖成半成品。

## 第三方 NOTICE 与项目许可证

项目采用 MIT + No Capture License（MITNC-1.1，`LicenseRef-MITNC-1.1`）。NC 表示 No Capture，不是 NonCommercial；非排除方可以商业使用。这是源码可用许可证，不是 OSI/FSF 认可的开源许可证。完整 `LICENSE`、`NOTICE` 和源码说明 `SOURCE.txt` 随两个二进制包安装，应用内的「关于与许可」对话框显示版权、无担保声明和许可证全文。

`build-source.py` 生成可重建的对应源码包。它只收集明确允许的源码、文档、测试和构建文件，排除版本库、二进制、构建暂存树、缓存、数据库、馆藏、配置与截图。项目继续随 AppImage/deb 提供这个源码包；第三方组件的源码与许可义务仍按各自条款履行。

MITNC-1.1 只覆盖第一方应用、前端、脚本和原创插件，不改标第三方组件。AppImage 保留 `libjbig0` 与 `hicolor-icon-theme` 的 GPL-2.0-or-later 许可、版权和精确对应源码；前者经 libtiff 间接动态加载，后者是聚合图标数据。不得只删除 `libjbig.so.0`，否则 libtiff 会缺少运行依赖。deb 不捆绑 `libjbig0`，用户系统中的发行版组件仍按各自许可处理。

NOTICE 收集过程：

1. 从两个最终二进制的 `go version -m` 读取实际 `dep`，合并去重。
2. 用 `go list -m -json all` 和 Go module cache 定位相同 `module@version`。
3. 收集模块根目录的 `LICENSE*`、`LICENCE*`、`COPYING*`、`NOTICE*`，同时收集 Go runtime 的 `LICENSE` 和 `PATENTS`。
4. 写入两个包的 `usr/share/doc/whale-library/third-party/`，附不含本地目录的 `MANIFEST.json`。
5. 任一实际模块没有 NOTICE、位于 module cache 外，或存在 `Replace`/本地替换时，构建失败，不静默漏许可。

收集范围包含 Wails MIT、modernc SQLite、modernc libc 等实际依赖；本项目不是只使用 `go-sqlite3`。模块许可证仅适用于各自组件。

## 解包验收

同时验证 deb 和 AppImage：

```bash
python3 packaging/verify-release.py
```

需要额外扫描私人标识时，把 JSON 字符串列表放在源码树之外的文件中，再显式传入。私人标识不会写进公开脚本或源码包：

```bash
python3 packaging/verify-release.py --private-markers-file /path/to/private-markers.json
```

只做了 deb/AppDir 预检、尚未生成 AppImage 时：

```bash
python3 packaging/verify-release.py --allow-missing-appimage
```

验证器使用 `dpkg-deb -x/-e` 和 AppImage 自带的 `--appimage-extract` 解包，**只扫描解包后的文件，不扫描压缩包字节**。检查内容包括：

- 两个 ELF、AppRun 默认原生与 `--web` 网页分派、两个 deb desktop；
- 网页 `--version` 确实报告 Go 1.26.12，测试使用隔离 HOME，不启动 HTTP 监听；
- amd64、desktop 字段、SVG 无外部图片或脚本、无 daemon 和 maintainer script；
- Wails、modernc SQLite、Go runtime 等 NOTICE 及 manifest；
- 馆藏/TSV/SQLite/截图/个人配置路径、个人绝对路径和内网标识；
- deb 的 GTK3/WebKitGTK 运行依赖。

脚本通过后仍应人工阅读最终文件清单和扫描命中上下文，并在干净 Ubuntu 26.04 做真实 GUI/网页运行验收。自动扫描不能替代发布者通读。
