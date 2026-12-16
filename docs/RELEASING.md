# 发行链路（macOS）

一页看完：**怎么从源码得到一个别人能双击的东西，以及每一步失败时先看哪里。**
理由与取舍在 `docs/DECISIONS.md` 四十四；验收证据在 `docs/ACCEPTANCE.md` ㊶。

## 0. 前置

| 需要 | 为什么 |
| --- | --- |
| macOS + Xcode Command Line Tools | `sips`、`iconutil`、`codesign`、`hdiutil`、`xcrun` 都在里面 |
| Go（版本见 `go.mod`）| 打包工具自己是 `go run` 起来的 |
| `CGO_ENABLED=0` | 产出一个不依赖本地 dylib 的静态二进制，`.app` 才能拷走 |
| git tag（可选）| `VERSION` 来自 `git describe --tags`；没有 tag 就是 `dev` |

## 1. 一条命令一个包

```bash
export CGO_ENABLED=0
make app          # → dist/Fox.app（含 Resources、Info.plist、ad-hoc 签名）
make dmg          # → dist/Fox.dmg（内含 Fox.app 和 /Applications 链接）
```

`make app` 做的事，按顺序：

1. `make version` — 打印 `Fox v… <commit> <date> go… darwin/arm64`（同一个 `buildinfo.String()`，App 里读的也是它）。
2. `go build -ldflags "-X …Version=… -X …Commit=… -X …Date=…"` → `dist/fox-topdown`。
3. `make pak`（没有 `dist/game.pak` 时）— 资产打进一个文件。
4. `make icon` — `docs/img/icon.png` → `dist/icon.icns`（10 个槽）。
5. `internal/appbundle` — 装 `Contents/{MacOS/fox, Info.plist, Resources/{game.pak, icon.icns, modules/}}`。
6. `make sign` — `SIGN` 为空则 ad-hoc；非空则用那个 identity 硬签（失败就红，不降级）。

## 2. 包内结构

```
dist/Fox.app/Contents/
├── Info.plist                      CFBundleIdentifier=com.frank515.fox，版本 + FoxCommit/FoxBuildDate
├── MacOS/fox                       可执行文件（静态，CGO 关闭）
└── Resources/
    ├── game.pak                    资产（manifest + 图集 + 音频 + 场景文本）
    ├── icon.icns                   Dock / Finder 里的图标
    └── modules/{demo,beat}/        Lua 模块（module.json + init.lua）
```

**运行时的路径解析不依赖工作目录**：`appdir.Resources()` = `<exe>/../../Resources`，
`examples/topdown/main.go` 先看包内、再看源码树（`pickDir`/`pickFile`）。
所以从 Finder 双击、从 `/` 启动、从任意目录启动，看到的都是同一份资产。

## 3. 验证（不要声音）

```bash
# 1. 版本行
dist/Fox.app/Contents/MacOS/fox -version

# 2. 从 / 跑一次，证明资源来自包内；静音 + 隐藏窗口，45 帧后自己退
cd / && FOX_NO_AUDIO=1 FOX_HIDDEN=1 FOX_CAPTURE=/tmp/smoke FOX_CAPTURE_FRAME=45 \
  /Users/frank515/Desktop/fox-engine/dist/Fox.app/Contents/MacOS/fox -lua
ls /tmp/smoke                     # frame.png + scene.json

# 3. 签名
codesign --verify --verbose=2 dist/Fox.app

# 4. 真·双击
open dist/Fox.app
```

第 2 步的日志里应该出现 `assets: …/Contents/Resources/game.pak (15 files, packed)`；
出现 `assets: examples/topdown/...` 就说明 **包内资源没装上**（`make app` 的 `-pak` 参数丢了），
而它在你本机"看着还能跑"，因为源码树在旁边。

## 4. 崩溃与日志落在哪

