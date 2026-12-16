# 子系统手册：ECS / 输入 / 物理（P3）

三个包都是**可选**的：不构造就不用，构造了也只通过 `pkg/core` 打交道。它们互不 import
（`internal/archtest/layering_test.go` 守着这条线），游戏负责把它们串起来。

| 包 | 一句话 | 依赖 |
| --- | --- | --- |
| `pkg/ecs` | donburi 的薄包装：延迟销毁 + 三个约定组件 | core、donburi |
| `pkg/input` | 动作映射（action mapping）：给动作名绑键，自动切键鼠/手柄 | core、ebiten |
| `pkg/physics` | 轴对齐 AABB 空间：六层 + Sensor 通道、Enter/Stay/Exit | core |

---

## 一、ECS（`pkg/ecs`）

### 为什么是包装而不是又一层框架

donburi 已经给了世界、实体、组件、查询。缺的只有游戏天天要用的三件小事，所以只补这三件：

1. **延迟销毁**。`Destroy` 只记账，`Flush` 在帧末真正移除。这样一步之内遍历实体、销毁实体
   不会打断遍历，也不用写「收集完再删」的样板。
2. **约定组件**。`Position`、`Velocity`、`Name` 各一个，配 `CTPosition`/`CTVelo`/`CTName`
   包级组件类型。组件身份必须全局唯一（donburi 按身份查找），所以类型由引擎提供，游戏不要再
   造一个同名同结构的。
3. **助手**。`Pos/SetPos/Vel/NameOf`，省掉 `donburi.Get[T](e, CT).Field` 那一串。

### 用法

```go
w := ecs.New()

e := w.Spawn(ecs.CTPosition, ecs.CTName, CTSprite)
ecs.SetPos(e, core.V(100, 80))
donburi.Get[ecs.Name](e, ecs.CTName).Value = "crate"

ecs.Each(w.World, func(e *donburi.Entry) {
    // 每个同时拥有 Position 和 Sprite 的实体
}, ecs.CTPosition, CTSprite)

w.Destroy(e)   // 只是记账
w.Flush()      // 帧末真正移除（FixedUpdate 最后一行）
```

- `Position` 的语义由游戏定义。示例里它是精灵左上角，因为渲染器的 `Pos` 和物理矩形都用左上角。
- 游戏自己的组件（示例里的 `Sprite`、`Collider`、`Prev`）留在游戏里。引擎不预设玩法的形状。
- `Query`/`Each` 是 `filter.Contains` 的薄包装，需要更复杂的过滤就直接用 donburi 的
  `donburi.NewQuery(filter.And(...))`。

---

## 二、输入（`pkg/input`）

### 动作，不是按键

游戏代码问的是「开火按了吗」，不是「空格按了吗」。这样键盘、手柄、以后的任意设备都只是
绑定的来源。

```go
in := input.New()
in.Bind(actUp, ebiten.KeyW, ebiten.KeyUp)      // 一个动作可以绑多个键
in.BindButtons(actFire, ebiten.GamepadButton0) // 也可以绑手柄按钮

// 每帧（或每个固定步）先采样一次
in.Update()

v := in.Vector(actUp, actDown, actLeft, actRight) // 摇杆优先，Y 已翻转成屏幕坐标
if in.JustPressed(actFire) { ... }
dev := in.Device() // Keyboard 或 Gamepad，随最后一次输入自动切换
```

### 三个设计点

- **`Source` 是可注入的接口**（`KeyPressed`/`ButtonPressed`/`Axis`/`Gamepads`）。生产用
  `ebitenSource`，测试用 fake 驱动：整个输入模块 6 个测试都不需要开窗口。
- **自动切换设备**：有按键按下就切键盘；扳机按下或摇杆越死区就切手柄。它只在 HUD 显示和
  「要不要画手柄提示」这类地方有用，逻辑本身不区分设备。
- **死区 `DeadZone = 0.2`**，摇杆优先于按键：手柄玩家不会因为摇杆漂移而和键盘打架。

---

## 三、物理（`pkg/physics`）

### 它是什么，不是什么

**是**：轴对齐矩形（AABB）的移动解算 + 接触报告。够做俯视、横版、平台跳跃的绝大多数需求。

**不是**：刚体模拟器。没有旋转、没有冲量堆叠、没有关节、没有连续碰撞检测。这些是 box2d
的事，等选型定了以后以**适配器**的方式接进同一套 `Space` 方法之后（见 ADR-0003）。

### 六层 + 一个独立 Sensor 通道

| 层 | 用途 |
| --- | --- |
| `Solid` | 墙、箱子、地形 |
| `Player` | 玩家 |
| `Enemy` | 敌人 |
| `Bullet` | 子弹、投射物 |
| `Pickup` | 拾取物 |
| `Debris` | 碎片、纯装饰物理 |
| `Sensor` | 触发区（不挡路，只报告） |

判定规则两条：

1. **配对**：`a.Mask.Has(b.Layer) || b.Mask.Has(a.Layer)`——任一方向命中即交互。写「子弹关心
   敌人」就够，不用两边都写。
