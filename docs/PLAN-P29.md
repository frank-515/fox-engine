# P29 需求线：把「假闭环」接上，把「招牌能力」补上

这一期不小：六条线，约 17 个工作日。写在这里的目的不是排一份好看的甘特图，而是**先把每一条的验收口径钉死**，否则做到一半会发现「看起来做了，其实没接上」——P28 的音量条就是这么留下来的。

三条铁律，先写在前面：

1. **不做打包、不做遥测、不做成就/云存档、不做编辑器**。这些是发行层，没有稳定内容管线之前做它们是给空壳刷漆。
2. **不换渲染后端**。Ebiten 本身就是 GPU 后端（Metal/D3D/OpenGL），换掉它等于重写整个 demo 层。见 R5 的「能拿到什么、拿不到什么」。
3. **每条线都必须能在无头宿主里被断言**。做不到断言的条目，宁可这一期不做——它会在下一期变成新的假闭环。

---

## 0. 依赖图与排期

```
R1 假闭环（3d）──┬─→ R2 本地化（2d）
                 ├─→ R3 音频总线（2d）
                 └─→ R4 动画状态机（3d）

R5 着色器 + 多 pass（4d）──→ R6 2D 光照（3d）
```

R1 是其它三条的地基（设置真的被消费、Esc 不再直接退、暂停菜单只有一份）。R5 必须在 R6 前面：2D 光照本质上就是一次「光图 × 场景」的着色器合成，没有 R5 的离屏目标和 shader 管线，R6 只能写成 CPU 像素循环。

| 线 | 内容 | 估时 | 能独立验收吗 |
| --- | --- | --- | --- |
| R1 | 假闭环收口 | 3 天 | 是 |
| R2 | 本地化（成熟包） | 2 天 | 是 |
| R3 | 音频总线 / 流式 / ducking | 2 天 | 是 |
| R4 | 动画状态机 + 混合树 | 3 天 | 是 |
| R5 | 着色器 + GPU 多 pass 链 | 4 天 | 是 |
| R6 | 2D 光照 | 3 天 | 是 |

---

## R1 假闭环收口（3 天）— 已完成（`0e7dee7`，验收见 ACCEPTANCE ㉞）

**目标**：玩家能摸到的东西，都必须真的连着线。

**现状（实证）**：

- `pkg/settings/settings.go:67` 有 `MasterVolume`、`:68` 有 `Muted`，但全仓除了设置页和测试没有任何代码读它们；`examples/topdown/game/game.go:798-799` 硬写 `SetSfxVolume(0.7)` / `SetMusicVolume(0.45)`。
- 设置页有两套：`internal/demohost/settings_page.go`（真设置）与 `examples/uilab/game/world.go` 自己的 demo 级设置。
- Esc 三种行为：`examples/uilab`、`diorama`、`enchant` 设了 `NoQuitKey: true`；`platformer`、`topdown` 没设，`pkg/engine/engine.go:296` 直接 `ebiten.Termination`。暂停菜单只有 `examples/topdown/game/menu.go` 一份。
- 存档只有 platformer 在用，无槽位、无自动存档、无存读档界面。
- 键位：`pkg/input` 有 `Bind`/`BindButtons`，但没有重映射 UI，绑定也不进设置文件。

