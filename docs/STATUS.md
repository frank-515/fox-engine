# Fox Engine 现状与下一步

- 版本：`v0.20.0-story`
- 日期：2026-12-16
- 用途：一页看懂"现在有什么、缺什么、下一步做什么"。细节在 `docs/SUBSYSTEMS.md`（API）、
  `docs/ACCEPTANCE.md`（12 项验收，逐项证据+命令）、`docs/DEPENDENCIES.md`（依赖）、
  `docs/DECISIONS.md`（每个决定的理由）、`docs/AUDIT.md`（启动链路与生命周期审计）、`PLAN.md`（原始路线图）。

---

## 一、它现在是什么

一个 **Go + Ebiten 的 2D 通用引擎**：不绑定视角（俯视/横版/单屏共用一套正交相机），
不绑定玩法，游戏通过模块注册接入。游戏示例只是验收手段，不是产品。

能做到：

| 层面 | 能力 |
| --- | --- |
| 循环 | Update / FixedUpdate / Render 三阶段，各有优先级；固定 60Hz + 渲染插值（alpha） |
| 时间 | 时间缩放（暂停、顿帧、慢动作共用一条通路） |
| 渲染 | 立即模式绘制队列（图层 → 同层按 y 排序 → 插入顺序稳定）、视口剔除、整数缩放、480×270 逻辑画布 |
| 相机 | 正交 + 等距（2:1）+ 任意旋转/缩放、边界夹取、平滑跟随、震屏、屏幕↔世界互转、像素对齐 |
| 动画 | 帧动画片段 + 播放器（幂等 Play、变速、非循环结束判定）；**事件帧**（`Clip.At(frame,name).AtArg(frame,name,arg)`，`Update` 返回本帧事件（帧号/名/参数/轨道），循环回绕分段处理，`Set.Validate()` 一次报全部内容错误）；**混合器** `Mixer`（Play/Queue/Fade/Blend1D/Layer，权重互补、出场轨道不发事件、同帧同名去重） |
| 流程 | 关卡切换编排：淡出 → 释放旧场景 → 加载新场景 → 淡入 |
| 存档 | 原子写（临时文件 + Sync + Rename）、"没有"与"坏了"分开报错、用户配置目录；**schema 版本 + 迁移链**（`Codec`、`RenameKey`/`EditKeys`、高版本拒绝、断链指名） |
| 背景 | 多层视差，可平铺，整像素瓦片自动对齐 |
| 文字 | 中文/日文/韩文（Fusion Pixel 12px 像素字体），字形缓存；**UAX #14 自动断行 + 中文禁则**、富文本（按段上色，超行补 `…`）、字面链兜底、缺字可查（`Has`/`Missing`，缺字照画方块不静默吞掉） |
| 物理 | AABB 空间：六层 + 独立 Sensor、轴分离滑动、子步进防穿透、单向平台、斜坡、台阶辅助、Enter/Stay/Exit 走队列 |
| 刚体 | Box2D v3（纯 Go 移植）：堆叠/斜坡/关节、Hit 事件、求解器线框，与 AABB 空间并存 |
| 输入 | 动作名 → 键/手柄绑定，可注入输入源（录像、脚本、测试），设备自动切换，死区 |
| ECS | donburi 薄包装：延迟销毁、`Position`/`Velocity`/`Name` 三个约定组件 |
| 素材 | 单一 `manifest.json`、按场景加载/卸载（引用计数）、fsnotify 热重载（61ms）+ 轮询退路、F5 强制重载 |
| 打包 | `atlasgen` 图集工具、`pakgen` → `.pak`（zip + 清单 + 逐文件 SHA-256）、字体子集化（7.3 MB → 741 KB） |
| 调试 | F1 浮层（FPS/帧时间/alpha/缩放）、F3 分区（`Section{Title,Lines}`：场景树、音频 voice、素材计数）、F2 线框；**浮层文本可无头 dump**（`overlay` 命令 + `scene.json.debug[]`） |
| 工程 | 视觉回归（14 张基线逐像素比对，表驱动）、自动 playtest（机器人跑 300 帧 + 阈值判定）、`-race` 可用、确定性时钟；示例注册表一处声明，宿主/MCP/Makefile 查表；`doccheck`/`democheck` 挡文档漂移与注册表漂移；**PR 门禁在 CI 上跑（Linux：fmt/vet/test/doc/registry/build + 脚手架往返），GPU 作业走 macOS nightly**；MIT 许可证；**`fox new` 一条命令开新 demo** |
| 玩法零件 | `prefab`（代码构造 + JSON 覆盖）、`attr`（属性 + 变化事件）、`particles`（确定性池）、`feedback`（顿帧/闪白/飘字） |
| 剧情 | **关卡脚本** `pkg/script`（条件 flag/var/AND/NOT；动作用引擎自执行 set/unset/add/setvar + 交游戏处理的 say/spawn/goto/sfx/shake；`Timeline` 按延迟）；**触发器** `pkg/trigger`（矩形 zone、once、条件、按 id 排序求值、`Forget` 跨关卡）；**对话** `pkg/dialogue`（图 + 打字机 + 条件选项 + `{变量}` 替换 + 看过哪段进存档）；**对话框** `pkg/ui.DialogueBox`（`dlg.*` 控件名，可点可选，向上生长） |
| 音频 | WAV/OGG/MP3 按魔数嗅探解码、按名播放、BGM 交叉淡变、静音、`nil` 后端可无头跑；**优先级 + 16 voice 上限**（UI<Effect<Weapon，严格更低才抢占，同级只丢，丢弃不解码，`Stolen`/`Dropped` 可观测） |
| UI | **一套 API**：`ui.Scene` + 树形 `ui.Node`（相对父节点坐标、每帧布局）。控件 11 种：面板/文字/按钮/开关/滑块/选项/列表/槽位/进度条/分隔线/精灵；浮动窗口可拖可叠可关，槽位可拖放交换，列表滚轮+拖动+惯性，提示与 toast 齐备；控件（`control.go`）与包装（`chrome.go`，`Chrome` 接口可替换）分离 |
| UI 皮肤 | `Theme` token（16 色 + 6 度量）、三套预设（dark/light/ember）、运行时换肤 |
| UI 数据量 | **变高列表**（换行行高不一，滚动按像素，1000 行只遍历可见的 ≤12 行）、**虚拟网格**（216 格背包不是 216 个节点）、**单行输入框**（打字/退格/MaxLen/Hint）；布局助手 `Place`/`VBox`/`HBox`/`Theme.Inset`（九宫锚点，不写死坐标） |
| **3D** | `pkg/gfx3d` 软件光栅：盒子/平面/棱台/OBJ 网格、透视相机 + 轨道、平行光 + 环境光、背面剔除、近平面裁剪、屏幕空间自适应细分、画家排序、纹理合批、billboard；**同一渲染器能画满屏场景，也能画进 UI 里 110×94 的转台**（`ui.Custom` + `OnDraw`） |
| 地图 | Tiled `.tmx` → 纯数据（图集/图层/对象/属性），剔除绘制、翻转位、图层偏移与不透明度 |
| AI 开发桥 | MCP over stdio，48 个工具 / 10 个 provider，11 个固定任务，抓帧 + 场景快照契约 + 无头控制 + **控件拾取与点击** + **浮层文本 dump**；可托管的 demo 名单直接查注册表 |
| **AI 操作器** | 替代可视化编辑器：`pkg/edit`（内容文档按路径读写，8 个动词，**类型不许变 + 错路径喊名字 + 先校验后换树**）、活状态 `inspect/get/set/call/undo`、崩溃包 `pkg/crash`（report/stack/scene/frame）+ `fox_crash`；见 [docs/OPERATOR.md](OPERATOR.md) |

