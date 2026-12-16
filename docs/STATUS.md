# Fox Engine 现状与下一步

- 版本：`v0.20.0-story`（工作区已到 R8：Lua 模块 + 发行链路）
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
| 动画 | 帧动画片段 + 播放器（幂等 Play、变速、非循环结束判定）；**事件帧**（`Clip.At(frame,name).AtArg(frame,name,arg)`，`Update` 返回本帧事件（帧号/名/参数/轨道），循环回绕分段处理，`Set.Validate()` 一次报全部内容错误）；**混合器** `Mixer`（Play/Queue/Fade/Blend1D/Layer，权重互补、出场轨道不发事件、同帧同名去重）；**状态机** `Machine`（节点 + 箭头 + `AnyState` + `ExitTime`/`Duration`/`Interrupt`，参数 float/bool/trigger，条件 `> < == !=`，同 tick 取列表第一条、trigger 只在胜出的那条里消费，`Update` 输出 `[]Sample` 与事件，`History` 留 16 条）；**混合树** `Tree`（1D 按 X 相邻两点分权、2D simple 三重心权重，节点内 N 条片段同时前进）；**FSM JSON** `LoadFSM` + `Reload`（坏文件保留旧定义并报错） |
| 流程 | 关卡切换编排：淡出 → 释放旧场景 → 加载新场景 → 淡入 |
| 存档 | 原子写（临时文件 + Sync + Rename）、"没有"与"坏了"分开报错、用户配置目录；**schema 版本 + 迁移链**（`Codec`、`RenameKey`/`EditKeys`、高版本拒绝、断链指名）；**槽位**（`Slotted`：1 自动 + 3 手动，meta 走旁路 `slots.json`，旧单文件 `Adopt` 迁入） |
| 背景 | 多层视差，可平铺，整像素瓦片自动对齐 |
| 文字 | 中文/日文/韩文（Fusion Pixel 12px 像素字体），字形缓存；**UAX #14 自动断行 + 中文禁则**、富文本（按段上色，超行补 `…`）、字面链兜底、缺字可查（`Has`/`Missing`，缺字照画方块不静默吞掉） |
| 物理 | AABB 空间：六层 + 独立 Sensor、轴分离滑动、子步进防穿透、单向平台、斜坡、台阶辅助、Enter/Stay/Exit 走队列 |
| 刚体 | Box2D v3（纯 Go 移植）：堆叠/斜坡/关节、Hit 事件、求解器线框，与 AABB 空间并存 |
| 输入 | 动作名 → 键/手柄绑定，可注入输入源（录像、脚本、测试），设备自动切换，死区 |
| ECS | donburi 薄包装：延迟销毁、`Position`/`Velocity`/`Name` 三个约定组件 |
| 素材 | 单一 `manifest.json`、按场景加载/卸载（引用计数）、fsnotify 热重载（61ms）+ 轮询退路、F5 强制重载 |
| 打包 | `atlasgen` 图集工具、`pakgen` → `.pak`（zip + 清单 + 逐文件 SHA-256）、字体子集化（7.3 MB → 741 KB） |
| 画面 | **着色器**：精灵可挂 Kage（`Sprite.Shader`/`Uniforms`）；**后处理链**：世界 → 离屏目标 → N 个全屏 pass（两池 ping-pong、半分辨率、加法混合）→ 屏幕；内置 11 段（dissolve/outline/wave/scanline/grayscale/radial + bright/blur/vignette/chromatic/crt），`Bloom` 配方现成；坐标系跟 device scale 与图集偏移无关（D-370） |
| 调试 | F1 浮层（FPS/帧时间/alpha/缩放）、F3 分区（`Section{Title,Lines}`：场景树、每总线电平表、素材计数）、F2 线框；**浮层文本可无头 dump**（`overlay` 命令 + `scene.json.debug[]`） |
| 工程 | 视觉回归（25 张基线逐像素比对，表驱动）、自动 playtest（机器人跑 300 帧 + 阈值判定）、`-race` 可用、确定性时钟；示例注册表一处声明，宿主/MCP/Makefile 查表；`doccheck`/`democheck` 挡文档漂移与注册表漂移；**PR 门禁在 CI 上跑（Linux：fmt/vet/test/doc/registry/build + 脚手架往返），GPU 作业走 macOS nightly**；MIT 许可证；**`fox new` 一条命令开新 demo** |
| 本地化 | `pkg/i18n`：zh/en 两张平铺文本表（65 键）、`T/SetLang/Lang/Langs/N/NativeName`；未知语言回退 zh 不 panic；数字按 locale 走 `message.Printer`（en 下 12345 → `12,345`）；设置页语言行即时生效、写盘、重建整页；`i18ncheck` 挡三种漂移（代码键 ⊆ zh 表、zh 与 en 键集相等、表里无孤儿键）；`FOX_LOCALE=en` 让截图和工具强制一种语言 |
| 玩法零件 | `prefab`（代码构造 + JSON 覆盖）、`attr`（属性 + 变化事件）、`particles`（确定性池）、`feedback`（顿帧/闪白/飘字） |
| 剧情 | **关卡脚本** `pkg/script`（条件 flag/var/AND/NOT；动作用引擎自执行 set/unset/add/setvar + 交游戏处理的 say/spawn/goto/sfx/shake；`Timeline` 按延迟）；**触发器** `pkg/trigger`（矩形 zone、once、条件、按 id 排序求值、`Forget` 跨关卡）；**对话** `pkg/dialogue`（图 + 打字机 + 条件选项 + `{变量}` 替换 + 看过哪段进存档）；**对话框** `pkg/ui.DialogueBox`（`dlg.*` 控件名，可点可选，向上生长） |
| 音频 | WAV/OGG/MP3 按魔数嗅探解码、按名播放、BGM 交叉淡变、静音、`nil` 后端可无头跑；**优先级 + 48 voice 上限**（UI<Effect<Weapon<Voice，严格更低才抢占，同级只丢，丢弃不解码，`Stolen`/`Dropped` 可观测）；**六条总线**（master/music/sfx/ui/voice/ambient，音量 = 推子 × 主音量 × duck，`PlayOn` 指定总线、`SetBusGain` 实时生效）；**ducking**（voice 在播 → music 淡到 0.4，停后 0.5s 回升；调用方自己 `Duck` 过的总线自动规则不抢）；**流式音乐**（`OpenMusic` 分块解码 0.5s 环形缓冲，内存与曲长无关，EOF 自回绕循环）；**电平表** `Levels()`（每总线峰值 dB + 活跃 voice 数，地板 −60 dB） |
| UI | **一套 API**：`ui.Scene` + 树形 `ui.Node`（相对父节点坐标、每帧布局）。控件 11 种：面板/文字/按钮/开关/滑块/选项/列表/槽位/进度条/分隔线/精灵；浮动窗口可拖可叠可关，槽位可拖放交换，列表滚轮+拖动+惯性，提示与 toast 齐备；控件（`control.go`）与包装（`chrome.go`，`Chrome` 接口可替换）分离 |
| UI 皮肤 | `Theme` token（16 色 + 6 度量）、三套预设（dark/light/ember）、运行时换肤 |
| UI 数据量 | **变高列表**（换行行高不一，滚动按像素，1000 行只遍历可见的 ≤12 行）、**虚拟网格**（216 格背包不是 216 个节点）、**单行输入框**（打字/退格/MaxLen/Hint）；布局助手 `Place`/`VBox`/`HBox`/`Theme.Inset`（九宫锚点，不写死坐标） |
| **3D** | `pkg/gfx3d`：**CPU 光栅 + z-buffer**（逐像素深度、透视正确属性插值、逐像素光照），不再排序、不再细分；`Texture` 是 CPU 位图（测试与无头可读）；不透明/`BlendAlpha`/`BlendAdd` 三种混合，先不透明后由远及近两趟；**点光源**（位置 + 半径 + 颜色 + 强度，平滑衰减到零，不投影）；**阴影**（256² 光空间深度图、按场景包围盒自适应、slope-scaled bias + 3×3 PCF）；**法线贴图**（逐顶点切线 + TBN 扰动，`NormalStrength` 0 表示 1）；**后处理**（暗角/泛光/对比度/饱和度/有序抖动，纯函数、逐帧确定性）；**glTF 2.0**（`.gltf`/`.glb`，节点层级烘进顶点、baseColor 线性→sRGB、`KHR_materials_unlit`、`alphaMode`，不取骨骼/动画/相机/灯光）＋ OBJ ＋ billboard；同一渲染器能画满屏，也能画进 UI 里 110×94 的转台，未覆盖像素保持全透明 |
| **Lua 模块** | `pkg/lua`（`gopher-lua` 5.1）：每模块一张独立环境表、`module.json` 白名单在**创建时**生效（没声明的宿主函数在脚本里不存在）、`os`/`io`/`require`/`debug`/`load` 一律不注册、**指令级预算**（默认 10 万条，实测 6.6ns/条，超了只停该模块且停在同一条指令）、`pcall` + Go `recover`、语法错误的 reload 保留旧函数、`state` 表跨 reload 存活；F3 有 `lua` 一栏，场景文档有 `world.scripts/scriptCalls/scriptEmits` |  <!-- 旧行注释：P25 的自研 VM 已退役（D-384） -->
| ~~脚本 VM（已退役）~~ | ~~`pkg/vm`：自研字节码 VM（26 条指令、闭集），源码 → 字节码（`let` / 赋值 / `if`·`else if` / `while` / `yield` / `return` / 宿主调用），逐帧**燃料**上限（默认 2 万条）、栈上限 64、`Disasm` 反汇编、`Trace` 逐指令钩子、错误带源码行；脚本只能碰宿主给的全局量与宿主函数，无表/闭包/文件/时钟 |
| 地图 | Tiled `.tmx` → 纯数据（图集/图层/对象/属性），剔除绘制、翻转位、图层偏移与不透明度 |
| 网络 | `pkg/lockstep`：**命令型 lockstep**（每 tick 每玩家 4 字节，不传状态）、输入延迟 + 预测 + 回滚重演、周期性交换校验和并报 tick + 双方哈希；传输层两实现（`InProc` 可注入延迟/丢包用于无时钟测试，`TCP` 走真 socket，读写各一个 goroutine、队列满报 `ErrBacklog` 而不是阻塞）；单线程 poll 驱动，无 goroutine（除 TCP 的读写泵）、无锁 |
| AI 开发桥 | MCP over stdio，50 个工具 / 11 个 provider，11 个固定任务，抓帧 + 场景快照契约 + 无头控制 + **控件拾取与点击** + **浮层文本 dump**；可托管的 demo 名单直接查注册表 |
| **发行（R8）** | `make app` → 可双击的 `dist/Fox.app`（`Contents/{MacOS/fox, Info.plist, Resources/{game.pak, icon.icns, modules/}}`，ad-hoc 签名，`codesign --verify` 过）；`make dmg` → 14 MB 的 `dist/Fox.dmg`；`Fox -version` 与 `make version` 读同一份 `buildinfo`（来自 `git describe --tags`，无 tag 报 `dev`）；运行时不依赖 cwd（`appdir.Resources()` = `<exe>/../../Resources`，双击与从 `/` 启动都读包内资产）；日志 `~/Library/Logs/Fox/fox.log`（保留 3 份、开档轮转），崩溃包 `~/Library/Application Support/Fox/crash/`；`make notarize` 缺 secret 时跳过不红。详见 [docs/RELEASING.md](RELEASING.md) |
| **运行时保障（R9）** | F3 内建 `[mem]` 一栏（heap/sys、obj/gc/pause、stack/goroutines；F3 关着时零成本，`Frozen` 时保持行数）；`pkg/meminfo.Trend` 给出**斜率**（字节与对象/千帧），跳过启动台阶；无头 `mem` 命令（可 `gc:true`）；`make soak` 五个 demo 各 3000 帧、斜率超阈值即红；`make check-windows` 与 CI 的 `windows` 作业（编译目标，不是支持平台）；`docs/STABILITY.md` + `make stability`：43 个包全部有名有姓（27 Stable / 15 Beta / 1 Experimental），新增包不写级别即红 |
| **AI 操作器** | 替代可视化编辑器：`pkg/edit`（内容文档按路径读写，8 个动词，**类型不许变 + 错路径喊名字 + 先校验后换树**）、活状态 `inspect/get/set/call/undo`、崩溃包 `pkg/crash`（report/stack/scene/frame）+ `fox_crash`；见 [docs/OPERATOR.md](OPERATOR.md) |

