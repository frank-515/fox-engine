# Fox Engine 现状 · `ember` 分支（Ember Ring）

- 分支：`ember` = 引擎模板（`main`）+ 《余烬擂台》Ember Ring（`examples/ember`）+ 模板的 `examples/hello`
- 用途：一页看懂引擎现在有什么、缺什么、怎么起一个新游戏。
  细节在 `docs/SUBSYSTEMS.md`（API）、`docs/STABILITY.md`（每个包的稳定级别）、
  `docs/HEADLESS.md`（无头协议）、`docs/MCP.md`（AI 开发桥）、`docs/WORKFLOW.md`（分支怎么用）、
  `docs/DECISIONS.md`（每个决定的理由）、`docs/ACCEPTANCE.md`（引擎验收历史）、`PLAN.md`（原始路线图）。

游戏项目不在 `main` 上：本分支是 `ember`（《余烬擂台》Ember Ring）；
`splinter`（《碎光》Splinter）是另一条分支。分支规则见 `docs/WORKFLOW.md`。

---

## 一、它现在是什么

一个 **Go + Ebiten 的 2D/3D 通用引擎**：不绑定视角、不绑定玩法，游戏通过模块注册接入。
本分支上有两个 demo：游戏 `examples/ember`（注册表第一行，引擎工具的默认）和模板的 `examples/hello`（`fox new` 脚手架生成的方块）。

能做到：

| 层面 | 能力 |
| --- | --- |
| 循环 | Update / FixedUpdate / Render 三阶段，各有优先级；固定 60Hz + 渲染插值（alpha） |
| 时间 | 时间缩放（暂停、顿帧、慢动作共用一条通路） |
| 渲染 | 立即模式绘制队列（图层 → 同层按 y 排序 → 插入顺序稳定）、视口剔除、整数缩放、480×270 逻辑画布；像素/平滑两种呈现（`FOX_STYLE`） |
| 相机 | 正交 + 等距（2:1）+ 任意旋转/缩放、边界夹取、平滑跟随、震屏、屏幕↔世界互转、像素对齐 |
| 动画 | 帧动画片段 + 播放器；事件帧；混合器 `Mixer`；状态机 `Machine`（JSON 可重载）；1D/2D 混合树 `Tree` |
| 流程 | 关卡切换编排：淡出 → 释放旧场景 → 加载新场景 → 淡入 |
| 存档 | 原子写、schema 版本 + 迁移链、1 自动 + 3 手动槽位（meta 旁路） |
| 背景 | 多层视差，可平铺，整像素瓦片自动对齐 |
| 文字 | 中文/日文/韩文像素字体（Fusion Pixel 12px）、字形缓存、UAX #14 断行 + 中文禁则、富文本 span、缺字回退 |
| 物理 | AABB 空间：六层 + Sensor、轴分离滑动、子步进、单向平台、斜坡、台阶辅助、Enter/Stay/Exit 队列 |
| 刚体 | Box2D v3（纯 Go 移植）：堆叠/斜坡/关节、Hit 事件、求解器线框 |
| 输入 | 动作名 → 键/手柄绑定，可注入输入源，设备自动切换，死区；`pkg/settings` 键位表 |
| ECS | donburi 薄包装：延迟销毁、`Position`/`Velocity`/`Name` |
| 素材 | 单一 `manifest.json`、按场景加载/卸载（引用计数）、热重载 + 轮询退路、`atlasgen` / `pakgen` / 字体子集化 |
| 画面 | Kage 着色器、后处理链（11 段内置 + `Bloom` 配方）、2D 光照 `pkg/light` |
| 调试 | F1 浮层、F3 分区、F2 线框；浮层文本可无头 dump；崩溃包 `pkg/crash` |
| 本地化 | `pkg/i18n`：zh/en 两张表（69 键）、`T/SetLang/...`；`i18ncheck` 挡漂移；`FOX_LOCALE` 强制语言 |
| 玩法零件 | `prefab`、`attr`、`particles`、`feedback`、`script`、`trigger`、`dialogue`、`replay`、`playtest`、`vm` |
| 音频 | WAV/OGG/MP3 解码、BGM 交叉淡变、优先级 + 48 voice 上限、六条总线、ducking、流式音乐、电平表、`nil` 后端可无头跑 |
| UI | `ui.Scene` + 树形 `ui.Node`、11 种控件、Theme token 三套预设、变高列表、虚拟网格、输入框、`Custom` 节点 |
| 3D | `pkg/gfx3d`：CPU 光栅 + z-buffer、mip 链、点光源、阴影、法线贴图、后处理、glTF 2.0 / OBJ / billboard |
| 地图 | Tiled `.tmx` → 纯数据，剔除绘制、翻转位、图层偏移与不透明度 |
| 网络 | `pkg/lockstep`（命令型 lockstep、预测/回滚/校验和）+ `pkg/netgame`（时钟、房间码大厅、N 人星形中继） |
| AI 开发桥 | MCP over stdio，50 个工具 / 11 个 provider，抓帧 + 场景快照 + 无头控制 + 控件拾取与点击 |
| **AI 操作器** | `pkg/edit`（内容文档按路径读写）、活状态 `inspect/get/set/call/undo`、崩溃包；见 `docs/OPERATOR.md` |
| 工程 | 视觉回归（4 张基线：`hello`，表驱动，全部来自模板 demo）、无头自走、`-race`、确定性时钟；示例注册表一处声明（`internal/demos`），宿主/MCP/Makefile 查表；`doccheck`/`democheck`/`i18ncheck`/`stabilitycheck` 挡漂移；CI 在 Linux 上跑 `make check` + 脚手架往返；MIT；**`fox new` 一条命令开新 demo** |