2. **阻挡**：按**移动方**的 mask 判定。玩家 mask 里有 `Solid` 就被墙挡住；墙的 mask 里有没有
   玩家不影响阻挡，只影响它能不能收到接触事件。

`Sensor = true` 的身体永不阻挡，但照样进接触列表——这就是触发区和子弹的写法。

### 接触事件

```go
contacts := space.Step(dt) // FixedUpdate 里，dt 固定
for _, c := range contacts {
    if c.Kind != physics.Enter { continue }
    a, b := space.Body(c.A), space.Body(c.B)
    // ...
}
```

- `Kind` 的零值是 `Exit`，**不是** `Enter`：漏判的代价比误判大。
- 接触有 `contactEpsilon = 0.05px` 的余量。滑动解算会把身体停在「刚好贴上」的位置，没有余量
  就永远看不到贴着的那堵墙（这是自写实现的第二个真问题，单测 `TestTouchingWallReportsEnterOnce`
  钉住了它）。
- `Body.Data any` 是给游戏挂后门的：示例在里头存 `*donburi.Entry`，于是接触事件能直接定位到实体。

### 移动与步进

```go
space.Move(id, v.Mul(speed*dt))  // 玩家这类「手动」移动：轴分离滑动，返回实际位移
space.Step(dt)                   // 积分所有 Vel，然后报告接触
```

`Step` 只认固定步长。变长 dt 会让同样的输入在不同帧率下走出不同轨迹，插值就是为此存在的。

### 性能

均匀网格（默认 `DefaultCell = 64`）做宽筛，一步之内只重建一次。`resolveAxis` 用「按本步位移
扩张后的矩形」去取邻居，所以快速子弹不会漏掉它刚穿过的墙。

实测（`TestStepBudgetWithManyBodies`，300 静态体 + 1000 子弹，60 步）：

| 版本 | 每步耗时 |
| --- | --- |
| 全扫描 `order` | 23.4 ms |
| 网格取邻居 | 5.1 ms |
| 双 map 交换 + 缓冲复用 | **1.16 ms**（预算 4 ms） |

---

## 四、固定步 + 插值

`engine` 的三段式给的是：固定步 `FixedUpdate`（1/60）、变步 `Update`、`Draw`。
`Ctx.Clock.Alpha` 是「这一步还剩下多少没走完」的比例。

游戏在每个固定步开头把上一帧位置存进 `Prev` 组件，画的时候：

```go
pos := prev + (cur - prev) * alpha
```

120Hz 屏上渲染次数是步进的两倍，不插值就会看到同一画面被画两次再跳一下。示例里只有玩家需要
插值（子弹移动快、体积小，看不出抖动），最后 `math.Round` 到整像素，否则像素画在纹素之间滑动
会闪。

---

## 五、属性、粒子、反馈与音频（玩法层）

这一层的完整说明在 [GAMEPLAY.md](GAMEPLAY.md)，这里只留每个包"是什么/不是什么"的速查。

### `pkg/attr`：属性集

```go
set := attr.New(map[attr.Name]float64{"hp": 2})
set.Subscribe(func(ch attr.Change) { /* ch.Name, ch.Old, ch.New */ })
set.Add("hp", -1)
```

- **是**：稀疏的具名数字 + 变化回调。缺失读 0，同值不触发，emit 前复制订阅表。
- **不是**：组件系统、不是公式系统、不做派生属性（`maxHp` 到 `hp` 的钳制由调用方 `Clamp`）。

### `pkg/particles`：粒子池

- **是**：固定容量的粒子数组，`Burst(Emitter)` 生成一批，`Update(dt)` 一个循环走完，
  `Particles()` 给渲染用。drag 用 `Exp(-k*dt)`，所以 30fps 和 144fps 轨迹一致。
- **不是**：不是精灵动画系统、不做碰撞（可选的世界边界反弹只是防飞出屏幕）、不排序。

### `pkg/feedback`：三个零件

| 类型 | API | 谁负责生效 |
| --- | --- | --- |
| `Hitstop` | `Trigger(d)` / `Update(realDt) float64` | 调用方把返回值写进 `Clock.TimeScale` |
| `Flash` | `Trigger(d)` / `Update(dt)` / `Amount() 0..1` | 调用方在实体上叠白 |
| `Numbers` | `Add(pos, text, color)` / `Update(dt)` / `Items()` | 调用方按相机投影画字 |

- **是**：纯状态机 + 计时。**不是**：不认识相机、不认识精灵、不画任何东西。

### `pkg/audio`：解码 + 混音

```go
sys := audio.New(backend)   // backend 可为 nil：静音但满功能
sys.LoadWAV("hit", data)
sys.Play("hit")
sys.PlayMusic("bgm", 2.5)   // 淡入 2.5s；换曲交叉淡变
sys.Update(dt)
```

- **是**：WAV 解码、按名取剪辑、sfx/music 两条音量、静音、淡变、`Stats()`。
- **不是**：不认识 Ebiten（后端接口由使用方实现），不做 3D 衰减、不做音轨分组、不流式播放。

### `pkg/audio` 的解码层（P5.5 新增）

```go
f, err := audio.LoadClip("bgm", data) // 嗅探 + 解码 + 注册，一步
fmt.Println(f)                        // wav / ogg / mp3 / unknown
```

