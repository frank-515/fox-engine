# Fox Engine · 规划说明

> 版本：v0.1（草案，待你点头）
> 日期：2026-12-16
> 一句话：**一个薄的、可插拔的 2D 游戏引擎内核，用两个示例游戏证明它不只能写俯视角射击。**

---

## 一、一页纸

| 问题 | 答案 |
| --- | --- |
| 这是什么 | 可复用的 Go 2D 游戏引擎库（library），不是游戏、不是编辑器 |
| 底座 | Ebiten v2.10.7（Ebitengine，屏上只给你一个画布和输入） |
| ECS | donburi v1.15.8（ECS = Entity Component System，实体-组件-系统） |
| 核心哲学 | **核心薄，能力靠模块拼**；六种视角不写进核心，做成适配器 |
| 主线程模型 | Update（逻辑）/ FixedUpdate（物理，固定 60Hz）/ Render（渲染，带插值）三段 |
| 第一期 | 骨架期：能开窗、能移动、能画图、有 FPS，打一个 tag |
| 验证方式 | 两个示例游戏：俯视角射击 + 横版平台跳跃 |
| 性能目标 | 同屏 300 实体 + 1000 发子弹，稳定 60 帧 |
| 不做的事 | 编辑器、3D、网络、手机触屏、运行时脚本 |

---

## 二、基线决策（四轮问卷，60 个答案）

完整记录在 [`docs/DECISIONS.md`](docs/DECISIONS.md)，这里只列影响架构的硬约束。

**必须满足的**

- 固定 480×270 逻辑分辨率 + 整数倍缩放；像素风 16×16 / 32×32
- 中文必须能显示（Fusion Pixel，12px）
- box2d 物理、LDtk 地图、单一 `manifest.json` 素材清单、`.pak` 打包
- 单摇杆移动 + 自动瞄准最近敌人、波次竞技场、冲刺、多武器、可破坏物件
- 三阶段调度 + 优先级、固定 60Hz 累加器、对象池、实体父子层级
- 图层 + 同层 y 排序、精灵级与全屏 Kage 着色器、世界/UI 双相机 + 剔除
- 六层碰撞 + Sensor 通道，Enter/Stay/Exit 走事件队列
- 物理固定步长 + 渲染插值
- 打击感四件套：顿帧、闪白、震屏、飘字
- 调试面板：帧时间分解、FPS 曲线、绘制次数、实体数、GC、资源命中率
- 强制分层，用 lint 守住
- 注释与文档全英文

**放宽了的**

- API 稳定性：v0.x，随时可大改，不承诺兼容
- 平台：只保证 macOS 本地 `go run`，不做交叉编译承诺

---

## 三、我替你做的 4 个裁决（不同意就推翻，成本我标了）

### 裁决 1：六种视角不写进核心，做成「适配器」

你勾了横版、俯视、等距、可旋转、单屏、伪 3D 透视——**六种全要**，同时又写「不要开发太多的东西」。这两句话只有一种解法：

> 核心只认「世界是 2D 平面 + 相机怎么投」，六种视角是六组相机/渲染器配置，不是六套代码路径。

- 俯视 / 横版 / 单屏 = 正交相机，P5–P6 就能用
- 等距 = 等距相机 + 菱形瓦片渲染器，P7
- 可旋转 = 自由相机，P8
- 伪 3D 射线投射 = **示例（example），不进核心**，P8

**代价**：伪 3D 玩家拿不到引擎级支持，只能抄示例。
**反悔成本**：低。以后真要做体素/射线游戏，把示例提成模块即可。

### 裁决 2：子弹不进 box2d，走轻量 AABB

你要「1000 发子弹 60 帧」，同时要 box2d。**这两个在同一套物理里无法共存**——1000 个刚体（rigid body）每帧解算，光 broadphase（粗筛）就吃掉整个帧预算。

> 物理层做两级：角色、墙、可破坏物走 box2d；子弹、粒子、拾取范围走自写的均匀网格 AABB。
> 两者统一在 `physics.World` 接口之下，游戏层看不出区别。

**代价**：子弹不会有旋转和堆叠（俯视角射击本来也不需要）。
**反悔成本**：中。要把子弹挪进 box2d 得改碰撞实现，但游戏层代码不用动。

### 裁决 3：整数缩放按场景分策略

你让我定。480×270 + 整数缩放在正交视角完美，但等距和可旋转相机很难保证整数倍，硬套会出黑边和像素抖动。

