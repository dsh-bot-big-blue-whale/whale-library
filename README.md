# 馆藏书架

独立的 Linux 本机图书馆程序。原生窗口使用 Go + Wails（GTK3/WebKitGTK），可选网页入口使用同一套 Go 检索代码。程序不依赖 Python、Calibre、网络账号或云服务。

功能：中图分类浏览、书名/作者/分类号/路径检索、分页、电子书下载。公开包不包含任何馆藏、书目、个人索引或用户配置。

## 馆藏目录

默认目录结构：

```text
馆藏根目录/
├── 管理/
│   ├── 藏书文件清单.list
│   ├── 中图三级.tsv
│   └── 中图三级增量.tsv
└── 藏书/
```

元数据 TSV 支持实际存在的 4/6/8 列格式。程序只读取馆藏，不修改书目和电子书。

## 原生窗口

```sh
./whale-library
```

首次启动会要求选择同时包含 `管理/` 和 `藏书/` 的根目录。点击「下载」打开系统保存对话框；已有文件不会被覆盖。可用「更换馆藏」切换书库。

用户设置保存在 `os.UserConfigDir()/whale-library/settings.json`，索引保存在 `os.UserCacheDir()/whale-library/`。Linux 下通常分别位于 `$XDG_CONFIG_HOME/whale-library/` 和 `$XDG_CACHE_HOME/whale-library/`；未设置 XDG 变量时使用用户主目录下的 `.config` 和 `.cache`。

也可用 `-library /path/to/library` 临时指定馆藏根目录，`-metadata` 和 `-index` 可分别覆盖元数据目录和索引路径。

## 可选网页入口

```sh
./whale-library-web -library /path/to/library -listen 127.0.0.1:16883
```

然后访问 `http://127.0.0.1:16883/`。只接受实际绑定到回环地址的监听配置；`0.0.0.0`、`::` 和局域网地址会被拒绝。网页入口不是对外服务，也不注册系统 daemon。

## 独立分发包

`packaging/build-release.sh` 生成 Linux amd64 AppImage 和 `.deb`：

- AppImage 默认启动原生窗口，`--web` 显式启动网页入口；GTK3、WebKitGTK 4.1、WebKit 子进程、沙箱辅助程序和 Noto CJK 中文字体均包含在包内，不需要另外安装这些运行库。
- `.deb` 安装 `whale-library`、`whale-library-web` 和桌面入口，不安装后台服务。
- `.deb` 的原生窗口依赖系统 GTK3、WebKitGTK 4.1、JavaScriptCoreGTK 4.1 和 libsoup 3；离线运行请使用 AppImage。
- 在 Ubuntu 24.04 上可安装 `libgtk-3-0t64 libwebkit2gtk-4.1-0 libjavascriptcoregtk-4.1-0 libsoup-3.0-0 fonts-noto-cjk`；其他 Debian/Ubuntu 版本的包名可能不同。系统需要有中文字体，deb 将 `fonts-noto-cjk` 列为推荐依赖。

## 构建与测试

发布构建固定使用 Go 1.26.12。原生构建需要 GTK3 和 WebKitGTK 4.1 开发包。

```sh
go test -race ./...
go test -race -tags 'desktop webkit2_41' ./...
go vet ./...
go vet -tags 'desktop webkit2_41' ./...

go build -buildvcs=false -trimpath -o bin/whale-library-web ./cmd/library
go build -buildvcs=false -trimpath \
  -tags 'desktop production webkit2_41' \
  -o bin/whale-library ./cmd/library
```

原生窗口必须带 `desktop production webkit2_41` 标签；缺少 `production` 会触发 Wails 的构建标签错误。

使用 `GO=/path/to/go1.26.12/bin/go APPIMAGETOOL=/path/to/appimagetool APPIMAGE_RUNTIME=/path/to/runtime-x86_64 packaging/build-release.sh` 构建发布包；AppImage runtime 的 SHA-256 固定在构建脚本中。再用 `packaging/verify-release.py` 解包检查文件清单、硬编码个人路径、真实用户名、内网地址和馆藏标识。

## 索引与安全边界

- 清单、基础/增量 TSV 和全部元数据 TSV 都参与一致性签名；每个文件从同一句柄读取并计算 SHA-256，构建后复核，混代输入不会发布。
- 临时 SQLite 完整建成后原子替换。缓存键包含格式版本、藏书根和全部输入；旧版索引自动重建。
- SQLite 查询使用参数绑定，搜索缓存和显示字段有长度上限，分页最大 100 条。
- 电子书优先用 Linux `openat2` 相对藏书根目录句柄打开，拒绝绝对路径、`..` 和目录内符号链接；根目录本身可以是符号链接。旧内核缺少 `openat2` 时，改用逐级 `openat + O_NOFOLLOW` 的安全实现，绝不回退到“先检查路径、再按路径打开”。
- 原生保存通过目标目录句柄创建临时文件，使用 `RENAME_NOREPLACE` 原子发布并同步目录；不支持无覆盖重命名时失败关闭。
- 网页限制 Host、`Sec-Fetch-Site`、请求头和全局并发；等待、索引构建、查询和客户端断开均传播取消。
- 不拼接 shell 命令、不执行电子书内容、不上传书目、不自动启动下载器或做种任务。

本项目不使用 Calibre 内核，也不导入种子台代码。图书馆与做种是完全分离的程序。

## 许可证与对应源码

本项目采用 PerryLink **GPLNC-1.0**（`LicenseRef-PerryLink-GPLNC-1.0`，2026-12-21 修订版）。NC 表示 **No Claude**，不是 NonCommercial；非排除方可以商业使用。它是源码可用许可证，不是 OSI/FSF 认可的开源许可证，也不是 GNU GPLv3。

完整条款见 `LICENSE` 和 `NOTICE`，应用内的「关于与许可」对话框也提供全文。分发二进制时必须同时提供对应源码。发布目录中的 `whale-library-0.2.0-source.tar.xz` 包含 Go 源码、前端、测试、构建与打包脚本、许可证和第三方 NOTICE 收集脚本，不包含私人馆藏、索引、配置、截图或构建机路径。`whale-library-0.2.0-system-third-party.tar.xz` 另含离线 AppImage 所用 Ubuntu 24.04 系统库、辅助程序与字体的精确版本对应源码包、`.dsc`、上游/Debian 打包文件及 SHA-256 清单。

源码包可用 `python3 packaging/build-source.py --source-root . --output /path/to/whale-library-0.2.0-source.tar.xz --version 0.2.0` 单独重建。第三方依赖仍使用各自许可证，其 NOTICE 位于二进制包的 `usr/share/doc/whale-library/third-party/`。
