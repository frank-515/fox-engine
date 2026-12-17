# Changelog

All notable changes to Fox Engine. Phases follow `PLAN.md`.

## [Unreleased]

第三十四期：**像素只是一个选项**。引擎从来没有"必须像素"，只是把 480×270、整数缩放、最近邻
焊在了呈现、精灵、瓦片、3D 光栅四处而没有一个地方说得出口。这一轮把它们变成可选择项，像素路径
逐像素不变（3 张基线 3/3）。详见 `docs/ACCEPTANCE.md` ㊾。

### Added
- `engine.Style`（`StylePixel` / `StyleSmooth`）与 `Config.Style`：分数缩放 + 线性采样的呈现路径，`FitCanvasFloat` 为纯函数，`Screen.ScaleF` 是真实倍率，`ToLogical` 在分数缩放下向下取整。
- `render.Renderer.Filter`、`tilemap.Renderer.Filter`、`gfx3d.World.Filter`：采样成为每个子系统各自的开关，默认最近邻。
- `gfx3d.World.Sample` + `SampleFactor()`：3D 层 2x..4x 超采样降采样，几何与光照的斜边不再是台阶。
- `FOX_STYLE=smooth`、`make shot-smooth`、`make run-smooth`：同一个二进制能出两种画风，抓帧不需要改代码。
- `docs/img/style-pixel-vs-smooth.png`：同一帧的像素/平滑对照（4x）。

### Changed
- `Screen.Present` 按 `Style` 分两条路；`LayerOffset` 用 `ScaleF`，界面层仍然不拿亚像素余量。

### Fixed
- 无（像素路径逐像素不变，3 张基线 3/3 一致）。

第三十三期：**只剩一个游戏**。七个能力 demo 删除（tag `demos-freeze` 保留最后一个含它们的
提交），仓库只留《余烬擂台》Ember Ring；顺带把上一轮判定为「值得改但该单独一轮」的两件事做掉：
两层 presenter 与统一的基本体锚点。详见 `docs/ACCEPTANCE.md` ㊽。

### Added
- `engine.Screen` 分两层：`Buf`（世界层，吃相机亚像素余量）、`UI`（界面层，只吃整数偏移）、
  `Compose()`（两层合影，抓帧/录像读它）、`LayerOffset(fractional bool)`（呈现策略，纯函数）。
- `engine.InterfaceLayer`（`OnInterface() bool`）：模块声明自己画在界面层，`Draw` 签名不变。
- `gfx3d.Taper` 改为与 `Box` 一样三轴居中；新增 `TestSolidsShareOneAnchor` 钉住语义。
- `make visreg-update` 之外，`internal/visreg -table -update` 只领真的动了的基线。
- `examples/ember/game/introspect.go`：`Hierarchy()`，让 ember 满足 `headless.Hierarchical`。
- `assets/fonts/fusion-pixel-12px-sc.ttf`：字体上移到仓库级（示例可以死，资产不能）。

### Changed
- 删除 `examples/{crates,diorama,enchant,platformer,sokoban,topdown,uilab}`、`cmd/fox`、
  `internal/gltfmk`、`internal/playtest`、`internal/headlesscheck/{diorama,lights,lua}.go`、
  Makefile 里 30 多个 demo 专属 target、`docs/img/baselines/` 里 23 张 demo 基线。
- 基线从 26 张降到 3 张，全部来自这款游戏：`ember`、`ember-hounds`、`ember-tomb`。
- `internal/headlesscheck` 改为驱动 ember（15 条 + 1 条 parity），`cmd/fox-headless` 的 flag
  改为 `-game ember`。
- `demohost.Capture` 优先读 `frameSource.Buffer()`（两层合影），否则抓帧会只拍到世界层。
- `demohost.Pause` 实现在界面层：暂停菜单是读的，不该跟着相机抖。
- 火盆碗口不再用 `Scale(1,-1,1)` 翻碗口（镜像会把绕序一起翻过来，那只碗一直画的是内壁），
  改成底部宽、口部窄的 taper，位置改为 `y = -h/2`。
- `docs/STATUS.md` 数字：68 包 / 870 测试 / 约 69.1k 行 / 3 基线；README 按「只有一个游戏」重写。

### Fixed
- **上下键是反的**：`move.up` 让 z 增加，而相机在 -Z 看向 +Z，等于「上」朝镜头走。键盘与 bot
  的同一套映射一起改。抓到它的是 headless 的「按住 up 读回 z」。
- **`Reset` 漏了相机前瞻 `lead`**：同一个种子重放到第 120 帧的摘要和全新一局不同。已清。

第三十二期：**运行时保障（R9）**。前两期把脚本层换成 Lua、把发行链路打通；这期回答"跑四个小时
还是不是好的"：F3 有一栏内存、`make soak` 会为"每帧漏一点"变红、每个包有稳定级别、
Windows 至少能编译。详见 `docs/DECISIONS.md` 四十五、`docs/ACCEPTANCE.md` ㊷、
`docs/STABILITY.md`。

### Added
- `pkg/meminfo`（新包）：`Snapshot`/`Read()`/`Lines()`/`FrozenLines()` + `Trend`
  （最近窗口的斜率，字节/千帧与对象/千帧，跳过启动台阶）。
- `pkg/debug`：F3 的 `[mem]` 是**内建段**，任何游戏打开 F3 都有；F3 关着时不调
  `ReadMemStats`（`ReadMemStats` 会短暂 stop-the-world，每 30 帧采一次）。
- `pkg/headless`：`mem` 命令（`gc:true` 先强制回收），`Reply.Mem` 直接是 `meminfo.Snapshot`。
- `internal/soak` + `make soak`：五个 demo 各 3000 帧，斜率超 24 KB/千帧或
  2000 对象/千帧就红；`SOAK_FRAMES` 可调；全流程 `FOX_NO_AUDIO=1`。
- `internal/stabilitycheck` + `docs/STABILITY.md` + `make stability`：43 个 `pkg/*`
  每个一个级别（27 Stable / 15 Beta / 1 Experimental），新增包不写级别即红。
- `make check-windows`：`GOOS=windows` 的 `build` + `vet` + 五个 demo。
- `.github/workflows/ci.yml` 的 `windows` 作业（交叉编译 + vet）；nightly 增加 `make soak`。
- `internal/headlesscheck` 的 `mem` 检查（5 条，含"强制回收后不大于回收前"）。

### Changed
- `make check` 增加 `stability` 一步：完整门禁现在是
  fmt-check + vet + arch + test + doccheck + democheck + i18ncheck + stability。

### Fixed
- **Windows 上整个仓库编译不过**：`internal/captureall` 直接用了 `syscall.Setpgid` 与
  `syscall.Kill`。拆成 `kill_unix.go`/`kill_windows.go`：Unix 上照旧按进程组杀（`go run`
  的孙进程一起走），Windows 上杀 wrapper，并把"可能漏一个孙进程"写进 `docs/STABILITY.md`。

第三十一期：**发行链路（R8）**。上期把脚本层换成了 Lua 模块；这期解决"别人拿到手怎么跑"——
一个能双击的 `.app`、一个 `.dmg`、一个能回答"这是哪次构建"的版本行，以及崩溃和日志终于落在
用户机器上该落的地方（`~/Library`），而不是进程的工作目录。详见 `docs/DECISIONS.md` 四十四、
`docs/ACCEPTANCE.md` ㊶、`docs/RELEASING.md`。

### Added
- `pkg/buildinfo`（新包）：`Version`/`Commit`/`Date` 三个 `-ldflags -X` 变量；`Tag()`/`Release()`/
  `String()`；没注入时诚实地报 `dev`。
- `pkg/appdir`（新包）：`Support()`/`Logs()`/`Resources()`/`CrashRoot()`/`CrashDir()`/`OpenLog()`；
  三个环境变量 `FOX_APP_SUPPORT`/`FOX_LOGS`/`FOX_RESOURCES`；macOS 走 `~/Library`，其它平台退 XDG。
- `pkg/appdir.OpenLog`：开档时轮转，保留 N 份（默认 3）；`keep=1` 直接删而不是改名。
- `internal/appbundle`（新工具）：把二进制 + `game.pak` + `icon.icns` + `modules/` 装进
  `Fox.app`，生成 `Info.plist`（含 `FoxCommit`/`FoxBuildDate` 可追溯字段）。
- `internal/iconmk`（新工具）：`sips` 十个槽 + `iconutil` → `dist/icon.icns`；源图 `docs/img/icon.png`。
- `internal/version`（新工具）：打印 `buildinfo.String()`，`make version` 用它。
- `Makefile`：`version`/`icon`/`app`/`sign`/`dmg`/`notarize`/`release` 七个目标；`VERSION` 来自
  `git describe --tags`，`LDFLAGS` 注入三个变量，`SIGN` 为空时 ad-hoc。
- `docs/RELEASING.md`：从 `make app` 到"别人右键打开"的完整流程与失败处理。
- `.github/workflows/nightly.yml`：`bundle` 作业（macOS，`fetch-depth: 0`）——`make app dmg` +
  从 `/` 跑一次自带资源冒烟 + 产物上传。

### Changed
- `examples/topdown`：`-assets`/`-pak`/`-modules` 的默认值优先取 `.app` 内的 `Contents/Resources`
  （`pickDir`/`pickFile`），双击启动不再依赖工作目录；新增 `-version`。
- `internal/demohost`：日志写到 `~/Library/Logs/Fox/fox.log`（抓帧与 `FOX_HIDDEN` 运行不写）；
  崩溃包落到 `~/Library/Application Support/Fox/crash`（`FOX_CRASH_DIR` 仍可覆盖）。

### Fixed
- 日志轮转在 `keep=1` 时留下 `fox.log.1`：原来的"先转活文件、再从旧挪到新"顺序让 `.1` 落在
  循环之外。改为三步定序（清理超界 → 从旧到新挪 → 活文件转 `.1`）。
- 双击 `.app` 时资产/模块找不到（cwd 为 `/`）：见上面的默认值改动。
- `dist/crash` 在 cwd 为 `/` 时 `MkdirAll` 静默失败：崩溃落点改到 `~/Library`。

第三十期：**从"能跑"到"敢给别人"**。六轮打磨（R1–R6：假闭环收口、本地化、音频总线、
动画状态机、着色器多 pass、2D 光照）之后是第七轮 **R7：Lua 模块**——模块隔离 + 指令级预算 +
失败隔离，并把自研的 `pkg/vm` 退役。详见 `docs/DECISIONS.md` 四十三、`docs/ACCEPTANCE.md` ㊵。

### Added
- `pkg/lua`（新包）：一套 `gopher-lua` 状态，**每模块一张独立环境表**；`module.json` 的 `api`
  白名单在**创建时**决定 `fox` 里有哪些函数（没声明的根本不存在）；`os`/`io`/`package`/`require`/
  `debug`/`dofile`/`load`/`loadfile`/`collectgarbage` 一律不注册，`print` 接宿主日志。
- `pkg/lua`：**指令级预算**（默认 10 万条）——用一个"数 `Done()` 调用"的 `context.Context` 实现，
  因为 gopher-lua 的 VM 每条指令问一次上下文；同一脚本在快机慢机上停在同一条指令。
  `pcall` + Go `recover`，超预算/报错只停用该模块；`CallStackSize=128` 兜住无限递归。
- `pkg/lua`：`LoadDir`/`Reload`/`Update`/`EachSecond`/`Infos`/`Lines`；语法错误的 reload 保留旧
  `update`，注入的 `state` 表跨 reload 存活；`BenchmarkRunaway` 实测一条指令 6.6ns。
- `examples/topdown/modules/{demo,beat}`：两个真模块（每 3 秒 `fox.emit("crate", x, y)`；每秒 tick
  一次），`-lua` / `FOX_LUA=1` 打开，`WorldOptions.ModulesDir` 可换目录。
- 场景文档新增 `world.scripts` / `scriptCalls` / `scriptEmits`；F3 面板新增 `lua` 一栏。
- `internal/headlesscheck`：`checkLua` 五条断言（默认关、两个模块、每帧被调、emit 落地、世界照常跑）。
- `internal/headlesscheck`：`-only <substr>` 只跑匹配的检查（一条问题两秒回答，不再整轮两分钟）。

### Changed
- `pkg/lua` 的白名单是**闭集**：加一个宿主能力要同时改 `hostAPIs` 与 `foxTable`。
- `go.mod`：新增 `github.com/yuin/gopher-lua v1.1.2`（纯 Go，`CGO_ENABLED=0` 可用）。

### Removed
- **`pkg/vm`（1873 行、26 条指令的自研字节码 VM）删除**：零 demo 引用，与 `pkg/lua` 是重复实现。
  `docs/ACCEPTANCE.md` ㉚ 标为历史，`docs/DECISIONS.md` 三十 同理。

### Fixed
- **`LState.SetMx` 被当成"递归深度"用了**：它是内存上限（MB），超了从看门狗 goroutine 打印
  `out of memory` 并 `os.Exit(3)`——实测任何带 Lua 的游戏只要进程过 120MB 就被库自己杀掉，
  stdout 上的裸文本还冲坏了 JSON 协议。改成 `glua.Options.CallStackSize`（D-381）。
- `luaModule.Update` 一开始写成了 `Update(*engine.Ctx) error`：接口是 `Update(*Ctx)`，
  签名不对**照样编译**，只是永远不被调用（现场表现：模块加载了、`calls` 恒为 0）。改回无返回值。

## [Unreleased]