> 像素场景（俯视/横版/单屏）强制整数倍缩放并居中留黑边；
> 等距/自由/伪 3D 场景用自适应缩放（`ebiten.SetScreenScaling` 的 FilterNearest 保像素质感）。
> 每个场景在配置里选，默认取像素策略。

**代价**：不同场景切换时窗口内容尺寸会变一次。
**反悔成本**：极低，一行配置。

### 裁决 4：加一个最小的时间缩放（你没有勾）

你勾了固定 60Hz + 累加器，但**没勾时间缩放**；可是打击感要「顿帧」。顿帧本质就是「让时间停 3~5 帧」。

> 直接实现一个 `Time.TimeScale float64`（约 20 行），顿帧 = 临时设 0 再恢复。
> 顺便白送慢动作和暂停，不额外收费。

**代价**：几乎为零。
**反悔成本**：零。

---

## 四、架构

### 4.1 分层（箭头 = 允许的依赖方向）

```
examples/topdown          examples/platformer
        │                        │
        └────────┬───────────────┘
                 ▼
        pkg/engine        ← 门面：模块注册、生命周期、主循环（唯一入口）
                 │
   ┌──────┬──────┼──────┬──────┬──────┐
   ▼      ▼      ▼      ▼      ▼      ▼
 scene  render  input  audio   ui   debug
   │      │      │
   └──────┴──────┴──────┐
                        ▼
                 pkg/physics   ← World 接口（box2d / 轻量 AABB 两个实现）
                        │
                        ▼
                 pkg/assets    ← manifest / 加载 / 缓存 / pak
                        │
                        ▼
                  pkg/core     ← 时间、事件总线、对象池、数学、ID
                        │
                        ▼
                   pkg/ecs     ← donburi 薄封装（对外不暴露 donburi 类型）
```

**铁律**：`core` 不许 import 它上面任何一层；`pkg/*` 不许 import `examples/*`。这两条用 `depguard` 在 lint 里卡死（对应你「强制分层」的选择）。

### 4.2 主循环长什么样

Ebiten 只给两个回调（`Update`、`Draw`），三段式得自己搭：

```
Update():
   累加器 += 真实 Δt × TimeScale
   for 累加器 >= 1/60:
       FixedUpdate(1/60)      // 物理、碰撞、确定性逻辑
       累加器 -= 1/60
   Update(真实 Δt)            // 动画、AI、UI
   alpha = 累加器 / (1/60)    // 给渲染做插值用

Draw():
   Render(alpha)              // 精灵位置 = lerp(上一物理帧, 当前物理帧, alpha)
```

`alpha` 插值是「120Hz 屏幕上手感跟 60Hz 一样」的关键，你第三轮选了它。

### 4.3 模块注册（对外形态）

```go
eng := engine.New(engine.Config{
    Title:  "Fox Shooter",
    Width:  480, Height: 270,
    Scale:  engine.ScaleInteger,
})

eng.Add(core.New(), render.New(), input.New(), physics.New(), assets.New())

eng.Run(scene.NewTopDown())
```

每个模块实现三个方法：`Init(*engine.Ctx)`、`Update(*engine.Ctx)`、`Draw(*engine.Ctx, *ebiten.Image)`。调度按你选的「三阶段 + 优先级」，`engine.Ctx` 里挂着 ECS World、资源、输入、物理和事件总线。

---

## 五、目录结构

```
fox-engine/
├── go.mod                     module github.com/frank-515/fox-engine
├── README.md
├── PLAN.md                    ← 本文件
├── CHANGELOG.md
├── docs/
│   ├── DECISIONS.md           四轮问卷的决策记录（防止重复问你）
│   └── adr/                   架构决策记录，一条一个文件
│       ├── 0001-ecs-donburi.md
│       ├── 0002-physics-two-tier.md
│       └── 0003-camera-projection.md
├── pkg/
│   ├── engine/                门面、主循环、模块注册、配置
│   ├── core/                  时间、事件总线、对象池、数学、ID
│   ├── ecs/                   donburi 封装：World/Entity/查询助手
│   ├── render/
│   │   ├── sprite/            图层 + y 排序 + 自动合批
│   │   ├── tile/              瓦片地图（含菱形等距）
│   │   ├── particle/          粒子
│   │   ├── debugdraw/         线框：碰撞盒、网格、路径
│   │   └── textbox/           文字与字形缓存
│   ├── camera/                正交 / 等距 / 自由 + 剔除 + 震动
│   ├── input/                 动作映射、输入方案、设备自动切换
│   ├── physics/               World 接口 + box2d 实现 + aabb 实现
│   ├── assets/                manifest、加载器、缓存、pak 读取、热重载
│   ├── audio/                 音量组、淡入淡出、BGM 切换
│   ├── ui/                    ebitenui 封装 + 像素皮肤 + 九宫格
│   ├── scene/                 场景栈、转场、按场景加载
│   └── debug/                 overlay（帧时间分解、曲线、计数）
├── internal/
│   ├── atlasgen/              图集打包工具（go run ./internal/atlasgen）
│   └── pakgen/                .pak 打包工具
└── examples/
    ├── topdown/               俯视角波次射击（主示例）
    └── platformer/            横版平台跳跃（通用性证明）
```