做不到（有意为之，不是漏做）：

- 后处理管线、阴影、骨骼动画、动画混合、z-buffer（3D 只到"简单 3D"：画家算法，大三角形互穿会闪）
- 触屏 / 虚拟摇杆（用户已否决）
- 多平台发行（只保证 macOS 本机 `CGO_ENABLED=0` 构建）
- **可视化编辑器**（拖拽、面板、属性检查器窗口）：替代品是 AI 操作器（`fox_inspect` / `fox_edit` / `fox_crash`，见 `docs/OPERATOR.md`）；地图仍用 Tiled 或代码，UI 仍是代码，素材仍用脚本
- 网络同步、回放录制（`Deterministic` 只保证"同帧同画面"，不是 lockstep 网络层）

## 二、代码地图

**60 个包**（33 个 `pkg` + 13 个 `internal` + 3 个 `cmd` + 11 个示例包），约 50.4k 行 Go（含测试），
**632 个测试函数 + 3 个基准**，`make check`（fmt-check + vet + test + doccheck + democheck）全绿。

| 包 | 干什么 | 依赖 |
| --- | --- | --- |
| `core` | 数学（`Vec2`/`Rect`）、事件总线、时钟 | 无 |
| `engine` | 三阶段循环、模块注册、逻辑画布、帧统计 | 仅 `core` |
| `render` | 绘制队列、排序、剔除、帧快照 | ebiten |
| `camera` | 正交 + 等距 + 自由旋转相机（跟随/缩放/边界/震屏/像素对齐） | core |
| `anim` / `scene` / `save` | 帧动画（含事件帧）+ 混合器、关卡切换编排、存档（版本 + 迁移） | image / 无 / 标准库 |
| `script` / `trigger` / `dialogue` | 关卡脚本（条件 + 动作 + 时间线）、触发器（矩形 zone/once/条件）、对话图（打字机/条件选项/变量替换）；**三个都只依赖 `script.Env`，互不 import** | 标准库（`dialogue` 另需 `script`） |
| `parallax` | 多层视差背景 | core、ebiten |
| `playtest` | 机器人报告 + 阈值判定 | 标准库 |
| `physics/box2d` | Box2D v3 适配器 + 求解器线框 | `physics`、ebiten |
| `text` | 字体加载与绘制、`Face()` 给 UI 用 | ebiten text/v2 |
| `debug` / `debugdraw` | FPS/帧时间面板、线框层 | engine |
| `ecs` | donburi 包装 + 延迟销毁 | donburi |
| `input` | 动作映射、注入源、设备切换 | ebiten |
| `physics` | AABB 空间、六层 + Sensor、接触事件 | core |
| `assets` | 清单、场景引用计数、Texture 抽象、监听/轮询热重载 | fsnotify |
| `pak` | `.pak` 读写与校验 | 标准库 |
| `prefab` / `attr` | 实体模板、属性与变化订阅 | 无（纯逻辑） |
| `particles` / `feedback` | 粒子池、顿帧/闪白/飘字 | 无（纯逻辑） |
| `audio` | 解码 + 混音器，后端由使用方实现 | go-mp3 / oggvorbis |
| `ui` | 单 API 控件层（含 `Custom` 节点：`OnDraw(dst, rect)` 把任意绘制挂进布局树）：`kind.go`（**Kind 行为表**：可拾取/可聚焦/按下/激活/摘要/步进六个问题查一张表，不再六处 switch）、`node.go`（树/控件语义）、`scene.go`（拾取/输入/拖放/物理/焦点）、`control.go`（控件）、`chrome.go`（包装）、`draw.go`（绘制）、`menu.go`、`theme.go`、`input.go` | ebiten text/v2 |
| `gfx3d` | 简单 3D：数学/相机/网格/基本体/软光栅/OBJ | ebiten |
| `headless` | 无头协议（27 命令、`As[T]` 能力链）、会话、客户端、控件拾取/拖放/滚动；**只依赖 ebiten + 标准库** | ebiten |
| `tilemap` | Tiled 加载 + 剔除渲染 | go-tiled / core |
| `internal/atlasgen` `pakgen` | 图集打包、`.pak` 生成 | 标准库 |
| `internal/mcpserver` `cmd/fox-mcp` | MCP 协议、48 个工具（10 个 provider） | 标准库 |
| `cmd/fox-headless` | 隐形窗口宿主：JSON lines over stdio，命令排空；五个 demo 都只调 `demohost.New` | `pkg/headless`、`internal/demohost` |
| `internal/headlesscheck` | 无头验收（155 条：确定性、输入、帧文件、层级/拾取/回放截图/差分、控件点选与模态、**对话与选择**、**文档编辑 11 条与活状态 7 条**、与窗口逐字节对比） | 标准库 + `pkg/headless` |
| `internal/demohost` | **示例胶水**：一套 `Host`/`UIHost` 顶替 5 份 `capture.go` + 3 份 UI 适配器；抓帧文档 `scene.json` 只有一个形状 | `pkg/headless`、`pkg/ui` |
| `cmd/fox-new` | **脚手架**：`-name` 生成两个文件（`main.go` + `game/game.go`）并往注册表插一行（`go/format` 后写入），`-remove` 原路拆掉，`-dry` 只看 | 标准库 |
| `internal/archtest` | 分层规则（`go list` 真实 import 图）：core 是叶子、engine 只依赖 core、子系统互不依赖（**明列两条允许边**：`ui→text`、`internal/demos→examples`） | 标准库 |
| `internal/visreg` / `playtest` | 逐像素回归比对、机器人报告判定 | 标准库 |