| 函数 | 作用 |
| --- | --- |
| `Sniff(data) Format` | 看魔数认格式：`RIFF….WAVE`、`OggS`、`ID3` 或 `0xFFEx` 帧同步 |
| `Decode(data)` | 嗅探后解码成 `*PCM` |
| `DecodeAs(f, data)` | 强制按指定格式解（测试和古怪文件用） |
| `DecodeOGG` / `DecodeMP3` | 具体解码器；float32 → int16 LE，`maxDecodedSeconds=600` 封顶 |

- 单声道/立体声都接受；后端 `audio_ebiten.go` 的 `widenToStereo` 负责把单声道喂给只收双声道的播放器。
- **不是**：不是流式播放，整段解码进内存。10 分钟的曲子约 100MB——所以有 600 秒上限。

### `pkg/assets` 的热重载（两条路）

| 方式 | 入口 | 延迟 | 适用 |
| --- | --- | --- | --- |
| 监听（默认） | `(*Loader).Watch() (*Watcher, error)` + `Changes()` | 去抖 60ms，实测 61ms | 本地目录 |
| 轮询（退路） | `(*Loader).Poll() []Change` | 0.25s 上限 | 网络盘、`.pak` 之外什么都没变却要保险 |

- `Watcher` 递归注册目录，新目录出现自动补注册；只重载**已加载项**，manifest 外的文件一律忽略。
- `.pak` 源不可监听：`Watch()` 返回 `ErrNoWatch`，示例自动退回轮询并在 HUD 上写明 `watch` / `poll`。
- `ReloadAll()`（F5）不依赖任何监听：强制重读 manifest 与每个已加载资源。

### `pkg/ui`：一套控件层（详见第九节）

```go
sc := ui.NewScene(480, 270, ui.ThemeDark(), font.Face(), font.LineHeight())
sc.Add(ui.NewButton("apply", "应用", image.Rect(288, 230, 344, 246), press))
sc.Add(ui.NewSlider("vol", "主音量", image.Rect(18, 74, 238, 90), 0.8, 0.05, changed))

hit := sc.Update(in) // in 由调用方交进来：鼠标、测试、无头协议
sc.Draw(dst)
```

- **是**：一棵节点树 + 11 种控件 + 浮动窗口/槽位/列表 + 可替换的包装（`Chrome`）+ 令牌化皮肤。
- **不是**：不是状态机、不暂停世界、不管输入从哪来——`ui.Input` 是唯一入口。
- 坐标系：`Node.Rect` 相对父节点，`Scene.layout()` 每帧算绝对矩形；顶层相对逻辑画布（480×270）。

### `pkg/tilemap`：Tiled 地图

```go
m, err := tilemap.LoadFS(src, "maps/level.tmx") // 或 LoadTMX(bytes)
r := tilemap.NewRenderer(m)
r.SetImageByName("ground", img)
r.Draw(dst, tilemap.View{X: camX, Y: camY, W: 480, H: 270, Zoom: 1})
```

- **是**：`.tmx` → 纯数据（图集/图层/对象/属性）；渲染按视图矩形剔除；`Drawn`/`Culled` 计数；
  支持水平/垂直/对角翻转位、图层偏移与不透明度、对象层自定义属性。
- **不是**：不做等距/六边形投影（数据读得进，画法要另写）、不做无限地图（go-tiled 未解 chunk）、
  不做自动图块/动画图块、不做碰撞生成（对象层交给游戏的物理或 ECS）。

---

## 六、P6–P9 新增的包（`v0.9.0-systems`）

这一轮补的是"每个游戏都要、之前没有"的那批，以及两块工程能力。六个新包全部**不 import ebiten**
（`pkg/anim`、`scene`、`save`、`playtest` 连 core 都不需要），所以它们能在 `go test` 里被直接断言，
不需要开窗口。

| 包 | 一句话 | 依赖 |
| --- | --- | --- |
| `pkg/anim` | 帧动画：片段 + 播放器状态 | 无 |
| `pkg/scene` | 关卡切换编排：淡出 → 换场景 → 淡入 | 无 |
| `pkg/save` | 原子写盘 + 读回 + 位置约定 | 标准库 |
| `pkg/parallax` | 多层视差背景，可平铺 | core、ebiten |
| `pkg/playtest` | 机器人报告 + 阈值判定 | 无 |
| `pkg/physics/box2d` | Box2D v3（纯 Go 移植）适配器 | `pkg/physics`、ebiten（仅线框） |

### `pkg/anim`：帧动画播放器

```go
clip := anim.Clip{Name: "run", Frames: []image.Rectangle{...}, FPS: 10, Loop: true}
set := anim.NewSet(clip, anim.Clip{Name: "idle", ...})
set.Play("run")           // 幂等：同名不重置
set.Update(1.0 / 60)      // 每帧一次
dst := set.Frame()        // 直接喂 render.Sprite.Src
```

- `Play` 幂等、`Replay` 强制重播、`SetSpeed` 变速、`Done` 判非循环片段结束。
- **是**：片段表 + 状态。**不是**：不做混合（两个动画交叉淡入）、不做骨骼、不做事件帧
  （要"第 3 帧生成一个火花"就在游戏里看 `Index()`）。