---

## 六、里程碑

工时按「我写 + 你验」估，不含你审阅和来回沟通。

| 阶段 | 目标 | 交付物 | 验收标准 | 估时 |
| --- | --- | --- | --- | --- |
| **P0** 规划 | 把 60 个答案变成可执行文档 | 本文件 + DECISIONS.md + ADR + 空仓库 | 你说「就按这个来」 | 现在 |
| **P1** 骨架 | 跑起来 | `go.mod`、主循环三段式、模块注册、480×270 整数缩放、FPS overlay、lint 分层规则 | `go run ./examples/topdown` 开窗，方块能走，左上角有 FPS，`go test ./...` 绿 | 1–2 天 |
| **P2** 渲染与相机 | 画得对 | sprite 渲染器（图层+y 排序+合批）、正交相机（跟随/平滑/剔除/震动）、debug 线框、文字渲染 + Fusion Pixel 中文 | 480×270 里排 200 个精灵，y 排序正确，中文不掉字，`-race` 无警告 | 3 天 |
| **P3** 输入与物理 | 能打 | 动作映射 + 输入方案自动切换、`physics.World` 接口 + box2d 实现 + 轻量 AABB、六层+Sensor、Enter/Stay/Exit 事件队列、固定步+插值 | 角色撞墙不穿模、子弹打中敌人收到事件、120Hz 屏上画面不抖 | 4 天 |
| **P4** 资源与工具链 | 能换素材 | `manifest.json`、加载/缓存/按场景卸载、`atlasgen` 图集工具、`pakgen` 打包、mtime 轮询热重载 + F5 | 改一张 png 不重启就变；打包后 `--prod` 模式读 pak 能跑 | 5 天 |
| **P5** 玩法骨架与打击感 | 好玩 | prefab（代码构造器 + JSON 覆盖）、属性系统 + 变化事件、粒子、顿帧/闪白/震屏/飘字、音效 + BGM 淡入淡出 | 打中敌人有顿帧和飘字；血量归零走事件；BGM 切场景渐弱 | 4 天 |
| **P6** 两个示例 | 证明通用 | `examples/topdown`（波次竞技场：移动、自动瞄准、冲刺、多武器、可破坏箱）与 `examples/platformer`（跑跳、单向平台、敌人巡逻） | 两个都能独立 `go run`；共用同一套引擎，不复制粘贴 | 5 天 |
| **P7** 等距视角 | 第 4 种视角 | 等距相机、菱形瓦片、深度键（depth key）、格子↔屏幕互转 | 手写一张 LDtk 等距图能跑，点哪格准 | 4 天 |
| **P8** 自由相机与伪 3D | 第 5、6 种 | 自由相机（任意旋转缩放）、`examples/raycast` 单列渲染示例 | 转 90° 视角排序不乱；射线示例能走动和打枪 | 4 天 |

进度：**P1 ✅ `v0.1.0-skeleton`** · **P2 ✅ `v0.2.0-render`** · **P2.5 ✅ `v0.3.0-mcp`（AI 开发桥，非引擎功能）** · **P2.6 ✅ `v0.4.0-toolkit`（工具扩到 19 个 + 扩展接口）** · **P3 ✅ `v0.5.0-physics`** · **P4 ✅ `v0.6.0-assets`** · **P4.1 ✅ `v0.6.1-assets`（走查补丁）** · **P5 ✅ `v0.7.0-gameplay`** · **P5.5 ✅ `v0.8.0-ecosystem`（依赖盘点 + 四块集成）** · P6 起未开始。