做不到（有意为之，不是漏做）：

- 骨骼动画（状态机与混合树做在**帧片段**上，没有骨骼/蒙皮/root motion；也没有子状态机嵌套）、雾、HDR/色调映射、多重采样抗锯齿；阴影只做**一盏主光的单张静态图**（无级联、无点光立方图、无体积光）；glTF 只取 bind pose（不读 skin 与动画、不读文件里的相机与灯光）
- 触屏 / 虚拟摇杆（用户已否决）
- 多平台发行（只保证 macOS 本机 `CGO_ENABLED=0` 构建）
- **可视化编辑器**（拖拽、面板、属性检查器窗口）：替代品是 AI 操作器（`fox_inspect` / `fox_edit` / `fox_crash`，见 `docs/OPERATOR.md`）；地图仍用 Tiled 或代码，UI 仍是代码，素材仍用脚本
- 网络同步**到大厅为止**：`pkg/lockstep` 有命令型 lockstep、预测、回滚、校验和交换；`pkg/netgame` 有 60 Hz 逻辑时钟、四字节输入编码、参考世界（`Arena`，定长快照 + 1/256 精度校验和）、每帧门面（`Match`）、房间码大厅（`Room`/`Client`）和 N 人星形中继（`relay`）。**没有**匹配服务、NAT 穿透、中继服务器、加密、运行中重连、服务端权威模拟；`examples/` 五个示例仍是单机，但有了 `cmd/fox-arena`：两个人（最多八个）开两个进程、一个房间码就能对打，无窗口模式（`-seconds N`）连开箱脚本都能验
- 回放录制：没有录制/回放文件格式，`lockstep` 的帧日志可以为它将来的落点
- 脚本 VM **没有**函数、闭包、数组/表、`break`/`continue`、字符串库；`yield` 是唯一的并发原语；本期没有任何示例使用它（示例本期删除）