| # | 条目 | 验收（可复跑） |
| --- | --- | --- |
| R1-1 | **设置真的驱动音频**：`demohost` 把 `MasterVolume`/`Muted` 推给 `audio.System`（`SetMaster` 需新增），音量用平方曲线 | 单测：`settings{MasterVolume:0.3, Muted:true}` 应用到假后端后 `au.Master()≈0.3`、`au.Muted()==true`；`grep -rn "SetSfxVolume(0.7)" examples` 为空 |
| R1-2 | **一套设置页**：删掉 `examples/uilab` 的 `resetSettings` 与它那套控件，改调 `demohost.NewPage` | `grep -rn "resetSettings" examples` 为空；uilab 的 F10 打开的是同一个 `demohost.Page` |
| R1-3 | **Esc 统一进暂停菜单**：`engine.Config` 增加 `OnPause` 钩子；`cmd/fox` 与五个 demo 都提供暂停页（继续 / 设置 / 存读档 / 回主菜单 / 退出，退出二次确认） | 无头断言：在五个 demo 里各发一次 Esc，`StillRunning()==true` 且 `PauseOpen()==true`；再发一次 Esc 恢复；`grep -rn "NoQuitKey" examples` 只剩暂停页自己用 |
| R1-4 | **存档产品化**：三槽位 + 自动存档（checkpoint/切场景）+ 存读档页（槽位号、时间、场景名、游玩时长、缩略图可选）；旧单文件存档能自动迁到槽位 1 | 迁移测试两条（v1 单文件→槽位、字段改名→读回）；无头：写档→读档→状态哈希一致；MCP `fox_save` 能列槽 |
| R1-5 | **键位重映射**：设置文件加 `bindings`（action → keys / buttons），设置页多一页「控制」，按键捕获（按下即绑定、Esc 取消、冲突提示）；`pkg/input` 支持从表重建 `Map` | 改键→退出→重开，`Bindings()` 仍是新键；settings 版本升 2，旧文件缺 `bindings` 字段时按默认表补齐（迁移测试） |
| R1-6 | **Locale 接线**：设置页语言选项调用 `i18n.SetLang`，界面即时切换 | 依赖 R2；断言：切到 `en` 后设置页标题字符串变化 |

**不保证**：不做多套主题热重载之外的 UI 重排；不做存档云同步。

---

## R2 本地化（2 天，成熟包）— 已完成（`e72da5b`，验收见 ACCEPTANCE ㉟）

**选型**：`golang.org/x/text`（`language` + `message/catalog`）。理由是它已经在 `go.mod` 里（`v0.41.0`，间接依赖，模块缓存已就位，`CGO_ENABLED=0` 可编译，不需要联网新增依赖）。`go-i18n` 功能更全但要新拉依赖，这一期不值得。

**目标**：`Locale` 不再是装饰品；中文/英文都能切，且**翻译缺一半会构建失败**，不会出现「一半中文一半英文」的界面。

| # | 条目 | 验收 |
| --- | --- | --- |
| R2-1 | 新包 `pkg/i18n`：`Bundle`（`language.Matcher` + `catalog.Builder`）、`T(key, args...)`、`SetLang(tag)`、`Lang()`、`Langs()`；未知语言回退 `zh` | 单测：`SetLang("en")` 后 `T("settings.title")` 为英文；`SetLang("xx")` 回退中文且不 panic |
| R2-2 | 文本表 `assets/i18n/zh.toml`、`en.toml`，`go:embed`；按前缀分组（`settings.*`、`pause.*`、`save.*`、`controls.*`） | 表能被 `Bundle` 加载；`Langs()==[zh,en]` |
| R2-3 | 界面硬编码中文迁出：`internal/demohost/settings_page.go`、`cmd/fox/menu.go`、各 demo 的暂停页/提示行 | `grep -P "[\x{4e00}-\x{9fa5}]" internal/demohost/*.go pkg/ui/*.go` 只剩注释与测试 |
| R2-4 | **对账门禁** `internal/i18ncheck`：① 代码里 `T("...")` 的 key 都在 `zh.toml`；② `en.toml` 的 key 集合与 `zh.toml` 完全相等；③ 没有孤儿 key | 门禁故意删一条英文 → 报错并指出 key；`make check` 挂上它 |
| R2-5 | 数字/日期走 `message.Printer`（千分位、`%d` 本地化） | 单测：`en` 下 12345 输出 `12,345` |
| R2-6 | 字体：英文用同一套 pixel 字体；中文缺字时走已有 fallback 链 | 截图基线 `settings-en` 一张 |

**不保证**：不做 RTL、不做复数规则以外的语法（中文没有复数）；不做运行时热更文本（fsnotify 热重载留到 R4 的 JSON 那套复用）。

---

## R3 音频总线 / 流式音乐 / ducking（2 天）— 已完成（`8cb1dc7`，验收见 ACCEPTANCE ㊱）

**现状（实证）**：`pkg/audio` 只有 `sfxVol`、`musicVol`、`master` 三个标量（`audio.go:313-325`），优先级和限流已有（`Priority`、`SetLimit`、`lowest`）；音乐会整段 `Decode` 进内存（`decode.go:82`）；每帧都对活着的 voice 重设音量（`audio.go:380`），所以总线增益接进去成本很低。