做不到（有意为之，不是漏做）：

- 骨骼动画、子状态机嵌套、雾、HDR/色调映射、多重采样抗锯齿；阴影只做一盏主光的单张静态图
- 触屏 / 虚拟摇杆（用户已否决）
- 可视化编辑器（拖拽、面板、属性检查器窗口）：替代品是 AI 操作器（`fox_inspect` / `fox_edit` / `fox_crash`）
- 网络同步到大厅为止：没有匹配服务、NAT 穿透、加密、运行中重连、服务端权威模拟
- 脚本 VM 没有函数、闭包、数组/表、`break`/`continue`、字符串库
- 3D 1080p 不做保证：CPU 光栅成本随像素走（480×270 1.6 ms → 960×540 6 ms）
- Tiled 等距地图：只有正交

## 二、代码地图

**70 个包**（44 个 `pkg` + 18 个 `internal` + 4 个 `cmd` + 4 个示例包），约 70.0k 行 Go（含测试），
**878 个测试函数 + 12 个基准**，`make check`（fmt-check + vet + arch + test + doccheck + democheck + i18ncheck + stability）全绿。

| 包 | 干什么 |
| --- | --- |
| `core` / `engine` | 数学、事件、时钟；三阶段循环、模块注册、逻辑画布 |
| `render` / `shader` / `light` / `camera` | 绘制队列、离屏/后处理链、Kage 着色器、2D 光照、相机 |
| `anim` / `scene` / `save` / `settings` | 帧动画与状态机、关卡切换编排、存档迁移与槽位、玩家设置与键位 |
| `ui` / `text` / `i18n` | 控件层、皮肤 token；文本断行/富文本/缺字；i18n 表 |
| `input` / `assets` / `pak` / `tilemap` / `parallax` | 输入映射、素材清单与热重载、`.pak` 容器、Tiled、视差 |
| `physics` / `physics/box2d` / `ecs` | AABB 空间与接触事件；Box2D v3 适配；donburi 包装 |
| `audio` | 混音器与总线（后端由使用方实现） |
| `gfx3d` | 3D CPU 光栅、glTF/OBJ、灯光阴影 |
| `particles` / `feedback` / `attr` / `prefab` | 粒子、打击感、属性、模板 |
| `script` / `trigger` / `dialogue` / `vm` | 关卡脚本、触发器、对话图、字节码 VM |
| `replay` / `playtest` / `lockstep` / `netgame` | 回放、机器人报告、命令型 lockstep、联网大厅 |
| `headless` / `edit` / `inspect` / `crash` / `debug` / `debugdraw` | 无头协议、内容编辑、活对象检查、崩溃包、调试浮层 |
| `internal/demohost` | 示例胶水：`Host`/`UIHost`、抓帧、暂停与设置页 |
| `internal/demos` | 示例注册表：`All/Names/Has/Build/Dir/Default`、基线 `Shot` 表 |
| `internal/archtest` / `visreg` / `doccheck` / `democheck` / `i18ncheck` / `stabilitycheck` | 门禁与回归工具 |
| `internal/captureall` / `soak` / `headlesscheck` | 批量抓帧、内存浸泡、无头协议验收（能力感知，demo 没有的项打印 skip） |
| `internal/atlasgen` / `pakgen` / `appbundle` / `iconmk` / `version` | 素材与打包小工具 |
| `internal/mcpserver` / `cmd/fox-mcp` | MCP 协议、50 个工具（11 个 provider） |
| `cmd/fox-headless` | 隐形窗口宿主：JSON lines over stdio，`-game` 默认取注册表第一行 |
| `cmd/fox-new` | 脚手架：`-name` 生成 `examples/<name>/{main.go,game/game.go}` 并往注册表插一行，`-remove` 拆掉，`-dry` 只看 |
| `cmd/fox-arena` | lockstep/netgame 的双人演示（引擎工具，不是游戏） |