## 二、代码地图

**81 个包**（43 个 `pkg` + 20 个 `internal` + 5 个 `cmd` + 13 个示例包），约 75.9k 行 Go（含测试），
**851 个测试函数 + 12 个基准**，`make check`（fmt-check + vet + arch + test + doccheck + democheck + i18ncheck + stability）全绿。

| 包 | 干什么 | 依赖 |
| --- | --- | --- |
| `core` | 数学（`Vec2`/`Rect`）、事件总线、时钟 | 无 |
| `engine` | 三阶段循环、模块注册、逻辑画布、帧统计 | 仅 `core` |
| `render` | 绘制队列、排序、剔除、帧快照；**离屏目标 + 多 pass 链**（`Target`/`Pass`/`Chain`/`Bloom`）、精灵挂 Kage（`Sprite.Shader`） | ebiten、`shader` |
| `shader` | Kage 注册表：懒编译、同名同源缓存、11 个内置程序（6 精灵效果 + 5 后处理） | ebiten |
| `camera` | 正交 + 等距 + 自由旋转相机（跟随/缩放/边界/震屏/像素对齐） | core |
| `anim` / `scene` / `save` | 帧动画（含事件帧）+ 混合器、关卡切换编排、存档（版本 + 迁移） | image / 无 / 标准库 |
| `vm` | 关卡脚本字节码 VM：编译、燃料、反汇编、trace | 标准库 |
| `settings` | 玩家设置：窗口模式/分辨率/垂直同步/音量/主题/语言 + **键位表**（v2）；旧文件升级、坏值修复并报告、原子写入 | 标准库 |
| `lockstep` / `netgame` | 命令型 lockstep（预测/回滚/校验和）+ 游戏面向层（时钟、四字节输入、参考世界、`Match`、房间码大厅、N 人星形中继） | 标准库（`netgame` 另需 `lockstep`） |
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
| `ui` | 单 API 控件层（含 `Custom` 节点：`OnDraw(dst, rect)` 把任意绘制挂进布局树）：`kind.go`（**Kind 行为表**）、`node.go`（树/控件语义）、`scene.go`（拾取/输入/拖放/物理/焦点/Tab 环/`Cancel`）、`edit.go`（文本框：光标/选区/剪贴板，按 rune）、`control.go`、`chrome.go`、`draw.go`、`theme.go`、`input.go`（键鼠 + 手柄十键映射） | ebiten text/v2 |
| `gfx3d` | 3D：数学/相机/网格/基本体/**CPU 光栅 + z-buffer**/点光源/glTF 2.0/OBJ | ebiten |
| `headless` | 无头协议（27 命令、`As[T]` 能力链）、会话、客户端、控件拾取/拖放/滚动；**只依赖 ebiten + 标准库** | ebiten |
| `tilemap` | Tiled 加载 + 剔除渲染 | go-tiled / core |
| `internal/atlasgen` `pakgen` | 图集打包、`.pak` 生成 | 标准库 |
| `internal/mcpserver` `cmd/fox-mcp` | MCP 协议、50 个工具（11 个 provider） | 标准库 |
| `cmd/fox-headless` | 隐形窗口宿主：JSON lines over stdio，命令排空；五个 demo 都只调 `demohost.New` | `pkg/headless`、`internal/demohost` |
| `internal/headlesscheck` | 无头验收（168 条：确定性、输入、帧文件、层级/拾取/回放截图/差分、控件点选与模态、**对话与选择**、**文档编辑 11 条与活状态 7 条**、与窗口逐字节对比） | 标准库 + `pkg/headless` |
| `internal/demohost` | **示例胶水**：一套 `Host`/`UIHost` 顶替 5 份 `capture.go` + 3 份 UI 适配器；设置读写与 F11 落盘；`settings_page.go` 是唯一的设置界面 | `pkg/headless`、`pkg/ui`、`pkg/settings`、`pkg/engine` |
| `cmd/fox-new` | **脚手架**：`-name` 生成两个文件（`main.go` + `game/game.go`）并往注册表插一行（`go/format` 后写入），`-remove` 原路拆掉，`-dry` 只看 | 标准库 |
| `internal/archtest` | 分层规则（`go list` 真实 import 图）：core 是叶子、engine 只依赖 core、子系统互不依赖（**明列两条允许边**：`ui→text`、`internal/demos→examples`） | 标准库 |
| `internal/visreg` / `playtest` | 逐像素回归比对、机器人报告判定 | 标准库 |

