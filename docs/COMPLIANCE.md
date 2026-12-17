# 合规审计（Splinter 1.0 封版）

- 日期：2026-12-17 · 分支 `smash` · 对应 `docs/PLAN-STEAM.md` 第 4 期 C 节
- 范围：代码依赖许可、素材许可、名称与文案、隐私与 EULA、年龄评级、图片审计。

## 1. 代码依赖许可（`go list -m all` 逐一核对）

用 `go list -deps ./examples/smash` 取出**真正编译进 Splinter 二进制**的模块（下表「链接」），
再用 `go list -m -json all` 逐个读取模块缓存里的 `LICENSE* / COPYING* / UNLICENSE* / NOTICE*` 文件判定许可。

### 1.1 链接进游戏二进制的模块（必须署名，均已在游戏内制作名单与 `examples/smash/assets/CREDITS.md` 列出）

| 模块 | 版本 | 许可 | 要求 |
| --- | --- | --- | --- |
| Go 标准库 | go 1.25.2 | BSD-3-Clause | 保留版权与许可声明 |
| `github.com/hajimehoshi/ebiten/v2` | v2.10.7 | Apache-2.0（附 NOTICE.md） | 保留 NOTICE、声明修改 |
| `github.com/ebitengine/purego` | v0.11.3 | Apache-2.0 | 保留声明 |
| `github.com/ebitengine/oto/v3` | v3.5.0 | Apache-2.0 | 保留声明 |
| `github.com/ebitengine/hideconsole` | v1.0.0 | Apache-2.0 | 保留声明 |
| `github.com/hajimehoshi/go-mp3` | v0.3.4 | Apache-2.0 | 保留声明 |
| `github.com/go-text/typesetting` | v0.3.5 | Unlicense OR BSD-3-Clause（双许可，取任一） | 游戏内按 Unlicense or BSD-3-Clause 列出 |
| `github.com/jfreymuth/oggvorbis` | v1.0.6 | MIT | 保留版权与许可声明 |
| `github.com/srwiley/rasterx` | v0.0.0-20220730225603-2ab79fcdd4ef | BSD-3-Clause | 保留声明 |
| `golang.org/x/image` | v0.45.0 | BSD-3-Clause | 保留声明 |
| `golang.org/x/sync` | v0.22.0 | BSD-3-Clause | 保留声明 |
| `golang.org/x/text` | v0.41.0 | BSD-3-Clause | 保留声明 |
| 本仓库 `fox-engine` | — | MIT（根 `LICENSE`） | 权利人是作者本人 |

结论：**全部为宽松许可（MIT / BSD / Apache-2.0 / Unlicense），没有 GPL / LGPL / MPL 等传染性许可，可以闭源商业发行。**
Apache-2.0 的模块（Ebiten 系）要求随分发保留 LICENSE 与 NOTICE：仓库内 `examples/smash/assets/CREDITS.md` 会随包复制到三平台安装目录，
其中列出模块与许可；正式上传 Steam 前建议把 `go mod vendor` 之外不必要——只需确认包内 `assets/CREDITS.md` 存在即可（`make splinter-*` 已 `cp`）。

### 1.2 只用于引擎其他示例 / 开发工具、**不**链接进 Splinter 的模块

`fsnotify`（BSD-3）、`go-tiled`（MIT）、`donburi`（MIT）、`gopher-lua`（MIT）、`box2d-go`（MIT）、`disintegration/imaging`、
`jakecoffman/cp`、`gen2brain/mpeg`、`ebitenui`、`testify`（MIT）、`go-spew`（ISC）、`go-difflib`（BSD-2）、`yaml.v3`（Apache-2.0 / MIT）、
`pierrec/lz4`（BSD-3）、`gomobile`（BSD-3）、`bitmapfont/v4`、`debugui` 等。它们不在 Splinter 二进制的依赖图里，不需要随游戏署名。

### 1.3 随 Steam 分发但不入库的 SDK

- Steamworks SDK 的 `steam_api64.dll` / `libsteam_api.so` / `libsteam_api.dylib` 属 Valve，**不提交进仓库**；
  打包时用 `STEAM_WIN_DLL=` / `STEAM_LINUX_SO=` 从 Steamworks 后台下载的 SDK 复制到包内，受 Steamworks 开发者条款约束。