### `pkg/scene`：切换编排

```go
tr := scene.New(scene.Transition{OutTime: 0.25, InTime: 0.25}, loader)
tr.Go("cave")             // 只登记，不立刻换
tr.Update(dt)             // 淡出 → 释放旧场景 → 加载新场景 → 淡入
dst.DrawImage(black, &ebiten.DrawImageOptions{Alpha: tr.Alpha()}) // 或者直接读 Alpha()
```

- `Loader` 只要两个方法（`LoadScene` / `ReleaseScene`），所以它不认识 `pkg/assets`；
  `OnSwap` 挂钩、`LastError()` 收失败。
- 顺序保证：**旧场景先释放再加载新的**，内存峰值不会翻倍。
- 坑：淡出结束判断必须带 `1e-9` 容差，逐帧累加会差最后一点点。

### `pkg/save`：存档

```go
save.Write("fox-engine", "progress.json", v)   // 临时文件 + Sync + Rename
var p Progress
err := save.Load("fox-engine", "progress.json", &p) // ErrNotExist = 第一次玩
```

- 原子写：断电不会留下半个文件；`Load` 把"没有"和"坏了"分开（两个不同错误）。
- 位置是 `os.UserConfigDir()`，不污染游戏目录。

### `pkg/parallax`：视差背景

```go
bg := parallax.New()
bg.Add(parallax.Layer{Image: hills, Factor: 0.2, Y: 60, RepeatX: true})
bg.Draw(dst, camX, camY, 480, 270)
```

- `Factor` = 跟随相机的比例（0 = 完全不动，1 = 和主世界一样快）。
- 平铺时**每块 tile 复制一份 options**：复用同一个 `DrawImageOptions` 会让 `GeoM` 累加，整层跑出屏幕。
- 像素对齐：整像素瓦片的位置会取整（见第七节）。

### `pkg/playtest`：自动对局判定

```go
rep := playtest.Report{Frames: 300, Distance: 535, Shots: 34, ...}
for _, v := range playtest.Check(rep, playtest.Minimums{...}) {
    log.Println("playtest:", v)
}
```

- 报告是**扁平 JSON**（一个字段一个数），所以能被 `jq`、diff、baseline 直接吃。
- 判定只有"低于最小值"一种规则：不猜"应该多少"，只防"突然变成 0"。

### `pkg/physics/box2d`：刚体适配器

```go
w := box2d.New(box2d.Config{Gravity: box2d.DefaultGravity, SubSteps: 4})
b := w.Add(box2d.RigidDef{Type: box2d.DynamicBody, Pos: core.V(240, 40),
    Shape: box2d.BoxShape(8, 8), Friction: 0.6})
w.Step(1.0 / 60)
for _, c := range contacts { if c.Kind == physics.Hit { ... } }
```

- 与 `pkg/physics.Space` **并存**，不是替换：AABB 空间给横版手感，刚体世界给堆叠/物理解谜。
- 差异（写在包注释）：**圆心定位**、**Y 轴不翻转**（正重力向 +Y = 向下）。
- `World.DebugDraw(wire, color)` 把求解器线框画进任意 `Wire` 接口（`debugdraw.Drawer` 结构化满足）。

## 七、像素对齐（这一轮修的两个"闪"）

两条独立的通路，同一个原则：**画面上的东西必须落在整像素上**，否则像素画的边缝会一开一合。

1. `pkg/render`：`Renderer.Snap`（默认开）。相机矩阵乘完之后，**只有当线性部分是单位矩阵**（纯平移相机）
   才把平移量四舍五入到整像素；旋转、缩放、等距一律跳过，billboard 分支不参与。
2. `pkg/parallax`：瓦片尺寸是整像素时，每块 tile 的落点取整。

为什么不直接在相机里取整：相机位置是**游戏逻辑**（平滑跟随、震屏、插值都吃它），
取整会让跟随变成阶梯；取整只应该发生在**最后一步采样**。

## 八、台阶辅助（`Body.StepUp`）

```go
g.player = g.space.Add(physics.Body{Rect: ..., StepUp: 6})
```

被挡住时，如果①脚下有支撑、②抬升不超过 `StepUp`、③目标位置是空的，就抬腿走过去。
三个条件缺一不可：没有①飞行中就能爬墙，没有②一单位也能爬楼，没有③会穿进天花板。

为什么需要它：斜坡的脚是按**身体中心**贴到坡面的，所以走到坡顶接平台时，前缘会比脚早
`slope × 半宽` 撞上平台的侧壁——3 px 的隐形墙。`StepUp` 把这类"物理正确、手感错误"的接缝抹平。

## 七、无头测试台（`v0.10.0-headless`）

细节在 `docs/HEADLESS.md`；这里只讲它和子系统之间的关系，因为这一节最容易被误解成"又一套渲染"。

它不是。它是**同一套模块在一个不可见的窗口里跑**：`pkg/headless` 只定义一个 `World` 接口和一个行协议，
真正干活的是 `examples/*/game` 里那个 `NewWorld`——窗口版和无头版调的是同一个函数，所以
`make headless-check` 才能拿 `bytes.Equal` 比出"第 200 帧逐字节相同"。