| # | 条目 | 验收 |
| --- | --- | --- |
| R3-1 | **总线**：`Bus` 六条（Master / Music / SFX / UI / Voice / Ambient），`PlayOn(bus, name)`，`SetBusGain(bus, v)`；voice 音量 = 总线增益 × 主音量 × 条目增益 | 单测：`SetBusGain(BusSFX, 0.5)` 后播放中的 fx voice `Volume()==0.5*master`；设置页多「音效/音乐/语音」三条滑块并驱动总线 |
| R3-2 | **ducking**：`Duck(bus, gain, attack, release)`；voice 在播时 music 自动压到 0.4，voice 结束后 0.5s 线性回升 | 假时钟测试：voice 起播 100ms 后 music 增益到 0.4；停播 500ms 后回 1.0（±0.01） |
| R3-3 | **流式音乐**：`OpenMusic(io.ReadSeeker, Format)` 分块解码（0.5s 一块）+ 环形缓冲，内存占用与曲长无关 | 10 分钟静音 OGG：常驻内存增量 < 1 MB（`runtime.ReadMemStats` 前后差）；`MusicName()`/`StopMusic(fade)` 行为不变 |
| R3-4 | **1000 发子弹不爆音**：限流上限 48，优先级 武器 > 特效 > UI；超出时抢占最低优先级最旧的一条 | 单测：一帧内 `PlayWith` 调 1000 次，存活 voice ≤ 48，`Stats().Dropped` 计数正确，无 panic |
| R3-5 | **F3 电平表**：每总线当前峰值（dB）+ 活跃 voice 数 | F3 浮层截图基线一张；`Stats()` 字段扩展有测试 |

**不保证**：不做 3D 空间音频（用户已否决位置音）；不做实时 DSP 效果链（混响/低通）。

---

## R4 动画状态机 + 混合树（3 天）— 已完成（`91a84fd`，验收见 ACCEPTANCE ㊲）

**现状（实证）**：`pkg/anim` 的 `Mixer` 已经有 `Queue`/`Fade`/`Blend1D`/`Layer`（`mixer.go`），也就是说"怎么播"已经够用；缺的是**"谁来决定播什么"**——现在散落在每个 demo 的 if-else 里。

| # | 条目 | 验收 |
| --- | --- | --- |
| R4-1 | `pkg/anim` 新增 `sm.go`：`Machine`（`nodes`、`transitions`、`AnyState`、`ExitTime`、`Duration`、`Interrupt`）、`Params`（float/bool/trigger）、`Machine.Update(dt) []Event` | 单测：`idle→run` 条件 `speed>0.1`，参数变化后下一 tick 切到 run；exit time 未到时不切 |
| R4-2 | 条件表达式：`>、<、==、!=`，bool、trigger（消费后自动复位）；同 tick 多条满足时取列表顺序第一条 | 单测：两个条件同时满足取第一条；trigger 用一次就复位 |
| R4-3 | 过渡带 `Fade` 时长，落到已有 `Mixer.Fade`；`Machine` 输出 `[]Sample` 直接给渲染 | 单测：过渡中 `Sample()` 返回两条带权重的样本 |
| R4-4 | **混合树 1D**（复用 `Band`）+ **2D simple**（按参数点周围三点的重心权重） | 单测：2D 参数落在三角形中心时三条权重各 1/3（±0.01） |
| R4-5 | JSON 定义 `assets/anim/player.fsm.json`，`LoadFSM` + `fsnotify` 热重载（复用 `pkg/assets` 的监听） | 改 JSON 保存后 500ms 内 `Machine` 结构变化且不崩；坏 JSON 保留旧定义并报错 |
| R4-6 | **platformer 改用状态机**：idle/run/jump/fall/hurt 五个节点，删掉手写 if-else | 无头断言：设 `jump` 参数→下一帧 `Machine.State()=="jump"`；事件帧（落地音效）仍只触发一次 |
| R4-7 | 调试：F3 里显示当前状态、参数表、最近 5 条过渡 | F3 截图基线一张 |
| R4-8 | MCP 工具 `fox_anim`：读状态/参数、写参数、列节点与过渡 | `docs/MCP.md` 表格加一行（doccheck 会查） |

