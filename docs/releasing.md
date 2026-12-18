# 发版与校验

## 校验下载文件

从[同一个 Release](https://github.com/kolapapa/LinkWatch/releases/latest) 下载 `.sha256` 和需要的 `.dmg` 或 `.zip`，放在同一目录。以下以 v0.7.0 为例，请按下载文件名调整版本号。

```sh
cd ~/Downloads
base=LinkWatch-0.7.0-macos-arm64
grep -F "  $base.dmg" "$base.sha256" | shasum -a 256 -c -
```

下载 ZIP 时将 `.dmg` 换成 `.zip`。若同时下载了 DMG、ZIP 和自动更新用的 `.tar.gz`，可以直接运行 `shasum -a 256 -c "$base.sha256"`。预期每个文件都显示 `OK`。校验值用来确认文件完整性，临时签名无法证明开发者身份。

## 自动更新签名

正式应用通过 MyGo 读取最新稳定版的 `update-darwin-arm64.json`，并验证配套 `.tar.gz`。应用包的临时签名和更新签名各自独立。构建时 `build.sh` 将 `assets/update.pub` 编入应用。`tools/sign` 按 MyGo 的 `signature2` 格式签署归档，并核对公私钥是否匹配。缺失密钥或签名失败会阻止发版。

维护者应离线备份私钥，只将它以 `MYGO_UPDATER_PRIVATE_KEY` 存入 GitHub Actions Secrets。只有推送版本标签时的签名步骤读取该值，普通构建和 PR 不需要密钥。保护仓库写权限与发布标签，审核工作流变更。不要直接覆盖已发布应用信任的公钥，否则旧版将无法验证后续更新。

独立发行的 fork 请先用 `mygo keygen` 创建自己的密钥，替换公钥、更新源、应用标识以及 `tools/sign` 中对应的发布地址和标识。

## 发布前检查

1. 在 `Info.plist` 更新 `CFBundleShortVersionString`，格式为 `X.Y.Z`。同时递增 `CFBundleVersion`。界面和菜单栏从应用包读取版本号。
2. 在 Mac 上运行下面的检查。`scripts/package.sh` 会先核对标签，再在独立目录里构建，校验 CPU 架构、归档、签名及 DMG。

```sh
version=$(plutil -extract CFBundleShortVersionString raw Info.plist)
go mod verify
go vet ./...
go test -race -count=1 ./...
./scripts/package.sh "v$version"
```

3. 提交版本变更，推送到 `main`。直接推送分支不会触发构建。以 `main` 为目标的拉取请求会执行依赖校验、静态检查和测试。若需提前验证安装包，可在 [macOS 工作流](https://github.com/kolapapa/LinkWatch/actions/workflows/macos.yml) 点 **Run workflow**，手动构建的临时产物保留 7 天，不发布。

## 创建发布标签

在已同步、工作区干净的 `main` 上执行以下命令。

```sh
set -e
git fetch origin main --tags
test "$(git branch --show-current)" = main
test -z "$(git status --porcelain)"
test "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)"
tag="v$(plutil -extract CFBundleShortVersionString raw Info.plist)"
git tag -a "$tag" -m "LinkWatch $tag"
git push origin "refs/tags/$tag"
```

推送 `vX.Y.Z` 标签后，GitHub Actions 会在 Apple Silicon 托管运行器上执行测试、打包和更新签名。用于传递给发布任务的临时产物保留 1 天，正式 Release 附件不受此期限影响。只有标签推送才会启动独立的发布任务，使用 GitHub 自动提供的 `GITHUB_TOKEN`，无需个人令牌。发布前再次校验文件摘要、标签和提交，发布后在 [Releases](https://github.com/kolapapa/LinkWatch/releases) 可下载 DMG、ZIP、SHA-256 清单、更新归档和签名清单。

- 标签与版本不符时会阻止发布。修复版本后使用新的正确标签。
- 工作流不运行依赖本机双网环境的 `LINKWATCH_LIVE` 或 `LINKWATCH_UI_TEST`。本地可选测试见[使用指南](guide.md#开发验证)。
- 应用目前使用 ad-hoc 签名。构建过程不包含 Apple 开发者证书和公证密钥。