```
pkg/engine   Prepare / Step / Render / Buffer     ← 一套循环，两个入口
    ↑
pkg/headless World 接口 + 12 命令 + Session + Client
    ↑                                  ↑
cmd/fox-headless（隐形窗口进程）      internal/mcpserver（12 个 fox_headless_* 工具）
```

三条约束值得记住：

- `pkg/headless` **不 import `pkg/render`**（子系统不互引）。协议有自己的 `Sprite`，字段同名，demo 里做一次转换。
- `World.Step` 必须"步进 + 渲染"一起做。只步进不画，模块 `Push` 的精灵会堆在队列里，画面出残影。
- 需要确定性的三样东西必须关：热重载、声卡、帧时间 overlay。`WorldOptions` 把它们做成显式开关，零值即关。

---

## 九、UI 控件层（`v0.14.0-ui`）

一期一层地长出来的东西，现在收敛成**一套 API**：`ui.Scene` 持有 `ui.Node` 树，没有第二个入口可选。

| 文件 | 管什么 |
| --- | --- |
| `node.go` | `Kind` 常量、`Node` 字段（`Children`/`Parent`/`Clip`/`Scroll`/`Get`/`Drop`）、`Input`、`Focusable`/`Summary`/`Nudge` |
| `scene.go` | 拾取、输入分发、拖放、滚动物理、焦点、modal、toast、`Walk`/`WalkDepth`/`Find`/`Abs` |
| `control.go` | **控件**：`NewButton/NewToggle/NewSlider/NewOptions/NewList/NewSlot/NewProgress/NewSeparator/NewSprite` 与它们的激活/几何/滚动计算 |
| `chrome.go` | **包装**：`Chrome` 接口（`Window`/`Panel`/`Scrim`/`Tooltip`/`Toast`/`Ghost`）+ `PixelChrome`；换皮的边界在这里，不在控件里 |
| `draw.go` | `Scene.Draw`、各控件的画法、`Clip` 的 `SubImage` 裁剪 |
| `theme.go` | `Theme` 令牌（16 色 + 6 度量）、`ThemeDark/Light/Ember`、`Normalize`、`WithAccent` |
| `menu.go` | 建立在 `Node` 上的暂停菜单（`NewMenu(scene, title, rows)`） |
| `input.go` | `ReadInput(mouse)`：**唯一**读设备的地方 |

```go
sc := ui.NewScene(480, 270, ui.ThemeByIndex(0), face.Face(), line)
win := &ui.Node{Kind: ui.Window, Name: "table", Rect: image.Rect(16, 30, 376, 216), Clip: true}
sc.Add(win)
win.Add(ui.NewSlot("table.slot.item", image.Rect(12, 26, 32, 46), getItem, dropItem))
win.Add(ui.NewButton("table.go", "附魔", image.Rect(12, 154, 72, 172), enchant))

hit := sc.Update(ui.Input{Mouse: pt, Pressed: true, Released: true})
sc.Draw(dst)
```

七条语义（每条都有测试钉住）：

- **可拾取的是控件**：面板/文字/分隔线不参与拾取——它们够大，会盖住真正要点的东西（D-182）。
- **按钮在抬起触发，滑块在按下抓住**。按钮能"按错了拖走再松手"，滑块能"点哪去哪"（D-186）。
- **模态是一棵子树**：`SetModal(node)` 之后只有该子树能被拾取、能进键盘导航（D-183），背后画 scrim（D-184）。
  对话框的按钮必须 `AddTo(panel, ...)`；写成 `Add(...)` 就是兄弟节点，会掉出子树——`uilab` 踩过。
- **窗口是容器**：`.Rect` 是标题栏 + 身体，`Clip` 只裁身体；拖标题栏只改窗口自己的 `.Rect`，子节点靠树自动跟随；
  按下窗口任意处即置顶（`raise`）；关闭盒是 chrome 画的，命中判定也在 chrome（`closeAt`）。
- **拖放**用 `Get`/`Drop` 两个回调：`Get` 返回当前物件，松手时 `Scene` 把它交给指针下的 `Drop`；
  超过 3 像素才算拖（`dragThreshold`），否则仍是一次点击。附魔台的槽位之间是**交换**（`*a, *b = *b, *a`）。
- **滚轮单位是行**：`Scroll` 是"翻过几行"，`clamp` 到 `[0, len-visibleRows]`，绝不越界；拖动有惯性
  （每帧 `vel *= 0.90`），越界 25% 回弹。滚轮只动视图，不动选中行。
- **输入从外面来**：`pkg/ui` 不引用 `ebiten/inpututil`。窗口把设备翻译成 `ui.Input`（`ReadInput`），
  测试直接构造，无头宿主把协议的 `x`/`y`/`dy` 翻译成同一个结构——**一份点选逻辑，三个宿主**。

无头侧对应 `headless.Interactive`（`UINodes` / `UIClick` / `UIHover`）、`Dragger`（`UIDrag`）、
`Scroller`（`UIScroll`）与五条命令 `ui` / `click` / `hover` / `drag` / `scroll`；`ui` 的回复是**先序树**
（`parent` + `depth` + `scroll`）。验收脚本 `internal/headlesscheck` 里有 13 条 UI 断言 + 13 条窗口断言，
其中"任意两个可聚焦控件不重叠"曾抓出 footer 三个按钮叠在同一行的布局 bug。

