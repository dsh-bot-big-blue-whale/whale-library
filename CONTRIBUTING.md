# 贡献与维护

## 反馈

普通故障、功能建议和界面翻译问题使用 GitHub Issues。安全问题不要发公开 Issue，使用本仓库的私有 Security Advisory。

提交前删除书名清单、馆藏文件、账号、访问令牌、内网地址和不必要的个人路径。错误日志只保留复现问题所需的最小部分。

## 开发环境

- Linux amd64；Go 1.26.12。
- 原生构建需要 GTK3 和 WebKitGTK 4.1 开发包。
- 前端不依赖 npm 包，不要求网络字体或外部 CDN。

## 修改要求

- 新功能先明确输入、输出、失败行为和不支持的平台。
- 安全修复必须有能区分旧实现和新实现的回归测试。
- 分类文件热更新不得触发书籍索引重建。
- 新增界面文本必须同时提供六种语言，不能动态拼接 HTML。
- 不引入账号依赖、云同步、自动后台更新或系统 daemon。
- 不提交个人馆藏、配置、索引、截图、凭据或构建机路径。

提交前运行：

```sh
gofmt -w cmd/library/*.go internal/catalog/*.go internal/appconfig/*.go
go test -race -count=1 ./...
go test -race -count=1 -tags 'desktop webkit2_41' ./...
go vet ./...
go vet -tags 'desktop webkit2_41' ./...
node --test cmd/library/web/check-i18n.cjs
node --test dsh-plugin/lib/*.test.mjs
python3 packaging/test_launchers.py
python3 packaging/test_build_source.py
sh -n 启动馆藏书架.sh 更新馆藏书架.sh 安装更新入口.sh
```

涉及发布包时再运行 `packaging/verify-release.py`，并在没有源码、私人馆藏和开发库的干净 Linux 环境测试 AppImage 与 deb。

## 许可证

新文件使用与项目一致的 MITNC-1.1（`LicenseRef-MITNC-1.1`）许可头和 BGV 版权署名。贡献者需要有权按该许可证提交代码和文档。第三方代码必须单独记录来源、版本、许可证和对应源码义务。