`examples/topdown`：900×400 世界、200 个箱子、射击与破坏、Esc 共享暂停菜单（原 F3 私有菜单已删）、抓帧钩子、自走机器人。
`examples/platformer`：1600×270 世界、跑跳 + 单向平台 + 斜坡 + 台阶辅助、两关切换 + 存档、三层视差、全程序化美术（零素材）。
`examples/crates`：Box2D 验证台（不是第三个示例游戏），20 箱 + 2 球 + 求解器线框。
`examples/uilab`：UI 试验台（480×270 设置页）：三页签、三滑块、三开关、三选项行、确认弹窗、toast、提示行，
全部按名字可列、按坐标可点；`-tab`/`-modal` 让截图直接落到指定页面。
`examples/diorama`：3D 陈列室（480×270）：地面 + 基座 + 棱台拼的狐狸雕像 + OBJ 木箱 + **glTF 灯笼（点光源在它体内）** + 3 个 billboard 余烬，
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
| 3D 场景 | 11 物体 / 530 三角形 / 剔除 162 / 绘制 361 / 覆盖 80 474 px / 被遮 2 426 px / 合批 1 / 1 个点光源 / 1 个 glTF 网格（480×270，第 40 帧） | `fox_headless_state` |
| 3D 光栅成本（480×270） | 满屏地面 + 点光源 **1.56–1.61 ms/帧**（≈635 fps 的余量，`Apple M4`，`-benchtime 2s -count 2`） | `go test ./pkg/gfx3d -bench BenchmarkDraw480x270` |
| 3D 光栅成本（960×540） | 同一场景 **5.82–6.13 ms/帧**（像素 ×4，耗时 ×3.8——三角形装配被摊薄，不是纯线性） | `go test ./pkg/gfx3d -bench BenchmarkDraw960x540` |
| 视觉回归 | 25 张基线（`topdown`/`topdown-vision`/`topdown-lights`/`topdown-menu`/`platformer`/`platformer-dissolve`/`platformer-story`/`platformer-anim`/`crates`/`uilab`/`uilab-chat`/`uilab-modal`/`enchant` 四态/`diorama`/`diorama-bloom`/`diorama-lit`/`diorama-ember`/`diorama-menu`/`settings-en`/`settings-audio`/`ember`/`ember-hounds`）逐像素比对 | `make visreg` |
| playtest | 300 帧 = 535 单位 / 34 发 / 6 破坏 / 13 伤害 / 209 实体 / 49.5 fps | `make playtest` |
| 无头 vs 窗口 | 平台第 200 帧 **3512 B / sha `9ea681973e866596` 逐字节相同**；俯视第 72 帧、UI 页第 20 帧、附魔台第 20 帧（背包开着）、陈列室第 20 帧（木箱展品）同样相同 | `make headless-check`（**168 条全过**） |
| 无头吞吐 | `step 600` ≈ 数十毫秒（命令排空，不等 60 次 tick） | `fox_headless_step` 实测 180 帧 6.1 ms |
| 测试 | 842 个函数 + 10 基准，`make check` 全绿，71 包 | `go test ./...` |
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
| ⑰ | 3D 补到可用：z-buffer、三种混合、点光源、glTF、选型结论（你追加） | 关闭 | `pkg/gfx3d` 12 文件（`raster.go`/`texture.go`/`gltf.go` 新），33 测试 + 2 基准；`internal/gltfmk` 生成灯笼 `.glb`（字节比对进 `go test`）；`make gltf`；3 张 3D 基线重拍 |
| ⑯ | 文本换行/富文本/缺字、列表虚拟化、布局器、输入框（你追加的三件 + 一个问题） | 关闭 | `pkg/text` 的 `wrap.go`/`rich.go`/`chain.go`（18 测试）、`pkg/ui` 的 `Rows`/`Grid`/`Field`/`Place`（17 断言）、`uilab -tab 3` 聊天页、`type` 无头命令、`checkChat` 12 条、第 9 张基线 |