## 十、简单 3D（`v0.15.0-3d`）

`pkg/gfx3d` 是"够用就好"的 3D：一个软件光栅器，输出 Ebiten 的三角形。它不是渲染引擎，是给别的东西
（雕像、转台、UI 里的立体图标、菜单背景）提供纵深的手段，所以只有九个文件、一个依赖（Ebiten）。

| 文件 | 管什么 |
| --- | --- |
| `vec.go` / `mat.go` | `Vec3`/`Vec4`/`Mat4`（行主序 `[16]float64`）、`Perspective`/`LookAt`/`Ortho`/`TRS`/`RotX/Y/Z`/`Mul` |
| `camera.go` | `Camera{Pos,Target,Up,FOV,Near,Far}`、`View`/`Proj(aspect)`/`ViewProj`/`Basis`、`Orbit(target,yaw,pitch,dist)` |
| `mesh.go` | `Mesh{Positions,Normals,UVs,Indices []uint32}`、`FaceNormal`/`Bounds`/`Clone`/`Baked`/`Append` |
| `primitives.go` | `Box`/`Cube`/`Plane`/`Quad`/`Taper` |
| `world.go` | `World{Objects,Light,Ambient,Lights}`、`Object{Name,Mesh,Mat,Pos,Rot,Scale,Spin,Billboard}`、`Material{Texture,Color,Unlit,DoubleSided,Blend}`、`Blend{Opaque,Alpha,Add}`、`PointLight`、`AddBillboard`、`Tick` |
| `render.go` | 主流程：剔除 → 近平面裁剪 → 投影 → **交给光栅器**；两趟（不透明 / 混合由远及近）；末了一次 `WritePixels` |
| `raster.go` | **CPU 光栅器**：`frame`（RGBA 预乘 + `float32` 深度）、逐像素重心坐标 + 深度测试、透视正确插值、逐像素光照、三种混合；`PointLight` 与 `shader.light` |
| `texture.go` | CPU `Texture{W,H,Pix}`、`TextureFromImage`/`LoadTexture`/`Fill`、`at(u,v)` 重复寻址 |
| `gltf.go` | `LoadGLTF`（`.gltf`/`.glb`）、节点层级烘进顶点、`RotX(π)` 换到 +Y 向下、baseColor 线性→sRGB、`alphaMode`、`KHR_materials_unlit` |
| `obj.go` | `LoadOBJ`/`ReadOBJ`（v/vt/vn/f、扇形三角化、负索引、`#` 注释） |

```go
hall := gfx3d.New()
hall.Ambient, hall.Light = 0.34, gfx3d.V3(-0.3, -1, -0.95)
hall.Add(&gfx3d.Object{Name: "floor", Mesh: gfx3d.Plane(30, 30, 15, 10), Mat: gfx3d.Material{Texture: ground}})
hall.Add(&gfx3d.Object{Name: "fox", Mesh: statue, Mat: gfx3d.Material{Color: orange}, Pos: gfx3d.V3(0, -0.95, 0), Spin: 0.7})

st := hall.Draw(dst, image.Rect(0, 0, 480, 270), gfx3d.Orbit(gfx3d.V3(0, -3, 0), 0.55, 0.24, 8.6))
// st = {Objects: 11, Tris: 530, Culled: 162, Clipped: 0, Drawn: 361, Pixels: 80474, Occluded: 2426, Batches: 1}
```

七条语义：

- **矩形即视口**：`Draw(dst, rect, cam)` 把世界画进任意矩形。满屏场景与 UI 里 110×94 的转台是同一个调用，
  `Proj` 的 aspect 由矩形的宽高算（D-200）。
- **+Y 向下**，与 2D 一致；`Orbit(yaw=0)` 的相机在 **-Z**，所以"面向观众"的模型朝 -Z（D-201、D-210）。
- **逐像素深度（z-buffer）**：三角形按像素竞争深度，近的赢；一个三角形穿过另一个时结果按像素决定，不再闪。
  代价是一帧要填 480×270 = 129 600 个像素——实测 **1.57 ms/帧**（满屏地面 + 点光源，`BenchmarkDraw480x270`），
  比它替代掉的分批 `DrawTriangles` 更省（D-279）。
- **顶点带 UV**，投影不丢（D-203）；纹理一律最近邻 + 重复寻址（D-206）。
- **背面剔除**在视图空间做（法线朝外才画），`Material.DoubleSided` 关掉它；近平面用 Sutherland-Hodgman 裁。
- **一帧一次上传**：所有三角形画进同一块 CPU 帧缓冲，末了 `WritePixels` + 一次 `DrawImage`，所以 `Batches` 恒为 1；
  没被任何三角形覆盖的像素保持全 0 alpha，因此 3D 能嵌在 UI 面板里而不糊掉底板。`Stats` 报
  `Objects/Tris/Culled/Clipped/Drawn/Pixels/Occluded/Batches`，无头快照与 HUD 读的是同一份数字。