**不保证**：不做骨骼动画状态机（2D 骨骼已否决）；不做子状态机嵌套（下一期再说）。

---

## R5 着色器 + GPU 多 pass 链（4 天）— 已完成（950da3c）

**先说实话：Ebiten 能给你什么、给不了什么。**

| 想要 | Ebiten 2.10.7 | 结论 |
| --- | --- | --- |
| 自定义片元/顶点着色 | `ebiten.NewShader`（Kage 语言）、`DrawTrianglesShader`、`DrawTrianglesShader32` | 可以做，这是这一期的核心 |
| 离屏渲染目标 | `ebiten.NewImage` 当作 target，再当纹理画出去 | 可以做 |
| 多 pass 后处理 | 上面两条组合 | 可以做 |
| 自定义几何（任意网格） | `DrawTriangles` + `ebiten.Vertex` | 可以做 |
| 混合模式 | 只有固定几种，`BlendMultiply` 之类的自定义混合要靠 shader 手动做 | 部分可以 |
| 自定义渲染管线 / 命令缓冲 | 无 | **拿不到** |
| 实例化 / MRT / 计算着色 / 几何着色 | 无 | **拿不到** |

所以「引入 GPU 渲染管线」在本项目里的准确含义是：**把 `pkg/render` 从「逐精灵 DrawImage」升级成「可插 shader 的、带离屏目标的、可串联 pass 的 2D 合成链」**。这也是 2D 引擎能达到的上限。

| # | 条目 | 验收 |
| --- | --- | --- |
| R5-1 | 新包 `pkg/shader`：`Compile(name, kageSrc)`（缓存、错误信息带行号）、`Set(name, uniforms map[string]any)`、`Get(name)`、`Builtins()` | 单测：编译坏 shader 返回带行号的错误；重复 `Compile` 同一名字只编译一次 |
| R5-2 | 内置 6 个：`dissolve`（噪声溶解）、`outline`（描边）、`wave`（水波扰动）、`scanline`（扫描线）、`grayscale`（灰化）、`radial`（径向遮罩） | 启动自检：`shader.Builtins()` 全部可编译（`TestBuiltins`），任一个坏掉 `make check` 立刻挂 |
| R5-3 | `pkg/render`：`Sprite.Shader`（名字）+ `Sprite.Uniforms`；`Renderer.Draw` 有 shader 时走 `DrawTrianglesShader`，无 shader 走原路径（保证旧基线逐像素不变） | 视觉基线：无 shader 的 14 张全部不变；有 shader 的新基线 3 张 |
| R5-4 | `pkg/render/target.go`：`Target`（逻辑分辨率、`Resize`、`Begin/End`、`Image()`、`DrawTo(dst, opts)`），`Chain`（有序 pass，支持半分辨率） | 单测：target 尺寸变化后内容被清空且不泄漏（多次 resize 不涨内存） |
| R5-5 | 后处理：`bloom`（阈值 + 两 pass 高斯 + 叠加）、`vignette`（暗角）、`chromatic`（色散）、`crt`（扫描线 + 轻微弯折） | 每个 pass 一条 benchmark；diorama 开 bloom 一张基线 |
| R5-6 | demo 接入：platformer 用 `dissolve` 做死亡、topdown 用 `radial` 做视野遮罩、diorama 用 `bloom` | 三张新基线；`make visreg` 全绿 |
| R5-7 | MCP：`fox_shader`（列、编译、改 uniform） | `docs/MCP.md` 加行 |

**风险**：Kage 是字符串，编译期查不出语法错——所以 R5-2 的 `TestBuiltins` 是必须项，不是可选项。

**不保证**：不做渲染图自动排序（pass 顺序手写）；不做到 shader 的热重载（下一期）。

---

## R6 2D 光照（3 天）— 已完成（`3cdd9ef`，验收见 ACCEPTANCE ㊴）

**依赖 R5**。方案：场景先画进 `scene` 目标 → 光源 additive 画进 `light` 目标（分辨率一半）→ 用 `multiply` 着色器合成 → 可选法线贴图增强。