第二十九期：**能走完的界面**。三件事一起补：设置页（改一项就生效就落盘 + F11 全屏）、
键盘/手柄导航（Tab 环、Shift+Tab、Esc 三层返回、手柄十键映射、只给键盘画焦点环）、
文本框（光标/选区/Home/End/Delete/Cmd+A/C/V/X，按 rune 计）。顺手修了窗口标题被切一半。

### Added
- `pkg/ui`：`Input.Tab`(+1/-1)、`Input.Cancel`、`Shift`/`Home`/`End`/`Delete`/`SelectAll`/`Copy`/`Cut`/`Paste`；
  `Scene.Cancel()`（modal → 窗口 → `OnCancel`）、`Scene.FocusRing()`/`SetFocusRing`、`Scene.Clip` 与 `GetClip`/`SetClip`；
  `pkg/ui/edit.go`：`editSel`/`seedCaret`/`moveCaret`/`caretTo`/`insert`/`backspace`/`deleteForward`/`cutSelection`。
- `pkg/ui/input.go`：Tab/Shift+Tab、Esc、Home/End、Delete、Cmd/Ctrl+A/C/X/V；手柄十字键、A/B、肩键。
- `internal/demohost/settings_page.go`：设置页（窗口模式/分辨率/垂直同步/音量/静音/主题/语言 + 恢复默认 + 关闭 + 状态行 + 键位提示）。
- `internal/demohost`：`Live`/`SaveSettings`/`SettingsPath`/`ToggleFullscreen`，`init` 里把 `engine.FullscreenToggle` 接上。
- `pkg/engine`：F11 全屏（hook 可换），`FullscreenToggle` 包级变量。
- `cmd/fox`：F10 打开设置页、F11 全屏，底部提示更新。

### Changed
- 文本框从"末尾追加重做"成"光标 + 选区"：`Node.Caret` / `Node.Anchor`（-1 = 无选区）。
- `Delete` 不再是 `Backspace` 的别名：向前删。
- 窗口标题栏高度跟随字体行高（`Scene.titleHeight()`）。

### Fixed
- `FocusOn` 绕过了光标种子，已有文字的输入框首次打字会插到最前面。
- `Anchor` 零值被当成"选区从 0 开始"，导致输入把整段文字替换掉（自己的测试抓到）。
- 设置页 Esc 只藏窗口、页面对象还活着，看起来像卡死。
- `docs/STATUS.md` 测试数/行数普查更新为 726 / 约 60.9k。

第二十八期：**玩家设置**。`pkg/settings`：窗口模式/分辨率/垂直同步/主音量/主题/语言，读旧文件会升级、
不可信的值会被修好并逐条报告、写入是临时文件 + rename。10 个测试，不需要显示器。

### Added
- `pkg/settings`（新包，不依赖 ebiten）：`Default`/`Validate`/`Parse`/`Load`/`Save`/`DefaultPath`/`Keys`、
  `Apply(Window)` 接口；旧布局（无 `version`）自动升级；更新版本的文件返回 `ErrNewerVersion`。
- `internal/demohost`：`LoadSettings` / `ApplySettings`（唯一的 ebiten adapter；确定性抓帧下忽略设置）。
- `cmd/fox` 选单与 `cmd/fox-arena` 启动时应用玩家设置。

### Fixed
- `docs/STATUS.md` 里那条"638 个函数 / 61 包"的实测数字落后了七八期，改成 696 / 67，并纳入 `doccheck` 之外的自觉维护。

第二十七期：**能开发网络游戏的那层**。`pkg/netgame`：60 Hz 逻辑时钟、四字节输入编码、参考世界
（定长快照 + 1/256 精度校验和）、每帧门面 `Match`、房间码大厅 `Room`/`Client`、N 人星形中继。
8 个测试，含"三人真 socket 互相听见且同一个 tick 哈希一致"。示例仍然全部单机，这一期只给底座。

### Added
- `pkg/netgame`（新包）：`Clock.Advance`（`TickRate=60`、`MaxCatchUp=5`、防死亡螺旋）、
  `Input.Encode`/`DecodeInput`（X/Y 各一字节 + 16 位按钮，越界夹紧）、`Arena`（确定性参考世界，
  定长数组、零 map、`Snapshot`/`Restore` 带版本号）、`Match`（`Update(dt)` 跑 tick，等对面时记 `Owed()`）、
  `Room`/`Client`（六位房间码、锁内分配座位、ready 屏障）、`relay`（房主星形转发，队列满丢帧不报错）。
- `pkg/lockstep` 新增 `Session.Confirmed(tick)`：哪一 tick 已经不可能再改。比较两个 peer 必须先问它，
  否则比的是预测。
- `internal/archtest` 声明 `pkg/netgame -> pkg/lockstep` 这条边（带理由、参与环检测）。
- `cmd/fox-arena`：两个进程、一个房间码就能对打的小游戏（WASD/方向键 + 空格；`-seconds N` 无窗口跑完并打印世界哈希）；
  `make arena` 起房主。

### Fixed
- 中继把 `ErrBacklog` 当致命错误：一个 guest 短暂慢于线路就会让整局断开。改为丢这一份，
  由输入帧自带的冗余在下一 tick 补回来（D-313）。
- `Room` 满员后没人 accept，第三个 peer 只能等到自己超时。改成监听器常驻、满员也回 `deny`（D-312）。
- `Room` 在 `WaitReady` 与 `Session` 之间没有同步，`-race` 直接报数据竞争。内部加锁，
  并写明"一个 goroutine 拥有房间"。

第二十六期：**脚本 VM**。`pkg/vm` 从零：源码 → 字节码（26 条指令的闭集）、逐帧燃料上限、
反汇编、逐指令 trace、带源码行的错误。17 个测试，含"无限循环只花一帧"与"短路不执行右侧"。

### Added
- `pkg/vm`（新包）：`Compile(src, hosts)` → `*Prog`；`New(prog, Options)` → `*Machine`；
  `Run()` 返回 `Yielded`/`Halted`/`OutOfFuel`/`Failed`；`Global`/`SetGlobal`/`Steps`/`PC`/`Depth`。
- 语言：`let`、赋值、`if`/`else if`/`else`、`while`、`yield`、`return`、宿主调用；表达式
  覆盖 `|| && == != < <= > >= + - * / %`、一元 `-`/`!`、括号、字符串拼接。
- 纪律：`Prog.Validate()` 在运行前查跳转越界、常量/全局越界、栈下溢、宿主 arity；
  `Disasm()` 反汇编带源码行；`Options.Trace` 逐指令钩子；`MaxStack=64`、`DefaultFuel=20000`。
- 17 个测试：算术与优先级、if/else-if、短路（数宿主调用次数）、while + yield 的帧数、
  宿主调用与返回值、全局量与游戏共享、运行时错误带行号、类型错误不静默、重复 `let` 报错、
  无限循环只花一帧、五个编译错误各带行号、arity 编译期检查、缺宿主在 New 报错、
  手搓坏程序被 Validate 拒、两次编译逐字节相同、trace 步数与机器一致、反汇编含源码行。

第二十五期：**阴影、法线贴图、后处理**。`pkg/gfx3d` 从"环境光 + 方向光 + 点光"补上一张
主光深度图（3×3 PCF）、切线空间法线贴图、以及整帧纯函数后处理（暗角/泛光/对比度/饱和度/抖动）。
顺带修掉两个真缺陷：深度图取样少翻一次 y（整片地板半亮半暗）、共边三角形之间的发丝缝。

### Added
- `pkg/gfx3d/shadow.go`：`ShadowsOn`、`ShadowMapSize`（256）、按场景包围盒自适应的光空间正交投影、
  slope-scaled bias、3×3 PCF；只有不透明非 billboard 物体投影。
- `pkg/gfx3d/post.go`：`Post{Vignette,Bloom,Threshold,Contrast,Saturation,Dither}`、4 倍降采样泛光、
  有序抖动；`World.Post` 每帧在合成后执行。
- `Material.NormalMap` / `Material.NormalStrength`：切线由 UV 导数逐顶点求并对法线正交化，
  TBN 扰动 + 无切线时的任意垂直兜底。
- 4 个测试：法线贴图改变受光（不硬编码手性）、阴影只落在遮挡物下方、暗角与泛光的像素级断言、后处理确定性。

### Fixed
- **深度图取样少了 y 翻转**：写图按屏幕坐标、读图按 NDC，每个点比的是镜像行上的深度，自比较变成掷硬币，
  整片地板一半亮一半暗（D-302）。
- **共边三角形之间的发丝缝**：两条边从相反方向算，浮点误差让正好压在边上的像素被两边同时踢出，
  墙上漏一道背景色。边测试留 1e-9 slack（D-303）。

第二十四期：**网络锁步**。`pkg/lockstep` 从零：命令型 lockstep、输入延迟 + 预测 + 回滚重演、
校验和交换报不同步、两种传输（进程内可注入延迟与丢包 / 真 socket）。九个测试，其中一个是
真 socket 双端跑 300 tick。

### Added
- `pkg/lockstep`（新包）：`Config{Players, Local, Delay, Horizon, CheckEvery, Window, Redundancy}`、
  `Session`（`Submit`/`Step`/`Tick`/`Stats`/`Desync`/`HashAt`/`Close`）、`Status`（`Stepped`/`Waiting`/`Finished`）、
  `Sim` 接口（`Step`/`Checksum`/`Snapshot`/`Restore`）。
- 传输：`Transport`（`Send`/`TryRecv`/`Close`）、`InProc`（`NewPair`/`WithDelay`/`WithDrop`/`Pending`）、
  `TCP`（`NewTCP`/`Listen`/`Dial`/`Addr`，帧 = 4 字节大端长度前缀 + JSON）。
- 帧：`Frame`/`Cmd`/`WriteFrame`/`ReadFrame`、`ProtocolVersion`、`MaxFrame`（64 KB）、
  `ErrFrameTooLarge`/`ErrBacklog`/`ErrClosed`/`ErrNoWindow`。
- 9 个测试：完美链路 300 tick 零预测零回滚且两端同世界；4 tick 延迟下必有预测必有回滚且历史一致；
  1/4 丢包下零不同步且一 tick 不落；故意漂移的一端被校验和抓到并报出 tick 与双方哈希；
  沉默超过 horizon 会 `Waiting`；非法配置全部被拒；帧往返与垃圾帧；真 socket 双端 300 tick。

### Fixed
- **真 socket 下两端互相卡死**：`TCP.TryRecv` 原用"读 deadline 设为 now"做非阻塞探测，而 Go 在
  deadline 已过期时连缓冲区里已有的字节也不返回，socket 永不排空，两边都阻塞在 `Write` 上（实测各 20 秒）。
  改成读、写各一个 goroutine + 队列，`Send` 永不阻塞（D-296）。
- **回滚把修正悄悄撤销**：重演时沿用第一次跑拍的 `snap[t]`，那是"前面可能猜错"的世界里的状态，
  下一次回滚从它恢复就把上一次修正抹掉了。重演时重拍每一 tick 的快照（D-297）。
- **正常的回滚被当成不同步**：校验和原来每秒发"刚跑完的那个 tick"，而它可能还带着猜测。
  改成只在 confirmed tick 上交换，确认乱序到达，所以宣布从前一个宣布点往后扫（D-295）。
- **同一 tick 被提交两次会让双方对"已确认"的 tick 取不同的值**：`Submit` 改成首写胜，
  重复调用只重发历史帧（D-298）。

### Changed
- 文档：`STATUS.md` 代码地图 62 → 63 包、649 → 657 测试、52.8k → 54.3k 行，新增"网络"一行；
  "做不到"里的网络同步改写为"只到会话层"（没有大厅/匹配/重连/NAT 穿透/联网 demo）。
- `docs/DECISIONS.md` 新增第二十八节 D-293…D-298。

第二十三期：**门禁修复与入口**。一次质量检测（`go vet` 干净、零 TODO、AST 体检）挖出两件事：
架构测试的绿是缓存给的谎（树里已有四条未声明依赖），以及文档里的旧数字（README 还写着 75 条验收、
7 张基线）。另加 `cmd/fox`：一个入口列出/启动/生成双击启动器。

### Added
- `cmd/fox` 的**选单窗口**：`fox`（无参数）或 `fox menu` 打开一个 `pkg/ui` 画的窗口，
  列出全部 demo，上下键/1-5/点击选择，Enter 进入；选中的 demo 以子进程启动（D-291）。
  模型（行、光标、命中测试）与像素分离，5 条测试不碰窗口。
- `fox launcher` 一并生成 `fox-menu.command`，index.html 的第一张卡就是它。
- `cmd/fox`：`list`（表驱动的 demo 清单）、`run <demo> [args…]`（参数直通 `main`）、
  `launcher [-out DIR]`（生成 `~/Desktop/fox-launcher/` 下的 `.command` 与 `index.html`）；5 个测试。
- `make arch`：`go test -count=1 ./internal/archtest`，并接进 `make check`。
- `internal/archtest`：`declaredEdges` 逐条声明兄弟依赖并写理由，没声明的边报错、声明了没人用的边也报错；
  新增 Tarjan 式环检测（报的是路径，不是集合）。

### Changed
- `TestSubsystemsDoNotImportEachOther` 从"一律禁止 + 一条白名单"改为"逐条声明 + 无环"：
  `headless→edit`、`headless→inspect`、`dialogue→script`、`trigger→script` 四条边有了名字和理由。
- `internal/doccheck` 的报错说清是哪一位数字错了（`[hundreds] says 1, tree has 5 (claim: "约 52.1k 行 Go")`）。

### Fixed
- 隐藏窗口不再可能是"默默发生的默认"：只有 `FOX_HIDDEN=1` 或 `FOX_CAPTURE` 才会隐藏，
  且发生时会往 stderr 写一行说明（D-292）。