`examples/topdown`：900×400 世界、200 个箱子、射击与破坏、F3 暂停菜单、抓帧钩子、自走机器人。
`examples/platformer`：1600×270 世界、跑跳 + 单向平台 + 斜坡 + 台阶辅助、两关切换 + 存档、三层视差、全程序化美术（零素材）。
`examples/crates`：Box2D 验证台（不是第三个示例游戏），20 箱 + 2 球 + 求解器线框。
`examples/uilab`：UI 试验台（480×270 设置页）：三页签、三滑块、三开关、三选项行、确认弹窗、toast、提示行，
全部按名字可列、按坐标可点；`-tab`/`-modal` 让截图直接落到指定页面。
`examples/diorama`：3D 陈列室（480×270）：地面 + 基座 + 棱台拼的狐狸雕像 + OBJ 木箱 + 3 个 billboard 余烬，
灯光与展品两块面板、顶栏两个 3D 图标、转台预览；拖空白处轨道旋转、滚轮缩放；`-menu`/`-exhibit`/`-theme`/`-no-embers`
让截图落到指定状态。
`examples/enchant`：附魔台（480×270）：可拖动的附魔窗口（两个输入槽 + 三行价格 + 等级进度 + 状态行）、
12 行可滚动背包窗口（含描述与「放进附魔槽」）、可换肤的设置窗口、5 格快捷栏；槽位之间拖放是**交换**；
`-bag`/`-set`/`-theme` 让截图落到指定窗口与皮肤。