| # | 条目 | 验收 |
| --- | --- | --- |
| R6-1 | 新包 `pkg/light`：`Light`（point/spot/directional，color、radius、intensity、falloff）、`Map`（半分辨率 light target、`Add`、`Clear`、`Image`） | 单测：点光在半径内的衰减单调、半径外为 0；`Map` 多次 Clear 不泄漏 |
| R6-2 | 合成：`multiply` 着色器（场景 × 光图 + ambient 保底），全黑区域可见 ambient 而不是纯黑 | 单测：ambient=0.15 时最暗像素 ≥ 0.15 亮度 |
| R6-3 | 法线贴图：`light2d` shader 里算 `N·L` + 高光指数 | diorama 地面用平铺法线图，开灯后出现明暗起伏（基线）。**实际**：法线由场景给 `Map.SetNormals`，不是 `Sprite.Normal`——逐 sprite 法线没人喂得起，D-374 |
| R6-4 | 性能：`light` pass 跑在逻辑分辨率一半；单帧 64 盏点光在 1280×720 下 ≤ 2ms（benchmark） | 基准测试；F3 显示光数/耗时 |
| R6-5 | demo 接入：diorama 一盏主灯 | 两张新基线。**实际**：enchant 换成 topdown 一盏随身灯（enchant 是 UI 界面、纯色背景、控件必须最后画，D-376） |
| R6-6 | 关灯回归：`LightsOn=false` 时像素与 R5 基线完全一致 | 像素 diff 为 0 |

**不保证**：不做阴影投射（遮挡体多边形/极坐标阴影）——这一期的光会「穿过墙」，写进 ACCEPTANCE 的「不保证」。它是下一期的独立条目，不是顺手能做对的。

---

## R7 Lua 模块（模块隔离）— 已完成

需求：内容仍用 Go 代码（你拍板"这个没事"），但**模块之间必须有隔离**，并且**用成熟的 Lua 实现**，不自己造 VM。

| 项 | 做法 | 状态 |
| --- | --- | --- |
| R7-1 | `pkg/lua`：一套 `gopher-lua` 状态，**每个模块一张独立环境表**（`setfenv`），`os`/`io`/`package`/`require`/`debug`/`dofile`/`load`/`loadfile`/`collectgarbage` 一律不注册 | 完成 |
| R7-2 | 权限是**创建**而不是**检查**：`module.json` 的 `api` 列表决定 `fox` 表里有哪些函数，没声明的函数在模块里根本不存在；未知 api 名直接拒绝加载 | 完成 |
| R7-3 | 预算按**指令数**（默认 10 万，实测 6.6ns/指令）。gopher-lua 没有 debug hook，但 VM 每条指令问一次 `ctx.Done()`，所以一个"数到 N 就关通道"的 Context 就是指令计数器 → 同一脚本在慢机器和快机器上停在**同一条指令** | 完成 |
| R7-4 | 失败隔离：`pcall` + Go 侧 `recover`；出错只停用该模块（保留行、写明原因），F3 面板 `lua` 一栏可见；语法错误的 reload **保留旧函数**（和坏 FSM 同一条规矩） | 完成 |
| R7-5 | demo 接线：topdown 加 `-lua` / `FOX_LUA`，`examples/topdown/modules/{demo,beat}` 两个真模块（每 3 秒 emit 一个箱子；每秒 tick 一次），emit 落地到 `spawnCrate`/`spawnMoss` | 完成 |
| R7-6 | 可观测：场景文档新增 `world.scripts` / `scriptCalls` / `scriptEmits`，无头侧 5 条断言 | 完成 |
| R7-7 | **`pkg/vm` 退役**（1873 行自研字节码 VM，零 demo 引用）。两套脚本实现里只能活一套 | 完成 |

## R8 发行链路 — 已完成（`docs/RELEASING.md`，验收见 ACCEPTANCE ㊶）

需求："`make build` 只产一个要在终端跑的可执行文件" → 反过来：**产出一个能双击的包**，并且双击之后
资源、日志、崩溃包都还找得到。

