# Whale Library DSH plugin

在 DeepSeek Harness 中用 `/library` 启动馆藏书架。插件只负责启动原生程序；检索、索引和下载仍由同一份 Go 核心完成。

## 安装与使用

- 要求 DSH `0.3.0-rc.4` 或兼容的 `0.3.x` 版本，以及 Linux 图形会话。
- 在 DSH 的插件页面安装 `dsh-whale-library-<version>.tgz`，启用后在输入框执行 `/library`。
- 默认从 PATH 查找 `whale-library`，与 deb 安装的 `/usr/bin/whale-library` 对应。
- 启动 AppImage：`/library /path/whale-library-0.3.1-x86_64.AppImage`。
- 无 FUSE 时：`/library "/path/whale-library.AppImage" --appimage-extract-and-run`。
- 路径含空格时使用单引号或双引号。参数按 argv 直接传递，不经过 shell。
- 禁用或卸载插件时，DSH 会终止由插件启动的子进程；直接启动的原生程序不受插件管理。

## 隐私与维护

插件没有遥测、自动更新或后台同步。它只向子进程传递图形会话、区域设置等白名单环境变量，不传递 DSH 凭据、`LD_PRELOAD` 或自定义秘密变量。

反馈地址：https://github.com/dsh-bot-big-blue-whale/whale-library/issues

## 开发

```sh
npm ci
npm test
npm pack
```

运行时没有 npm 依赖，也不需要编译客户端。许可见 `LICENSE`。
