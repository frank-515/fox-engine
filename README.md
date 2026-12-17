# 🦊 Fox Engine · 《碎光》Splinter

**`splinter` 分支 = 引擎模板（`main`）+ 《碎光》Splinter 这款游戏。**
一条玻璃长廊，一颗钢球，别停下。

[![Go 1.25+](https://img.shields.io/badge/go-1.25%2B-00ADD8?logo=go)](https://go.dev)
[![No CGO](https://img.shields.io/badge/cgo-none-success)]()
[![MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Tests](https://img.shields.io/badge/tests-930-brightgreen)]()
[![Baselines](https://img.shields.io/badge/visual%20baselines-2-blue)]()

![碎光：标题页](docs/img/splinter/title.png)

第一人称自动前进，鼠标/方向键瞄准，左键/空格发射钢球：打碎挡路的玻璃和水晶，一路飞向关卡尽头。
玩法和 Mediocre 的 Smash Hit（《粉碎撞击》）对齐——自动前进、一次一颗钢球、抛物线重力、墙面反弹、
钢球穿过碎掉的玻璃继续飞、撞上没打碎的玻璃扣 10 颗、击中水晶连击变多球、缓时/无限球/爆裂/护盾
四种道具；**美术全部是新的五章大理石主题**（公开 CC0 大理石贴图 + 程序化绘制 + 像素字体，480×270 逻辑画布整数放大），
不包含任何原作素材。

```bash
make splinter-run                                  # 直接玩（标题页 → 选模式）
go run ./examples/smash -mode campaign -level 12   # 直接进第 12 关（1..40）
go run ./examples/smash -mode endless              # 无尽模式
go run ./examples/smash -mode daily                # 今天的每日挑战
go run ./examples/smash -mode zen                  # 禅模式（不会失败）
```

---

## 游戏里有什么

| | |
| --- | --- |
| ![第一区：象牙工坊](docs/img/splinter/01-ivory-atelier.png) | ![连发与碎玻璃](docs/img/splinter/06-shatter.png) |
| **五章主题区**（象牙工坊、琥珀廊、翡翠温室、紫罗兰穹顶、鎏金长廊），每区 8 关共 40 关，每章一个招牌机关、一首循环曲 | **手感**：顿帧、FOV 冲击、侧倾、受击反馈、连发档位、准星命中标记、准星蓝圈干拉提示 |
| ![连发 HUD 与关卡](docs/img/splinter/08-cascade.png) | ![选关页](docs/img/splinter/select.png) |
| **四种额外模式**：无尽、每日挑战、禅模式、关卡选择；奖牌与解锁 | **界面流**：标题 / 选关 / 暂停 / 设置（6 页）/ 制作名单 / 结算 / 失败 |
| ![结算页](docs/img/splinter/over-campaign.png) | |

- **内容**：40 关战役、7 位存档槽与世界纪录、24 个 Steam 成就、10 种语言（zh、zh-Hant、en、ja、ko、fr、de、es、pt、ru）、4 条教程提示。
- **操作**：键鼠与手柄导航、全键位重绑（`settings.json` 持久化）、三文件版本化存档 + `.bak` 恢复。
- **本地化**：像素字体子集（`assets/fonts/fusion-pixel-12px-sc.ttf`）；游戏 10 语言在 `examples/smash/game/lang/*.json`。
- **Steam**：`pkg/steam`（在 `main` 上）薄封装——成就 / 统计 / 离线排行榜队列；`-tags steam` 时 purego 动态加载 Steamworks，没有库自动退回 noop。
- **试玩版**：`-demo` 构建（第 1 章、前两个无尽区、3 个成就）；`-movie` 录 30s/60s 预告片。

## 工程与打包

| 目标 | 干什么 |
| --- | --- |
| `make splinter` | 本机二进制 `dist/splinter`（`-tags steam`，无库自动 noop） |
| `make splinter-win` / `splinter-linux` / `splinter-mac` | 三平台包（`dist/splinter-win64.zip`、`splinter-linux.tar.gz`、`Splinter.app`） |
| `make splinter-demo-all` | 三平台试玩版 |
| `make splinter-screens` | 1080p 标题 + 每个菜单页 + 10 语言截图到 `dist/smash-p2` |
| `make splinter-storeart` / `splinter-trailer` | 商店截图、胶囊、24×2 成就图标（`internal/storeart`）/ 30s+60s 预告片 |
| `make splinter-accept` / `splinter-soak` | 机器人 40 关 × 20 次验收 / 3 小时模拟浸泡 |
| `make splinter-rc` | 三平台 RC 包 + `dist/smash-rc/SHA256SUMS.txt` |

引擎侧目标（`make check`、`make visreg`、`make headless-check`、`make new`、`make shot` …）和 `main` 上完全一样。

## 测试与基线

- `make check`：fmt / vet / arch / 全部测试（含本游戏 4 期测试）/ doccheck / democheck / i18ncheck / stability。
- `make visreg`：2 张基线（`docs/img/baselines/splinter.png` 实机画面、`hello.png`）逐像素比对。
- 游戏专属测试：`examples/smash/game/{game,p2,p3,p4,polish,tune}_test.go`。

## 这个分支的发行文档

| 文件 | 内容 |
| --- | --- |
| [docs/PLAN-STEAM.md](docs/PLAN-STEAM.md) | 四期 Steam 计划（完整度、商店、封版） |
| [docs/STORE/](docs/STORE/README.md) | 商店页文案、胶囊图说明、EULA、隐私、分级、定价清单、首发 8 周排期、试玩计划 |
| [docs/RELEASING.md](docs/RELEASING.md) / [docs/RELEASE-RUNBOOK.md](docs/RELEASE-RUNBOOK.md) | 发布流程与 RC 操作手册 |
| [docs/COMPLIANCE.md](docs/COMPLIANCE.md) / [docs/RC-v1.0.0-rc1.md](docs/RC-v1.0.0-rc1.md) | 合规检查 / RC 验收记录 |
| [docs/BUGS.md](docs/BUGS.md) / [docs/BACKLOG.md](docs/BACKLOG.md) | 已知问题与待办 |
| [docs/WORKFLOW.md](docs/WORKFLOW.md) / [docs/INTEGRATION.md](docs/INTEGRATION.md) | 分支与集成规则（引擎模板在 `main`） |

## 分支一览

| 分支 | 是什么 |
| --- | --- |
| `main` | 引擎库 + 模板：`pkg/`（含 `pkg/demohost`、`pkg/steam`）、`cmd/`、`examples/hello`、`make check` 门禁 |
| `ember` | 《余烬擂台》Ember Ring（3D 斜俯视肉鸽）= 模板 + 这个游戏 |
| `splinter` | 本分支：《碎光》Splinter = 模板 + 这个游戏（代码在 `examples/smash`，目录名是历史遗留） |
| `smash` | 拆分前的旧合并分支（历史存档，`v1.0.0-rc1`/`rc2` 标签在它上面，不再开发） |

引擎改进先落 `main`，再在本分支 `git merge main`；版本与 tag 约定（引擎 `v0.x`，游戏 `splinter/vX.Y.Z`）见 [docs/WORKFLOW.md](docs/WORKFLOW.md)。