## 三、实测数字（不是估算）

| 项目 | 数字 | 怎么来的 |
| --- | --- | --- |
| AABB 物理步进 | 1.16–1.29 ms/step（1300 体，含 1000 子弹） | 物理基准测试 |
| 刚体 300 箱 | **0.574 ms/步**（帧预算 3.4%） | `make bench` |
| 刚体 300 箱 + 1000 子弹 | **2.714 ms/步**（帧预算 16%） | `make bench` |
| 渲染排序 | 18.9 µs/帧（1300 精灵） | 基准测试 |
| 热重载 | 写入 → 重载 **61 ms** | `pkg/assets` 单测实测（去抖 60ms） |
| 字体 | 7 316 996 B → **741 120 B / 3 919 字** | `make font` |
| 素材目录 / `.pak` | 7.8 MB → **840 KB**；`game.pak` **324 KB**（源的 35%） | `make pak` |
| 3D 场景 | 10 物体 / 512 三角形 / 剔除 146 / 细分 1682 / 绘制 1933 / 合批 171（480×270，第 20 帧） | `fox_headless_state` |
| 视觉回归 | 11 张基线（`topdown`/`platformer`/`crates`/`uilab`/`uilab-chat`/`uilab-modal`/`enchant` 的 bag、table、light 三态 + `diorama`/`diorama-menu`）**129600 px 完全一致** | `make visreg` |
| playtest | 300 帧 = 535 单位 / 34 发 / 6 破坏 / 13 伤害 / 209 实体 / 49.5 fps | `make playtest` |
| 无头 vs 窗口 | 平台第 200 帧 **3512 B / sha `9ea681973e866596` 逐字节相同**；俯视第 72 帧、UI 页第 20 帧、附魔台第 20 帧（背包开着）、陈列室第 20 帧（木箱展品）同样相同 | `make headless-check`（**107 条全过**） |
| 无头吞吐 | `step 600` ≈ 数十毫秒（命令排空，不等 60 次 tick） | `fox_headless_step` 实测 180 帧 6.1 ms |
| 测试 | 472 个函数 + 3 基准，`make check` ≈ 9s（缓存热），48 包全绿 | `go test ./...` |
| 数据竞争 | `make race` 31 包全 ok（无 DATA RACE） | `make race` |

## 四、AI 原生开发桥

- `fox_frame` / `fox_zoom` / `fox_pixels` / `fox_scene`：抓一帧、放大、取像素颜色、读结构化场景快照。
- 13 个仓库类工具：读文件、搜代码、改文件、构建、测试、git、文档检索。
- **18 个无头工具**：`fox_headless_start/step/input/press/hold/state/sprites/frame/actions/reset/status/stop`
  + `ui`/`click`/`hover`/`drag`/`scroll`/`type` —— AI 现在能"起一个世界、快进到第 180 帧、点一下跳、读玩家的 y、
  抓帧看像素"，也能"列出界面控件的树（含父子与深度）、按坐标点一下、把快捷栏的剑拖进附魔槽、滚一下背包、
  往输入框里打一句中文、看它变成什么值"，全程不用窗口。见 `docs/HEADLESS.md`。