- 游戏内文字已列出「Steamworks SDK: Valve Corporation (not redistributed)」。

## 2. 外部素材与字体许可

| 素材 | 来源 | 许可 | 核验 |
| --- | --- | --- | --- |
| 大理石贴图 `assets/tex/marble*.png / slate*.png / sand*.png` | ambientCG（Marble016 / Marble020 + 仓库自带基线） | CC0 1.0 | `examples/smash/assets/CREDITS.md` 记录来源与下载地址；CC0 无需署名，仍署 |
| 字体 `assets/fonts/fusion-pixel-12px-sc.ttf` | Fusion Pixel 12px（SIL OFL 1.1）子集 | OFL 1.1 | 仅作为子集嵌入，未单独售卖；制作名单注明字体与 OFL |
| 其余美术（玻璃、晶体、钢球、碎片、光带、道具球、字标、UI） | `examples/smash/game/art.go` 程序化生成；商店素材由 `internal/storeart` 从实机画面生成 | 原创 | 无第三方图片文件、无 AI 位图 |
| 音效与音乐 | `examples/smash/game/audio.go` 启动时合成 | 原创 | 不随包分发音频文件 |
| 成就图标 24×2、胶囊图 9 张、截图 8 张 | `internal/storeart` 离线生成（游戏 480×270 帧 ×4 最近邻 + 像素字体字标） | 原创 / 像素风 | 见 `docs/STORE/README.md` |

## 3. 名称与文案审计

- 玩家可见文本（`examples/smash/game/lang/*.json` 10 语言、`docs/STORE/store-page.md` 正文、`internal/steam/catalog.go` 成就名/描述）
  **均不含 “Smash Hit”**，只写「第一人称轨道射击 / 玻璃破坏街机」类型描述。
- 仓库中仍出现 “Smash Hit” 的只有：内部代码注释（`level.go` / `physics.go` / `main.go`，说明玩法渊源，不随游戏呈现）、
  开发文档与本审计自身。`examples/smash/README.md` 的开发说明中有一处提到玩法对齐对象，属内部文档，非商店或游戏内文案。
- 标题字标「碎光 / SPLINTER」为 `internal/storeart` 像素字体拼出，无第三方 Logo；成就图标为自绘 12×12 像素图案（`storeart` 13 种）。
- 未使用原作的图标、音效、关卡名、配乐或贴图；关卡主题（象牙工坊、青苔回廊、熔金回廊等）为原创命名，见 `docs/STORE/store-page.md`。

## 4. 隐私、EULA 与年龄评级

| 项 | 文档 | 游戏内 | 状态 |
| --- | --- | --- | --- |
| 隐私声明（不收集数据、无遥测） | `docs/STORE/privacy.md` | 10 语言制作名单页尾部摘要（「隐私：本游戏不收集任何数据…」） | 文档与游戏内摘要就绪；上架需人工填到 Steamworks 隐私政策链接 |
| EULA | `docs/STORE/eula.md` | 10 语言制作名单页尾部摘要（「EULA：按现状提供…完整条款见商店页」） | 文档与游戏内摘要就绪；上架需人工填写 Steamworks EULA |
| 年龄评级（IARC） | `docs/STORE/rating.md`（建议答案：全年龄 / Everyone） | — | 问卷答案已备；**需人工在 Steamworks 后台提交 IARC 问卷** |
| 制作名单许可证页 | 10 语言 `credits.body`（含 Go / Ebiten / 各依赖许可 + 字体 + CC0 + Steamworks SDK 说明） | 菜单 → 制作名单（可滚动） | 已实现，`TestCreditsListEveryLicence` 测试守护 |

## 5. 已知未在本机完成的合规动作（待人工）

1. Steamworks 后台：隐私政策 URL、EULA、IARC 问卷、语言表、手柄声明、系统需求填写的最终提交。
2. 发行前再跑一次 `go list -deps` 与本表比对（若第 4 期后未再增依赖，则一致）。
3. 正式分发包中确认 `assets/CREDITS.md` 随包存在（`make splinter-win/linux/mac` 已自动复制）。