- 选单的帮助行原来写 `↑↓`，像素字体没有这两个字形，画成两个空心方块；改成"上下键"。
- 架构测试被 Go 测试缓存长期缓存为绿：它用 `exec` 读外面的世界，缓存看不见答案变化。
  仓库搬家让缓存失效时才暴露——四期前就已经红了。
- README 的旧数字：`75 acceptance checks` → 155，`seven committed baselines` → 14，
  `make test` 的说明里"含架构测试"不再成立（现在是 `make arch`）。
- `docs/STATUS.md` 的行数（52.0k → 52.5k）与包/测试普查（62 包 / 644 测试）。
- **CI 的端到端往返从没真跑过**：前三次 push 都在 `tests`/`layering` 就断了，
  `fox new` 脚手架往返一执行就死在 `fbdev: failed to open /dev/fb0`（Linux runner 无显示）。
  工作流装 `xvfb`、无头步骤包 `xvfb-run -a`；`49800279693` 九步全绿，main 上第一次真绿灯。

第二十二期：**3D 可用化**。四项一次做完：z-buffer 替换画家算法、glTF 2.0 加载、点光源与三种混合、
后端选型结论（不换 Tetra3D，附实测）。资产走"代码即资产"（`make gltf` + 字节比对测试），
点光的呼吸跟随"房间是活的"开关。3 张 3D 基线按新管线重拍，其余 11 张逐像素不变。

### Added
- `pkg/gfx3d/raster.go`：**CPU 光栅器 + z-buffer**。`frame` 管 RGBA 预乘帧缓冲与 `float32` 深度；
  逐像素重心坐标 → 深度测试 → 透视正确属性插值 → 逐像素光照 → 三种混合；`occluded`/`wrote` 回传给统计。
- `pkg/gfx3d/texture.go`：`Texture{W,H,Pix}`（straight RGBA）、`TextureFromImage`/`LoadTexture`/`Set`/`Fill`、
  `at(u,v)` 重复寻址。`Material.Texture` 与 `AddBillboard` 从 `*ebiten.Image` 改为 `*Texture`（D-280）。
- `pkg/gfx3d/gltf.go`：`LoadGLTF`（`.gltf` 与 `.glb`）——JSON/BIN 分块、data URI 与外部 `.bin`/图片、
  accessor（float/ubyte/ushort/uint、`byteStride`）、节点层级 `TRS`/`matrix` 烘进顶点、`RotX(π)` 换到 +Y 向下、
  baseColor 线性→sRGB、`alphaMode`、`KHR_materials_unlit`、`DoubleSided`；`Asset.AddTo(world, prefix)`。
- `gfx3d.PointLight{Pos,Color,Radius,Intensity}` + `World.Lights`，`(1-d/r)²` 平滑衰减，背面无贡献。
- `gfx3d.Blend`（`BlendOpaque`/`BlendAlpha`/`BlendAdd`）；`Draw` 分两趟：不透明 → 混合由远及近。
- `internal/gltfmk`：把 `examples/diorama/assets/lantern.glb`（2 028 B，含 16×16 PNG 纹理）从代码生成，可复跑。
- 示例 `diorama`：glTF 灯笼立在左侧，灯体内一个点光源（带闪烁）；快照新增 `lights`/`gltf` 两个字段。
- 测试：深度缓冲、透视正确插值、点光射程与背面、加法/透明混合、glTF（`.gltf`/`.glb`/sRGB/alphaMode）、
  `BenchmarkDraw480x270`、`BenchmarkDraw960x540`（分辨率翻倍的代价），以及 `internal/gltfmk` 的
  "仓库里的 `.glb` 与生成器逐字节相同"。
- `make gltf`：重新生成 `examples/diorama/assets/lantern.glb`。

### Changed
- `Draw` 不再排序三角形、不再细分：删除 `Subdivided`，`Stats` 改为 `Objects/Tris/Culled/Clipped/Drawn/Pixels/Occluded/Batches`，
  `Drawn` 语义＝进入光栅器的三角形数。3D 一帧只上传一次（`Batches` 恒为 1），未覆盖像素保持全透明，所以能嵌进 UI 面板。
- `examples/diorama` 三张基线重拍（`diorama`/`diorama-ember`/`diorama-menu`）；其余 11 张与旧基线**逐像素一致**。

### Fixed
- 大三角形互穿闪烁（画家算法的固有限制）与 billboard 只能靠细分躲遮挡：现在逐像素判深度。
- 余烬发光改为加法混合（以前走不透明路径，辉光被裁成方块）。
- 灯笼的闪烁改为跟随 `embers` 开关：关掉活物，房间真的静止（否则"20 帧逐字节相同"这条无头断言不成立）。
- `go run ./internal/headlesscheck` 之前会跑陈旧的 `dist/fox-headless`，改完代码复跑仍是旧二进制；
  文档里记下这条陷阱（`make headless-check` 会先 `headless-build`）。

### 第二十一期：AI 操作器（同上一次提交）

第二十一期：**AI 操作器**（不做可视化编辑器）。F3 浮层接进平台关、内容文档按路径读写、活状态可读可写可撤销、
崩溃包两侧都写；另加两道文档门禁（工具表、命令表逐条对账）。说明见 `docs/OPERATOR.md`。

### Added
- `pkg/edit`：`Doc{ID,Doc,File,Root,Validate,Apply}` + `Set`，8 个动词（list/get/set/insert/delete/save/revert/json），
  路径语法 `a.b[2].c`；**值必须保持原类型**（`sameType`）、**错路径报错并列出同级字段**、
  **copy → Validate → 换树 → Apply，装不回去就回滚**；17 个测试。
- `pkg/headless`：`edit` 命令（27 条）+ `Editor` 可选接口；`inspect/get/set/call` 的回复补 `path` 回显。
- `pkg/trigger`：`Runner.Restore(fired)`——重建 runner 后保留"已触发"，加宽 zone 不会让风再吹一次。
- `pkg/crash`：`Entry`/`List(dir)`（目录不存在＝空列表，按时间倒序）。
- `cmd/fox-headless`：`OnFail` 里判 `crash.IsCrash` 就写崩溃包（report/stack/scene/frame + 最近 32 条请求）；
  新测试用假世界验证 bundle 内容与"取不到帧时 `hasFrame=false`"。
- `internal/mcpserver`：`fox_inspect`（活状态 tree/paths/get/set/call/undo）、`fox_edit`、`fox_crash`（45 → 48 工具，
  9 → 10 provider）。
- `examples/platformer`：`content/actors.json` + `edits.go`（zones / dialogue / actors 三个文档）、F3 四段
  （world/zones/actors/docs）、`-f3` 姿态旗标；`docs/img/f3-panel.png`。
- `internal/doccheck`：**工具表与命令表逐条对账**（docs/MCP.md 的 48 行、docs/HEADLESS.md 的 30 行，双向）。
- `internal/headlesscheck`：`checkEdit` 11 条、`checkInspect` 7 条（137 → 155）。

### Fixed
- platformer 的 `Inspect()` 每次调用都新建注册表，导致 `set` 之后 `undo` 永远"没得撤"（`undoDepth` 恒为 0）：
  注册表改为建一次（字段是闭包，跨关卡仍然是活的）。
- `inspect` 的 `get/set/call` 回复不带 `path`：与 `edit` 不一致，工具侧只能自己记住路径。
- **抓帧时会弹出可关闭的窗口**：`demohost.Run` 在 `FOX_CAPTURE` 下不隐藏窗口，于是 `make visreg` 每抓一张
  就在桌面上开一个窗；点一下关闭＝进程正常退出、没有 `frame.png`，看起来像基线坏了。现在抓帧一律
  `SetWindowVisible(false)`（`FOX_HIDDEN=1` 可让任意一次运行静默）。
- **抓帧半路挂死**：冻结时机原本是"第 N 帧"，但同一张 shot 还要求"时钟到 0.6s/1.0s"——冻结之后世界不动，
  这个时钟永远到不了（`topdown` 更是卡在打击停顿的 `TimeScale=0` 上）。现在冻结发生在**快门打开的那一帧**
  （帧数与 settle 同时满足），`Clock.TickFrozen` 推进 `Elapsed` 但**不理会 `TimeScale`**；带 `WithShutter`
  的抓帧永不冻结（它要的是活世界里的一个瞬间）。
- `internal/captureall`：每个抓帧给 `-timeout`（默认 3 分钟）并且**整组 SIGKILL**——`go run` 只是包装，
  只杀它会把游戏子进程留成屏幕上那个关不掉的窗口；顺带 2 个测试（退出码、超时被杀）。

## [v0.20.0-story] - 2026-12-16

第二十期：**会讲故事**。动画事件带参数、一个会混合的播放器、关卡脚本与触发器、分支对话，
四件事共用一条边界：地形是代码，内容是 JSON。验收见 `docs/ACCEPTANCE.md` 第 ㉕ 节。

### Added
- `pkg/anim`：`Event{Frame,Name,Arg,Track}`、`Clip.AtArg`、`State.Update` 返回 `[]Event`、
  `Set.Validate()`（一次报全部内容错误：越界帧/空名/同帧同名同参重复）。
- `pkg/anim/mixer.go`：`Mixer` + `Track`/`Band`/`Sample`，Play/Queue/Fade/Blend1D/Layer，
  fade 权重互补、出场轨道不发事件、同帧同名去重、30fps 与 60fps 事件序列逐条一致。
- `pkg/script`：`Env`（flag/var/text）、`Cond`/`Cmp`（flag、var、AND、NOT）、9 个动作
  （`set`/`unset`/`add`/`setvar` 由引擎执行，`say`/`spawn`/`goto`/`sfx`/`shake` 交 `Handler`）、
  `ApplyAll`、`Timeline`。
- `pkg/trigger`：矩形 `Zone`（`once`、`when`、`then`）、`Runner.Step(probe)` 边沿检测、
  按 id 排序求值、`Forget`（跨关卡）、JSON 装载（`DisallowUnknownFields` + 尾部检查）。
- `pkg/dialogue`：`Book`/`Script`/`Node`/`Choice` + `Runner`（打字机、条件选项、`{变量}` 替换、
  `Seen` 往返、`LoadBook`/`SaveBook`）。
- `pkg/ui.DialogueBox`：`dlg`/`dlg.portrait`/`dlg.speaker`/`dlg.text`/`dlg.next`/`dlg.choice.N`，
  向上生长，`SetPortrait` 缺图即隐藏（不画空框）。
- `pkg/headless`：`talk`/`advance`/`choose` 三条命令 + `Dialoguer` 接口 + `DialogueState`。
- `internal/mcpserver`：`fox_headless_talk`/`fox_headless_advance`/`fox_headless_choose`（42 → 45 工具）。
- `examples/platformer`：`content/dialogue.json`、`content/zones.json`、`story.go`
  （木牌/猫头鹰/钥匙/锁门/洞口 + 三个 zone）、`headless.go`（对话适配）、`-story` 姿态旗标、
  存档 v3（`Flags`/`Seen`）、`story_test.go`（6 条内容级测试）。
- 基线 `platformer-story.png`（第 14 张）。
- `internal/headlesscheck`：`checkStory` 24 条（115 → 137）：含"拿钥匙 → 开门 → 撞出口 → 下一关"的整条链路。

### Fixed
- `inspect` 作为会话第一条命令时 panic（世界未初始化就读活状态）：现在先步进一次。
- `choose` 在打字过程中原本"先补完再说"，导致同一个下标在两种时机下含义不同：选择现在就是选择。
- `ui` 的无头验收假设 platformer 没有 UI 层（P20 之后不再成立）：改用 `topdown` 作"没有控件"的样本。
- 对话框的"继续 ▸"在像素字体里是缺字（空心方块）：换成 `→`。
- v2 存档没有 `Flags`/`Seen`：迁移 2→3 建空值，补真实 v2 文件的测试。

### Changed
- `make check` 的文档数字（59 包 / 604 测试 / 45 工具 / 14 基线 / 47.8k 行）由 doccheck 对账。

## [v0.19.0-portable] - 2026-12-16

第十九期：**工程化，能给别人**。门禁能跑在 PR 上，许可证有了，新开一个 demo 是一条命令，
UI 的六个 switch 收成一张表，两个没人测的包补上测试并多两张基线。验收见 `docs/ACCEPTANCE.md` 第 ㉔ 节。

### Added
- `.github/workflows/ci.yml`：Linux 上 gofmt/vet/test/doccheck/democheck/build + **脚手架往返**
  （生成 → 构建 → 无头跑一帧 → 删除 → 断言树是干净的）。
- `.github/workflows/nightly.yml`：macOS 上 `visreg` + `headless-check` + `playtest` + `race`，
  失败也上传截图产物。
- `LICENSE`：MIT，2026 frank515。
- `cmd/fox-new`：`-name` 生成 `examples/<name>/main.go` + `game/game.go` 两个文件，并向
  `internal/demos` 的 `fox-new:begin` / `fox-new:imports` marker 插行；`-remove` 原路拆除，`-dry` 只看；
  落盘前 `go/format`。
- `pkg/ui/kind.go`：`kindBehavior{Pickable, Focusable, Press, Activate, Summary, Step}` + `kindTable`，
  取代拾取/悬停按下/激活/聚焦/摘要/步进六处 switch。
- `pkg/parallax`：分块循环抽成纯函数 `tiles(...)`，可无 GPU 测试。
- 两张新基线：`enchant-ember.png`、`diorama-ember.png`。

### Fixed
- **`internal/archtest` 在 HEAD 上就是红的**（`internal/demos→examples`、`pkg/ui→pkg/text`）：
  改为明列两条允许边并写理由，其余规则不变。