## 六、现在真正的缺口（按"还会不会挡路"排）

3D 补到可用之后，剩下的都不是"每个游戏都要"的东西了：

1. **等距的地图**：`pkg/tilemap` 读得进正交 `.tmx`，**没有等距**（全仓 `Isometric` 零处）。
   真要做等距游戏，这一层要重写 200 行：菱形切图 + y 排序 + 深度偏移。
2. ~~**文本编辑的光标**~~（**已关闭**：P28-C 交付了光标、选区、剪贴板、IME，见 `docs/ACCEPTANCE.md` ㉝；
   D-219 那条"只有末尾追加"的记载已过期）。仍未做的是**横向滚动与撤销栈**：文字长过框宽会画出框外，
   退格删掉一整段也不能恢复——见第七节候选 A。
3. **富文本只有颜色**：`Span` 不带字号/粗体/描边/上标，也不能嵌图片。做物品名后缀、伤害数字够用；
   做图文混排不够（那是排版引擎）。
4. **1080p 的 3D**：光栅器逐像素算，成本随像素走。480×270 是 **1.57 ms**，960×540 是 **5.98 ms**；
   1920×1080 没测，按像素推算是 **≈24 ms/帧**——那是"24 fps 封顶"，不是"够用"。
5. **3D 的视觉项**：阴影（一盏主光的静态深度图）、法线贴图、后处理已经在 P25 交付（见代码地图里 `gfx3d` 一行）；
   仍没有的是级联阴影、点光立方图、体积光和 glTF 的骨骼/动画/相机/灯光（只取 bind pose）。