| 东西 | 位置 | 什么时候写 |
| --- | --- | --- |
| 日志 | `~/Library/Logs/Fox/fox.log` | 每次**正常**启动（双击、`open`、终端直接跑）；保留 3 份，开档时轮转 |
| 日志（旧） | `~/Library/Logs/Fox/fox.log.1`、`.2` | 上一次、上上次的会话 |
| 崩溃包 | `~/Library/Application Support/Fox/crash/<game>-<nanostamp>/` | 只在崩了的时候；含 `crash.json`、堆栈、场景快照、帧 |
| 设置 | 见 `pkg/config`（`FOX_CONFIG_DIR` 可改） | 改设置时 |

抓帧（`FOX_CAPTURE`）和 `FOX_HIDDEN=1` 的**工具运行不写日志**：它们不是玩家会话。
`FOX_CRASH_DIR` 可以强行改崩溃落点（工具和测试用它）。

## 5. 给别人

| 情况 | 对方要做什么 |
| --- | --- |
| 同一台机器 | 双击就行 |
| 拷到别人的 Mac（同一账号体系的 ad-hoc 包） | 右键 → 打开 → 再点"打开"；或 `xattr -dr com.apple.quarantine /Applications/Fox.app` |
| 想"双击就开、没有任何提示" | 需要付费开发者账号（$99/年）+ 公证，见第 6 节 |

`.dmg` 只是为了方便传输（`hdiutil create -format UDZO`），它不含任何签名魔法：
里面的 `Fox.app` 是什么签名，拷出去就还是什么签名。

## 6. 公证（有账号之后）

```bash
export APPLE_ID=you@example.com
export APPLE_TEAM_ID=ABCDE12345
export APPLE_PASSWORD=xxxx-xxxx-xxxx-xxxx   # app-specific password
export SIGN="Developer ID Application: Your Name (ABCDE12345)"
make release        # app → dmg → notarize → 装订（staple）
```

三个 secret 缺任意一个，`make notarize` 会**打印跳过原因并成功退出**（D-390）：
构建不该因为一个每年 $99 的外部条件而红，但也不能假装已经公证过了。
CI 里的签名 identity 来自 `secrets.MACOS_SIGN_IDENTITY`，fork 上为空 → 自动 ad-hoc。

## 7. 常见失败

| 症状 | 原因 | 处理 |
| --- | --- | --- |
| `iconmk: source: no such file` | `docs/img/icon.png` 不在 | 源图必须存在；`.icns` 是派生物，不进版本库 |
| `sips: … unrecognized option` | 源图不是 PNG/尺寸极端 | 换成正方形 PNG（1024² 或 1536²） |
| `appbundle: … is not darwin` | 在 Linux/Windows 上打 `.app` | 只在 macOS 打包（D-392：CI 用 macOS runner） |
| `codesign: … CSSMERR_TP_NOT_TRUSTED` | 用了自签 identity 而没有信任链 | 用 ad-hoc（`SIGN=` 留空）或 Developer ID |
| 双击后白屏、没有箱子 | 资产没进包 / `Resources` 路径算错 | 按第 3 节第 2 步从 `/` 跑，看日志里的 `assets:` 行 |
| `Fox -version` 输出 `dev` | `go build` 没带 `-ldflags` | 用 `make app`，不要 `go build ./examples/topdown` |
| 夜里 CI 的 bundle 红了 | 见 artifact `Fox-dmg` 里的 `frame.png` 是否存在 | 那是"冒烟没出帧"，通常是 pak 或 modules 没装上 |

## 8. 每天被机器检查的部分

`.github/workflows/nightly.yml` 的 `bundle` 作业（macOS runner，`fetch-depth: 0`）：

```bash
make app dmg
cd / && FOX_NO_AUDIO=1 FOX_HIDDEN=1 FOX_CAPTURE=$RUNNER_TEMP/smoke …/fox -lua
test -s $RUNNER_TEMP/smoke/frame.png
```

冒烟**故意从 `/` 跑**：从仓库根跑的话，任何一个漏掉的 cwd 相对路径都会"碰巧通过"。
产物 `Fox.dmg` 与 `frame.png` 作为 artifact 保留 7 天——包坏了可以下下来双击，而不是靠猜。