- `internal/demos` 的 marker 缩进（tab）与生成器匹配串不一致导致的行插不进。
- registry 模板用了错的包别名（`game` 是 diorama 的别名），现在写成 `{{.Name}}`。

### Changed
- `make check` 的文档数字（54 包 / 518 测试 / 13 基线 / 42.0k 行）由 doccheck 对账。

## [v0.18.0-senses] - 2026-12-16

第十八期：**能听见、看得见**。混音器知道谁更重要，动画知道"这一帧该响/该出东西"，
调试面板给出的是这一帧的真实数字且无头能读成文本，存档带上版本号并能把老文件背上来。
验收见 `docs/ACCEPTANCE.md` 第 ㉓ 节。

### Added
- `pkg/audio`：`Priority`（UI < Effect < Weapon）、`PlayWith`、16 voice 上限、严格更低优先级的抢占、
  `SetLimit`/`Limit`，`Stats` 增 `Limit`/`Stolen`/`Dropped`；被丢弃的请求不解码。
- `pkg/anim`：`Clip.Events`（`Event{Frame,Name}`）、`(*Clip).At(frame,name)`；`State.Update` 现在返回
  **本帧触发的事件名**（跨帧只在进入帧触发，循环回绕分段，`done` 后不再触发）。
- `pkg/save`：`Codec{Version, Migrations}`、`Migration`、`ErrNewer`、`RenameKey`、`EditKeys`；
  文件是 `{"version":N,"data":{…}}`，无 `version` 键的旧文件视为 0 版。
- `pkg/debug`：`Section` 注册表、`AddSection`/`Toggle`/`ToggleDetails`/`Dump`；F1 显隐、F3 展开。
- 无头协议第 23 条命令 `overlay`（读/拨浮层，回 `overlay[]` 与两个开关）与 `scene.json` 的 `debug[]`；
  `cmd/fox-headless -overlay`；MCP `fox_headless_overlay`，`fox_headless_start` 增 `overlay` 参数。

### Changed
- topdown：开火走 `PriorityWeapon`（`clipShot` 此前只注册素材、从未播放）；注册 `world`/`audio`/`assets`
  三个 F3 分区；`scene.json` 增 `debug[]`。
- platformer：run clip 在帧 1/3 挂 `step` 事件，落地生成尘雾（上限 24）；存档升级到 schema v2，
  真迁移 v0→v1（`clears`→`clearsTotal`）与 v1→v2（`best_x`→`best` 并把负数夹到 0）。
- `platformer.png` 基线重生成（尘雾是画面变化），其余 10 张逐字节未变。
- 文档：`HEADLESS.md` 增 `overlay` 命令与 `-overlay`；`MCP.md` 增工具与 `overlay` 参数；
  `STATUS.md` 数字按真值更新（500 测试、42 工具、41.2k 行、23 命令）。

### 复跑

```bash
export CGO_ENABLED=0
make check            # 53 包 / 500 测试 / 42 工具 / 11 基线
make headless-check   # 115 条
make visreg           # 11 张一致
make playtest         # the run still plays
```


## [v0.17.1-registry] - 2026-12-16

第十七期下半：**一张表 + 三道闸**。示例、截图、白名单、文档数字此前各有各的抄本；现在只有一处声明，
其余全部查表，且"表和现实不一致"会红。验收见 `docs/ACCEPTANCE.md` 第 ㉒ 节。

### Added
- `internal/demos`：`Demo{Name,Dir,Summary,Build}`（5 条，各带 headless 构建参数）与
  `Shot{Name,Dir,Frame,Args,Env}`（11 条，新增 `uilab-modal`、`diorama-menu`）+ `BaselinePath`。
- `internal/captureall`：并发跑整张截图表，`-only`/`-j`/`-keep-going`；写前先删旧 `frame.png`。
- `internal/visreg -table -dir`：一次进程比对全部基线，逐条 diff 图。
- `internal/doccheck`：包数/行数/测试函数/工具与 provider 数/基线数，按登记句式对账（`make doccheck`）。
- `internal/democheck`：目录、`main.go`、shot 唯一性、`FOX_*` 环境、基线存在且 480×270、孤儿基线（`make democheck`）。
- `internal/demohost/entry.go`：`DefineCapture`/`CaptureRequest`（`Asked`/`Deterministic`/`Devices`/`Module`）、
  `EnvString`/`EnvInt`/`EnvBool`、`Font`。
- `internal/demohost/schematest.Check`：五份 `schema_test.go` 的共用断言。
- 两张新基线：`uilab-modal.png`（确认对话框）、`diorama-menu.png`（3D 标题页）。

### Changed
- `cmd/fox-headless`：五路 `switch`、`startWindows`、字体常量全部删除，改调 `demos.Build`。
- `internal/mcpserver`：demo 白名单与 `game` 参数描述都由注册表生成。
- `Makefile`：`baseline`/`visreg` 从 30 行 shell 变成 4 行；`check` = `fmt-check vet test doccheck democheck`；
  `fmt` 保留为写入手。
- 五个示例 `main.go` 与 `crates/main.go` 改用 `demohost` 入口胶水；`crates` 的手写 `captureModule` 删除，
  `sandbox.Snapshot()` 改为类型化 `cratesScene`，`Scene` 报告真实 `{480,270,3}`。
- 文档数字修正（`doccheck` 抓出来的）：包 48→53、`internal` 8→13、行数 39.1k→39.9k、基线 3→11、
  `MCP.md` 工具数、`HEADLESS.md` 无头工具 19→22。

### 净减
`examples/**/*.go`：7912 → 7273 行（**−639**）。

### 复跑

```bash
export CGO_ENABLED=0
make check          # fmt-check + vet + test(53 包/472 函数) + doccheck + democheck
make visreg         # 11 张基线 129600 px 一致
make headless-check # 107 条
make playtest       # "the run still plays"
```

## [v0.17.0-dedup] - 2026-12-16

第十七期：**止血收束**。不加功能，只收掉两处会让 AI 与人都栽跟头的重复与空洞：示例层抄了五遍的胶水，
以及一份没有 schema 的 `scene.json`。验收见 `docs/ACCEPTANCE.md` 第 ㉑ 节。

### Added
- `internal/demohost`：一套示例胶水。`Host` 实现 `headless.World`（Step 先喂输入再画），`UIHost` 只在游戏有
  控件时提供 `UINodes`/`UIClick`/`UIHover`/`UIDrag`/`UIScroll`；`Capture` 一份替代五份抓帧钩子
  （`WithSettle` 等时钟、`WithShutter` 等"那一刻"、4× 帧号后放弃）；`Nodes()` 树 dump、`Keys()` 快照键清单。
- `pkg/headless`：`Unwrapper` + `As[T]` 能力链——适配器不必重声明每个可选接口；`Interactive`/`Dragger`/
  `Scroller`/`Typer`/`Hierarchical`/`FrameNumber`/`TotalSteps` 一律走链。
- `pkg/headless.SceneFile`（`scene.json` 的类型）：`{game, frame, screen{w,h,scale}, ui?, …快照字段平铺}`，
  `MarshalJSON` 负责合并，保留键 `game/frame/screen/ui` 优先。
- `Session.WindowScale`：宿主把窗口倍率告诉协议，`scene.json` 里的 `screen.scale` 不再是猜的。
- 五个示例各有 `SnapshotKeys` + `schema_test.go`（`TestSnapshotSchema`）。
- `internal/headlesscheck`：`ui` 拒绝、能力链、`scene.json` 信封 5 条断言；总数 102 → **107**。

### Changed
- 五个示例的 `world.go` 只实现 `Advance`/`Buffer`/`Snapshot`/`SetAction`/`Actions`/`Reset`（UI 示例加
  `Scene`/`TakeInput`/`Push`）；`platformer`/`topdown` 新增 `scene.go`（快照结构 + 构造器），`uilab`/`enchant`/
  `diorama` 用 `SnapshotDoc` 结构体取代裸 map。
- `cmd/fox-headless`：五个 case 都缩成 `demohost.New(w)`；会话带 `WindowScale: 3`。
- `scene.json` 的 `screen` 统一为小写 `{w,h,scale}`（此前示例之间本就不一致）。

### Removed
- 五份 `examples/*/game/capture.go`（`uilab` 与 `enchant` 的两份仅差 1 行注释）。
- 三个 UI 示例里各自复制的 `UINodes`/`UIClick`/`UIHover`/`UIDrag`/`UIScroll`/`snapshotMap`。


## [v0.16.0-ui2] - 2026-12-16

第十六期：**让 UI 到"可用"水平**。三件被对话/背包场景卡住的事——文本换行与富文本、列表虚拟化、布局器——
都在原有包上加，没有新包；外加一个输入框和一个无头 `type` 命令。验收见 `docs/ACCEPTANCE.md` 第 ⑳ 节。

### Added
- `pkg/text`（换行）：`(*Font).Wrap(s, width)` 走 **UAX #14**（`go-text/typesetting` 的 `segmenter`）+
  **中文禁则**（`。，」` 不起行、`（「` 不收行；用"推出前一个字"实现，保证不超宽）、`MeasureBlock`/
  `BlockHeight`、runewidth 全局缓存（键 `{fontID, rune}`）。
- `pkg/text`（富文本）：`Span{Text,Color}`、`Styled`、`Plain`、`DrawSpans(dst, spans, x, y, width, align, maxLines)`
  （超行补 `…`）、`MeasureSpans`、`SpanLines`、行布局缓存。
- `pkg/text`（字面链与缺字）：`Chain(fonts...)`（`text/v2.NewMultiFace`，保留首字面尺寸）、
  `(*Font).WithFallback`、`Has(r)`、`Missing(s) []rune`、`ErrNoFace`。缺字**照画 `.notdef`**，不静默替换。
- `pkg/ui`（变高列表）：`Rows`（一次测量 + 高度前缀和 + 二分命中 + `Visible`）、`Node.Rows` 让 `List` 变高并按
  **像素**滚动，`Node.ItemSpans` 每行多色。
- `pkg/ui`（虚拟网格）：`Kind=Grid` + `Cols/CellW/CellH/Count/DrawCell/PressCell`，只画可见行、命中靠算术。
- `pkg/ui`（输入框）：`Kind=Field` + `MaxLen`/`Hint`，`Input.Typed`/`Backspace`，`Scene.editFocused`；
  `Changed` 每帧最多一次。
- `pkg/ui`（布局）：`Anchor{H,V,DX,DY}` + 九宫预置、`Place`、`Theme.Inset`、`Flow`/`VBox`/`HBox`
  + `Next`/`NextSized`/`Rest`/`Cursor`。
- 无头协议第 22 个命令 **`type`**（`Request.Text`，字符串而非键名）+ 可选接口 `headless.Typer`；
  MCP 工具 `fox_headless_type`。
- `cmd/fox-headless`：`-tab`/`-modal`，让 UI 页的第 4 页与弹窗可以直接开局。
- `examples/uilab` 第 4 个页签「聊天」：变高日志（多色发送者、长消息换行、故意混三个缺字）、输入框 + 发送
  （Enter 亦发）、200 行联系人、216 格背包；整页由 `VBox`/`Rest`/`Theme.Inset` 推出。
- `internal/headlesscheck`：`checkChat()` 12 条 + `host.band()`（区域像素哈希），总数 91 → **102**。
- `Makefile`：`shot-ui` 增加聊天页；`baseline`/`visreg` 纳入 `uilab-chat`。
- 基线 `docs/img/baselines/uilab-chat.png`（第 9 张）。

### Fixed
- `examples/uilab` **从来没有实现 `UIDrag`/`UIScroll`**：对 UI 页的任何拖动、滚轮都会被无头拒绝
  （`enchant` 有、`uilab` 没有）。补齐，并用"滚完可见带像素必须变化"的断言堵住回归。
- `go.mod`：`go mod tidy` 清掉 v0.14 之后就不再 import 的 `ebitenui`、`frustra/bbcode`、`golang.org/x/exp`；
  `go-text/typesetting`、`box2d-go` 由 indirect 升为 direct。

### Changed
- 文档：`DECISIONS` 第十九节（D-212…D-223）、`SUBSYSTEMS` 第十一节、`STATUS`（版本/能力/数字/缺口/候选 G）、
  `ACCEPTANCE` 第 ⑳ 节、`HEADLESS.md`（`type` 与 `-tab`）。

## [v0.15.0-3d] - 2026-12-16

第十五期：**简单 3D**。一个软件光栅器（`pkg/gfx3d`）+ 一个能把任意绘制挂进布局树的节点（`ui.Custom`），
加上一个 480×270 的 3D 陈列室示例。验收见 `docs/ACCEPTANCE.md` 第 ⑲ 节。

### Added
- `pkg/gfx3d`：`Vec3`/`Vec4`/`Mat4`（行主序 `[16]float64`）、`Perspective`/`LookAt`/`Ortho`/`TRS`/
  `RotX`/`RotY`/`RotZ`/`Mul`、`Camera{Pos,Target,Up,FOV,Near,Far}` + `View`/`Proj(aspect)`/`ViewProj` +
  `Orbit(target,yaw,pitch,dist)`、`Mesh{Positions,Normals,UVs,Indices}` + `FaceNormal`/`Bounds`/`Clone`/
  `Baked`/`Append`。