P5.5 落地时的范围：用户要求「把很多别的引擎都有的补上」，所以这一轮只做**依赖与集成**，不开新玩法。
四个包按「只做一层」的原则接：`pkg/audio` 加按魔数嗅探的 ogg/mp3 解码（示例 BGM 705KB→35KB）、
`pkg/assets` 加 fsnotify 监听（实测写入→重载 61ms，`.pak` 退回轮询）、`pkg/ui` 包 ebitenui
（主题从游戏字体长出来，示例 F3 暂停菜单）、`pkg/tilemap` 包 go-tiled（`.tmx` → 纯数据 + 剔除渲染，
10 个单测）。舰队的账本写在 `docs/DEPENDENCIES.md`：8 个直接依赖逐行交代，8 个被拒候选也逐行交代。
两处刻意不做：① 示例不接地图地面，留给 P6 的横版（那时地图才是非它不可）；② box2d 继续留在门外，
`go mod tidy` 已把它移出 `go.mod`。

P5 落地时的范围裁决：**只做引擎零件，不做玩法系统**。四个验收点（顿帧+飘字 / 血量归零走事件 /
BGM 渐弱）由五个纯逻辑包 `prefab`、`attr`、`particles`、`feedback`、`audio` 提供，示例只负责接线。
计划里"音效 + BGM 淡入淡出"照做，占位素材自己合成（无版权风险）。三处偏离：① 音频解码只做 WAV
（16-bit PCM），ogg/mp3 等以后接 `oto` 的解码器；② 抓帧契约从"第 N 帧"补成"某个时刻"
（`FOX_CAPTURE_ON=impact`），因为顿帧会改变世界推进速度，固定帧号对不齐；③ 受击闪白用叠白块而不是
染色——Ebiten 的 `ColorScale` 只能压暗，这也让闪白和火花共用同一张 1×1 白图、不额外切纹理。
box2d（`oliverbestmann/box2d-go`，你已批准）**没有在 P5 接入**：它属于 P3 遗留的物理适配器，
与打击感无关，单独一期做才不把两件事搅在一起。

P4 落地时的偏离：① 热重载用 mtime 轮询而不是 fsnotify——引依赖要你点头，而轮询的代价在一个
60 帧循环里是噪声（ADR-0004）；② 字体不在素材层光栅化，只交出字节，由 `pkg/text` 的调用方重建，
否则 `pkg/assets` 会 import 兄弟子系统（archtest 会抓）；③ pak 没有做增量与签名，校验和防的是
损坏不是恶意；④ `-race` 在本机仍然跑不了（CLT 链接器比 macOS 27.2 SDK 旧，任何 cgo 链接都报
`tapi error: malformed file`），所以并发安全靠"单线程 + CGO_ENABLED=0 全量测试"守，不靠 race。

P4.1 走查修的三件事：① `shot-pak` 任务原本没有抓帧变量，会开窗等人关再被超时杀掉，改成
`make shot-pak`；② pak 模式仍开着热重载，空转四次 `Stat`，改为打包模式自动关闭；③ 撤回
"两种模式抓帧逐像素相同"的说法——相机平滑吃墙钟，两次运行差 6ms 就错位 0.13 像素。补了
`TestPackedAssetsMatchTheSource` 用字节 + 解码像素证明"打包不改变素材"，并用 `FOX_NO_HOT`
反向验证了"关掉就真的不重载"。

P3 落地时的偏离：① box2d 没进——依赖选型要你先拍板，且本机 cgo 链接坏（CLT 与 SDK 不匹配），
所以物理先用纯 Go 自写 `pkg/physics`，API 按「以后能被 box2d 适配器替换」的形状设计（ADR-0003）；
② 「输入方案自动切换」落在 `input.Map.Device()` 上：一个动作名绑多套键，设备随最后一次输入自动
切换，而不是维护多份方案表。

P2 实际落地时的两处偏离，都记在 CHANGELOG 里：① 精灵排序走「立即模式绘制队列」，ECS 推迟到 P3 与输入/物理一起进（理由见 ADR-0002）；② 合批没有手写，靠「同图集+同纹理连续绘制」让 Ebiten 自己合，P4 的 `atlasgen` 才是手写批处理的入场点。

**约 34 人日**，不含你审阅。你说的「不要开发太多」我理解成：**P1–P6 是主干（22 天），P7–P8 是按需追加**。所以建议先干到 P6，再决定要不要 P7/P8。

---

## 七、依赖清单（每一条都等你点头）

Go 1.25.2 已装好；Ebiten v2.10.7 要求 Go ≥ 1.25.0，**刚好够，不用升级**。

