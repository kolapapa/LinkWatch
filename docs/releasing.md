# 发版与校验

## 校验下载文件

从[同一个 Release](https://github.com/kolapapa/LinkWatch/releases/latest) 下载 `.sha256` 和需要的 `.dmg` 或 `.zip`，放在同一目录。以下以 v0.6.3 为例，请按下载文件名调整版本号。

```sh
cd ~/Downloads
base=LinkWatch-0.6.3-macos-arm64
grep -F "  $base.dmg" "$base.sha256" | shasum -a 256 -c -
```

下载 ZIP 时将 `.dmg` 换成 `.zip`。两份都下载了可以直接运行 `shasum -a 256 -c "$base.sha256"`。预期每个文件都显示 `OK`。校验值用来确认文件完整性，临时签名无法证明开发者身份。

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

3. 提交版本变更，推送到 `main`，确认 [macOS 工作流](https://github.com/kolapapa/LinkWatch/actions/workflows/macos.yml) 通过。若需单独验证，可在 Actions 中点 **Run workflow**，手动运行只生成临时构建产物。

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

GitHub Actions 会在 Apple Silicon 托管运行器上执行测试和打包。普通构建只读仓库，产物保留 7 天。只有标签推送才会启动独立的发布任务，使用 GitHub 自动提供的 `GITHUB_TOKEN`，无需个人令牌。发布前再次校验文件摘要、标签和提交，发布后在 [Releases](https://github.com/kolapapa/LinkWatch/releases) 可下载 DMG、ZIP 和 SHA-256 清单。

- 标签与版本不符时会阻止发布。修复版本后使用新的正确标签。
- 工作流不运行依赖本机双网环境的 `LINKWATCH_LIVE` 或 `LINKWATCH_UI_TEST`。本地可选测试见[使用指南](guide.md#开发验证)。
- 应用目前使用 ad-hoc 签名。构建过程不包含 Apple 开发者证书和公证密钥。