- 11 个任务：`shot` `shot-pak` `shot-fx` `shot-menu` `shot-ui` `shot-enchant` `check` `atlas` `pak` `bench-render` `lint`。
- 抓帧契约：`scene.json` 字段**只增不改名**；`FOX_CAPTURE_ON=impact` 抓"顿帧 + 火花 + 飘字"同帧；
  `FOX_MENU=1` 开着菜单启动；`FOX_HUD=0` 关面板。

## 五、上一版点名的 12 项：全部关闭

`docs/ACCEPTANCE.md` 里逐项写了"做了什么 / 证据 / 怎么复跑"，这里只记账。

| # | 缺口 | 状态 | 一行证据 |
| --- | --- | --- | --- |
| ① | 精灵帧动画 | 关闭 | `pkg/anim`，9 测试，示例 idle/run |
| ② | 单向平台 / 斜坡 | 关闭 | `OneWay`/`DropThrough`/`Slope`/`SurfaceAt`/`SlopeRise`/`StepUp`，44 测试 |
| ③ | 关卡切换编排 | 关闭 | `pkg/scene`，7 测试，示例 hills⇄cave |
| ④ | 字体 7.3 MB | 关闭 | 741 120 B / 3 919 字；pak 1.9 MB → 324 KB |
| ⑤ | 刚体物理 | 关闭 | `pkg/physics/box2d`（纯 Go），12 测试 + 2 基准，0.574 ms/300 箱 |
| ⑥ | 等距 / 自由相机 | 关闭 | `Projection`/`Rotation`/`IsoRatio`，camera 17 测试 |
| ⑦ | 存档 | 关闭 | `pkg/save`，8 测试，切关自动存 |
| ⑧ | 视差背景 | 关闭 | `pkg/parallax`，6 测试，示例三层 |
| ⑨ | 视觉回归 | 关闭 | `internal/visreg`，3 基线 129600 px 一致 |
| ⑩ | 自动 playtest | 关闭 | 机器人 300 帧 + 阈值判定，`make playtest` |
| ⑪ | `-race` | 关闭 | Xcode SDK + box2d checkptr 例外，35 包全 ok |
| ⑫ | 第二个示例 | 关闭 | `examples/platformer`，零素材，与俯视示例零共享玩法代码 |
| ⑬ | 地面闪 + 穿模（你上手后追加） | 关闭 | 渲染像素对齐 + 视差瓦片取整 + 物理子步进 + 楔形美术 + 台阶辅助 |
| ⑭ | UI 层级可拾取、可点（你追加） | 关闭 | `pkg/ui` 控件层 21 测试 + `examples/uilab` 三页/弹窗 + `ui`/`click`/`hover` 三命令 + 13 条无头验收 |
| ⑮ | 简单 3D：场景里、UI 里、贴图 + 平行光、OBJ、程序化基本体 | 关闭 | `pkg/gfx3d` 9 文件，27 测试（含 2 条守拐点的白盒）；`examples/diorama`；`ui.Custom` + `OnDraw`；15 条无头断言 + 与窗口逐字节相同 |
| ⑯ | 文本换行/富文本/缺字、列表虚拟化、布局器、输入框（你追加的三件 + 一个问题） | 关闭 | `pkg/text` 的 `wrap.go`/`rich.go`/`chain.go`（18 测试）、`pkg/ui` 的 `Rows`/`Grid`/`Field`/`Place`（17 断言）、`uilab -tab 3` 聊天页、`type` 无头命令、`checkChat` 12 条、第 9 张基线 |

## 六、现在真正的缺口（按"还会不会挡路"排）

UI 层补完之后，剩下的都不是"每个游戏都要"的东西了：

1. **动画事件帧**：现在只能轮询 `Set.Index()`，"第 3 帧生成一个火花/播音效"要游戏自己数帧。
   顺手就能加（`Clip.Events map[int]string` + `Set.Changed()`），但没需求前不加。
2. **等距的地图**：`pkg/tilemap` 读得进等距 `.tmx`（数据层），但画法还是正交切图。
   真要做等距游戏，这一层要重写 200 行。
3. **文本编辑的光标**：字段只支持"末尾追加 + 退格"（D-219）。要拖选、要中间插入、要复制粘贴，
   就得先有一层自己的文本模型（光标、选区、撤销栈），不是一个字段的事。