6. **网络 / 回放**：`Deterministic` 保证"同帧同画面"，但没有输入录制→重放的通路。
   `input.Source` 注入是现成的钩子（录成 `[]Action` 序列即可），但没有实现，也没有测试。
7. **发行只到"能双击"**：`.app` 里只装了 topdown，别的示例仍靠 `go run` / `fox-launcher`；
   签名是 ad-hoc（别人机器上要右键 → 打开），真公证要付费账号；没有 Windows/Linux 包，
   没有差分更新，崩溃包只落本机不上报（R8，见 `docs/RELEASING.md` 第 5 节）。
8. **地形仍然程序化**：`zones.json`/`dialogue.json` 让**内容**走数据，地形不走（D-260）。
   没有关卡编辑器。

## 七、下一步候选（挑一个，不要都做）

设置页、键盘/手柄导航、文本光标三件已经在 P28 交付（见 `docs/ACCEPTANCE.md` ㉝、D-318..D-326）。
剩下这三个是"打磨"里最明显的下一层：

### 候选 A｜文本框的横向滚动与撤销栈（2 天）

现在光标、选区、剪贴板都有，但文字长过框宽会画到框外，也没有撤销：退格删了一整段就回不去了。
做法是给 `Field` 一个水平偏移（`Scroll` 复用）、一个 `Undo` 栈（按编辑事务记，不按帧）。
风险：这是唯一"改坏了会丢用户输入"的子系统，测试要比别的多。

### 候选 B｜（R1 已关闭）设置页接进剩下的入口

原计划：把 `demohost.Page` 包一层让 arena 与 demo 都能挂。R1 之后这条已落地：
两个游戏用共享暂停菜单（含设置与存读档），三个 UI 实验室用 `F10` 打开同一套设置页，
`cmd/fox` 选单的 F10 仍在。剩下的只有 `cmd/fox-arena`——它是手写的 `ebiten.Game`，接的同一天再补。

### 候选 C｜示例用上脚本 VM 与触发器（3–4 天）

`pkg/script`、`pkg/trigger`、`pkg/dialogue` 都有测试，但几个 demo 一行都没用过。脚本层已经改走 `pkg/lua`（自研 `pkg/vm` 已退役，D-384）。
价值：证明"内容走数据"这条路真的能跑；风险：容易变成写关卡，而不是打磨引擎。

推荐顺序：**B（一小时级，直接补闭环）→ A（输入手感）→ C（内容管线）**。