| 项 | 做法 | 状态 |
| --- | --- | --- |
| R8-1 | `pkg/buildinfo`：`Version`/`Commit`/`Date` 三个 `-ldflags -X` 变量 + `String()`；`make version` 与 `Fox -version` 读同一份 | 完成 |
| R8-2 | `pkg/appdir`：`Support`/`Logs`/`Resources`/`CrashRoot`/`OpenLog`；macOS 走 `~/Library`，其它平台退 XDG；三个 env 可覆盖 | 完成 |
| R8-3 | `internal/appbundle`：`Contents/{MacOS/fox, Info.plist, Resources/{game.pak, icon.icns, modules/}}`，`Info.plist` 带 `FoxCommit`/`FoxBuildDate` | 完成 |
| R8-4 | `internal/iconmk`：`sips` 十槽 + `iconutil` → `dist/icon.icns`；源图 `docs/img/icon.png` | 完成 |
| R8-5 | 运行时资源不依赖 cwd：`appdir.Resources()` = `<exe>/../../Resources`；topdown 的 `-pak`/`-assets`/`-modules` 先看包内 | 完成（`cd /` 实测读包内 pak + modules） |
| R8-6 | 日志与崩溃落点改到 `~/Library`；抓帧/`FOX_HIDDEN` 运行不写日志；日志按会话轮转保留 3 份 | 完成（`TestOpenLogRotatesAndKeepsTheTail`） |
| R8-7 | `Makefile`：`version`/`icon`/`app`/`sign`/`dmg`/`notarize`/`release`；`SIGN` 空 → ad-hoc；notarize 缺 secret 跳过不红 | 完成（`make app`/`make dmg` 实测，14 MB DMG） |
| R8-8 | CI：nightly 的 `bundle` 作业（macOS，`fetch-depth: 0`）——`make app dmg` + **从 `/`** 冒烟 + artifact | 完成（未在本机跑过 CI，只复跑了同样的命令） |

**明确不做**：Windows/Linux 包、差分更新、崩溃上报、公证（要付费账号）。

## 明确不做（这一期）

- **不把玩法数据化**：关卡、实体、参数仍写在 Go 里；Lua 是**行为层**，不是内容格式。
- **不做脚本热重载的 UI**：`Reload` 有 API、mtime 轮询也有，但没有"按一下重载"的键——先有人用再说。

| 不做 | 原因 |
| --- | --- |
| ~~打包（`.app`/Info.plist/公证）~~ | R8 已做 `.app`/`.dmg`/ad-hoc 签名；**公证**仍不做（付费账号） |
| 遥测 / 成就 / 云存档 | 同上，且需要服务端 |
| 关卡/UI 可视化编辑器 | 用户要的是 AI 操作器；人用的编辑器是最后一块 |
| 压缩纹理（BC7/ETC2） | 收益在分发体积，不在开发体验 |
| 3D 物理 / NavMesh | 引擎主线还是 2D；3D 只做演示 |
| 多语言 RTL / 复数之外语法 | 目标只有中英 |

---

## 全局验收口径

每一期都必须同时满足：

1. `make check`（fmt-check + vet + arch + test + doccheck + democheck + i18ncheck）
2. `make visreg`（旧基线零漂移，新基线逐张复核过）
3. `make headless-check`（无头宿主仍能跑完所有 demo）
4. `docs/MCP.md` 工具表与实际工具一一对应（doccheck 会查）
5. `docs/DECISIONS.md` 新增本节的决定编号与理由
6. `docs/ACCEPTANCE.md` 新增本节：保证 / 不保证 / 复跑命令 / 被自己的测试抓到的 bug

---

## 风险登记

| 风险 | 影响 | 应对 |
| --- | --- | --- |
| Kage 只在真实 GPU 后端可用；纯逻辑无头路径不渲染 | 视觉基线必须走「隐藏窗口 + 抓帧」路径，不能走纯 `headless.World` | `make visreg` 已走隐藏窗口，保持现状；纯无头只断言逻辑 |
| R5 改 `Renderer.Draw` 可能改变旧基线像素 | 14 张基线漂移 | shader 为空时走与现在逐字节相同的分支，先跑一遍零 diff 再往下做 |
| R4 状态机把 platformer 行为改坏 | 手感回归 | 保留旧实现做影子对比测试：同输入序列下两份输出的帧号一致 |
| R3 流式音乐在 `CGO_ENABLED=0` 下的解码器行为 | ogg/mp3 已是纯 Go 库，风险低 | 先跑 10 分钟 OGG/MP3 各一条内存断言 |
| x/text 引入会让 `go.mod` 的 indirect 变 direct | 无功能影响 | 只改 require 分组，不动版本 |