- **混合是材质属性，不是猜的**：`BlendOpaque`（alpha<0.5 镂空，写深度）、`BlendAlpha`（source-over）、
  `BlendAdd`（发光）后两种**测试深度但不写深度**，且整帧先画不透明、再把混合物体按远近排一遍（D-281）。
- **光照逐像素**：环境 + 平行光 + 任意个 `PointLight{Pos,Color,Radius,Intensity}`，点光按 `(1-d/r)²` 平滑衰减到零，
  背面无贡献；没有阴影、没有法线贴图——有法线就用作者法线做平滑着色，没有就退回面法线（D-282）。
- **`Taper` 是雕像的关键**：上下截面不同的棱台，朝 -Y 生长，六面十二三角形。箱子拼出来的是台阶轮廓，
  棱台拼出来的是雕刻（D-207）。

UI 里嵌 3D 用 `ui.Custom`：

```go
box := &ui.Node{Kind: ui.Custom, Name: "exhibit.preview", Rect: image.Rect(18, 92, 128, 186)}
box.OnDraw = func(dst *ebiten.Image, r image.Rectangle) { preview.Draw(dst, r, previewCamera) }
box.Press = func(*ui.Node) { spin += 0.4 }   // Custom 本身不可拾取，想点它要挂 Press
```

`examples/diorama` 是验收手段：一个 480×270 的陈列室，地面 + 基座 + 狐狸雕像 + OBJ 木箱 + **glTF 灯笼 + 灯体内的点光源** + 三个 billboard 余烬，
左侧灯光面板（两个滑块 + 两个开关）、右侧展品面板（三行列表 + 转台预览 + 选中名）、顶栏两个 3D 图标、
底部一行统计；拖空白处转相机、滚轮缩放、Esc 回标题、Enter 进展厅，中间有一层黑场过场。
无头侧 20 条断言（`internal/headlesscheck` 的 `checkDiorama`），与窗口逐字节相同。

**3D 资产是代码的输出**：`internal/gltfmk` 生成 `examples/diorama/assets/lantern.glb`（2 028 B：24 顶点、12 三角形、
16×16 PNG 木格纹理），`make gltf` 复跑，`go test ./internal/gltfmk` **逐字节**比对仓库里的文件——生成器改了不重跑就红（D-285）。
坐标转换是 `RotX(π)` 而**不是镜像**：镜像的行列式为负，叉积反号，正面会被背面剔除整片剔掉。

成本按像素走：480×270 **1.57 ms/帧**，960×540 **5.98 ms/帧**（`BenchmarkDraw480x270` / `BenchmarkDraw960x540`）。
所以"3D 嵌在 UI 里"是这一层的用法，"全屏 1080p 3D"不是（按像素推算 ≈24 ms/帧）。

## 十一、文本、虚拟列表与布局器（`v0.16.0-ui2`）

这一节是"做对话框 / 聊天框 / 200 行背包"真正卡住的三件事。三件都在原有包上加，没有新包、没有新框架。

### 文本层（`pkg/text`）

`text/v2` 负责 shaping（把字符串变成字形序列），**不负责断行**——那是调用方的事。所以"这句话在这个宽度里
怎么折"以前得游戏自己写。现在 `pkg/text` 补上三件周边能力：

| 文件 | 管什么 |
| --- | --- |
| `wrap.go` | `Wrap(s, width) []string`（UAX #14 断行机会 + 禁则）、`MeasureBlock`、`BlockHeight`、`runeWidth`（全局 advance 缓存，键是 `{fontID, rune}`） |
| `rich.go` | `Span{Text,Color}`、`Styled`/`Plain`、`DrawSpans(dst, spans, x, y, width, align, maxLines)`（超出行数补 `…`）、`MeasureSpans`、`SpanLines`、行布局缓存 |
| `chain.go` | `Chain(fonts...)`（字面链，缺字去下一个字面找）、`(*Font).WithFallback`、`Has(r)`、`Missing(s)` |

```go
face, _ := text.LoadFile("font.ttf", 12)
emoji, _ := text.LoadFile("emoji.ttf", 12)
face = face.WithFallback(emoji)          // 主字面没有的字去 emoji 里找

lines := face.Wrap("狐狸在雪地里走了很久，脚下的雪发出细碎的声响。", 180)
for i, ln := range lines { face.Draw(dst, ln, 8, float64(i)*14, color.White) }

// 名字一个颜色、正文一个颜色，宽度 180，最多 4 行，超了补省略号
face.DrawSpans(dst, []text.Span{
    text.Styled("臭包：", gold),
    text.Styled("今晚八点，老地方？", white),
}, 8, 20, 180, text.AlignLeft, 4)

if miss := face.Missing("龘靐齉"); len(miss) > 0 {
    log.Printf("这些东西会画成空心方块: %v", miss)   // 0x9F98 0x9F90 0x9F49
}
```

三条语义：

- **不超宽**：`Wrap` 返回的每一行都不比 `width` 宽，`width <= 0` 时只按 `\n` 切。禁则处理用"把前一个字
  一起推到下一行"实现（D-214），所以宁可少一个字，也不让标点挂在行外被裁掉。