- 基本体 `Box`/`Cube`/`Plane`/`Quad`/**`Taper`**（棱台，朝 -Y 生长）；`World{Objects,Light,Ambient}` +
  `Object{Name,Mesh,Mat,Pos,Rot,Scale,Spin,Billboard,Hidden}` + `Add`/`Get`/`Remove`/`AddBillboard`/`Tick`。
- 软件光栅：背面剔除、近平面 Sutherland-Hodgman 裁剪、**屏幕空间自适应细分**（>36 px 的带纹理三角形切四块，
  最多 4 层）、平面着色、**画家排序**、按纹理合批（`maxBatchVerts=6000`）、`FilterNearest` +
  非白纹理 `AddressRepeat`。`World.Draw(dst, rect, cam) Stats`——**矩形即视口**，满屏与 UI 小格子共用一条路径。
- `LoadOBJ`/`ReadOBJ`：v/vt/vn/f、扇形三角化、负索引、行内 `#` 注释、`vt` 的 v 翻转。
- `pkg/ui`：`Kind` 增 `Custom`，`Node.OnDraw func(*ebiten.Image, image.Rectangle)`，`Scene.Draw` 在裁剪区内调它。
- 第五个示例 `examples/diorama`：狐狸陈列室（480×270）。地面 + 基座 + 棱台拼的坐姿狐狸 + OBJ 木箱 +
  3 个 billboard 余烬；灯光/展品两块面板、顶栏两个 3D 图标、110×94 转台预览；轨道相机（拖空白处旋转、
  滚轮缩放）、Esc 回标题、Enter 进展厅、黑场过场；`-menu`/`-exhibit`/`-theme`/`-no-embers` 落到指定状态。
- `cmd/fox-headless`：`-game diorama`；`internal/mcpserver` 白名单同步。
- `internal/headlesscheck`：`checkDiorama()` 15 条 + `parity:diorama`，总数 75 → **91**。
- `Makefile`：`run-diorama`、`shot-diorama`；`baseline`/`visreg` 纳入 diorama。
- 基线 `docs/img/baselines/diorama.png`（第 8 张）。

### Fixed
- **投影丢 UV**：`project()` 返回的顶点不带 `u/v`，导致所有带贴图的三角形只采样一个纹素（地面无网格、
  木箱纯色、余烬 billboard 完全消失）。新增 `projected{u,v}` 与 `TestProjectCarriesUV`。
- **`TRS` 旋转轴错位**：原实现把 rot 的 (x,y,z) 当成 (yaw,pitch,roll) 用，`V3(0,π,0)` 实际绕 X 转半圈，
  模型上下颠倒。改为字面 XYZ，新增 `TestTRSRotatesAboutTheAxisItNames`。
- 演示层：拖控件时同时转相机（`hit == nil` 在手势完成时才算数，改用 `Hovered()` 判定）。

## [v0.14.0-ui] - 2026-12-16

第十四期：**浮动窗口、控件与包装分离、一套 UI API**。上期留下的三件事（合并两套 API、滚动物理 + 列表、
主题 token 化）全部做完，并在此基础上做出一个真实的复杂界面：附魔台。验收见 `docs/ACCEPTANCE.md` 第 ⑱ 节。

### Added
- `pkg/ui` 重写为一套 API：`Scene` + 树形 `Node`。`Node.Rect` 改为**相对父节点**，`Scene.layout()`
  每帧算绝对矩形；`Children`/`Parent`/`Clip`；新增 `Abs`/`Walk`/`WalkDepth`/`Find`。
  `ui.UI`/`Config`/`EbitenUI`/`DebugRect` 与 ebitenui 依赖全部删除，`Menu` 重建在 `Node` 上
  （`NewMenu(scene, title, rows)`）。
- 新控件：`Window`（可拖标题栏、置顶、关闭盒、体裁剪）、`List`（滚轮 + 拖动 + 惯性 + 滚条）、
  `Slot`（悬停/点击/拖出/放下/交换）、`Progress`、`Separator`、`Sprite`。
- 拖放：`Node.Get`/`Node.Drop` 回调，`Scene.Dragging()`，3 像素阈值，拖影由 chrome 画。
- 控件与包装分离：`pkg/ui/control.go` 是控件，`pkg/ui/chrome.go` 是包装（`Chrome` 接口：`Window`/
  `Panel`/`Scrim`/`Tooltip`/`Toast`/`Ghost`，默认 `PixelChrome{}`，`Scene.Chrome` 可替换）。
- 主题 token 化：`Theme{Name, Text, TextDim, Accent, Panel, PanelRaised, PanelHover, PanelBorder, RowAlt,
  WindowBar, WindowBarIdle, Slot, SlotBorder, SlotHover, Scrim, Shadow, Tooltip, RowHeight, TitleHeight,
  SlotSize, Pad, Spacing}`；预设 `ThemeDark/ThemeLight/ThemeEmber`、`Themes`、`ThemeByIndex`、`Normalize`、
  `WithAccent`。`Palette`/`DefaultPalette` 删除，`NewScene(w,h,theme,face,line)`。
- `Node.Focusable/Summary/Nudge`、`Input` 增 `Wheel`，`Scene.SetModal(*Node)` 改为**子树**语义。
- 第四个示例 `examples/enchant`：480×270 附魔台。两个输入槽、三行带价格的附魔、等级进度、状态行、
  「附魔/换一个/清空」；背包窗口 12 行滚动列表 + 描述 + 「放进附魔槽」；设置窗口主题选项 + 开关 + 关闭；
  底部 5 格快捷栏；槽位之间拖放按**交换**处理；`-bag`/`-set`/`-theme` 让截图落到指定状态。
- `pkg/headless`：命令 19 → **21**（`drag`/`scroll`），`Request` 增 `x2`/`y2`/`dy`；`UINode` 增
  `parent`/`depth`/`scroll`；可选接口 `Dragger`/`Scroller`。
- MCP：`fox_headless_drag`、`fox_headless_scroll`（38 → 40 个工具）；`fox_headless_start` 支持
  `game=enchant` 与 `bag`/`set`/`theme` 参数。
- `internal/headlesscheck`：`windows:` 13 条（子树父子、浮动窗口挡住下层、滚轮只动视图不动选择、
  大滚动不越界、快捷栏拖到槽位、点附魔扣费、拖动窗口体不移动窗口、设置窗口换肤、关窗带走子节点、
  空格是 miss）+ `parity:enchant`。62 → **75** 条。
- `make shot-enchant`（四张：table/bag/settings/light）；`make baseline`/`visreg` 增 3 张 enchant 基线。

### Changed
- 按钮在**抬起**触发，滑块按下即抓；滚轮严格夹在 `[0, maxScroll]`，越界拖动有回弹。
- 键盘：列表里 ↑↓ 走行（`Nudge` + `scrollTo`），其他控件 ↑↓ 移焦点；←→ 调值。
- 菜单 / 对话框把整个面板子树设为 modal（不再用"从第几个开始"的下标）。

### Fixed
- 对话框按钮原本与面板**平级**，不在 modal 子树里，于是键盘焦点丢失、按钮点不动——`examples/uilab`
  改为 `AddTo(panel, ...)`，验收里那条"弹窗把焦点放在取消上"从此是真的。
- 附魔台首版排版：背包窗口压住附魔行、`放进附魔槽` 与描述文字重叠、选项文字被裁、快捷栏画在窗口之上。
  窗口绘制顺序改为 HUD → 窗口，几何全部重排。


## [v0.13.0-ui] - 2026-12-16

第十三期：**UI 控件层**。菜单第一次能被名字列出来、被坐标点到、被脚本驱动——而且窗口版与无头版用的是
同一份点选逻辑。验收见 `docs/ACCEPTANCE.md` 第 ⑰ 节。

### Added
- `pkg/ui/node.go`：自持输入的控件层。`Scene`（`NewScene`/`Add`/`Nodes`/`Size`/`SetModal`/`Modal`/`Say`/
  `Hovered`/`Focused`/`Pick`/`Hover`/`Click`/`FocusOn`/`Activate`/`Update`/`Draw`/`HintOf`），控件
  `panel`/`label`/`button`/`toggle`/`slider`/`options`，`Node`（名字、矩形、文字、状态、`Press`/`Changed`）。
  只消费 `ui.Input`，从不读 Ebiten 设备。
- `pkg/ui/node_test.go`：21 个测试——拾取跳过面板/文字、模态拦住下层、按下与抬起语义、滑块映射与夹紧、
  `Changed` 只在真变化时触发、键盘循环与 `FocusOn`、空场景安全。
- `pkg/headless`：可选接口 `Interactive`（`UINodes`/`UIClick`/`UIHover`）+ `UINode`（`order`/`name`/`kind`/
  `rect`/`text`/`value`/`focused`/`hovered`/`enabled`/`focusable`）；`Reply` 新增 `ui`/`hit`/`hitValue`/`focused`；
  命令 `ui`/`click`/`hover`（后两者各步进一帧）；`runScript` 接受 `click`/`hover`。
- `examples/uilab`：第三个示例（480×270 设置页）。三个页签、三个滑块、三个开关、三个选项行、弹窗确认、
  toast、提示行；`-tab`/`-modal` 让截图直接落到指定页面。窗口版读真实鼠标键盘，无头版由协议喂同一个
  `ui.Input`。
- MCP：`fox_headless_ui`、`fox_headless_click`、`fox_headless_hover`（35 → 38 个工具）；`fox_headless_start`
  支持 `game=uilab`。
- `internal/headlesscheck`：13 条 UI 验收（列表、焦点、**控件不重叠**、点页签、选项行、点空、悬停、弹窗打开、
  模态拦截、取消、取消后原页仍在、无控件世界报错）+ `parity:uilab`（窗口帧与无头帧逐字节相同）。48 → 62 条。
- `make shot-ui`（四张证据图）、`make visreg` 加入 `uilab` 基线。

### Changed
- 开关的方向键改为**定向**（右=开、左=关）；滑块与开关都只在值真的变化时回调 `Changed`。
- 滑块的点击映射与绘制共用 `sliderTrack()`：点哪就是哪，而不是"矩形百分比"。
- 弹窗背后加 scrim，并默认把焦点放在"取消"上（破坏性操作的默认值不是"确认"）。
- 字体子集外的字（`琥珀`、`↑↓`）换成子集内的写法：缺字会画成空心方块，这属于内容问题，不是渲染问题。


## [v0.12.0-lifecycle] - 2026-12-16

第十二期：**启动链路与整个生命周期的审计**。11 条问题、修 10 条、1 条澄清。
完整清单、证据与复跑命令见 `docs/AUDIT.md`；验收见 `docs/ACCEPTANCE.md` 第 ⑯ 节。

### Added
- `pkg/engine`：可选接口 `Closer`（`Close() error`，逆 Init 顺序执行一次）；`(*Engine).Close() error`（幂等、
  `errors.Join` 汇总、关完 `bus.Reset()`）；`(*Engine).Err() error`（粘性失败原因）。
- `engine.Config`：`CrashOnPanic`（零值 = 把 panic 收成错误）、`NoQuitKey`（把 Escape 让给游戏）。
- `pkg/core`：`Bus.Reset()`。
- `pkg/audio`：可选 `Closer`（voice 级）+ `(*System).Close() error`；所有丢弃点都会关 voice。
- `pkg/pak`：`MaxEntryBytes`（256 MiB）、`MaxTotalBytes`（1 GiB），先按声明拒、再按 `io.LimitReader` 兜底、
  读完二次校验真实长度。
- `docs/AUDIT.md`：审计报告（问题表 + 修法 + 刻意不修 + 复跑命令）。
- 测试：`pkg/engine/lifecycle_test.go`（10 个）、`pkg/audio/close_test.go`（5 个）、
  `examples/topdown/game/lifecycle_test.go`（2 个）、`pkg/pak` 的体积上限 1 个。
- `internal/headlesscheck`：44 → **48** 条（`reset` 连做 20 次后与全新世界同帧；`quit` 后退出码必须是 0）。

### Changed
- `(*Engine).prepare()`：Init 错误**粘性**（不再每帧重试）；已 Init 的模块**跳过**（晚加模块不再让全员重跑）；
  Init 之前就记账，失败的模块也能被 Close 触达。
- `(*Engine).Step()` 改成具名返回值，非 `CrashOnPanic` 时 `defer recover` 成粘性错误；`Render()` 同样。
- `(*Engine).Run()`：`ebiten.Termination` → `nil`，随后 `Close()`。
- `examples/topdown`：`game.Close()`（watcher + 音频）、`World.Close()`（引擎 + game + 素材源）、`Reset()` 先关。
- `examples/platformer`：`World.Close()`、`Reset()` 先关、`main` 里 `defer w.Close()`。

### Fixed
- 正常退出打印 "Termination" 且**退出码 1**（每次 Esc 都像崩溃）。
- 音频 voice 从不 Close：射手每分钟约 600 个 player 连同解码缓冲泄漏。
- fsnotify watcher 从不 Close：每次 reset 漏 2 个 goroutine（实测 5 次 reset 4 → 14）。
- 模块 panic 炸进程 → 收成 `Err()`，并保证 `Close` 仍执行。
- `.pak` 无体积上限 → zip 炸弹能在报错前吃光内存。


## [v0.11.0-layered] - 2026-12-16

第十一期：把无头模式从"能看一张图"推到"能解释这一帧、能点中它、能一边打一边拍、能量化改没改"。
逐项验收见 `docs/ACCEPTANCE.md` 第 ⑮ 节，协议细节见 `docs/HEADLESS.md`。

### Added
- `pkg/render`：`screen.go`（`screenRectOfTexture` / `screenRectOfWorld`）；`SpriteInfo` 增 `screen`；
  `Draw` 在 blit 前用**同一份** `op.GeoM` 记录画布 AABB，剔除分支用相机矩阵近似。旋转精灵取外接矩形。
- `pkg/headless`：`hierarchy.go`（`Node`/`Layer`/`CameraInfo`/`Hierarchy`、`GroupLayers`、可选接口 `Hierarchical`、
  `Node.Point`、`DefaultPickLimit`）、`clip.go`（`Clip`+`Validate`+`MaxClipScale`、最近邻 `crop`、`Diff`）。
- `pkg/headless` 新命令 4 个：`hierarchy`（相机 + 分层 + 绘制顺序）、`pick`（点 → 名字，最上面先）、
  `shot`（跑脚本再抓帧，可裁剪放大）、`diff`（与 PNG 比，可写出标红图）。
- `internal/mcpserver`：`fox_headless_hierarchy` / `fox_headless_pick` / `fox_headless_shot` / `fox_headless_diff`。
  工具总数 31 → **35**。
- `internal/headlesscheck`：25 → **44** 条（层级 6、拾取 4、回放截图 5、差分 6）。
- 单测：`pkg/headless` 新增 11 个（`Point`、`GroupLayers`、层级/拾取/脚本/裁剪/最近邻放大）。

### Changed
- `hierarchy` 的层卷起来放在 `Session` 里算（`GroupLayers`），世界只交节点：世界算错层也不会和节点表对不上。
- `fox_headless_sprites` 的输出同时打印 `world` 与 `screen`。

### Fixed
- `Request` 的 `X, Y float64` 共享一个 json tag 导致 `x`/`y` 被整体丢弃（`pick` 永远拿到 0,0）。**Go 的字段组
  共享 tag**，拆成两个独立字段。
- `ebiten.Image.ReadPixels` 在 v2 没有返回值，原写法编译不过。

### Repo
- 模块路径 `github.com/frank515/fox-engine` → **`github.com/frank-515/fox-engine`**（GitHub 上 `frank515`
  是另一个账号，旧路径会让 `go get` 打到别人的命名空间）。63 个文件 127 处全量替换。
- 仓库建好并推送：`https://github.com/frank-515/fox-engine`（private），含全部历史与 tag。

## [v0.10.0-headless] - 2026-12-16

第十期：给引擎装一个**可以脚本化、可以逐字节验收**的无头模式（headless mode），并让 AI 通过 MCP 完整驱动它。
逐项验收见 `docs/ACCEPTANCE.md` 第 ⑭ 节，协议细节见 `docs/HEADLESS.md`。

### Added
- `pkg/engine`：手动步进 API。`Prepare() error`（幂等）、`Step(dt float64) (int, error)`（`dt<=0` 视为一个固定步；
  `Deterministic` 时喂常量步长；返回本帧 fixed 步数）、`Render() *ebiten.Image`（清屏 → 所有 Drawer → 返回逻辑画布）、
  `Buffer()`。`gameLoop` 改为这三步的薄适配，窗口与脚本共用同一套循环。5 个单测。
- `pkg/headless`：无头协议。`World` 接口（`Name/Step/Snapshot/Sprites/Frame/SetAction/Actions/Reset`）+
  可选 `Sized`；12 个命令 `hello ping step input press hold state sprites frame actions reset quit`；
  `Session`（`step` 上限 20 万、panic 转错误、坏行不致死不吞 `quit`）；`Client`（按 `id` 对齐回复）+ `Raw`；
  `writeFrame`（`.png` 结尾写文件，其余写 `frame.png` + `scene.json`）。18 个单测。
- `cmd/fox-headless`：隐形窗口宿主。`ebiten.SetWindowVisible(false)` + 关 vsync，
  `Update` 里**排空**全部待执行命令（`step 600` 只花几十毫秒），stdin EOF 或 `quit` 终止。
  flags：`-game platformer|topdown`、`-auto`、`-tps`、`-visible`、`-quiet`、`-assets`、`-hud`。
- `pkg/input.Scripted`：脚本化输入源（`Set/Clear/Down/KeyPressed/ButtonPressed/Axis`，零值可用），
  行为与真实键盘一致（含 `JustPressed`/`JustReleased`）。3 个单测。
- `internal/headlesscheck`：无头验收程序（25 条）。确定性（跨进程帧哈希相同）、reset 回放、点按/长按输入、
  绘制列表、帧文件语义、坏行不致死不吞 `quit`，以及与窗口版抓帧的**逐字节对比**。
- `internal/mcpserver`：`headless` provider，12 个 `fox_headless_*` 工具（单例会话、按需重建二进制、
  stderr 尾巴、120 s 超时、`quit`→`Kill`）。工具总数 31，provider 9 个。
- `Makefile`：`headless-build` / `headless` / `headless-check` / `headless-check-fast`。
- `examples/{platformer,topdown}/game/`：两个 demo 从 `package main` 拆成可 import 的 `game` 子包，
  `main.go` 只剩 flag + `NewWorld` + `Run`。`WorldOptions` 把 `Deterministic`/`TrackSprites`/`HotReload`/
  `NoAudio`/`HUD` 做成显式开关，窗口抓帧与无头宿主共用同一套模块。

### Changed
- `examples/*` 的文件位置变了（`game.go` → `game/game.go` 等），`./examples/...` 的构建路径不变。
- `pkg/core.Clock.NextStep` 加 `stepEpsilon = 1e-9`：`1/60` 在二进制里不精确，原判据会让 70 帧只跑出 59 个
  固定步（`step 200` 实际只推进 199 步），"帧号 → 状态"不可复现。

### Fixed
- 无头"只步进不渲染"导致的残影：模块在 `Update` 里 `Push` 精灵、`Renderer` 在 `Draw` 里 `Reset` 队列，
  于是"步进了但不画"会把 200 帧精灵全堆在队列里（`renderer.queued=4000`）。`World.Step` 现在每帧都 `Render()`。
- `press` 对轮询式输入不可见：`SetAction(true)` 紧跟 `false` 都发生在两次采样之间。改为"排队 + 下一帧按下、
  该帧结束松开"，并用测试钉住"第一帧 down、之后 up"。
- HUD 零值兜底覆盖显式 `FOX_HUD=0`，导致俯视示例 38% 像素差。零值现在是"不画面板"。

## [v0.9.0-systems] - 2026-12-16

第六到第九期：把 `docs/STATUS.md` 点名的 12 项缺口一次做完，并在你上手玩之后，
修掉横版示例的"地面闪"和"物体穿模"。逐项验收见 `docs/ACCEPTANCE.md`。

### Added
- `pkg/anim`：帧动画。`Clip{Name,Frames,FPS,Loop}`、`Set`（`Play` 幂等 / `Replay` / `Update` / `Index` / `Frame` /
  `Done` / `SetSpeed`）。不 import ebiten，9 个单测。
- `pkg/scene`：关卡切换编排。`Transition{OutTime,InTime}` + `Phase` + `Loader`（只要 `LoadScene`/`ReleaseScene`）+
  `Go`/`Update`/`Alpha`/`OnSwap`/`OnError`/`SetCurrent`。淡出 → 释放旧场景 → 加载新场景 → 淡入，7 个单测。
- `pkg/save`：存档。`Write`/`WriteBytes`（临时文件 + `Sync` + `Chmod 0644` + `Rename`）、`Load`（`ErrNotExist`
  与"损坏"分开）、`Exists`/`Remove`/`Dir`/`Path`。8 个单测。
- `pkg/parallax`：多层视差。`Layer{Image,Factor,Y,Scale,RepeatX,RepeatY,Alpha,Tint,ParallaxY}`、`System`、纯函数
  `Offset`/`wrap`、`Draw`。平铺时每块 tile 复制 options（复用会让 `GeoM` 累加）。6 个单测。
- `pkg/playtest`：机器人报告（扁平 JSON）+ `Minimums` + `Check` → `[]Violation`。7 个单测。
- `pkg/physics/rigid.go`：刚体契约（`ShapeKind`/`Shape`/`RigidDef`/`Rigid`/`RigidWorld`/`RigidContact`，
  `Kind` 新增 `Hit`）。不含任何后端。
- `pkg/physics/box2d`：Box2D v3（`oliverbestmann/box2d-go v0.1.1`，**纯 Go、无需 cgo**）适配器。
  `Config{Gravity,SubSteps,DisableSleep,MaxSpeed}`、`World.Add/Step/Bodies/Count/Stats/Close`、
  `Body.Position/Angle/Velocity/ApplyImpulse/Mass/Awake/Data`；`debug.go` 把求解器线框画进任意 `Wire` 接口。
  12 个单测 + 2 个基准（300 箱 0.574 ms/步，+1000 子弹 2.714 ms/步）。
- `pkg/physics`：`Body.OneWay` / `DropThrough` / `Slope` / `SurfaceAt(x)` / `SlopeRise()` / `StepUp`。
  竖直求解支持负斜率（右上角为高锚点）；水平方向斜坡永不阻挡；台阶辅助三条件（有支撑、不超高、目标为空）。
- `pkg/physics.Space.Move`：按 `maxSubStep = 4` 切片 + 无阻挡时精确赋值；`resolveAxis` 返回是否被推开。
  `tunnel_test.go` 4 个测试（1000 单位/秒落 8px 平台、20 单位/步撞 4px 墙、无阻挡位移逐位相等、短位移原样应用）。
- `pkg/camera`：`Projection`（Ortho/Iso）+ `Rotation` + `IsoRatio`（默认 0.5 = 2:1）；`matrix()` 统一构造，
  `ViewRect` 用反变换取 AABB，`ScreenToWorld` 真矩阵求逆，`Billboards()`/`WorldMatrix(p)` 实现 `core.Projector`。
  `pkg/render` 在 `Projector && Billboards()` 时叠加精灵世界矩阵。17 个单测（`iso_test.go`）。
- `pkg/render`：`Renderer.Snap`（默认开）+ `snapTranslation`——只对纯平移相机把平移量取整到像素，
  旋转/缩放/等距一律跳过。`snap_test.go` 4 组测试。
- `pkg/engine.Config.Deterministic`：时钟喂常量 `FixedStep` 而不是真实 dt。视觉回归与抓帧对比的前提。
- `internal/visreg`：逐像素回归 CLI（`-want/-got/-out/-json/-tolerance/-max-diff/-quiet`，差异涂洋红，退出码 0/1/2）。
  8 个单测；3 张基线在 `docs/img/baselines/`。
- `internal/playtest`：报告判定 CLI（默认阈值 min-frames 280 / distance 300 / shots 20 / broken 1 / damage 5 /
  entities 100 / fps 20）。
- `examples/platformer`：第二个示例（横版，全程序化美术、零素材文件）。跑跳 + 土狼时间 + 跳跃缓冲、单向平台、
  斜坡、两关切换（hills ⇄ cave）+ 存档、三层视差、`terrain` 层用 `vector.Path` 填梯形斜坡并画 2 单位草线、
  `slopeCheck()` 载入时校验坡高。
- `examples/crates`：Box2D 验证台（不是第三个示例游戏）。4 静态体 + 20 箱 + 2 球，`FOX_WIRE=1` 打开线框，
  `FOX_CAPTURE` 抓帧写 `frame.png` + `scene.json`（含 solver/contacts/islands/energy）。
- `examples/topdown/bot.go`：自走机器人（`FOX_PLAYTEST=<dir>`，8 方向 × 45 帧 + 每 9 帧开火，跑完写
  `playtest.json` 并退出）。
- `tools/subset-font.py` + `make font`：字符集 = ASCII + GB2312 一级汉字 + 标点 + `--extra` + `--scan <dir>`
  （扫仓库真实用字）。字体 7 316 996 B → **741 120 B / 3 919 字**。
- `Makefile`：`race`（切 cgo + 指 Xcode SDK + 只给 box2d-go 关 checkptr）、`font`、`shot-platformer`、
  `run-platformer`、`shot-crates`、`run-crates`、`playtest`、`baseline`、`visreg`、`bench`；变量 `PYTHON`/`SDK`/
  `BOX2D`/`PLATFORMER`/`CRATES`/`DET`。
- `docs/ACCEPTANCE.md`：12 项 + 闪/穿模修复的验收书（做了什么 / 证据 / 复跑命令）。

### Changed
- `pkg/physics.Kind` 增加第四个值 `Hit`（刚体的撞击事件，带 `Speed` 与撞击点）；`String()` 输出 `"hit"`。
- `go.mod`：新增直接依赖 `oliverbestmann/box2d-go v0.1.1`（纯 Go，不破坏 `CGO_ENABLED=0`）。依赖总数 8 → 9。
- 字体全量文件移出素材目录（`tools/font-src/`，已 `.gitignore`）；`examples/topdown/assets` 7.8 MB → 840 KB，
  `dist/game.pak` 1.9 MB → **324 KB**。
- `examples/platformer` 关卡数据重写：所有斜坡满足 `|slope| × W <= H`（原来的 `0.5 × 100 > 30`、`0.6 × 90 > 40`
  会把坡面跑到地面块下面，就是"陷进地里"）；斜坡顶接平台时平台比坡顶低 2 单位，避免前缘撞侧壁。
- 平地与斜坡现在共用同一条 2 单位草线（`groundCap`），屏幕上的可走边和碰撞面同源。

### Fixed
- 横版示例"固定不动的地方会闪（地面闪）"：相机平滑跟随产生小数平移，方块边缘落在半像素上，砖缝一开一合。
  `Renderer.Snap` 在采样前把纯平移取整；视差瓦片同样取整。实测相邻两帧地面边界位移**全部是整数 2 px**。
- "物体会穿模"三个原因分别修掉：高速穿透（子步进 + 精确落点）、斜坡数据越界（`SlopeRise` + 载入校验）、
  美术与碰撞不一致（楔形按 `SurfaceAt` 的角点绘制）。
- 斜坡顶接平台处的约 3 px 隐形墙：`Body.StepUp`（示例给狐狸 6 单位）。
- `-race` 可用：根因是 CLT 的老 `ld` 读不了 Xcode SDK 的 `.tbd`（`tapi error`）+ box2d-go 的 unsafe 指针算术
  触发 checkptr。`make race` 用 `-isysroot $SDK` 与 `-gcflags=github.com/oliverbestmann/box2d-go=-d=checkptr=0` 解决，
  35 个包全 ok。

## [v0.8.0-ecosystem] - 2026-12-16

第五期半：依赖盘点那一轮。用户的要求是「重复检查、完善一下，看还需要引入什么第三方依赖，
并且选择较好的那一批引入进去，把它们的集成系统做好。像很多别的引擎都有的，我们不能少」。

### Added
- `docs/DEPENDENCIES.md`：依赖账本。8 个直接依赖逐行写「做什么 / 在哪用 / 谁决定的」，
  另有 8 个评估过但没引的候选（含 box2d-go、LDtk、pflag、zerolog、toml、gonum）逐行写理由。
- `pkg/audio/decode.go`：按**魔数**而不是扩展名分派格式。
  `Format`（wav/ogg/mp3/unknown）、`Sniff`、`Decode`、`DecodeAs`、`DecodeOGG`（`jfreymuth/oggvorbis`）、
  `DecodeMP3`（`hajimehoshi/go-mp3`）、`(*System).LoadClip`（嗅探+解码+注册一步）；解码上限 600 秒。7 组单测。
- `pkg/assets/watch.go`：`fsnotify` 监听。`(*Loader).Watch()` 返回 `*Watcher`，
  `Changes() <-chan []Change`、`Close()`；递归注册目录、60ms 去抖、只重载已加载项、
  manifest 变化时全量。`ErrNoWatch` 表示源不可监听（`.pak`）。3 个单测，实测写入→重载 61ms。
- `pkg/ui`：`ebitenui` 包装。`New(Config)` 建根容器 + 从游戏字体长出来的主题（换掉全部字体槽）；
  `Root()` / `EbitenUI()` / `Update` / `Draw(screen, opacity)`（含半透明遮罩）/ `DebugRect`；
  `NewMenu(title, items)` 给居中面板 + 键盘高亮（`Move` / `Confirm` / `Show` / `Hide` / `Toggle` / `Selected`）。
  4 个纯逻辑单测（高亮回绕、越界钳制、空菜单）。
- `pkg/tilemap`：`go-tiled` 包装。`LoadTMX(bytes)` / `LoadFS(fs, name)` → 纯数据 `Map` / `Set` / `Layer` / `Object`；
  `Renderer` 按 `View{X,Y,W,H,Zoom}` 剔除绘制，支持翻转位、图层偏移与不透明度、`Drawn`/`Culled` 计数。
  10 个单测（几何、图集切分与越界、翻转位、对象属性、剔除范围、坏输入）。
- `pkg/text`：`(*Font).Face()` 暴露 `text/v2` 面，供 UI 与 Ebiten 原生排版共用同一份字体。
- `examples/topdown/menu.go`：F3 暂停菜单（继续 / 静音 / 退出），优先级 800（压住 HUD、被调试面板压住）；
  打开时 `game.paused` 冻结玩法与物理，`ui.Update` 照常跑。`FOX_MENU=1` 直接开着菜单启动，供抓帧。
- `make shot-menu` 与 MCP 任务 `shot-menu`；`docs/img/phase55-menu.png` 作为 UI 层证据。
- `docs/adr/0006-ecosystem.md`：这一轮六个缺口的取舍与被拒方案。

### Changed
- 示例 BGM 从 `audio/bgm.wav`（705KB）换成 `audio/bgm.ogg`（35KB），`make pak` 随之从 7.7MB 降到约 2MB；
  `manifest.json` 的 `audio` 列表与 `game.go` 的 `assetBGM` 同步。
- 示例热重载默认改用 `Watcher`（`assets: watching … with fsnotify`），`-hot poll` / `FOX_HOT=poll` 保留轮询退路；
  HUD 的资源行显示当前模式（`重载 0 watch`）。
- 示例音频后端 `audio_ebiten.go` 接受单声道与立体声（`widenToStereo`），`ebitenVoice` 存原始字节。
- `scene.json` 的 `world` 段再增一个字段 `ui`（`"closed"` 或 `"open 0/3"`），`internal/mcpserver` 的镜像结构同步；
  字段只增不改名。
- 示例 `viewW/viewH` 从 `main()` 的局部常量提到包级，供菜单与抓帧共用。
- `go.mod`：新增 `ebitenui/ebitenui`、`lafriks/go-tiled`、`hajimehoshi/go-mp3`、`jfreymuth/oggvorbis`、
  `fsnotify/fsnotify` 五个直接依赖；`oliverbestmann/box2d-go` 经 `go mod tidy` 移出（未 import）。

### Fixed
- `pkg/ui` 的菜单在首帧前调 `Button.Text()` 会拿到 nil 并 panic（控件文本在首次 `Validate` 才建）；
  `refresh()` 改为跳过空文本，按钮的初始颜色本来就是对的。
- `pkg/tilemap` 的 `Set.Tile` 原本只校验下界，传入超出图集范围的高 id 会返回一个图外的矩形；补上上界校验。
- `pkg/tilemap` 的 `Map.Set` 原本假定图集按 `firstgid` 升序排列（从尾部扫）；改为取「不超过 id 的最大 firstgid」。
- `pkg/tilemap` 的 `LayerRange` 在视图完全位于地图左上方时返回负的右/下边界，循环边界被翻反；补 clamp。

## [v0.7.0-gameplay] - 2026-12-16

第五期：把"打中东西"做成一件事，并且让它走引擎而不是走游戏代码。

### Added
- `pkg/prefab`：实体模板 = 代码构造器 + JSON 覆盖。JSON 只能改**已声明**的键，未知模板/未知键
  直接报错；`Override` 全量校验后一次性写入，`Get` 返回副本。10 个单测。
- `pkg/attr`：具名属性集 + 变化订阅。缺失读 0、同值不触发、emit 前复制订阅表（回调内可增删订阅）。
  血量归零不再由伤害代码判断，而是订阅者收到 `Change{Name:"hp",New:0}` 后发事件。9 个单测。
- `pkg/particles`：确定性粒子池（同 seed 同序列），`Emitter` 的每个区间是闭区间，`drag` 用
  `Exp(-k*dt)` 保证帧率无关，池满丢最旧（默认 2048）。11 个单测。
- `pkg/feedback`：`Hitstop`（取较长余量、`Update(realDt)` 返回 0/1）、`Flash`（1→0 线性、可重触发）、
  `Numbers`（飘字上升+淡出、上限丢最旧）。9 个单测。
- `pkg/audio`：WAV 解码（16-bit PCM、1–2 声道、8k–192kHz、容忍外来 chunk）、`Backend`/`Voice`
  接口、混音器（按名播放、BGM 交叉淡变、静音、音量、统计）。`audio.New(nil)` 合法：静音但满功能。
  18 个单测。
- `pkg/assets` 新增两类资源：`audio` 与 `data`，`Audio(path)` / `Data(path)` 取字节；场景卸载与
  加载回滚一并覆盖音频（`releaseLocked`）。
- `examples/topdown`：箱子有血量（prefab 覆盖为 2）、伤害走 `attr`、死亡走 `Died` 事件；
  命中火花 7 发 / 击碎碎片 22 发、伤害飘字、受击闪白、顿帧 0.05s / 0.09s、震屏、四段音效 + BGM。
- 占位音频 `assets/audio/{shot,hit,break,bgm}.wav`（自生成，44100Hz 单声道，无版权问题）；
  `assets/prefabs.json` 覆盖箱/狐狸/子弹的数值。
- `examples/topdown/audio_ebiten.go`：Ebiten + oto 音频后端（延迟建 player、循环用
  `NewInfiniteLoop`），**`CGO_ENABLED=0` 可编译**。
- `FOX_NO_AUDIO=1`（静音启动）、`FOX_HUD=0`（关 HUD 面板，只留飘字）、`FOX_CAPTURE_ON=impact`
  （等到"有顿帧 + 有火花 + 有飘字"的那一帧再抓）。
- `make shot-fx` 与 MCP 任务 `shot-fx`：抓一帧"正在挨打"的画面给 AI 看。
- `docs/GAMEPLAY.md`（玩法层总览 + 一次命中的完整数据流 + 实测数字）、
  `docs/adr/0005-gameplay-feedback.md`（七个决定与被拒方案）。

### Changed
- `scene.json` 的 `world` 段再增量五个字段：`particles`、`numbers`、`hitstopMs`、`deaths`、
  `damage`，另加 `audio`（一行摘要，如 `music bgm 45% sfx 2 live`）。`fox_scene` 多打印
  `feel` 与 `audio` 两行。字段只增不改名。
- 示例 HUD 增加两行：`粒子 / 飘字 / 击倒` 与 `音频 开 音乐 bgm 35% 顿帧 顿`，并在世界坐标画伤害飘字。
- 示例计数器改名对齐语义：`hits` → `wallHits`、`shots` → `broken`，另加 `damageDealt`。
  （`scene.json` 里的 `hits` / `destroyed` 字段名不变，含义不变。）
- `go.mod` 新增传递依赖 `ebitengine/oto/v3`、`jfreymuth/pulse`（来自 `ebiten/v2/audio`）。

### Fixed
- 淡变速率必须按**距离**算（`rateFor(from,to,seconds)`）：原实现用固定每秒增量，
  从 0 淡到 0.5 会在半个时长内走完；两个单测当场抓到。
- `LoadScene` 中途失败会留下已加载的资产（实测残留 `images/fox.png`），改为记录并回滚。
- `ReleaseScene` 完全漏算 `sc.Audio`，是真泄漏，补上。

## [v0.6.1-assets] - 2026-12-16

P4 走查补丁：把「验收」里说不清的地方补成可复现的证据，并修掉自己埋的一个坑。

### Fixed
- `shot-pak` 任务会挂：它只跑 `go run ./examples/topdown -pak ...`，没有 `FOX_CAPTURE`，
  于是开个窗口等人关，最后被 120 秒超时杀掉。改为 `make shot-pak`，带抓帧环境变量，70 帧后退出。
- pak 模式下热重载仍开着，每 0.25 秒空 `Stat` 四次。现在 `-pak`/`FOX_PAK` 会关掉热重载，
  启动日志写明 `hot reload off (packed build)`。

### Added
- 示例的三个参数接受同名环境变量作为默认值（`FOX_ASSETS` / `FOX_PAK` / `FOX_NO_HOT`），
  命令行优先。原因很实在：MCP 抓帧只能传环境，不能传命令行。
- `internal/pakgen/parity_test.go`：`TestPackedAssetsMatchTheSource`——清单里每个文件，
  pak 字节必须等于磁盘字节，PNG 还要比解码后的 RGBA 缓冲区。0.25s 跑完。
- `make shot-pak`、`make run-prod` 进 README 的快速开始。

### Changed
- 撤回上一版"目录模式与 pak 模式抓帧逐像素相同"的说法：两次独立运行差 6ms，相机平滑用
  墙钟，整屏错开 0.13 像素、12394 个像素不同——素材没变。证据改为三层：世界状态逐字段相同、
  素材字节相同（校验和 + 测试）、素材像素相同（解码后比对）。见 `docs/ASSETS.md` 第七节。

## [v0.6.0-assets] - 2026-12-16

第四期：素材从「画在代码里」变成「文件 + 清单 + 容器」，并且改完文件不用重启。

### Added
- `pkg/assets`：清单解析（严格校验：版本、空场景、绝对路径、`../`、反斜杠、未知字段、字体尺寸）、
  `Source` 抽象（目录 / pak 两种实现）、`Backend` 抽象（Ebiten 在示例侧）、场景级加载与引用计数
  卸载、mtime 轮询热重载 + `ReloadAll` 强制重载、`Version` 计数供字体重建。20 个单测，无需窗口。
- `pkg/pak`：`.pak` 容器 = zip + `manifest.json` + `checksums.json`（逐文件 SHA-256）。
  写入按扩展名选压缩方式（已压缩格式 store），读取时全量校验并在缺文件/多文件/哈希不符时拒绝。
  6 个单测，含篡改检测与路径逃逸。
- `internal/atlasgen`：货架打包器（确定性、2px 内边距、帧不重叠），输出 `atlas.png` + 与
  `assets.Atlas` 同构的 `atlas.json`。5 个单测。
- `internal/pakgen`：把素材目录打进 `.pak`，打印体积比（示例：7.0MB → 1.7MB）。
- `docs/ASSETS.md`：清单/图集/容器/加载器/热重载的完整说明与本期实测数字。
- `docs/adr/0004-asset-pipeline.md`：为什么清单只有一层、为什么容器是 zip、为什么原地换像素、
  为什么轮询而不是 fsnotify。
- `make atlas` / `make pak` / `make assets` / `make run-prod`；`mcp/tasks.json` 增加 `atlas`、
  `pak`、`shot-pak` 三个可声明任务——AI 桥不用改一行 Go 就能驱动素材管线。
- `scene.json` 的 `world` 段再增量两个字段：`assets`、`reloads`；`fox_scene` 多打一行
  `assets N loaded, R hot reload(s)`。

### Changed
- 示例的贴图、图集、字体全部改从 `examples/topdown/assets/manifest.json` 加载；
  `examples/topdown/assets.go`（`go:embed` 字体）删除，程序不再自带素材。
- 示例新增 `-assets` / `-pak` / `-no-hot` 三个参数；`-pak dist/game.pak` 走打包产物。
- 精灵组件带上 `Src image.Rectangle`，于是箱/苔藓/子弹都从同一张图集里取帧——一次绘制调用
  能合批的东西，不再因为拆成三张图而散开。
- HUD 增加一行「资源 N 个 xxKB 重载 R 文件名」，改文件时不看日志也能确认热重载活着。

### Fixed
- 素材加载一度让 `pkg/assets` 直接 import `pkg/text`，被 archtest 的兄弟子系统规则拦下。
  改成只交出 TTF 字节 + 设计尺寸，光栅化留给 `pkg/text` 的调用方——规则拦住的是一次真实的
  分层错误，不是形式主义。

## [v0.5.0-physics] - 2026-12-16

第三期：引擎有了实体、有了一致的输入、有了能挡人的物理。示例改成由这三者驱动，验收靠
`scene.json` 里的数字而不是靠肉眼。

### Added
- `pkg/ecs`：donburi 的薄包装。延迟销毁（`Destroy` 记账 / `Flush` 帧末移除）、约定的
  `Position`/`Velocity`/`Name` 组件、`Pos/SetPos/Vel/NameOf` 助手。5 个单测。
- `pkg/input`：动作映射。一个动作可绑多个键，可绑手柄按钮；`Source` 接口可注入，所以 6 个
  单测不用开窗口；`Vector()` 摇杆优先、Y 已翻转、死区 0.2；`Device()` 随最后一次输入在
  键盘/手柄之间自动切换。
- `pkg/physics`：六层（Solid/Player/Enemy/Bullet/Pickup/Debris）+ 独立 `Sensor` 通道的
  AABB 空间。`Move` 轴分离滑动，`Step` 积分速度并报告 `Enter/Stay/Exit`，均匀网格宽筛，
  双 map 交换收集接触。`Body.Data any` 让游戏挂自己的实体指针。13 个单测，含 1300 体性能用例。
- `docs/SUBSYSTEMS.md`：三个子系统的用法、层表、判定规则、性能数字。
- `docs/adr/0003-ecs-and-physics.md`：为什么 ECS 只包一层、为什么物理先自写、box2d 怎么接。
- 示例新增射击：空格/手柄 A 键发射，子弹是 `Sensor`（只报告不挡路），命中即销毁箱子并抛
  `HitCrate`；撞墙走 `HitWall` 震屏。
- `FOX_AUTO=walk|run`：无头演示驱动。`walk` 只走（用来证明撞墙停住），`run` 边走边打
  （用来证明接触销毁）。抓帧不再需要有人按键。
- `scene.json` 的 `world` 段增量字段：`entities`、`bodies`、`bullets`、`contacts`、
  `destroyed`。只加不改，旧客户端照常能解。
- `Space.Each`：调试线框和工具遍历身体用，玩法应该读接触列表。

### Changed
- `examples/topdown` 从「手写 struct 管箱子」改成实体：箱子/苔藓/狐狸/子弹都是 ECS 实体，
  位置以物理为准，`FixedUpdate` 末尾 `Flush`。
- 示例的移动改成 `input.Vector`，键位从 `main.go` 里的绑定读，不再是 `ebiten.IsKeyPressed`
  散落在 gameplay 里。
- 抓帧前把两张展示箱挪开出生点一个身位：实体压在实体里会被第一步解算弹出去，看起来像 bug。

### Fixed
- **接触需要余量**：滑动解算把身体停在「刚好贴着」墙的位置，严格重叠判定永远看不到这堵墙，
  `Enter` 一次都不来。加 `contactEpsilon = 0.05px` 后，贴上算 `Enter`、贴着算 `Stay`。
  单测 `TestTouchingWallReportsEnterOnce` 钉住。
- **接触收集的性能**：首版 23.4ms/step（对全场 `order` 全扫描）。改成按位移扩张后的矩形从网格
  取邻居（5.1ms），再改成双 map 交换 + 复用缓冲，1.16ms/step。
- `pkg/ecs` 里 `Position` 的注释写着「锚点是精灵底部中心」，而渲染器和物理都用左上角。改成
  「锚点语义由游戏定义，示例用左上角」。

## [v0.4.0-toolkit] - 2026-12-16

The bridge grows from ten tools to nineteen and gains an extension story, so the
tool set can follow the project instead of being frozen in the server.

### Added
- `Provider` interface in `internal/mcpserver`: tools now arrive in named
  bundles (status, repo, edit, build, git, docs, demo, tasks). Adding a feature
  means implementing two methods and listing the provider in `providers()`;
  `registerTool` rejects duplicate names and nil schemas/handlers at startup.
- `mcp/tasks.json` + `fox_tasks` / `fox_task`: declared project commands, re-read
  on every call, with an argv allowlist (go, gofmt, make, git, golangci-lint,
  staticcheck), 0-300 s timeouts and validated extra arguments. This is how the
  set extends without a shell and without recompiling.
- `fox_apply`: up to 32 search-and-replace edits in one call, fully validated
  before the first write, so a rejected batch changes nothing.
- `fox_symbol`: declarations from `go/parser` — real signatures without bodies,
  types, consts, vars; a method also matches its receiver's type.
- `fox_todo`: TODO / FIXME / XXX / HACK markers with counts and locations.
- `fox_deps`: direct versus indirect requirements from `go.mod`, plus the size of
  the module graph.
- `fox_stat`: kind, size, mode, mtime and entry count for one path.
- `fox_zoom`: crop a canvas rectangle and magnify it 1-8x, returning just that
  crop — the manual 6x check from phase 2 as a tool.
- `fox_pixels`: dominant colours with their share, plus exact colours at named
  points, so a tint or a flash can be asserted without a human looking.
- `fox_status` now prints tools grouped by provider and the declared task names.
- Tests for every new tool, including apply's transactionality, symbol's
  receiver matching, the task manifest's validation and `parsePoints`.

### Changed
- `internal/mcpserver/tools.go` replaced by `providers.go`; handlers moved into
  `tools_edit.go`, `tools_ast.go`, `tools_deps.go` and `tools_tasks.go`.
- `fox_deps` deliberately does not shell out to `go mod why`: it downloads
  modules, turning a one-second question into a network call.

## [v0.3.0-mcp] - 2026-12-16

Phase 2.5 — the AI bridge. No engine feature is added here; instead the engine
becomes something an AI assistant can develop against: read, edit, build, test,
inspect git, and look at a real rendered frame.

### Added
- `cmd/fox-mcp` + `internal/mcpserver`: a hand-written Model Context Protocol
  server (JSON-RPC 2.0 over newline-delimited stdio) with ten tools —
  `fox_status`, `fox_tree`, `fox_read`, `fox_write`, `fox_grep`, `fox_go`,
  `fox_git`, `fox_frame`, `fox_scene`, `fox_docs`. See `docs/MCP.md`.
- `fox_frame` returns the framebuffer as an `image/png` content block, so a model
  can see the game instead of guessing. `fox_scene` returns the same frame as
  text: camera, renderer counters, timings and the resolved draw order.
- `pkg/render`: `Sprite.Name` (debug label), `Renderer.TrackLastFrame` and
  `Renderer.Snapshot()` returning `[]SpriteInfo` — plain data, JSON-serialisable,
  off by default so a normal run allocates nothing extra.
- `examples/topdown/capture.go` (`dev.capture`, priority 1200): `FOX_CAPTURE=<dir>`
  plus `FOX_CAPTURE_FRAME=<n>` writes `frame.png` and `scene.json`, then exits.
  Waits for one second of game clock before writing so the FPS figure is real.
- `Makefile`: `mcp`, `shot`, `race` targets; `export CGO_ENABLED ?= 0`.
- `docs/MCP.md`, `.mcp.json` project config, and tests for the protocol layer,
  path confinement, every read-only tool and the capture summary.

### Changed
- `engine.Config`: `Resizable` / `Vsync` became `DisableResize` / `DisableVsync`,
  so the zero value means "on". The old pair defaulted to off while the comments
  claimed on, which left vsync disabled and spun the loop at six figures of FPS.
- `FrameStats.Record` ignores deltas below 1 ms: Ebiten calls `Update` several
  times within microseconds at startup, and folding those in poisoned the
  smoothed estimate for hundreds of frames.
- `examples/topdown/game.go` names its sprites (`fox`, `crate`, `moss`) so scene
  dumps are readable.
- `examples/topdown/shot.go` replaced by `capture.go`: one code path, two
  artefacts, and a JSON contract instead of a bare PNG.

### Notes
- No new dependencies. The MCP protocol was written by hand rather than pulling
  an SDK; the reasoning is in `docs/MCP.md`.
- On this machine `CGO_ENABLED=0` is required: the Command Line Tools linker
  rejects the macOS 27.2 SDK's `libresolv.tbd` (`tapi error: malformed file`).
  Ebiten does not need cgo on macOS, so the Makefile exports it.
- `internal/mcpserver` duplicates `sceneDump` as `sceneFile` on purpose: the
  layering test forbids importing `examples/`. The JSON keys are the contract.

## [v0.2.0-render] - 2026-12-16

Phase 2 — drawing correctly. 200+ sprites with per-frame depth sorting, a camera
that follows and shakes, Chinese text, and a wireframe debug layer.

### Added
- `pkg/core`: `Vec2` and `Rect` as the single vocabulary for world geometry, plus
  the `Transform` interface (world→canvas matrix + visible rect) so renderers can
  consume a camera without importing `pkg/camera`.
- `pkg/render`: immediate-mode sprite queue sorted by `(Layer, SortY, push
  order)`, stable so equal keys never flicker; view-rectangle culling with 4px
  padding; per-frame `Queued` / `Drawn` / `Culled` counters. See ADR-0002.
- `pkg/render`: `Sprite` with sub-rectangle source, pivot (`Origin`), non-uniform
  scale, rotation around the pivot, flipping, tint, layer and depth key; exact
  world AABB for culling and wireframes (rotation-aware).
- `pkg/camera`: orthographic camera with zoom, level-bounds clamping that centres
  instead of fighting when the view is larger than the level, half-life smooth
  follow (frame-rate independent), decaying sinusoidal shake, `ScreenToWorld` /
  `WorldToScreen`.
- `pkg/text`: TrueType/OpenType loading (file, `fs.FS`, reader, bytes) on top of
  Ebiten's `text/v2` shaper, so glyphs are rasterised and cached by the engine —
  Chinese, Japanese and Korean work as soon as the font covers them. Measure,
  aligned draw, per-line spacing.
- `pkg/debugdraw`: world-space wireframe layer (rect, line, cross) stroked after
  sprites, toggle with `F2`.
- `examples/topdown`: 900×400 level, 200 crates plus ground decals on layer -1,
  a procedurally drawn fox, camera follow + bounds + shake on wall hits, Chinese
  HUD sized to its text, `F1` overlay, `F2` wireframes.
- `examples/topdown/shot.go`: `FOX_SHOT=out.png` renders one finished frame to a
  PNG and exits, so the visual acceptance criteria can be checked without a human.
- Bundled Fusion Pixel 12px proportional (zh_hans) with its OFL licence in
  `examples/topdown/assets/fonts/`; embedded into the demo binary via `go:embed`.
- Tests: camera geometry/bounds/smoothing/shake, sprite bounds (origin, scale,
  flip, rotation), queue ordering and stability, scene-level depth ordering, font
  loading and cmap coverage of the Chinese glyphs the demo uses.

### Changed
- The ECS (donburi) moved from phase 2 to phase 3: the renderer needed a draw
  queue, not an entity store, and physics is where entities first earn their
  keep. ADR-0002 records the reasoning.
- Batching is delegated to Ebiten: sprites sorted by layer and depth still share
  a texture, so consecutive draws merge. Hand-written batching belongs with the
  atlas tool in phase 4.

### Notes
- `golang.org/x/image` became a direct dependency, used only by the font coverage
  test (Ebitengine already required it transitively).
- The demo binary grows to ~21 MB because the 7 MB font is embedded; phase 4
  moves it into the packed asset pipeline.

## [v0.1.0-skeleton] - 2026-12-16

First runnable skeleton. The point of this phase is to prove the loop and the
module contract, not to draw a game.

### Added
- `pkg/engine`: facade, module registry with per-phase priorities, three-phase
  main loop (`Update` / `FixedUpdate` / `Render`), lazy initialisation.
- `pkg/engine`: fixed-size logical canvas with integer scaling, centring and
  letterboxing (`FitCanvas`), plus `ToLogical` for future mouse picking.
- `pkg/engine`: per-frame statistics (FPS, phase timings, fixed-step count,
  120-frame FPS history).
- `pkg/core`: `Clock` with fixed step accumulator, time scale (pause, hitstop,
  slow motion), clamped frame delta and a step-count ceiling.
- `pkg/core`: typed publish/subscribe event bus, delivering once per frame after
  all updates, with cascades deferred to the next frame.
- `pkg/debug`: overlay with frame timings, alpha, scale; toggle with `F1`.
- `examples/topdown`: drive a square with WASD/arrows on the fixed clock, drawn
  with alpha interpolation; publishes an event on canvas edges to exercise the bus.
- `internal/archtest`: import-graph tests enforcing the layering rules.
- `.golangci.yml` (depguard mirror of the arch tests), `Makefile`, `.gitignore`.
- `docs/adr/0001-three-phase-loop.md`.

### Notes
- No CGO: Ebitengine v2.10.7 builds a plain binary on macOS arm64.
- Chinese text rendering is not wired yet; the overlay uses Ebiten's built-in
  ASCII bitmap font on purpose so phase 1 needs zero external assets.
