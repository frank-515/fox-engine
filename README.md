# 🦊 Fox Engine

**一个给 Go 用的小型、模块化 2D/3D 引擎 —— `main` 分支既是能被外部 `go get` 的库，也是开新游戏的模板。**

[![Go 1.25+](https://img.shields.io/badge/go-1.25%2B-00ADD8?logo=go)](https://go.dev)
[![No CGO](https://img.shields.io/badge/cgo-none-success)]()
[![MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Tests](https://img.shields.io/badge/tests-859-brightgreen)]()
[![Baselines](https://img.shields.io/badge/visual%20baselines-1-blue)]()

![hello: the starter demo — one square on a dark canvas](docs/img/baselines/hello.png)

`main` 上只有引擎和它自己的起步 demo `examples/hello`（一个方块，四个方向，一个基线）。
**游戏不在 `main` 上**：每个游戏是一个从模板拉出来的分支，见 [docs/WORKFLOW.md](docs/WORKFLOW.md)。

| 分支 | 是什么 |
| --- | --- |
| `main` | 引擎库 + 模板：`pkg/`（含 `pkg/demohost`、`pkg/steam`）、`cmd/`、`examples/hello`、引擎文档、`make check` 门禁 |
| `ember` | 《余烬擂台》Ember Ring（3D 斜俯视肉鸽）——分支 = 模板 + 这个游戏 |
| `splinter` | 《碎光》Splinter（第一人称打碎玻璃的 Smash Hit 式跑酷）——分支 = 模板 + 这个游戏 |
| `smash` | 拆分前的旧合并分支（历史存档，不再开发） |

## 两种集成方式

- **当库 import**：独立 Go module 里 `require github.com/frank-515/fox-engine` + `replace => ../fox-engine`，
  然后 `import "github.com/frank-515/fox-engine/pkg/engine"` 等。步骤、最小示例、每个 `pkg` 干什么用见
  **[docs/INTEGRATION.md](docs/INTEGRATION.md)**。
- **模板仓库起步**：`git switch -c mygame main` → `go run ./cmd/fox-new -name mygame`，同一个仓库里开发，`make check` 一条命令全过。

## 快速开始

```bash
make run                 # 跑 examples/hello（一个真窗口，方向键移动）
make check               # 全部门禁：fmt / vet / 分层 / 测试 / 文档数字 / 注册表 / 翻译 / 稳定级别
make shot                # 无窗口拍一帧到 dist/capture/
make headless-check      # 无头协议验收（确定性、输入、抓帧、与窗口逐字节对比）
make visreg              # 与 docs/img/baselines/hello.png 逐像素比对
```

## 开一个新游戏

```bash
git switch -c mygame main
go run ./cmd/fox-new -name mygame          # 生成 examples/mygame + 注册表一行
make run EXAMPLE=./examples/mygame
make baseline                              # 把 mygame 的截图收成它的第一条基线
make check                                 # 文档里的数字过不了 doccheck 会点名到行
```

`fox-new` 生成的 `examples/<name>/game/game.go` 是一个能跑的最小世界：引擎循环、输入、
快照、`Reset`、`Sprites()`/`Hierarchy()`（所以 `pick`、`hierarchy` 这些 AI 工具不需要额外胶水）。
所有引擎工具（`cmd/fox-headless`、`cmd/fox-mcp`、`internal/captureall`、`internal/soak`）都从
`internal/demos` 的注册表读 demo，不认名字。

## 引擎里有什么

只列一眼能看懂的，完整表在 [docs/STATUS.md](docs/STATUS.md)：

- **循环**：Update / FixedUpdate（固定 60Hz）/ Render（插值 alpha），模块按优先级注册
- **渲染**：立即模式绘制队列、整像素缩放 + 平滑呈现两种风格（`FOX_STYLE`）、Kage 着色器、后处理链、2D 光照
- **3D**：`pkg/gfx3d` CPU 光栅 + z-buffer、点光源、阴影、法线贴图、glTF 2.0 / OBJ
- **玩法零件**：帧动画/状态机/混合树、Box2D v3 与 AABB 物理、粒子、打击感、属性、对话、脚本 VM、触发器、回放、机器人试玩
- **工程**：素材清单 + `.pak` + 字体子集、存档迁移与槽位、i18n、设置页与键位、无头协议（JSON lines）、MCP 开发桥（50 工具 / 11 provider）、确定性时钟、视觉回归、崩溃包
- **AI 操作器**：`pkg/edit` 按路径改内容文档、`inspect` 读写活对象，代替可视化编辑器（[docs/OPERATOR.md](docs/OPERATOR.md)）

## Makefile 一览

| 目标 | 干什么 |
| --- | --- |
| `run` / `run-smooth` | 跑 `$(EXAMPLE)`（默认 `./examples/hello`）像素/平滑风格 |
| `build` | 编译全部包 + `dist/hello` |
| `new NAME=mygame` | 脚手架一个新 demo |
| `test` / `race` / `cover` / `bench` | 测试、竞态检测、覆盖率、基准 |
| `arch` / `doccheck` / `democheck` / `i18ncheck` / `stability` | 各项门禁（`make check` 串起来） |
| `baseline` / `visreg` / `visreg-update` | 拍基线 / 比基线 / 只收下真的变了的 |
| `shot` / `shot-smooth` | 无窗口抓一帧到 `dist/capture/` |
| `headless-build` / `headless` / `headless-check` / `headless-check-fast` | 无头宿主构建、手动驱动、验收 |
| `soak` | 注册表里每个 demo 跑 3000 帧，抓内存泄漏 |
| `mcp` | 起 MCP 服务器（stdio） |
| `font` | 从源字体重建像素字体子集（需要 fonttools） |
| `check-windows` | 交叉编译 + vet 到 Windows（只证明能编译） |
| `fmt` / `fmt-check` / `vet` / `lint` | 格式化与静态检查 |

打包、签名、商店素材、预告片这类目标是**游戏分支自己的**，不在模板上。

## 文档

| 文件 | 内容 |
| --- | --- |
| [docs/INTEGRATION.md](docs/INTEGRATION.md) | **集成指南**：外部项目怎么 import、模板怎么起步、`pkg/demohost` / `pkg/steam` 怎么用 |
| [docs/WORKFLOW.md](docs/WORKFLOW.md) | **分支模型**：模板怎么升级、游戏分支怎么合、版本与 tag 约定 |
| [docs/STATUS.md](docs/STATUS.md) | 引擎现在有什么、缺什么、下一步候选 |
| [docs/STABILITY.md](docs/STABILITY.md) | 每个 `pkg/*` 的稳定级别（Stable/Beta/Experimental） |
| [docs/HEADLESS.md](docs/HEADLESS.md) | 无头模式：为什么是隐形窗口、27 条命令、验收项 |
| [docs/MCP.md](docs/MCP.md) | MCP 开发桥：50 个工具 / 11 个 provider、抓帧契约 |
| [docs/OPERATOR.md](docs/OPERATOR.md) | AI 操作器：F3 文本、活状态、内容文档、崩溃包 |
| [docs/SUBSYSTEMS.md](docs/SUBSYSTEMS.md) | 子系统 API 与实测数字 |
| [docs/GAMEPLAY.md](docs/GAMEPLAY.md) / [docs/STORY.md](docs/STORY.md) | 玩法零件 / 叙事零件怎么用 |
| [docs/ASSETS.md](docs/ASSETS.md) / [docs/DEPENDENCIES.md](docs/DEPENDENCIES.md) | 素材管线 / 依赖清单 |
| [docs/DECISIONS.md](docs/DECISIONS.md) / [docs/ACCEPTANCE.md](docs/ACCEPTANCE.md) | 决定与理由 / 引擎验收历史 |
| [PLAN.md](PLAN.md) | 原始路线图 |

## 要求

- Go 1.25+（Ebitengine v2.10.7 要求 1.25.0）
- 不要 CGO（`make race` 除外，它需要 Xcode 链接器，见 Makefile 注释）

## License

MIT。