4. **富文本只有颜色**：`Span` 不带字号/粗体/描边/上标。做物品名后缀、伤害数字没问题；做"整段对话里的
   强调"够用；做图文混排不够（那要 inline 图片，属于排版引擎）。
5. **音频输出的节流**：现在每条音效一次性喂给 oto，密集开火时不做 voice 限制（示例里够用）。
6. **地图以外的关卡来源**：目前关卡要么代码（platformer），要么 Tiled（topdown 没接）。
   没有"关卡脚本"这层（对话、触发器、事件表）。
7. **网络/回放**：`Deterministic` 保证"同帧同画面"，但没有输入录制→重放的通路。真要做，`input.Source`
   注入已经是现成的钩子（录成 `[]Action` 序列即可）。

## 七、下一步候选（挑一个，不要都做）

### 候选 A｜把"等距"做成真的（2–3 天）

`pkg/tilemap` 加等距绘制（菱形贴图 + y 排序 + 深度偏移），`examples/crates` 或新开一个等距小场景。
风险：等距下精灵遮挡排序（"西班牙式立牌 vs 平铺精灵"）会暴露 `render` 的排序键不够用。
价值：`camera` 的等距投影现在只有单测，没有画面证据。

### 候选 B｜动画事件帧 + 关卡脚本（2 天）

`anim.Clip.Events` + `scene.Trigger`（进入区域触发一次回调），把"飘字/音效/开门"从游戏代码里挪进数据。
价值：内容侧改一行 JSON 就能加效果，不用改 Go。

### 候选 C｜音频与 HUD 收尾（1 天）

voice 上限 + 优先级抢占；HUD 换成 `pkg/text` 自己的绘制（摆脱 ASCII 限制）。
价值：日常最容易被看见的两个毛边。

### 候选 D｜第三个示例：等距或物理解谜（3–4 天）

用 `box2d` + `camera` 等距 + `tilemap` 等距，做一个"推箱子/堆叠"小品。
价值：一次性验证三个还没被真实用过的能力，但成本最高、最容易变成"做游戏"而不是"做引擎"。

### 候选 G｜文本编辑的下半层（2 天）

字段升级成"有光标的文本模型"：`Cursor`/`Selection`/`Insert/Delete/Split`，字段只负责画。连带把复制粘贴
（`ebiten.Clipboard`）、Home/End、双击选词做掉。价值：对话框、控制台、存档命名都用得上；风险：这是唯一
一个"改坏了会丢用户输入"的子系统，测试要比别的多。

推荐顺序：**G（输入手感）→ C（毛边）→ E①（3D 的 z-buffer）→ B（数据驱动）→ A（等距）→ D（第三个示例）**。理由：G 与 C 都是一两天见效，G 直接决定"聊天框能不能用"；
E① 修的是这一轮唯一主动欠下的账（画家算法会穿模）；B 让后面每个功能的接入成本变低；
A 和 D 是同类风险，先做小的（A）再决定要不要做大的（D）。

### 候选 E｜3D 的下一层（3–4 天）

按代价从低到高：① 软 z-buffer（治"大三角形互穿"，要改渲染路径到逐像素写帧缓冲）；
② 近平面之外的视锥剔除（现在连屏幕外的物体也走完全流程）；③ 网格法线插值（现在一个三角形一个色，
棱台看起来有棱）；④ 骨骼动画（真做要引入场景图，和 D-199 的决定冲突，建议不做）。

### 候选 F｜3D 的素材管线（2 天）

`LoadOBJ` 只读几何：没有材质、没有贴图坐标以外的信息、也不进 `.pak`。要做"外部模型进游戏"，
得给 OBJ 配一个 mtl 子集 + 把网格烘进 pak，再让 `examples/diorama` 用真模型而不是代码拼的雕像。

## 八、需要你拍板

1. 下一轮做 A / B / C / D / E / F 哪个（或组合）。推荐 E①（软 z-buffer）——它治的是现在唯一会"看起来像 bug"
   的 3D 毛边；其次是 F（让美术能真的做一个模型进来，而不是靠代码拼棱台）。
2. `box2d` 要不要进示例：现在只有 `examples/crates` 验证台，没有"玩法"用它。要不要给它一个真场景？
3. 第三个示例要不要开（开之前先定它验证的是"等距"还是"刚体玩法"）。
4. 狐狸雕像现在是代码用 12 个棱台拼的，能认出是狐狸但不算好看。要不要换成一个真 OBJ（先做候选 F 才能进）？
