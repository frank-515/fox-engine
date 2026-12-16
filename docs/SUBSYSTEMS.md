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

### `pkg/ui`：一层薄包装

```go
u := ui.New(ui.Config{Face: font.Face(), Width: 480, Height: 270})
m := u.NewMenu("暂停", []ui.Item{
    {Label: "继续", OnPress: resume},
    {Label: "静音", OnPress: toggleMute},
})
m.Show(); m.Move(1); m.Confirm()
u.Update(); u.DrawPlain(dst)
```

- **是**：一个根容器 + 一个从游戏字体长出来的主题 + 一个菜单（标题 + 若干行，键盘/鼠标共享高亮）。
- **不是**：不是状态机、不暂停世界、不做窗口/滚动/输入框的封装（需要时用 `EbitenUI()` 逃生口）。
- 布局坐标系 = 逻辑分辨率（480×270），不是窗口像素：ebitenui 按传入图像的坐标布局，而引擎传的就是逻辑画布。
- 主题只换"字体槽"（`DefaultFace`、按钮、标签、文本、输入框、多行文本），九宫格与状态色沿用 basic-dark。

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