`examples/hello`：模板 demo（480×270 一个方块，四个动作），`fox new` 生成的形状：
`Name/Size/Run/Add/Advance/Buffer/Snapshot/Reset/SetAction/Actions/Priority/Update/Draw/Sprites/Hierarchy`。
`examples/ember`：《余烬擂台》Ember Ring（480×270，3D 斜俯视 + 2D 光照）：
3 张地图（`-map 0|1|2`）、2 套火形态（`-form 0|1`）、Boss 二阶段、回放（`pkg/replay`，`-record`/`-play`）、
无头 bot 对打（`-duel N -limit S`）、词条与每日种子、本地记录本、手柄环、帧预算（`FOX_PERF=1`）、
发行物（`dist/ember`、`Ember Ring.app`、`Ember Ring.dmg`）与三十秒自剪宣传片（`make trailer`）。
玩法与操作见 `examples/ember/README.md`（或根 `README.md`）。

## 三、实测数字（不是估算）

| 项目 | 数字 | 怎么来的 |
| --- | --- | --- |
| 刚体 300 箱 | **0.574 ms/步** | `make bench` |
| 3D 光栅成本（480×270） | 满屏地面 + 点光源 **1.6 ms/帧** | `go test ./pkg/gfx3d -bench BenchmarkDraw480x270` |
| 字体 | 7.3 MB → **741 KB / 3919 字** | `make font` |
| 视觉回归 | 4 张基线（`hello` + 3 张 Ember）逐像素比对 | `make visreg` |
| 无头 vs 窗口 | 第 60 帧逐字节相同；`dist/fox-headless` 通过 `make headless-check` | `make headless-check` |
| 测试 | 878 个函数 + 12 基准，68 包 | `go test ./...` |

## 四、怎么起项目

1. `git switch -c <游戏名> main`（或从已有游戏分支开始）。
2. `go run ./cmd/fox-new -name <demo名>` —— 生成 `examples/<demo名>` 两份文件并在注册表加一行。
3. 往 `internal/demos/demos.go` 的 `shots` 表加基线行，`make baseline` 拍第一张图。
4. 游戏自己的文档、打包目标、商店素材等放在这个分支上，不合并回 `main`。
5. 引擎改进先落 `main`，再 `git switch <游戏分支> && git merge main`。

详细的规则、合并顺序、发版方式见 `docs/WORKFLOW.md`。

## 四点五、这款游戏（Ember Ring）

- 入口：`make run`（`EXAMPLE ?= ./examples/ember`）；打包：`make app` / `make dmg` / `make release`（见 Makefile 末尾 Ember 段）。
- 引擎工具默认跑它：`cmd/fox-headless` 不带 `-game`、`internal/mcpserver` 的 `fox_headless_start` 默认、`captureall`/`soak` 的第一行。
- 基线：`ember`、`ember-hounds`、`ember-tomb` 三张（另有模板的 `hello`），`make visreg` 比对。
- 它是从模板拉出来的游戏分支：引擎改动回到 `main`，再 `git merge main` 拿回来。

## 五、现在真正的缺口（按"还会不会挡路"排）

1. **等距地图**：`pkg/tilemap` 只有正交。
2. **富文本只有颜色**：没有字号/描边/图文混排。
3. **1080p 的 3D**：CPU 光栅随像素线性涨。
4. **3D 光照项**：无级联阴影、点光立方图、体积光；glTF 只取 bind pose。
5. **网络**：没有匹配、NAT 穿透、重连、权威服务端。
6. **内容管线**：关卡仍是代码或脚本，没有关卡编辑器（替代品是 `fox_inspect` / `fox_edit`）。
7. **文本编辑的光标选区**等 UI 编辑细节按需再加。

## 六、下一步候选

- **A｜等距 Tiled 地图**（200 行：菱形切图 + 深度排序）——想做等距/斜俯视游戏前的最后一块空白。
- **B｜输入录制 → 回放文件**：`replay` 已有，缺的是从 `input.Source` 录一遍再放的壳。
- **C｜`fox new` 生成可选项**：`--pixel` / `--smooth` 模板，新游戏不用再抄 hello 改风格。

挑一个做，不要都做。