- **不发明字形**：字库里没有的字照画 `.notdef`（空心方块），`Has`/`Missing` 让你能统计和断言（D-215）。
  能被看见的缺失是 bug 报告，被悄悄换成空格的缺失是谜案。
- **行高一致**：`Chain` 保留第一个字面的 `Size`/`LineSpacing`，否则多字面混排会让行高随字变化（两个字面
  尺寸不同就等于每行都换一次行距）。

### 变高列表与网格（`pkg/ui`）

| API | 用途 |
| --- | --- |
| `ui.NewRows(items, font, width, line)` | 一次测完所有行的折行数与高度，存前缀和；`Total()`/`Top(i)`/`Height(i)`/`IndexAt(y)`（二分）/`Visible(y0,y1)` |
| `Node.Kind = ui.List` + `Node.Rows` | 变高列表：滚动按**像素**走（滚轮一格 = `RowHeight` 而不是一行），斑马纹/选中/滚动条照旧 |
| `Node.Kind = ui.Grid` + `Cols/CellW/CellH/Count/DrawCell/PressCell` | 虚拟网格：只画可见行，命中靠算术。200 格背包不是 200 个节点（D-218） |
| `Node.Kind = ui.Field` + `MaxLen`/`Hint` | 单行输入：聚焦后收 `Input.Typed`/`Backspace`，`Changed` 每帧最多一次 |

```go
rows := ui.NewRows(msgs, face, 260, face.LineHeight()+4)   // 行高 = 行盒 + 间隙
log := ui.NewList("chat.log", area, msgs, len(msgs)-1)
log.Rows = rows                       // 有 Rows 就是变高列表
log.ItemSpans = spans                 // 每行的彩色片段
log.Scroll = rows.Total() - float64(area.Dy())   // 滚到底

bag := &ui.Node{Kind: ui.Grid, Name: "bag", Rect: r, Cols: 9, CellW: 14, CellH: 14, Count: 216}
bag.DrawCell = func(dst *ebiten.Image, cell image.Rectangle, idx int) { /* 自己画 */ }
bag.PressCell = func(idx int) { selectItem(idx) }

name := &ui.Node{Kind: ui.Field, Name: "chat.input", Rect: r, MaxLen: 60, Hint: "说点什么…"}
name.Changed = func(n *ui.Node) { w.input = n.Text }
```

三条语义：

- **只画可见的**：`Rows.Visible` 给出可见区间的首行/末行/像素偏移，`drawWrappedList` 只遍历这几行；
  `drawGrid` 从 `Scroll` 与 `CellH` 算可见行。1000 行 / 100 px 视口只访问 ≤ 12 行（有测试守着）。
- **滚动单位跟着模型走**：`Rows != nil` 或 `Grid` 用像素，普通列表用行。同一个滚轮、同一段惯性代码，
  四条分支收在 `pixelScroll`/`wheelStep`/`dragStep`/`maxScroll` 四个小函数里。
- **字段是"末尾追加"**（D-219）：`Input.Typed` 追加到结尾，`Backspace` 删一个 rune，`MaxLen` 截断，
  控制字符（`< ' '`）不入；未聚焦时一律忽略。

### 布局器（`pkg/ui/layout.go`）

| API | 用途 |
| --- | --- |
| `ui.Anchor{H,V,DX,DY}` + `TopLeft … BottomRight` 九宫 | 九种预置锚点，`DX`/`DY` 是相对该锚点的偏移 |
| `ui.Place(area, anchor, w, h) image.Rectangle` | 在 `area` 里按锚点摆一个 `w×h` 的块（超宽时仍贴右，不偷偷居中） |
| `ui.VBox/HBox(area, gap)` + `Next/NextSized/Rest/Cursor` | 行流：按顺序切带宽/带高，`gap` 只加在已有元素之后 |
| `Theme.Inset(area)` | 面板内边距（主题度量），过小退化为一个点而不是负矩形 |

```go
body := image.Rect(8, 52, 472, 212)
flow := ui.VBox(body.Inset(6), 3)
flow.Next(12)                     // 标题栏
left := flow.Rest()               // 剩下的全给左边
hint := ui.Place(body, ui.BottomCenter, body.Dx()-40, 14)   // 底部居中一条
```

语义：**没有 `Node.Anchor` 字段**（D-220）。锚点是函数，不是节点的属性：节点本来就相对父节点定位，
窗口也不会 resize，再加一层约束只会得到半套 flexbox。

### 第四个页签（`examples/uilab -tab 3`）

一页聊天：左侧"狐狸邮箱"窗口里是变高日志（发送者金色、自己灰、长消息换三行、故意混了三个缺字），
底部输入框 + 发送按钮（Enter 也发）；右上 200 行联系人（虚拟化，滚轮按行），右下 216 格背包
（虚拟网格，点击选格）。整页的矩形都来自 `VBox`/`Rest`/`Theme.Inset`，没有一串手写坐标。

无头侧 12 条断言（`checkChat`）：开页即有历史、控件齐全、点输入框拿到焦点、打字进字段、发送只加一条、
发送清空字段、点格子选中、200 行列表滚得动（像素证据）、滚动后点击选到后面的联系人、日志滚得动、能抓帧。