| 依赖 | 版本 | 用途 | 状态 |
| --- | --- | --- | --- |
| `github.com/hajimehoshi/ebiten/v2` | v2.10.7 | 窗口、绘制、输入、音频底座 | ✅ 必需 |
| `github.com/yohamta/donburi` | v1.15.8 | ECS，零依赖，自带 events/transform | ✅ 你已选 |
| `github.com/oliverbestmann/box2d-go` | v0.1.1 | Box2D v3 的纯 Go 移植 | ⏸ 选型保留，未 import（D-132） |
| `github.com/ebitenui/ebitenui` | v0.7.3 | UI 控件 | ✅ 已接入 `pkg/ui` |
| `github.com/lafriks/go-tiled` | v0.15.0 | Tiled `.tmx` 解析（替代 ldtkgo：你选了 Tiled 路线） | ✅ 已接入 `pkg/tilemap` |
| `github.com/hajimehoshi/go-mp3` | v0.3.4 | 解 MP3 | ✅ 已接入 `pkg/audio` |
| `github.com/jfreymuth/oggvorbis` | v1.0.6 | 解 OGG Vorbis | ✅ 已接入 `pkg/audio` |
| `github.com/fsnotify/fsnotify` | v1.10.1 | 热重载文件监听 | ✅ 已接入 `pkg/assets` |
| `github.com/solarlune/ldtkgo` | — | LDtk 解析 | ❌ 不引（Tiled 路线，两种格式没收益） |

完整账本（含被拒候选与理由）：[`docs/DEPENDENCIES.md`](docs/DEPENDENCIES.md)。

**两条要你知道的核查结果**

1. **box2d 其实不用 CGO。** 你第二轮是「接受 CGO 才要 box2d」，但 `oliverbestmann/box2d-go` 是把 Box2D v3 的 C 代码整份转译成 Go 的，纯 Go、无 CGO、`go build` 直接过。代价是它还年轻（v0.1.1，2025 年 9 月）。备选 `ByteArena/box2d` 也是纯 Go，但 2018 年就停更了。
2. **ldtkgo 只对到 LDtk 0.9.3，而 LDtk 现在是 1.5.3。** 核心结构（levels/layers/tiles/entities/properties）几年没变，但新特性可能缺。所以我会**在 `assets/ldtk` 外面包一层自己的类型**——库缺东西时换成自写解析器，游戏代码不用动。

---

## 八、性能预算（怎么做到 300 + 1000）

单帧 16.6ms 的分配：

| 环节 | 预算 | 手段 |
| --- | --- | --- |
| FixedUpdate（物理） | 4ms | box2d 只装角色和墙（约 50 个 body）；子弹走均匀网格（uniform grid），每帧只比相邻格子 |
| Update（逻辑） | 3ms | donburi archetype 查询；组件全是值类型；子弹全走对象池，零分配 |
| Render | 8ms | 视口剔除 + 按纹理键排序合批；瓦片只画可见格子；粒子走 `DrawTriangles` 顶点批 |
| 余量 | 1.6ms | 留给 GC 尾部和系统抖动 |

`debug` 面板里会有这四段各自的耗时条，超标直接从面板上看出来。

---

## 九、风险

| 风险 | 影响 | 应对 |
| --- | --- | --- |
| box2d-go 还年轻，可能撞 bug | 物理行为异常 | 接口隔离 + 单测对 1000 次模拟结果做快照；必要时切 ByteArena |
| ldtkgo 落后上游 4 个大版本 | 新地图特性读不到 | 自封装类型 + 用真实 `.ldtk` 文件做回归测试 |
| ebitenui 在 480×270 下字号过大 | UI 挤成一团 | 压字号 + 自绘像素皮肤；实在不行关键界面绕开 ebitenui 自己画 |
| 等距视角 + y 排序 + 剔除互相打架 | 遮挡错误 | 深度键设计单独开会，先写 ADR-0003 再动手 |
| 六种视角诱惑导致核心膨胀 | 永远做不完 | 裁决 1：视角=配置，不是代码；P7/P8 单独立项 |

---

## 十、现在需要你三句话

1. **就按这个来？** 还是哪条要改（尤其第三节的 4 个裁决）。
2. **依赖清单**里 box2d 选谁：`oliverbestmann/box2d-go`（新、纯 Go）还是 `ByteArena/box2d`（老、纯 Go、稳）？我的建议是前者。
3. **热重载监听**：用 mtime 轮询（零依赖，200ms 延迟）还是加 `fsnotify`（即时，多一个依赖）？我的建议是先轮询，P4 结束再说。

签完我就从 P1 开始写，第一期只交骨架，打 tag。
