# 验收清单（v0.10.0-headless）

这一份是"你点名的 12 项，逐项做了什么、证据是什么、怎么自己复跑"。
所有数字都是本机实测（Apple M1 Pro / macOS 27.2.1 / Go 1.26.1），不是估算。

前置约定（每条命令都要加，否则默认 cgo 会撞上本机 CommandLineTools 的老链接器）：

```bash
export CGO_ENABLED=0
```

一条命令跑全部：`make check`（gofmt + vet + test，35 个包全绿）。

| # | 缺口 | 状态 | 落在哪 |
| --- | --- | --- | --- |
| ① | 精灵帧动画 | 完成 | `pkg/anim` |
| ② | 单向平台 / 斜坡 | 完成 | `pkg/physics`（`Slope`/`SurfaceAt`/`OneWay`/`StepUp`） |
| ③ | 关卡切换编排 | 完成 | `pkg/scene` |
| ④ | 字体 7.3 MB 未子集化 | 完成 | `tools/subset-font.py` + `make font` |
| ⑤ | 刚体物理（box2d） | 完成 | `pkg/physics/rigid.go` + `pkg/physics/box2d` |
| ⑥ | 等距 / 自由相机 | 完成 | `pkg/camera`（`Projection`/`Rotation`） |
| ⑦ | 存档 | 完成 | `pkg/save` |
| ⑧ | 视差背景 | 完成 | `pkg/parallax` |
| ⑨ | 视觉回归 | 完成 | `internal/visreg` + 3 张基线 |
| ⑩ | 自动 playtest | 完成 | `pkg/playtest` + `internal/playtest` |
| ⑪ | `-race` 可用 | 完成 | `Makefile` 的 `race` 目标 |
| ⑫ | 第二个示例 | 完成 | `examples/platformer` |
| ⑬ | 横版"地面闪" + "物体穿模" | 完成 | `pkg/render`、`pkg/parallax`、`pkg/physics`、`examples/platformer` |

---

## ① 精灵帧动画

`pkg/anim`。两个类型：`Clip{Name, Frames, FPS, Loop}` 是"一段帧序列"，`Set` 是"一组片段 + 当前状态"。

- `Set.Play(name)` 幂等：同名再调不重置（每帧无脑调 Play 不会把动画锁在第一帧）。
- `Set.Replay(name)` 强制从头播；`Set.Update(dt)` 推进；`Set.Index()` 取当前帧号；`Set.Frame()` 直接取 `Src` 矩形喂给 `render.Sprite.Src`；`Set.Done()` 判断非循环片段是否播完；`Set.SetSpeed(k)` 变速（受击慢放、跑步加速）。
- 没有绘制：`pkg/anim` 不 import ebiten，画面全靠 `render` 那一条通路。

证据：`pkg/anim` 9 个测试。示例里 `examples/platformer/art.go` 用 `foxStrip()` 生成 4 帧 16×16，`animClips()` 组出 `idle`/`run`，`game.go` 按速度切状态。

```bash
CGO_ENABLED=0 go test ./pkg/anim/ -v
```

## ② 单向平台 / 斜坡 / 台阶

`pkg/physics`，四个字段和一条规则：

- `OneWay`：从上方落下时阻挡，其余方向一律穿过。`prevBottom > o.Y+0.5` 才算"从上面来"，所以"跳上去"和"已经在平台里"是两件事。
- `DropThrough`：一个秒级倒计时，>0 期间忽略单向平台——"按住下 + 跳"穿下去，`Step` 自己递减。
- `Slope`（dy/dx）+ `SurfaceAt(x)`：斜坡在水平移动时**不是墙**（跳过），只在竖直求解时把脚贴到表面高度。正斜率以左上角为高锚点、负斜率以右上角为高锚点，一个公式两个方向。
- `SlopeRise() = |Slope| * W`：这条斜坡越过多少高度。**若 rise > 方块自身高度，坡面会跑出碰撞体**——关卡编排错误，`examples/platformer` 的 `slopeCheck()` 在载入时检查并报错。
- `StepUp`：走路的台阶辅助。被挡住时，如果脚下有支撑、目标位置在 `StepUp` 高度内是空的，就抬腿走上去（一单位一单位地试，取最小抬升）。没有它，斜坡顶端接平台就是一道隐形墙。

证据：`pkg/physics` 44 个测试，其中 `stepup_test.go` 7 个（走上 4 单位台阶、只抬最少高度、12 单位墙拒绝、默认关闭、悬空不许爬、头顶有天花板拒绝、斜坡接平台能上去），`tunnel_test.go` 4 个，`platform_test.go` 覆盖单向/斜坡。

```bash
CGO_ENABLED=0 go test ./pkg/physics/ -run 'Slope|OneWay|StepUp' -v
```

## ③ 关卡切换编排

`pkg/scene`。`Transition{OutTime, InTime}` + `Phase`（`Idle`→`FadingOut`→`Swapping`→`FadingIn`→`Idle`）+ `Loader` 接口（只要两个方法：`LoadScene(name)`、`ReleaseScene(name)`，所以它不认识 `assets`）。

- `Go(name)` 只登记请求，真正换场景发生在淡出结束那一帧：先释放旧场景、再加载新场景、再淡入。
- `OnSwap(func(string) error)` 挂钩、`OnError` / `LastError()` 收集失败、`SetCurrent(name)` 让引导（bootstrap）时不算一次切换。
- 踩坑记一笔：淡出完成判断必须带 `timeEps = 1e-9`，12 帧 × 1/60 累加起来会差一点点，用 `>=` 会永远不 swap。

证据：`pkg/scene` 7 个测试。示例里走出 `exitX` → 淡出 → 换关卡（`hills` ⇄ `cave`）→ 淡入，同时存档。

```bash
CGO_ENABLED=0 go test ./pkg/scene/ -v
```

## ④ 字体子集化

`tools/subset-font.py`（fonttools 4.69.1），字符集 = ASCII `0x20–0x7E` + GB2312 一级汉字（`0xB0A1–0xD7F9`）+ 常用标点 + `--extra` + **`--scan DIR`**（遍历 `.go/.json/.md/.tmx/.txt/.yaml/.yml`，把仓库里真正出现过的字都收进来）。子集化保留 `layout_features=["*"]`、`name_IDs=["*"]`（OFL 许可要求）、`notdef_outline=True`。

| | 之前 | 之后 |
| --- | --- | --- |
| 字体文件 | 7 316 996 B | **741 120 B / 3 919 字** |
| `examples/topdown/assets` | 7.8 MB | **840 KB** |
| `dist/game.pak` | 1.9 MB | **324 KB**（源的 35%） |

全量字体移出素材目录（`tools/font-src/`，已 `.gitignore`），`make font` 重新生成；`PYTHON=/tmp/fontenv/bin/python` 是因为本机 `pip3 --user` 被禁。

```bash
make font && make pak && ls -l dist/game.pak
```

## ⑤ 刚体物理（box2d）

选型是 `oliverbestmann/box2d-go v0.1.1`——**纯 Go**（ccgo 把 Box2D v3 的 C 翻成 Go），`grep 'import "C"'` 无命中，所以 `CGO_ENABLED=0` 也能用，这是关键。

分两层，因为分层规则禁止兄弟包互引：

- `pkg/physics/rigid.go`：契约，不含后端。`ShapeKind`（Box/Circle/Poly）、`Shape` + `BoxShape/CircleShape/PolyShape`、`RigidDef`、`Rigid` 接口、`RigidWorld`（`Add/Step/Bodies/Count/Close`）、`RigidContact{Begin/End/Hit}`（`Kind` 加了第四个值 `Hit`，带 `Speed` 与撞击点）。
- `pkg/physics/box2d`：适配器（`pkg/a/...` 可以 import `pkg/a`，规则不破例）。`Config{Gravity,SubSteps,DisableSleep,MaxSpeed}`、`World.Add/Step/Bodies/Count/Stats/Close`、`Body.Position/SetPosition/Angle/Velocity/ApplyImpulse/Mass/Awake/Data`。
- `pkg/physics/box2d/debug.go`：把 Box2D 的 `DebugDraw` 回调转成线段，喂给本地 `Wire` 接口（`debugdraw.Drawer` 结构化满足，不需要互相 import）。

两处与 AABB 空间**不同**，都写在包注释里：圆心定位（AABB 是左上角）、Y 轴不翻转（正重力向 +Y = 屏幕向下）。

证据：12 个测试（落地静止、restitution 反弹、Sensor 一进一出且不阻挡、Hit 带速度与点、销毁后安全、六边形落地、**同场景两次构建 180 步后逐位相同**、Mask 不交无接触、同冲量轻者更快且静态体不动、300 箱 180 步全有限、Close 后 Step 安全、线框出 ≥20 条线）。

性能（`-benchtime 60x`）：

| 场景 | 每步 | 占 16.6 ms 帧预算 |
| --- | --- | --- |
| 300 箱 | **0.574 ms** | 3.4% |
| 300 箱 + 1000 子弹 | **2.714 ms** | 16% |

另有 `examples/crates`（物理沙盒，不是第三个示例游戏，是验证台）：4 个静态体 + 20 箱 + 2 球，`FOX_WIRE=1` 开线框，`FOX_CAPTURE` 抓帧。

```bash
CGO_ENABLED=0 go test ./pkg/physics/box2d/ -v
CGO_ENABLED=0 make bench            # 含 BenchmarkStep300 / BenchmarkStep300Plus1000Bullets
CGO_ENABLED=0 make run-crates       # 或 make shot-crates 抓帧
```

## ⑥ 等距 / 自由相机

`pkg/camera` 加 `Projection`（`Ortho` / `Iso`）+ `Rotation` + `IsoRatio`（默认 `0.5`，也就是 2:1 等距）。

- 一个 `matrix()` 统一构造"缩放 → 旋转 → 等距 → 平移"，`GeoM` 与 `ScreenToWorld` 真矩阵求逆共用它，不会出现"画得对、点不准"。
- `ViewRect()` 用反变换取四个角再求 AABB，所以旋转/等距视口下的剔除仍然正确。
- `Billboards()` / `WorldMatrix(p)` 实现 `core.Projector`：精灵仍立在世界上（等距下是"西班牙式"立牌），`pkg/render` 在 `Projector && Billboards()` 时把精灵自己的世界矩阵叠上去。
- 关掉 `Projection=Iso` 就是普通正交；`Rotation=0` 就是固定视角。"非固定视角"因此是**一个相机的三个参数**，不是三套相机。

证据：`pkg/camera` 17 个测试（`iso_test.go` 专测投影、反变换、视口 AABB、billboard 矩阵）。

```bash
CGO_ENABLED=0 go test ./pkg/camera/ -v
```

## ⑦ 存档

`pkg/save`：`Write` / `WriteBytes` 走"临时文件 + `Sync` + `Chmod 0644` + `Rename`"，断电也不会留半个文件；`Load` 把 `ErrNotExist`（第一次玩）和"文件坏了"分开；`Exists` / `Remove` / `Dir(app)` / `Path(app)` 走 `os.UserConfigDir()`。

证据：8 个测试。示例里每次切关卡写一份（`FOX_NO_SAVE=1` 关掉，抓帧用）。

```bash
CGO_ENABLED=0 go test ./pkg/save/ -v
```

## ⑧ 视差背景

`pkg/parallax`：`Layer{Image, Factor, Y, Scale, RepeatX, RepeatY, Alpha, Tint, ParallaxY}` + `System.Add/Len/Layers` + 纯函数 `Offset`/`wrap` + `Draw(dst, camX, camY, viewW, viewH)`。

踩坑：最初平铺循环里复用同一个 `DrawImageOptions`，`GeoM` 累加导致整层跑出屏；现在每块 tile 复制 base options。另一个坑就是⑬里的像素对齐。

证据：6 个测试。示例三层（因子 0 / 0.2 / 0.5）。

```bash
CGO_ENABLED=0 go test ./pkg/parallax/ -v
```

## ⑨ 视觉回归

`internal/visreg`（CLI）：`-want/-got/-out/-json/-tolerance(默认2)/-max-diff(默认0.001)/-quiet`。差异像素涂洋红写 diff PNG，退出码 0/1/2。

三张基线在 `docs/img/baselines/`，`make baseline` 重生成，`make visreg` 比对：

```bash
CGO_ENABLED=0 make baseline   # topdown 72 帧 / platformer 200 帧 / crates 240 帧
CGO_ENABLED=0 make visreg
# ok: 480x270 identical (129600 px)   ← 三条都是这句
```

**让视觉回归真正成立的关键改动**：`engine.Config.Deterministic`（时钟喂常量 `FixedStep` 而不是真实 dt）。没有它，同一份代码两次抓帧会有几十像素的随机漂移，比对毫无意义。

- `platformer`：两次抓帧 129600 px 完全一致。
- `topdown`：要同时 `FOX_DET=1 FOX_DEBUG=0 FOX_HUD=0`（`pkg/debug` 的帧面板画的是真实时间，本身就是变量）。

## ⑩ 自动 playtest

两层：`pkg/playtest`（`Report` 扁平 JSON + `Minimums` + `Check() → []Violation`，纯逻辑，7 个测试）和 `internal/playtest`（CLI，默认阈值 `min-frames 280 / distance 300 / shots 20 / broken 1 / damage 5 / entities 100 / fps 20`）。

驱动在示例里：`examples/topdown/bot.go`，`FOX_PLAYTEST=<dir>` 打开、`FOX_PLAYTEST_FRAMES` 调长度；8 方向 × 45 帧固定路线、每 9 帧开火，跑完写 `playtest.json` 再 `os.Exit(0)`。

实测 300 帧：535 单位位移 / 34 发子弹 / 破坏 6 / 伤害 13 / 209 实体 / 49.5 fps → `internal/playtest` 判 ok。

```bash
CGO_ENABLED=0 make playtest && cat dist/playtest/playtest.json | head -20
```

## ⑪ `-race` 可用

两个独立的坑，都解决在 `Makefile` 的 `race` 目标里：

1. `CGO_ENABLED=1` 时默认用 `/Library/Developer/CommandLineTools` 的老 `ld`，读不了 Xcode SDK 的 `.tbd`，报 `tapi error: malformed file`。解法：`SDK=$(xcrun --sdk macosx --show-sdk-path)`，把 `SDKROOT` / `CGO_CFLAGS` / `CGO_LDFLAGS` 都指到 `-isysroot $SDK`。
2. `-race` 会打开 `checkptr`，而 box2d-go 的 unsafe 指针算术合法但不合 `checkptr` 的口味，直接 `fatal error: checkptr: pointer arithmetic result points to invalid allocation`。解法：只给这一个包关掉检查 `-gcflags="$(BOX2D)=-d=checkptr=0"`。

```bash
CGO_ENABLED=0 make race      # 切 cgo + Xcode SDK + checkptr 例外，35 个包全 ok、无 FAIL
```

## ⑫ 第二个示例（横版）

`examples/platformer`，**全程序化美术，零素材文件**（`art.go` 里 `solid()` 1×1 白图、`gradient()`、`hills()`、`foxStrip()` 4 帧 16×16）。

覆盖到的引擎件：`anim`（idle/run）、`physics`（重力 900、跑速 110、跳 260、土狼时间 0.08、跳跃缓冲 0.10、单向平台、斜坡、台阶）、`scene`（走出 `exitX` 切关）、`save`（切关存档）、`parallax`（三层）、`render`（y 排序 + 像素对齐）、`camera`（跟随 + 边界）、`feedback`（可选）。

"通用"的实证：俯视示例和横版示例**没有共享任何玩法代码**，共享的是引擎包；两个示例的相机是同一个结构体，参数不同。

```bash
CGO_ENABLED=0 make run-platformer   # 手动玩：A/D 或 ←→ 跑，空格/W/↑ 跳，S/↓ 穿单向平台，R 清存档
CGO_ENABLED=0 make shot-platformer  # 抓一帧到 dist/capture-platformer/
```

---

## ⑬ 横版"地面会闪"与"物体穿模"

这两条是你上手玩之后点出来的，原因各不相同，都不是"看起来的小毛病"。

### 闪：相机的小数位移

复现方式是抓连续两帧逐像素比：静止时两帧 129600 px 完全一致，说明不是"静止也闪"；但 `scene.json` 里 `camera.pos` 是 `373.571 / 375.405 / 377.238` 这种小数——相机平滑跟随产生非整数平移，方块边缘落在半像素上，Ebiten 的过滤把一条边摊到两列，地面砖缝就一开一合。

三处修：

1. `pkg/render`：新增 `Renderer.Snap`（默认开）。相机矩阵乘完之后调 `snapTranslation(&op.GeoM)`——反解线性部分，**只有纯平移相机**才把平移量 `math.Round` 到整像素；旋转/缩放/等距一律跳过（不能为了消闪把等距网格也拽偏）。billboard 分支不参与。
2. `pkg/parallax`：瓦片尺寸是整像素时，每块 tile 的位置也取整（`nearlyInt` 判断），否则只会造成间距不均。
3. `pkg/camera` 平滑跟随本身不动——闪是**采样**问题，不是**运动**问题。

证据（实测两帧的色块边界）：地面那一行所有边界位移都是 **整数 2 px**（20→18、160→158、180→178、400→398），没有半像素过渡；视差层按因子位移 1 px。`pkg/render/snap_test.go` 4 组测试锁住几何。

### 穿模：三个不同的原因

1. **高速穿透**（子弹打薄墙、快落穿薄平台）：`Space.Move` 现在把位移按 `maxSubStep = 4` 切片，每片重新取脚底高度再解算；整段没有被推开时最后**精确赋值**成 `before+delta`，消除累加漂移。4 单位 = 8px 平台的一半，穿透是"不可能"而不是"不常见"。测试 `tunnel_test.go`：1000 单位/秒落 8px 平台必须停在 y=200；20 单位/步撞 4px 墙必须停住；无阻挡位移必须逐位相等。
2. **斜坡表面跑出碰撞体**（数据错）：旧关卡里 `slope 0.5 × 宽 100 = 落差 50 > 块高 30`，坡面右端跑到地面块下面，狐狸走上去就被贴到画面外——看起来就是"陷进地里"。现在 `SlopeRise()` 让这种数据可判，`slopeCheck()` 在载入时报错；两个关卡按"rise ≤ 高度"重写。
3. **美术与碰撞不一致**（画矩形、碰梯形）：斜坡以前按矩形精灵画，碰撞是楔形，两者天然对不上。现在示例里的 `terrain` 层（`examples/platformer/terrain.go`）用 `vector.Path` + `DrawTriangles` 按**同一组角点**（`block.corners()` 由 `SurfaceAt` 推导）填梯形，并沿可走边画 2 单位草线；平地也加了同一条草线（`groundCap`），所以坡道和平台边缘长得一样。

最后一处细节值得记：斜坡顶端接平台时，脚是按**身体中心**贴到坡面的，所以前缘会先撞上平台的侧壁——差 slope×半宽 ≈ 3 px 的隐形墙。这就是 `StepUp`（②）存在的原因，示例里给狐狸 6 单位。

![斜坡：楔形美术 + 草线，和碰撞面同一组角点](img/phase9-ramp.png)

现场验证：

```bash
CGO_ENABLED=0 make run-platformer
# 走完整张图（约 1360 单位）→ 自动切到 cave → 再走到 1200 → 回到 hills
CGO_ENABLED=0 FOX_AUTO=run FOX_CAPTURE=/tmp/lv FOX_CAPTURE_FRAME=900 go run ./examples/platformer
python3 -c "import json;d=json.load(open('/tmp/lv/scene.json'));print(d['world']['level'],d['world']['player'])"
```

---

## ⑭ 无头测试台 + MCP 完整控制（P10）

**做了什么**

- `pkg/engine` 新增手动步进：`Prepare()` / `Step(dt)` / `Render()` / `Buffer()`；`gameLoop` 变成薄适配，
  所以窗口和脚本用的是同一套循环（`Step` 顺序：输入 → 逻辑 → 绘制）。
- `pkg/headless`：`World` 接口 + 12 个命令（`hello ping step input press hold state sprites frame actions reset quit`）
  + `Session`（安全边界：`step` 上限 20 万、panic 转错误、坏行不致死不吞 `quit`）+ `Client`（按 `id` 对齐回复）+ `Raw`（故意发坏行）。
- `cmd/fox-headless`：`SetWindowVisible(false)` 的隐形窗口宿主，命令在 `Update` 里排空，
  `-game platformer|topdown`、`-auto`、`-tps`、`-visible`、`-quiet`、`-assets`、`-hud`。
- 两个 demo 拆成 `main.go` + `game/` 子包，`NewWorld` 由窗口版和无头版共用；`WorldOptions` 把
  `Deterministic` / `TrackSprites` / `HotReload` / `NoAudio` / `HUD` 做成显式开关。
- `pkg/input.Scripted`：脚本化输入源（按下/松开/手柄，行为和真实键盘一致，含 `JustPressed`）。
- MCP：`internal/mcpserver/tools_headless.go` 12 个 `fox_headless_*` 工具（单例会话、按需重建、stderr 尾巴、120s 超时、`quit`→`Kill`）。

**证据（2026-12-16 实跑）**

```
$ make headless-check
ok    determinism: frame 200 is byte-identical across processes
ok    reset: rewinds to frame 0 and replays to the same digest
ok    input: a tap lifts the player          （y 224 -> 206.08, grounded false）
ok    input: hold is stronger than a tap
ok    frame: a directory path also writes scene.json
ok    errors: a broken line does not kill the session
ok    parity:platformer: frame 200 is byte-identical to the window
ok    parity:topdown: frame 72 is byte-identical to the window
all checks passed        ← 25 条
```

"逐字节相同"是真的字节：`3521 B` 那类"差不多"不算；两条 parity 是 `bytes.Equal` 比出来的，
平台示例第 200 帧 3512 B、sha256 前 16 位 `9ea681973e866596`。

**过程中修掉的两个真问题**

1. **只步进不渲染 → 残影**：`Step` 只跑逻辑、`Frame()` 才画，会让模块 `Push` 的精灵堆在队列里
   （`renderer.queued=4000`），画面出现狐狸残影、与窗口版差 2.9128%。修法：`Step` 每帧都 `Render()`。
2. **时钟丢步**：`1/60` 二进制不精确，70 帧只跑出 59 个固定步。`pkg/core` 加 `stepEpsilon=1e-9`，
   并加测试钉住"5000 帧每帧恰好 1 步"。

**怎么复跑**

```bash
make headless-check        # 25 条（最后两条要能开窗口）
make headless-check-fast   # 23 条，无显示环境
make headless              # 手工敲 JSON：step / press jump / state / frame
```

---

## ⑮ 画面层级 + 交互回放 + 截图反馈（P11）

**目标**：让 AI 不只看得到一张图，还能**解释**这一帧是怎么叠出来的、**点中**画面里的东西、
**一边打一遍拍**、并且能**量化**"改了没有"。这是"AI 原生开发"缺的最后一段：之前只能看像素，
说不清"这个像素底下是谁"，也没法把"按一下跳、等 6 帧"变成一次原子调用。

**做了什么**

- `pkg/render/screen.go`：`screenRectOfTexture` / `screenRectOfWorld`，把最终矩阵（`op.GeoM`）换算成画布 AABB。
- `pkg/render`：`SpriteInfo` 增 `screen [4]float64`；`Draw` 在 blit **之前**用同一份矩阵 `record`；剔除分支用
  相机矩阵投影 `world bounds` 近似（保留"它本来会在哪"）。旋转精灵取外接矩形（刻意的：点狐狸中间不该落进腿缝）。
- `pkg/headless/hierarchy.go`：`Node` / `Layer` / `CameraInfo` / `Hierarchy` 纯数据类型、`GroupLayers`（层卷起来只
  有一个实现，世界算错了也不会和节点表对不上）、可选接口 `Hierarchical`、`Node.Point`、`DefaultPickLimit=8`。
- `pkg/headless/clip.go`：`Clip`（`Validate` 越界报错、`MaxClipScale=16`）、`crop`（**最近邻**手写循环）、
  `Diff`、`Session.pixels/diffFrames`。
- `pkg/headless`：新命令 `hierarchy` / `pick` / `shot` / `diff`；`shot` 的 `script` 复用 `Request`
  （只允许 `step`/`press`/`hold`/`input`，`quit` 与 `frame` 一律拒绝）。
- 两个 demo 各写一份 `Hierarchy()`（`pkg/headless` 不 import `pkg/render`，`internal/archtest` 的子系统互引规则）；
  `headlessSprites` 补 `Order`（= 切片下标，渲染器就是按绘制顺序记录的）与 `Screen`。
- MCP 新增 4 个工具：`fox_headless_hierarchy` / `pick` / `shot` / `diff`（`shot` 默认把 PNG **内联**返回，
  模型看不见文件路径）。工具总数 31 → **35**，provider 仍是 9。
- `internal/headlesscheck`：25 → **44** 条（新增 21 条：层级 6、拾取 4、回放截图 5、差分 6）。

**证据（2026-12-16，Mac mini，实跑）**

```
$ ./dist/fox-headless -game platformer -quiet     # step 120 → hierarchy
hierarchy: sprites 20, drawn 9, culled 11, layers [(-1,5),(0,15)]
camera: ortho at (240,135) zoom 1 rotation 0 view [0,0,480x270]
node  5 'fox' layer 0 world [231,224,16x16] screen [263,224,16x16]   ← 相机跟随，两套矩形不同

$ pick x=24 y=230    → [(5,'fox',224)]
$ pick x=240 y=200   → [(2,'block',200)]

$ shot script=[press jump, step 6] clip=80x60@3
   → 240x180, 949 B, sha 706d7ec9193b7986, ran 6, state.player [24, 206.0833]   ← 起跳生效

$ diff 同帧 vs 自身        → changed 0
$ diff 跳起 6 帧 vs 同帧   → changed 176 / 129600 (0.136%), maxDelta 194, box [26,207,11,32]
```

MCP 侧（`/tmp/drive.py`，`initialize` → 4 个新工具 → `stop`）：`fox_headless_shot` 返回 1 个 `image/png` 内联块
（`320x240, 1019 B, sha c7964c8e5eb52b2e`），`fox_headless_diff` 对一张完全不同的旧参考图给出
`1273/129600 (0.982%), box [5,7,471x263]`——说明比较逻辑对"整张都不一样"也不会崩。

**过程中修掉的两个实现级 bug**

1. `Request` 里 `X, Y float64 \`json:"x,omitempty"\`` —— Go 的字段组**共享同一个 tag**，`x`/`y` 在 `encoding/json`
   里重名而被整体丢弃：`pick` 永远拿到 (0,0)、返回 0 命中。拆成两个独立字段，注释写明原因。
2. `ebiten.Image.ReadPixels` 在 v2 **没有返回值**，按 `if err := ...` 写直接编译失败；改为直接调用 + nil 兜住。

**怎么复跑**

```bash
make headless-check        # 75 条（最后三条要能开窗口）
make headless-check-fast   # 59 条，无显示环境
make headless              # 手工敲：hierarchy / pick x=24 y=230 / shot / diff
```

---

## ⑯ 生命周期：关闭、退出、重开（v0.12.0）

审计报告见 `docs/AUDIT.md`。这一节只放"能被机器判定的"那部分。

| # | 断言 | 证据 |
| --- | --- | --- |
| 1 | `Close` 按**逆 Init 顺序**执行，且只执行一次 | `pkg/engine` · `TestCloseRunsInReverseInitOrder` / `TestCloseIsIdempotent` |
| 2 | 关闭后再 `Step` 返回 `errClosed`（粘性） | `TestStepAfterCloseReportsClosed` |
| 3 | 没跑过就关闭是安全的 | `TestCloseBeforePrepareIsSafe` |
| 4 | 一个模块的 Close 报错不阻止其它模块关闭 | `TestCloseErrorsAreJoinedAndDoNotBlock` |
| 5 | 晚加模块只 Init 它自己（不再全员重跑） | `TestLateModuleInitsOnlyItself` |
| 6 | 模块 panic → 粘性错误 → 仍然 Cleanup | `TestPanicBecomesStickyErrorAndStillCloses` / `TestDrawPanicIsRecoveredToo` |
| 7 | `CrashOnPanic` 时 panic 原样逃出（给 fuzz 用） | `TestCrashOnPanicEscapes` |
| 8 | Init 失败只跑一次，失败的模块也会被 Close，后面的模块不会被 Init | `TestInitErrorIsStickyAndClosesTheBrokenModule` |
| 9 | 一次性的 voice 播完会被 Close；`Play` 剪枝也关；`System.Close` 全关 | `pkg/audio` · `TestFinishedVoiceIsClosed` / `TestPruneOnPlayClosesAsWell` / `TestSystemCloseClosesEverything` |
| 10 | 没有 `Closer` 的 voice 也不会炸 | `TestVoiceWithoutCloserIsFine` |
| 11 | 5 次 reset 不漏 goroutine（修复前 4 → 14） | `examples/topdown/game` · `TestResetReleasesTheWatcher` |
| 12 | 20 次 reset 后与全新世界同帧 | `headlesscheck` · `reset: twenty resets leave the same frame as a fresh world` |
| 13 | `quit` 后退出码是 **0** | `headlesscheck` · `exit: quitting is a normal end, not a failure` |
| 14 | 300 MiB 的 pak 条目在读完之前被拒 | `pkg/pak` · `TestOpenRefusesAnOversizedEntry` |

**怎么复跑**

```bash
CGO_ENABLED=0 go test ./pkg/engine/ -run 'Close|Panic|Late|InitError' -v
CGO_ENABLED=0 go test ./pkg/audio/ -run 'Close|Prune|Finished|Voice' -v
CGO_ENABLED=0 go test ./examples/topdown/game/ -run 'Reset|Close' -v
CGO_ENABLED=0 go test ./pkg/pak/ -run 'Oversized' -v
make headless-check        # 75 条
```

---

## ⑰ UI 控件层（v0.13.0）

要求原文：「先补 UI 层级（让菜单也可拾取、可点），至少让这个引擎能够达到可用水平的 UI 设计支持，
并做一个复杂 demo 展示这个。」

| # | 断言 | 证据 |
| --- | --- | --- |
| 1 | 控件层**不读设备**：只吃 `ui.Input`，窗口/测试/无头各喂一份 | `pkg/ui` · `node.go` 无 `ebiten/inpututil` 引用（`go list -deps` 可验） |
| 2 | 面板与文字**不可拾取**，只有按钮/开关/滑块/选项可拾取 | `TestPickSkipsPanelsAndLabels` |
| 3 | 后加的控件赢得共享区域；被隐藏的不可拾取、不可聚焦 | `TestPickPrefersTheTopmostControl` / `TestHiddenAndDisabledNodes` |
| 4 | 按钮在**抬起**时触发，按下不触发；移出后在别处松开不触发 | `TestClickPressesOnRelease` / `TestClickOutsideReleasesNothing` |
| 5 | 滑块按下即定位，跟随拖动并夹紧在 0..1 | `TestSliderDragMapsThroughTheVisibleTrack` / `TestSliderValueClampsAndFiresChanged` |
| 6 | 滑块的点击映射与绘制共用同一条轨道（点中点 = 50%） | `TestSliderDragMapsThroughTheVisibleTrack` 断言 `sliderTrack()` |
| 7 | `Changed` 只在值真的变化时回调（同一点连点两次不重复触发） | `TestSliderValueClampsAndFiresChanged` / `TestNudgeStepsAndClamps` |
| 8 | 开关的方向键是定向的（右=开、左=关） | `TestNudgeStepsAndClamps` |
| 9 | 键盘焦点循环，`FocusOn` 按名字定位；失败不移动焦点 | `TestKeyboardFocusWraps` / `TestFocusOnByName` |
| 10 | 模态组拦住下层：点击与键盘都进不去；清掉后恢复 | `TestModalBlocksEverythingOutsideIt` |
| 11 | toast 到帧数自动消失；空场景一切操作安全 | `TestToastExpires` / `TestEmptySceneIsSafe` |
| 12 | 无控件世界对 `ui` **报错**而不是回空列表 | `pkg/headless` · `TestUIWithoutSupportIsAnError`；`headlesscheck` · `ui: a sprite-only world refuses to list widgets` |
| 13 | `ui` 按绘制顺序列出，`limit` 截断但 `count` 是全量 | `TestUIReportsWidgetsInDrawOrder` / `TestUILimitTruncatesButCountStaysWhole` |
| 14 | `click` 报告命中控件、新值、焦点，并**恰好步进一帧** | `TestClickReportsTheWidgetAndStepsAFrame` / `TestClickCarriesTheWidgetValue` |
| 15 | 点空不是错误（`hit` 为空）；控件的错会变成失败命令 | `TestClickOnNothingIsStillOK` / `TestClickErrorBecomesAFailedCommand` |
| 16 | `hover` 只移指针，报告指针下的控件，也步进一帧 | `TestHoverMovesThePointerAndStepsOnce` |
| 17 | 脚本里可以 `click`/`hover`，未知 verb 报错并列出允许项 | `TestRunScriptClicksAndHovers` / `TestRunScriptRejectsAnUnknownVerbByNamingTheAllowedOnes` |
| 18 | 端到端：点页签换页、点选项行改值、点空无副作用、悬停有回应 | `headlesscheck` · `ui:` 前 8 条 |
| 19 | 弹窗：打开后焦点落在"取消"，下层点不穿，取消后原页仍在 | `headlesscheck` · `ui: reset opens…` / `ui: the page behind a dialog cannot be clicked` / `ui: cancelling leaves the page as it was` |
| 20 | **任意两个可聚焦控件不重叠**（footer 三按钮曾经叠在一起） | `headlesscheck` · `ui: no two controls overlap` |
| 21 | UI 页第 20 帧：窗口版与无头版**逐字节相同** | `headlesscheck` · `parity:uilab: frame 20 is byte-identical to the window` |
| 22 | 视觉基线：`docs/img/baselines/uilab.png` 逐像素一致 | `make visreg`（7 张基线全部 129600 px 一致） |

**怎么复跑**

```bash
CGO_ENABLED=0 go test ./pkg/ui/ -v              # 30 个测试（树/窗口/列表/槽位/拖放/主题/菜单）
CGO_ENABLED=0 go test ./pkg/headless/ -run 'UI|Click|Hover|Script' -v
make headless-check                              # 75 条，其中 ui: 13 条
make shot-ui                                     # 四张证据图（三页 + 弹窗）
make visreg                                      # 含 uilab 基线
```

页面证据图：`docs/img/ui-audio.png`、`docs/img/ui-video.png`、`docs/img/ui-dialog.png`。

---

## ⑱ 浮动窗口与一套 UI API（`v0.14.0-ui`）

要求原文：「把 pkg/ui 两套合成一套 API……滚动物理 + 列表控件……UI 主题 token 化。这三个都做。以及：
提供更多基础控件，并分离控件和外头的包装。让这套东西能够支持浮动窗口等常见游戏 UI 类型，
列举并实现在一个复杂 demo 中，类似我的世界附魔台 UI。」

| # | 断言 | 证据 |
| --- | --- | --- |
| 1 | 只有**一套**入口：`Scene` + `Node`；`ui.New`/`EbitenUI`/`Palette` 已不存在，ebitenui 依赖被移除 | `go doc ./pkg/ui`；`go list -deps ./pkg/ui` 里没有 `ebitenui` |
| 2 | 子节点矩形**相对父节点**；`Scene.Abs`/`Walk`/`WalkDepth` 给出绝对矩形与深度 | `TestWindowDragMovesItsChildren` / `TestWalkSkipsHiddenSubtrees` / `TestFindReachesIntoWindows` |
| 3 | 拖窗口只改窗口自己的矩形，子节点跟着动；按下窗口任意处置顶 | `TestWindowDragMovesItsChildren` / `TestWindowRaisesToTheFront` |
| 4 | 窗口体**裁剪**子节点：超出身体的控件不画、也不可拾取 | `TestClipKeepsChildrenInside` |
| 5 | 关闭盒：点在盒内关窗（连同子节点），点在别处不关 | `TestWindowCloseBoxHidesIt` |
| 6 | 列表：滚轮只动视图不动选中；`Scroll` 严格夹在 `[0, len-visible]` | `TestListWheelScrollsAndClamps` / `TestListNudgeStopsAtTheEnds` |
| 7 | 列表拖动有惯性、越界回弹，最终停在合法区间 | `TestListDragAndInertia` |
| 8 | 槽位拖放：`Get` 取件、`Drop` 收件，落下就换件 | `TestSlotDragDropsOnTheOtherSlot` |
| 9 | 对话框/菜单把**子树**设为 modal：子树外点不进、键盘进不去；按钮挂错父节点会掉出子树 | `TestModalBlocksEverythingOutsideIt` / `TestWidgetsOnlyPickableWhenLive`（`uilab` 的弹窗按钮已改为 `AddTo`） |
| 10 | 皮肤是令牌：三套预设经 `Normalize()` 后每个字段都非零，零值主题被填满 | `TestThemeNormalizeFillsMeasurements` |
| 11 | 无头 `ui` 回复是**先序树**：`parent` 指回容器、`depth` 递增、`scroll` 与 `value` 分开 | `headlesscheck` · `windows: a child widget names its parent window` / `windows: scrolling does not move the selection` |
| 12 | 浮动窗口**挡住**下层：被背包盖住的附魔行点不到 | `headlesscheck` · `windows: a floating window takes the press, not the window behind it` |
| 13 | 手势端到端：快捷栏拖到槽位、点附魔扣费、拖动窗口体不移动窗口、设置窗口换肤、关窗带走子节点、空格是 miss、大滚动不越界 | `headlesscheck` · `windows:` 后 9 条 |
| 14 | 附魔台第 20 帧（背包开着）窗口版与无头版**逐字节相同** | `headlesscheck` · `parity:enchant: frame 20 is byte-identical to the window` |
| 15 | 视觉基线：`enchant.png`（背包）、`enchant-table.png`（只有附魔台）、`enchant-light.png`（浅色皮）逐像素一致 | `make visreg`（7 张基线全部 129600 px 一致） |

**怎么复跑**

```bash
CGO_ENABLED=0 go test ./pkg/ui/ -v                 # 控件 + 树 + 窗口 + 拖放 + 滚动 + 主题
CGO_ENABLED=0 go test ./pkg/headless/ -v
make headless-check                                # 75 条，其中 windows: 13 条
make shot-enchant                                  # 四张证据图：table / bag / settings / light
make visreg                                        # 含 enchant 的三张基线
```

手工驱动附魔台（不经过 MCP）：

```bash
CGO_ENABLED=0 go build -o /tmp/foxh ./cmd/fox-headless
printf '%s\n' \
  '{"id":1,"cmd":"step","n":5}' \
  '{"id":2,"cmd":"scroll","x":300,"y":130,"dy":2}' \
  '{"id":3,"cmd":"drag","x":234,"y":240,"x2":38,"y2":66}' \
  '{"id":4,"cmd":"click","x":58,"y":193}' \
  '{"id":5,"cmd":"state"}' | /tmp/foxh -game enchant -quiet -bag
# 期望：scroll 命中 bag.list；drag 落进 table.slot.item；click 扣 3 级 + 1 颗青金石，
#      state 里 enchanted 变成附魔书、level 12 → 9、lapis 8 → 7
```

截图证据：`docs/img/baselines/enchant-table.png`、`enchant.png`、`enchant-light.png`
（`make shot-enchant` 另外还会写 `dist/capture-enchant/{table,bag,settings,light}/frame.png`）。

## ⑲ 简单 3D：场景里、UI 里（`v0.15.0-3d`）

目标（`pkg/ui` 补完之后你点名的下一个方向）：让引擎能画**纵深的实体**，并且同一个渲染器既能铺满屏幕，
也能塞进 UI 的一个小格子里。不追求"3D 引擎"，只追求"够用的立体感"。

### 做了什么

- **`pkg/gfx3d`**（9 文件）：`Vec3`/`Vec4`/`Mat4`（行主序）、`Perspective`/`LookAt`/`Ortho`/`TRS`、
  `Camera` + `Orbit`、`Mesh`、基本体 `Box`/`Cube`/`Plane`/`Quad`/**`Taper`**、`World`/`Object`/`Material`、
  `LoadOBJ`/`ReadOBJ`。
- **软件光栅**：视图变换 → 背面剔除 → 近平面 Sutherland-Hodgman 裁剪 → 投影（NDC y 翻转一次）→
  **屏幕空间自适应细分**（>36 px 的带纹理三角形切成四块，最多 4 层）→ 平面着色 →
  按质心深度**画家排序** → 按纹理合批（≤6000 顶点/批）。`Stats` 报 `Objects/Tris/Culled/Clipped/
  Subdivided/Drawn/Batches`。
- **`ui.Custom`**：`Kind` 加 `Custom`，`Node.OnDraw func(dst *ebiten.Image, r image.Rectangle)`；
  `Scene.Draw` 在裁剪区内调它。3D 面板、圆形图标都走这条路（D-208）。
- **第五个示例 `examples/diorama`**：480×270 狐狸陈列室。地面（程序化网格贴图）+ 基座 + 棱台拼的坐姿狐狸 +
  OBJ 木箱 + 3 个 billboard 余烬；左「灯光」面板（入射角/环境光滑块、自转/余烬开关）、
  右「展品」面板（三行列表 + 110×94 转台预览 + 选中名）、顶栏两个 3D 图标（`Custom`）、底部统计；
  Esc 回标题、Enter 进展厅、黑场过场；拖空白处轨道旋转、滚轮缩放、拖控件不转相机。
- **无头 / MCP**：`cmd/fox-headless` 加 `-game diorama`（含 `-menu`/`-exhibit`），MCP 白名单同步。
- **`internal/headlesscheck`**：新增 `checkDiorama()` 15 条 + `parity:diorama`；总数 75 → **91**。
- **`Makefile`**：`run-diorama`、`shot-diorama`（hall/menu/crate 三张）；`baseline`/`visreg` 加 diorama。

### 证据

| 断言 | 结果 | 复跑 |
| --- | --- | --- |
| 3D 场景规模 | 10 物体 / 512 三角形 / 剔除 146 / 细分 1682 / 绘制 1933 / 合批 171 | `fox_headless_state` |
| 拖空白处转相机 | 相机 yaw 变化 > 0.1 | `make headless-check` |
| 拖面板**不**转相机 | 相机四元组不变 | 同上 |
| 滚轮在空白处缩放 | `dist` 变化；滚在列表上则列表行号变化、`dist` 不变 | 同上 |
| 选中列表行改预览 | `selected` 变化且预览画面变化 | 同上 |
| 关掉自转 + 余烬后静止 | 裁剪区 20 帧**逐字节相同** | 同上 |
| `reset` 回到开局 | 相机与开局快照一致（不写死数值） | 同上 |
| 两个冷启动同帧 | 第 20 帧画面相同 | 同上 |
| 无头 vs 窗口 | `-exhibit crate` 第 20 帧**逐字节相同** | `parity:diorama` |
| `ui.Custom` 进树 | `exhibit.preview` 的 `parent=exhibit`、`kind=custom` | `fox_headless_ui` |
| 单测 | `pkg/gfx3d` 27 个（含"投影必须带 UV"与"TRS 绕它命名的轴"两条白盒） | `go test ./pkg/gfx3d` |

```bash
export CGO_ENABLED=0
go test ./pkg/gfx3d -v                 # 27 条
make run-diorama                       # 窗口里跑
make shot-diorama                      # 三张状态图
make headless-check                    # 91 条（含 parity:diorama）
```

截图证据：`docs/img/baselines/diorama.png`（`-exhibit crate` 第 20 帧，480×270）。

### 没做到（明确记账）

- **没有 z-buffer**：画家算法按三角形质心排序，两个大三角形互相穿过时会闪。靠"细分 + 场景摆放"规避。
  要根治得改到逐像素写帧缓冲（见 `docs/STATUS.md` 候选 E①）。
- **没有法线插值**：一个三角形一个颜色，棱台的棱很明显（这是"低多边形"的外观，不是缺陷，但要知道原因）。
- **没有骨骼/动画**：`Object.Spin` 只有匀速自转。
- **OBJ 只读几何**：不读 mtl、不读贴图，得自己给 `Material.Texture`。
- **不引用第三方 3D 库**：评估过 Tetra3D（能编译、能画进矩形），但它的场景图 API 会接管引擎的相机与绘制路径，
  换来的能力本期用不上。理由与代价写在 `docs/DECISIONS.md` D-199。

---

## 复跑全部验收

```bash
export CGO_ENABLED=0
make check        # 47 个包，426 个测试函数
make headless-check  # 无头 91 条：确定性 + 输入 + 帧文件 + 层级/拾取/回放/差分 + 控件点选/模态 + 浮动窗口/拖放/滚动 + 3D 场景 + 与窗口逐字节对比
make visreg       # 八条基线逐像素一致（含 uilab、enchant 三态、diorama）
make playtest     # 机器人跑 300 帧，阈值判定 ok
make bench        # 渲染 18.9 µs/帧；box2d 300 箱 0.574 ms/步、+1000 子弹 2.714 ms/步
make race         # 数据竞争检测，35 个包全 ok
make pak          # dist/game.pak 324 KB
```

make playtest     # 机器人跑 300 帧，阈值判定 ok
make bench        # 渲染 18.9 µs/帧；box2d 300 箱 0.574 ms/步、+1000 子弹 2.714 ms/步
make race         # 数据竞争检测，35 个包全 ok
make pak          # dist/game.pak 324 KB
```

生成物在 `dist/`（`capture-*` 抓帧、`playtest/playtest.json`、`game.pak`），基线在 `docs/img/baselines/`。
`go build ./...` 会在仓库根留下 `platformer`/`visreg`/`crates` 等同名可执行文件，提交前记得 `rm -f`（`make build` 只输出 `dist/fox-topdown` 一个二进制，其余仍会落在根目录）。

---

## ⑳ 文本、虚拟列表与布局器（`v0.16.0-ui2`）

这一期回答的是三件把"可用水平 UI"卡住的事，外加一个问题："这些是不是该换成第三方组件？"

**问题先答**：文本渲染**已经是**第三方组件——`text/v2` 内部就是 go-text/typesetting + HarfBuzz 移植，
它做 shaping 不做断行；缺的是 shaping 之外的三件事（断行、字面链、缺字统计），所以升级了本来就在
`go.sum` 里的 `go-text/typesetting` 并直接调用它的 `segmenter`，没有引入任何新框架。列表虚拟化与布局器
没有合适的现成组件：ebitenui 的布局绑在它自己的树模型上（v0.14 已经把那个模型删了），引入等于把 UI 层
再裂成两套（D-212、D-218、D-220 是这三个判断的原文）。`go mod tidy` 顺手清掉了 `ebitenui`/`bbcode`/`x/exp`
三个"已经不用但还挂在 require 里"的依赖。

### ① 文本换行 + 富文本 + 缺字兜底

做了什么：`pkg/text/wrap.go`（UAX #14 断行 + 中文禁则 + 行宽缓存）、`pkg/text/rich.go`（`Span` 分段上色、
`DrawSpans` 带行数上限与 `…` 截断）、`pkg/text/chain.go`（`NewMultiFace` 字面链、`Has`/`Missing`）。

证据：

| 断言 | 命令 |
| --- | --- |
| 18 条测试全过（中文按字断、拉丁词不切碎、显式 `\n` 必断、超宽 rune 硬断、`width<=0` 关断行、拼回等于原文、`MeasureBlock` 与 `Wrap` 高度一致） | `go test ./pkg/text -v` |
| **禁则**：`。` 不起行、`（` 不收行、推出的实现不让任何一行超出 `width` | `go test ./pkg/text -run 'Closing|Opening|Kinsoku'` |
| 缺字可查：`Missing("龘靐齉")` 返回 3 个 rune，`Has` 与 `Missing` 结论一致 | 同上 |
| 字面链不改变行高（`WithFallback` 后 `LineHeight()` 不变） | 同上 |

看画面：`docs/img/baselines/uilab-chat.png` 里第 5 条消息换了 3 行且 `。` 与 `么` 同行；第 6 条消息的
`龘靐齉` 画成三个空心方块（故意留的，证明缺字是"可见的 bug 报告"而不是静默消失）。

### ② 列表虚拟化

做了什么：`ui.Rows`（一次测完、高度前缀和、二分命中、`Visible` 可见区间）、`Node.Rows` 让 `List` 变高并
按像素滚动、`Node.Kind=Grid`（只画可见行、命中靠算术、`DrawCell` 回调）。

证据：

| 断言 | 命令 |
| --- | --- |
| **1000 行 / 100 px 视口只访问 ≤ 12 行**（虚拟化的核心承诺） | `go test ./pkg/ui -run RowsVisible` |
| 变高列表滚轮按像素走、不越界；连滚 200 次 `Scroll` 正好等于 `rows*10-20` | `go test ./pkg/ui -run RowsScrolls` |
| 变高列表点击命中第 2 行（前缀和 + 二分） | `go test ./pkg/ui -run WrappedListRowClick` |
| `Grid` 命中 `(25,15) → 6`，滚动 10 px 后同一点变 10，越界点击不改选 | `go test ./pkg/ui -run 'GridPicks|GridScroll'` |
| 无头：200 行联系人滚 6 格后可见带**像素变化**，再点一下选到更靠后的联系人 | `make headless-check`（`chat:` 条目） |

### ③ 布局器

做了什么：`ui.Anchor` + 九宫预置、`ui.Place`、`ui.VBox`/`HBox` + `Flow.Next/NextSized/Rest`、`Theme.Inset`。
**没有** `Node.Anchor` 字段（D-220：窗口不 resize，半套约束不如函数）。

证据：`go test ./pkg/ui -run 'Place|Flow|Inset'` 覆盖九宫各角、超宽仍贴右、`gap` 只加在已有元素之后、
过小的 `Inset` 退化成一个点；`uilab` 的聊天页整页矩形都由 `VBox`/`Rest`/`Theme.Inset` 推出（见源码，
没有一串常量）。

### ④ 输入框 + 无头 `type` 命令（这一期顺带补的两处缺口）

- `ui.Node.Kind=Field`：聚焦后收 `Typed`/`Backspace`、`MaxLen` 截断、控制字符不入、`Changed` 每帧最多一次
  （`go test ./pkg/ui -run Field`，4 条）。
- 无头协议加 `type`（参数是**字符串**，D-221）：`{"cmd":"type","text":"引擎好了吗？"}`。MCP 侧
  `fox_headless_type`。
- 修掉的真 bug：`examples/uilab` **从未实现 `UIDrag`/`UIScroll`**，所以对 UI 页的任何拖拽与滚轮都会被无头
  拒答（"this world has no scroll support"）。这不是新功能缺失，是旧缺口——`enchant` 有、`uilab` 没有。
  现在两个示例行为一致，且 `checkChat` 用"滚完可见带像素必须变化"堵住回归。

### 补：有头是默认，选单是入口（P23.1）

- `fox`（无参数）= `fox menu`：一个 `pkg/ui` 画的窗口列出 5 个 demo，上下键 / 1-5 / 点击选择，
  Enter 进入。窗口截图见本轮实测（`go build -o /tmp/foxprobe ./cmd/fox && /tmp/foxprobe menu`）。
- 选中的 demo 以子进程启动（`go run ./examples/<name>`），自己的窗口、自己的崩溃包。
- 隐藏窗口只能显式：`FOX_HIDDEN=1` 或 `FOX_CAPTURE`，且 `FOX_HIDDEN` 会在 stderr 说明是哪个窗口被藏了。
- 选单模型与像素分离，`cmd/fox/menu_test.go` 5 条：行=demo 表、光标双向绕行、点击命中行矩形、
  6 个 demo 也仍能塞进窗口、空表不 panic。
- 实测：`/tmp/foxprobe run diorama` 打开 `Fox Engine - Diorama` 窗口（3D 大厅 + 菜单），
  `engine: 1 modules ready | logical 480x270 | 60 TPS`。

### 复跑

```bash
export CGO_ENABLED=0
make check                       # 47 包 / 458 测试函数，包含上面全部断言
make headless-build && make headless-check   # 107 条，含 12 条 chat、5 条 scene.json
make visreg                      # 9 张基线（新增 uilab-chat.png）逐像素一致
CGO_ENABLED=0 go run ./examples/uilab -tab 3   # 用眼睛看：打字、Enter 发送、滚联系人、点背包格
```

已知边界（写在明面上）：字段无光标移动/选段（D-219）；`Span` 只有颜色（D-216）；网格格子不能单独聚焦
（D-218）；禁则用"推出"所以某行可能少一个字（D-214）。

---

## ㉑ 止血收束：一套示例胶水、一份 scene.json（`v0.17.0-dedup`）

这一期不加功能，只收掉两处"AI 友好型陷阱"：示例层抄了五遍的胶水，和一份没有 schema 的快照。

### 抄了五遍的胶水

`diff examples/uilab/game/capture.go examples/enchant/game/capture.go` 改造前只差 1 行注释（全文 77 行，diff 4 行）；
`UINodes`/`UIClick`/`UIHover`/`UIDrag`/`UIScroll` + `snapshotMap` 在三个 UI 示例的 `world.go` 里各写一遍；
`headless.World` 的 8 个方法每个示例重抄。加一个示例要改 5 处（`cmd/fox-headless` 的 flag/switch、MCP 白名单、
Makefile 17 处、headlesscheck main + per-demo、parity 列表）。

现在：`internal/demohost` 一个包。

- `Host` 实现 `headless.World`：`Step` = 先 `TakeInput` → 塞指针 → `Push`，再 `Advance`；`Frame` 在没画布时报
  `<name>: no logical canvas`，不是空图。
- `UIHost`（`Host` + 五个手势）**只在游戏有控件时**由 `New()` 返回。所以"这个世界没有 UI 层"这句话重新成立——
  改造中一度变成"有 UI 层但零控件"，`ui: a sprite-only world refuses to list widgets` 直接变红，加了
  `TestWidgetlessHostIsNotInteractive` 钉住。
- 可选能力走 `headless.Unwrapper` + `As[T]`：`Host.Unwrap()` 把 demo 交回协议，`Interactive`/`Dragger`/
  `Scroller`/`Typer`/`Hierarchical`/`FrameNumber` 都从链条上找。这是这一期最值钱的一小块：以后加一个可选接口，
  不需要改任何适配器。
- `Capture` 一份：`WithSettle`（等时钟）、`WithShutter`（等到"那一刻"，4× 帧号后放弃并记一行日志）；
  `Document`/`Write` 单独导出，可测。

每个示例现在只写 `Advance`/`Buffer`/`Snapshot`/`SetAction`/`Actions`/`Reset`（UI 示例加 `Scene`/`TakeInput`/`Push`），
五份 `capture.go` 全删。

### 快照：类型 + 一份形状

- 五个示例的快照都是**类型化 struct**（`platformScene`、`sceneDump`、`SnapshotDoc`…），并各有一份
  `SnapshotKeys` 清单 + `TestSnapshotSchema`：`demohost.Keys(<Struct>{})` 必须与清单 `slices.Equal`。
  改字段名而忘改承诺 = 单测红，而不是 MCP 拿到 0。
- `scene.json` 的两个写手（协议 `frame` 命令、游戏自己的抓帧钩子）现在写同一个类型
  `headless.SceneFile`，形状 `{game, frame, screen{w,h,scale}, ui?, …快照字段平铺}`。快照平铺而不是塞进
  `"state"`，因为验收文档里写着 `scene.json["world"]["level"]`——文档里的路径读不到正是这一期要消灭的静默失败。
  保留键 `game/frame/screen/ui` 优先，快照伪造不了信封（`TestDocumentShape` 里放了一个 `"frame":999` 的贼）。

### 补：有头是默认，选单是入口（P23.1）

- `fox`（无参数）= `fox menu`：一个 `pkg/ui` 画的窗口列出 5 个 demo，上下键 / 1-5 / 点击选择，
  Enter 进入。窗口截图见本轮实测（`go build -o /tmp/foxprobe ./cmd/fox && /tmp/foxprobe menu`）。
- 选中的 demo 以子进程启动（`go run ./examples/<name>`），自己的窗口、自己的崩溃包。
- 隐藏窗口只能显式：`FOX_HIDDEN=1` 或 `FOX_CAPTURE`，且 `FOX_HIDDEN` 会在 stderr 说明是哪个窗口被藏了。
- 选单模型与像素分离，`cmd/fox/menu_test.go` 5 条：行=demo 表、光标双向绕行、点击命中行矩形、
  6 个 demo 也仍能塞进窗口、空表不 panic。
- 实测：`/tmp/foxprobe run diorama` 打开 `Fox Engine - Diorama` 窗口（3D 大厅 + 菜单），
  `engine: 1 modules ready | logical 480x270 | 60 TPS`。

### 复跑

```bash
export CGO_ENABLED=0
gofmt -l pkg examples cmd internal          # 空
go vet ./...                                # 空
go test ./...                               # 472 函数，48 包
make headless-build && make headless-check  # 107 条全过
make visreg                                 # 9 张基线逐像素 129600 px 一致
make playtest                               # 300 帧 "the run still plays"
grep -rn "capture.go" examples/ | wc -l     # 0：五份抓帧钩子已不存在
grep -rn "snapshotMap" examples/ | wc -l    # 0：裸 map 快照已不存在
```

### 已知边界

- `scene.json` 的 `screen` 现在是 `{w,h,scale}` 小写键（此前平台示例是 `{W,H,Scale}`，示例之间本就不一致）。
  读 `world` 的路径没变；读 `screen` 大写键的外部脚本要改一行。
- `uilab` 的 `frame` 在快照里自带帧号，协议信封拿不到 `FrameNumber` 时以快照的为准（`frame: 0` 才回填）。


## ㉒ 注册表与门禁：示例一处声明，数字自动对账（`v0.17.1-registry`）

㉑ 把胶水收进了一个包，但**"有几个示例、几张基线、哪些名字能托管"还散在四个地方**：`cmd/fox-headless` 的五路
`switch`、`internal/mcpserver` 的白名单与工具描述、Makefile 的 9 段 `FOX_CAPTURE=…`、以及文档里手写的计数。
这一期把它们全挂到一张表上，并给"表和现实不一致"这件事加了闸。

| # | 验收项 | 证据 | 命令 |
| --- | --- | --- | --- |
| 1 | 示例注册表 | `internal/demos`：5 条 `Demo{Name,Dir,Summary,Build}`（各带 headless 构建参数）+ 11 条 `Shot{Name,Dir,Frame,Args,Env}` | `go run ./internal/democheck` |
| 2 | 宿主查表 | `cmd/fox-headless` 的 `newWorld`/`startWindows`/字体常量全部消失，只剩 `demos.Build(name, demos.Options{…})` | `grep -c "examples/" cmd/fox-headless/main.go` → 0 |
| 3 | MCP 查表 | 白名单 `!demos.Has(game)`；错误信息与 `game` 参数描述都由 `demos.Names()` 生成 | `grep -n "demos.Has" internal/mcpserver/tools_headless.go` |
| 4 | Makefile 查表 | `baseline`/`visreg` 只剩 `captureall` + `visreg -table` 两行 | `make visreg` |
| 5 | 抓帧一条命令 | `internal/captureall`：并发跑表里每条 shot，写 `dist/capture-visreg/<name>/frame.png`，先删旧图（旧图会让失败看起来像成功） | `go run ./internal/captureall -out dist/x -j 4`（每张 `-timeout` 默认 3 分钟，超时整组 SIGKILL；抓帧窗口不显示） |
| 6 | 比对一条命令 | `visreg -table`：11 条基线循环比对，逐条 diff 图落在同目录 | `go run ./internal/visreg -table -dir dist/x` |
| 7 | 文档对账 | `internal/doccheck`：包数、行数、测试函数、工具/provider 数、基线数，按**登记过的句式**逐条核对 | `make doccheck` |
| 8 | 注册表对账 | `internal/democheck`：目录存在、`main.go` 在、shot 唯一、env 必须是 `FOX_*`、基线存在且 480×270、孤儿基线报错 | `make democheck` |
| 9 | 三条新门禁 | `make check` = `fmt-check vet test doccheck democheck`（`fmt` 从"写入式"改成"检查式"，另留 `make fmt` 修） | `make check` |
| 10 | 净减 | `examples/**/*.go`：7912 → **7273 行**（−639），见下方"减了什么" | `find examples -name '*.go' \| xargs cat \| wc -l` |

### 减了什么（同一份代码的第 N 份副本）

- **五个 `main.go` 的入口胶水**：两套环境读取（`envString`/`envInt`，`crates` 里还有第三套手写数字解析）、
  `-capture`/`-capture-frame` 注册、"问了就挂 Capture"分支、四份 `fontPath` 常量与它上面那段一样的注释 →
  `internal/demohost/entry.go` 的 `DefineCapture`/`EnvString`/`EnvInt`/`EnvBool`/`Font`/`Module`。
- **`examples/crates` 自己写的 `captureModule`**（60 行，裸 map 写 `scene.json`）→ `demohost.NewCapture` +
  `sandbox.Snapshot()` 返回类型化 `cratesScene`。顺手补了 `sandbox.Size()`，`scene.json.screen` 从 `0x0` 变成
  `{480,270,3}`。
- **五份 `schema_test.go` 的同一段断言** → `internal/demohost/schematest.Check`，每个示例剩 5 行。

### 补：有头是默认，选单是入口（P23.1）

- `fox`（无参数）= `fox menu`：一个 `pkg/ui` 画的窗口列出 5 个 demo，上下键 / 1-5 / 点击选择，
  Enter 进入。窗口截图见本轮实测（`go build -o /tmp/foxprobe ./cmd/fox && /tmp/foxprobe menu`）。
- 选中的 demo 以子进程启动（`go run ./examples/<name>`），自己的窗口、自己的崩溃包。
- 隐藏窗口只能显式：`FOX_HIDDEN=1` 或 `FOX_CAPTURE`，且 `FOX_HIDDEN` 会在 stderr 说明是哪个窗口被藏了。
- 选单模型与像素分离，`cmd/fox/menu_test.go` 5 条：行=demo 表、光标双向绕行、点击命中行矩形、
  6 个 demo 也仍能塞进窗口、空表不 panic。
- 实测：`/tmp/foxprobe run diorama` 打开 `Fox Engine - Diorama` 窗口（3D 大厅 + 菜单），
  `engine: 1 modules ready | logical 480x270 | 60 TPS`。

### 复跑

```bash
export CGO_ENABLED=0
make check                                  # 含 3 条新门禁
gofmt -l pkg examples cmd internal           # 空
go vet ./...                                 # 空
go test ./...                                # 472 函数，53 包
make visreg                                  # 11 张基线 129600 px 一致（新增 uilab-modal、diorama-menu）
make headless-check                          # 107 条全过
make playtest                                # 300 帧 "the run still plays"
make doccheck                                # 53 包 / 472 测试 / 41 工具 / 11 基线，全部对得上
```

### 这一期被门禁抓到的真实漂移

`doccheck` 第一次跑就抓到 4 处：`STATUS.md` 写着"48 个包 / 27 pkg / 8 internal / 39.1k 行 / 3 张基线"、
`MCP.md` 写着"Thirty-eight tools"、`HEADLESS.md` 写着"暴露 19 个工具"。真值是 52 包（27/12/2/11）、
40k 行、11 张基线、41 工具、22 个无头工具。这些数字此前每期都在错、每期都没人发现——现在错了 `make check` 就红。

### 已知边界

- `doccheck` 只核对**登记过的句式**（当前态描述）。`ACCEPTANCE`/`AUDIT` 里"当时 31 包 357 测试"那类历史快照
  不参与核对，也不该被改写。
- 表驱动后加一个示例仍需手写 `Demo.Build`（世界构造本来就只有示例自己知道）；能自动的只有名字、目录、
  构建参数、抓帧与白名单。

---

## ㉓ P18：能听见、看得见（`v0.18.0-senses`）

这一期的四件事都能用一句话说清"没有它会怎样"：子弹打光音轨、动画只有时长没有事件、调试只能靠截图猜、
存档改名就吞进度。

| # | 验收点 | 实现 | 复跑 |
| --- | --- | --- | --- |
| 1 | **1000 发子弹并发不爆音** | `pkg/audio`：`Priority`（UI < Effect < Weapon）、16 voice 上限、满额时抢**严格更低优先级**的受害者，同级只丢不抢 | `go test ./pkg/audio -run Priority -v`（`plays=8 dropped=992 live=8`；跨时间 1000 发全响） |
| 2 | 抢占不误伤 | 同优先级最老的**不抢**，`dropped++` 且**不解码** | 同上 `TestSamePriorityDropsInsteadOfStealing` |
| 3 | 主炮真的出声 | topdown `fire()` 走 `PriorityWeapon`（此前 `clipShot` 只注册素材，**从未播放**） | `make playtest` / 手动听 |
| 4 | **动画事件帧** | `pkg/anim`：`Clip.Events` + `At(frame,name)`，`State.Update` 返回本帧触发的事件名 | `go test ./pkg/anim -run Event -v`（8 条） |
| 5 | 事件帧的边界 | 只在**进入帧**触发；循环回绕按 `(before,last]+(0,after]` 分段；非循环末帧只触发一次；`done` 后不再触发 | 同上 `TestLoopWrapFiresFrameZero` 等 |
| 6 | 示例真的用上了 | platformer 的 run clip 在帧 1/3 挂 `step`，落地时生成 3 粒尘雾（上限 24，受重力） | `make visreg`（`platformer.png` 基线变化） |
| 7 | **F3 调试浮层** | `pkg/debug`：`Section` 注册表 + `Dump()`；F1 显隐、F3 展开；行距 16px，用 Ebiten 内置位图字体（字体坏了它还能画） | 窗口里按 F1/F3 |
| 8 | 浮层有东西看 | topdown 注册 `world`（实体按类型计数、物理/接触/粒子/顿帧）、`audio`（clips/live/limit/stolen/dropped）、`assets`（loaded/reloads） | `fox_headless_overlay` |
| 9 | **无头能 dump 浮层** | 协议新增 `overlay` 命令；`scene.json` 新增 `debug[]`（恒在，空 = 浮层关，避免"没采"和"没画"混淆） | `make headless-check`（8 条 overlay 检查） |
| 10 | 没有浮层就说没有 | 没编进浮层的 demo：**改**开关报错 `built without the debug overlay`，**读**答"隐藏、0 行"，不假装 | 同上 |
| 11 | **存档有版本** | `pkg/save`：`Codec{Version, Migrations}`，文件是 `{"version":N,"data":{…}}`；无 `version` 键视为 0 版（旧文件原样进迁移链） | `go test ./pkg/save -v` |
| 12 | 迁移钩子能修值，不只改名 | `save.RenameKey` / `save.EditKeys`；platformer 的 v1→v2 把 `best_x` 改名并把负数夹到 0 | 同上 |
| 13 | **改字段名老存档能读回** | platformer 真迁移：v0（无版本，`clears`/`best_x`）→ v1 → v2（`clearsTotal`/`best`） | `go test ./examples/platformer/game -run Save -v`（12 clears / 640.5 一字不差） |
| 14 | 新版本存档要拒绝 | 文件 `version` 高于本构建 → `ErrNewer`，不半读再写回 | `TestNewerVersionRefused` |
| 15 | 迁移链断了要指名 | 缺哪一步就报 `version 1 to 2`，不静默 | `TestMissingStepIsNamed` |

### 补：有头是默认，选单是入口（P23.1）

- `fox`（无参数）= `fox menu`：一个 `pkg/ui` 画的窗口列出 5 个 demo，上下键 / 1-5 / 点击选择，
  Enter 进入。窗口截图见本轮实测（`go build -o /tmp/foxprobe ./cmd/fox && /tmp/foxprobe menu`）。
- 选中的 demo 以子进程启动（`go run ./examples/<name>`），自己的窗口、自己的崩溃包。
- 隐藏窗口只能显式：`FOX_HIDDEN=1` 或 `FOX_CAPTURE`，且 `FOX_HIDDEN` 会在 stderr 说明是哪个窗口被藏了。
- 选单模型与像素分离，`cmd/fox/menu_test.go` 5 条：行=demo 表、光标双向绕行、点击命中行矩形、
  6 个 demo 也仍能塞进窗口、空表不 panic。
- 实测：`/tmp/foxprobe run diorama` 打开 `Fox Engine - Diorama` 窗口（3D 大厅 + 菜单），
  `engine: 1 modules ready | logical 480x270 | 60 TPS`。

### 复跑

```bash
export CGO_ENABLED=0
make check              # 53 包 / 500 测试函数 / 42 工具 / 11 基线（doccheck 全对）
make headless-build && make headless-check   # 115 条
make visreg             # 11 张基线一致（platformer.png 因尘雾重生成，其余 10 张逐字节未变）
make playtest           # 300 帧 "the run still plays"
```

### 这一期被自己的测试抓到的错

- 优先级测试最初两次失败都是**我的预期写错**：先假设 1000 发同帧会互相抢占（实际同级只丢），
  后把"每 10 发清一次"当预算（超了 2 发）。改成 8 才和 16 上限对上——上限是 16，但特效占着位子。
- 浮层的 `debug[]` 一开始用 `omitempty`，schema 测试立刻红：`schemaDump` 的零值没有这个键，
  而"键可能不存在"正是这套 schema 断言要消灭的东西。改成恒在 + 空数组。
- 协议里 `press {"key":"F1"}` 根本到不了浮层：`SetAction` 只认**注册过的 action**，`F1` 不在表里，
  返回 `unknown action`。这说明"用动作名驱动 UI 开关"是错的路子，才有了独立的 `overlay` 命令。

### 已知边界

- 浮层的"碰撞盒"仍由 F2（`pkg/debugdraw`）负责，没并进 F3：两个键各管一件事，比一个键轮播三态好按。
- `audio.Stats().Dropped` 只统计"被丢弃的播放请求"，不是"玩家听见几个声音"——16 voice 上限是**同时**上限。
- 存档迁移只保证"结构能上来"，不保证"语义能上来"：删掉的字段无法恢复，只能在迁移里填默认值。

## ㉔ P19：工程化，能给别人（`v0.19.0-portable`）

这一期没有新玩法，只有"别人能不能用、别人敢不敢改"。四件事：门禁能在 PR 上跑、
许可证和脚手架都有、UI 的六个 switch 收成一张表、两个没人测的包补上测试加两张新基线。

| # | 验收点 | 实现 | 复跑 |
| --- | --- | --- | --- |
| 1 | **PR 自动过门禁** | `.github/workflows/ci.yml`：Linux 上 gofmt → vet → test → doccheck → democheck → build，再跑一次脚手架往返；Ebiten 的 X 依赖显式装上，全程不开窗口 | 推一个 PR 看 Actions；本地等价命令 `make check` |
| 2 | GPU 作业不堵 PR | `nightly.yml`（macOS）：`visreg` + `headless-check` + `playtest` + `race`，失败也上传截图产物 | Actions 里手动 dispatch |
| 3 | **许可证** | `LICENSE`：MIT，2026 frank515 | 打开文件 |
| 4 | **`fox new` 一条命令开 demo** | `cmd/fox-new`：生成 `examples/<name>/main.go` + `game/game.go`（**两个文件**），并往 `internal/demos` 的 begin/imports marker 插行；`go/format` 之后才落盘 | `go run ./cmd/fox-new -name smoke && go build ./...` |
| 5 | 生成的东西真能跑 | 生成的 demo 直接进注册表，宿主/MCP/Makefile 都能看见 | `{"cmd":"step","frames":10}` 进 `fox-headless -game smoke` 得到 `"ok":true` |
| 6 | 拆得干净 | `-remove` 删目录 + 删行 + 删 import，`git status` 只剩 marker 那三行 | `go run ./cmd/fox-new -name smoke -remove && git status` |
| 7 | **Kind 行为表化** | `pkg/ui/kind.go`：`kindBehavior{Pickable,Focusable,Press,Activate,Summary,Step}` + `kindTable`，六处 switch（拾取/悬停按下/激活/聚焦/摘要/步进）全部改查表 | `go test ./pkg/ui -run Kind -v`（6 条） |
| 8 | 表是完备的 | 每个 `Kind` 必须有表项，表项数 == Kind 数；`Custom`/`Slot` 的条件性写明 | 同上 `TestKindTableCoversEveryKind` |
| 9 | 行为没被顺手改坏 | `Window`/`Field` 按下**不** arm（原 switch 也不 arm），`Step` 只在值真变化时 fire `Changed` | 同上 + `make headless-check` 115 条 |
| 10 | **parallax 补测** | 把分块循环抽成纯函数 `tiles(...)`，测：平铺覆盖左边缘、不重复只一份、Y 重复叠行、整像素才对齐、零尺寸不循环、数量受视口约束 | `go test ./pkg/parallax -v`（11 条） |
| 11 | **render 补测** | `screen_test.go`：纹理矩形随平移/缩放、旋转取包围盒、子矩形用自己的尺寸、世界矩形过相机投影、等距压扁、`CullPadding` 恰好保住边缘精灵 | `go test ./pkg/render -v`（12 条） |
| 12 | **两张新基线** | `enchant-ember.png`（ember 皮肤 + 设置窗口）、`diorama-ember.png`（3D 展品换材质）；旧的 11 张逐字节未变 | `make baseline` 后 `git status docs/img/baselines` 只多两个 `??` |
| 13 | 分层规则不再说谎 | `archtest` 原本**在 HEAD 上就是红的**：`internal/demos` 依赖 examples、`pkg/ui` 依赖 `pkg/text`。现在两条都写成明列的允许边，理由写在注释里 | `go test ./internal/archtest -v` |

### 补：有头是默认，选单是入口（P23.1）

- `fox`（无参数）= `fox menu`：一个 `pkg/ui` 画的窗口列出 5 个 demo，上下键 / 1-5 / 点击选择，
  Enter 进入。窗口截图见本轮实测（`go build -o /tmp/foxprobe ./cmd/fox && /tmp/foxprobe menu`）。
- 选中的 demo 以子进程启动（`go run ./examples/<name>`），自己的窗口、自己的崩溃包。
- 隐藏窗口只能显式：`FOX_HIDDEN=1` 或 `FOX_CAPTURE`，且 `FOX_HIDDEN` 会在 stderr 说明是哪个窗口被藏了。
- 选单模型与像素分离，`cmd/fox/menu_test.go` 5 条：行=demo 表、光标双向绕行、点击命中行矩形、
  6 个 demo 也仍能塞进窗口、空表不 panic。
- 实测：`/tmp/foxprobe run diorama` 打开 `Fox Engine - Diorama` 窗口（3D 大厅 + 菜单），
  `engine: 1 modules ready | logical 480x270 | 60 TPS`。

### 复跑

```bash
export CGO_ENABLED=0
make check              # 54 包 / 518 测试函数 / 42 工具 / 13 基线（doccheck 全对）
make visreg             # 13 张基线一致
make headless-check     # 115 条
make playtest           # 300 帧 "the run still plays"
go run ./cmd/fox-new -name smoke && go build ./... && go run ./cmd/fox-new -name smoke -remove
```

### 这一期被自己的门禁抓到的错

- **`archtest` 一直是红的，`make check` 却一直绿**：`check` 只跑 `go test ./...`，而 archtest 就在
  `./...` 里——所以它红过，只是没人看输出。这次接 CI 才发现。两条违规都是真的：`internal/demos`
  本来就要 import 每个 demo，`pkg/ui` 本来就要 `pkg/text` 排版。修法不是放宽规则，是把两条
  **允许边**写进代码并列理由，其余一律仍然禁止。
- 生成器第一版插注册表行用 `"// fox-new:begin"` 找 marker，但文件里那行有 tab 缩进，`strings.Index`
  失败 → 报"lost its fox-new markers"，同时 import 已经插进去了，于是 `imported as smoke and not used`。
  两个错叠在一起，看着像 "marker 找得到但行插不进去"。修法是 marker 常量带 `\t` 前缀。
- 生成器的 registry 模板写的是 `game.NewWorld(game.Options{…})`：别名是 `smoke`，而 `game` 恰好是
  `diorama` 的别名，编译错误指向"diorama 没有 Auto 字段"——一个拼写错误在另一个包里报错。模板改成
  `{{.Name}}.NewWorld({{.Name}}.Options{…})`。
- 生成的文件一开始要手动 `gofmt`，否则 `fmt-check` 红。改成落盘前 `go/format`；解析失败就原样写回，
  让编译器去指名行号，而不是让格式化器报一个没有行号的错。
- `tiles` 的测试我自己先写错了预期：从 `-100` 起、视口 270、瓦片 100，要 **4** 行才盖住底边
  （`-100/0/100/200`），不是 3 行。是测试红了我才数清楚。

### 已知边界

- CI 的 Linux 作业**不开窗口**：所有 GPU 相关（截图、视觉回归、playtest 的 fps 判定）都在 nightly 的
  macOS 上跑，所以"PR 全绿"不等于"画面没变"。
- `fox new` 只生成"画一个方块"的最小 demo：它证明四条通路（窗口/抓帧/无头/MCP）都接上了，
  不生成美术、不生成存档、不替你设计玩法。
- Kind 行为表只覆盖"六个通用问题"；控件自己的布局和绘制仍在 `control.go` / `draw.go`，
  表不是万能的，只是把"每个 Kind 都得分一遍的 switch"收成一处。

---

## ㉕ P20：动画事件、混合、关卡脚本、触发器、对话（`v0.20.0-story`）

这一期做的是"游戏会讲故事"的四件套：**动画事件帧补完**、**动画混合**、**关卡脚本/触发器**、
**对话/剧情**。四件事共用一个决定：**地形保持程序化，只有内容走数据**（D-260）。因此
`content/dialogue.json` 与 `content/zones.json` 是这一期唯一的素材，两者都在启动时校验，错一条就起不来。

| # | 做了什么 | 证据（复跑） |
| --- | --- | --- |
| 1 | **事件带参数与轨道**：`Event{Frame,Name,Arg,Track}`，`Clip.AtArg(frame,name,arg)`，`State.Update` 返回 `[]Event` | `go test ./pkg/anim -run 'Event\|AtArg' -v` |
| 2 | **`Set.Validate()` 一次报全部内容错误**：越界帧、空名、同帧同名同参重复（排序后 join，不是遇到第一个就返回） | `go test ./pkg/anim -run Validate -v` |
| 3 | **`Mixer`**：Play/Queue/Fade/Blend1D/Layer，权重互补（prev 1−w、base w），**出场轨道不发事件**，同帧同名去重，30/60fps 事件序列逐条一致 | `go test ./pkg/anim -run 'Mixer\|Blend\|Fade' -v`（12 条） |
| 4 | **`pkg/script`**：`Env`（flag/var/text 三种值，nil 安全）、`Cond{Flag,Var,Not,All}`、`Cmp`、9 个动作常量、`Action.Validate`、`Timeline`（按延迟、同延迟按声明序） | `go test ./pkg/script -v`（14 条） |
| 5 | **`pkg/trigger`**：矩形 zone、`once`、`when` 条件、按 id 排序求值（map 序遍历 = 不可复现）、错误聚合成 `zone X: …`、`Forget` 清边沿与 once 但保留 flags | `go test ./pkg/trigger -v`（10 条） |
| 6 | **JSON 装载器会说人话**：`DisallowUnknownFields` + 尾部多余数据检查；`zones.json` 里 `"not":[...]` 与漏 `at` 都在启动时报出确切字段 | 故意改坏一行，`go run ./examples/platformer` 立刻指名 |
| 7 | **`pkg/dialogue`**：`Book`/`Script`/`Node`/`Choice` + `Runner`（打字机按 rune、`Text` 是**可见**字符数、条件选项、`{var}` 替换、`Seen` 往返） | `go test ./pkg/dialogue -v`（15 条） |
| 8 | **`Choose` 不是 `Advance`**：选择在打字过程中也照选（下标含义不随帧计时器改变）；`Advance` 先补完再前进；等选择时 `Advance` 拒绝 | `pkg/dialogue` 的 `TestChooseDuringTypingStillChooses` |
| 9 | **`pkg/ui.DialogueBox`**：`dlg`/`dlg.portrait`/`dlg.speaker`/`dlg.text`/`dlg.next`/`dlg.choice.N`，**向上生长**（bottom 固定），只用现有 Kind 拼 | `go test ./pkg/ui -run Dialogue -v`（11 条） |
| 10 | **画像缺图不画空框**：`SetPortrait(key,img)`，没有图的 key 直接隐藏（空框在截图里像渲染 bug） | `go test ./pkg/ui -run Portrait -v` |
| 11 | **platformer 的剧情**：木牌/老猫头鹰（三选项，其一带 `when:{flag:hasKey}`）/钥匙/锁门/洞口；风区 shaking、平台提示区、洞穴问候（`when:{not:{flag:metOwl}}`） | `content/dialogue.json`、`content/zones.json` |
| 12 | **存档 v3**：`Flags` + `Seen`，迁移链 0→1→2→3 各有一条真实测试（v2 文件读进来必须能写 flag，不能是 nil map） | `go test ./examples/platformer/game -run Save -v` |
| 13 | **内容级测试**（不需要窗口）：每段对话 32 键内必然结束、钥匙才出现的第三选项、`Seen` 往返、风区 once + `Forget`、洞穴问候两分支 | `go test ./examples/platformer/game -v` |
| 14 | **无头三条命令**：`talk` / `advance` / `choose`，回复带 `dialogue{open,script,node,speaker,text,typing,choices}` | `go test ./pkg/headless -v`；`make headless-check` 的 `checkStory`（20 条） |
| 15 | **MCP 三个工具**：`fox_headless_talk`/`_advance`/`_choose`（42 → 45） | `python3` 手搓 JSON-RPC：`tools/list` 45 个；`talk→advance→choose` 走完猫头鹰分支 |
| 16 | **`world.dlg` 进快照**：`open/script/node/speaker/text/typing/choices`，`world.zones.near/fired`、`world.anim_events` | `{"cmd":"state"}` 与 `docs/HEADLESS.md` 的字段表 |
| 17 | **新基线 `platformer-story.png`**（第 14 张）：对话框 + 完整一行 + 画像 + 前进按钮；旧的 13 张里 12 张逐字节未变，`platformer.png` 因关卡里多了木牌/猫头鹰/钥匙而更新 | `make visreg` → `14 baselines match` |

### 补：有头是默认，选单是入口（P23.1）

- `fox`（无参数）= `fox menu`：一个 `pkg/ui` 画的窗口列出 5 个 demo，上下键 / 1-5 / 点击选择，
  Enter 进入。窗口截图见本轮实测（`go build -o /tmp/foxprobe ./cmd/fox && /tmp/foxprobe menu`）。
- 选中的 demo 以子进程启动（`go run ./examples/<name>`），自己的窗口、自己的崩溃包。
- 隐藏窗口只能显式：`FOX_HIDDEN=1` 或 `FOX_CAPTURE`，且 `FOX_HIDDEN` 会在 stderr 说明是哪个窗口被藏了。
- 选单模型与像素分离，`cmd/fox/menu_test.go` 5 条：行=demo 表、光标双向绕行、点击命中行矩形、
  6 个 demo 也仍能塞进窗口、空表不 panic。
- 实测：`/tmp/foxprobe run diorama` 打开 `Fox Engine - Diorama` 窗口（3D 大厅 + 菜单），
  `engine: 1 modules ready | logical 480x270 | 60 TPS`。

### 复跑

```bash
export CGO_ENABLED=0
make check              # 59 包 / 604 测试函数 / 45 工具 / 14 基线（doccheck 全对）
make visreg             # 14 张基线一致
make headless-check     # 137 条（新增 checkStory 24 条）
make playtest           # 300 帧 "the run still plays"
```

### 这一期被自己的门禁抓到的错（全部是真错）

- **`inspect` 在第一步之前 panic**：registry 的 getter 读活的世界的 `g.space`，而世界在第一次 `Step`
  之前还没 Init。修法不是给每个 getter 加 nil 判断，而是**让 `inspect` 命令先步进一次**——和
  `talk`/`click` 同一条规矩；顺带给 `click`/`talk` 也补上（"第一条命令就能用"）。
- **`choose` 在打字中先补完再选**：原型写的是"点击常发生在字还没打完时，所以先补完"，结果同一个
  `index` 在两种时机下含义不同。改成"选择就是选择"，并把测试改名成 `TestChooseDuringTypingStillChooses`。
- **`ui` 的验收假设 platformer 没有 UI 层**：P20 给它加了对话框，这条断言就红了。红得对——那条断言
  真正想说的是"没有控件的世界要报错"，于是把"没有"的样本换成 `topdown`，另加一条"隐藏的对话框
  列 0 个控件、且不是错误"。
- **`hold` 撞进坑里死一次又读成"够不到"**：验收里"走过去和猫头鹰说话"最初是盲跑 200 帧，
  狐狸掉进 x=180 的坑、死亡重生，最后报"not within reach"——一个和真正原因无关的错。改成
  `call world/player teleport`，让"把人放到位"和"剩下的都是真的"分开。
- **`继续 ▸` 画成空心方块**：像素字体没有 U+25B8。截图里看着像渲染 bug，实际是缺字。换成 `→`
  （字体有），并把缺字检查写进 `pkg/text` 的既有断言。
- **老存档没有 `Flags`**：v2 文件读进来是 nil map，第一次拾钥匙就 panic。迁移 2→3 建空 map，并补一条
  真实 v2 文件的测试。

### 已知边界

- 脚本**没有 VM**：只有 flag/var/AND/NOT，没有循环、没有函数、没有算术表达式。够 2D 关卡用，
  多的逻辑属于游戏代码（D-258）。
- 地形仍然程序化：没有关卡编辑器，也没有从 JSON 生成地形。改坡的收益/成本不对等（D-260）。
- 对话是一次性的图，没有历史回看、没有语音、没有逐字音效；`Seen` 只记"看过哪段"。
- `Mixer` 与 `State` 并存：单人动画继续用 `State`（更省），玩家/NPC 才需要混合（D-255）。

## ㉖ P22：3D 补到可用（`v0.22.0-3d`）

你点了四项，并且说"都做"：**① 深度缓冲 ② glTF ③ 光照 ④ 后端选型**。四项之外多做了一件
——**混合模式**，因为不做它，"余烬的辉光"在这一期的新管线里会被裁成方块（画家算法时代它靠
绘制顺序侥幸是对的）。

| # | 做了什么 | 证据（复跑） |
| --- | --- | --- |
| 1 | **CPU 光栅 + z-buffer**：`raster.go` 一个 `frame`（RGBA 预乘 `pix` + `float32` 深度 `dep`），逐像素重心坐标 → 深度测试 → 透视正确插值 → 光照 → 混合；画家排序与屏幕空间细分整段删除 | `go test ./pkg/gfx3d -run 'Depth\|Occlud' -v` |
| 2 | **`Stats` 换了口径**：`Objects/Tris/Culled/Clipped/Drawn/Pixels/Occluded/Batches`，`Drawn` = 进光栅器的三角形数（不以"写到像素"为条件），`Batches` 恒为 1（一帧一次上传） | `make headless-check` 的 `checkDiorama`；`docs/SUBSYSTEMS.md` 的字段表 |
| 3 | **三种混合**：`BlendOpaque`/`BlendAlpha`/`BlendAdd`；后两者**测深度不写深度**，按离眼距离由远及近排；`BlendAdd` 是饱和加法（余烬、灯笼的辉光） | `go test ./pkg/gfx3d -run Blend -v` |
| 4 | **纹理改成 CPU 位图**：`Texture{W,H,Pix}` + `TextureFromImage`/`LoadTexture`，`AddBillboard` 从 `*ebiten.Image` 改成 `*Texture`（理由：`ReadPixels` 在测试与循环外 panic） | `go test ./pkg/gfx3d -run Texture -v` |
| 5 | **点光源**：`PointLight{Pos,Color,Radius,Intensity}`，衰减 `(1-d/r)²`，超半径无贡献、背面无贡献、可着色；diorama 把它放进灯笼体内并让它闪 | `checkDiorama` 的 `lights 1`；截图里地面有暖色光池 |
| 6 | **glTF 2.0**：`.gltf`（data URI / 外部 `.bin` / 外部图片）与 `.glb`（JSON+BIN 分块），accessor（float/ubyte/ushort/uint + `byteStride`），节点 `matrix` 或 `TRS`+四元数烘进顶点，baseColor 线性→sRGB（真传输函数），`alphaMode`→`BlendAlpha`，`KHR_materials_unlit`，`DoubleSided`；**不取**骨骼/动画/相机/灯光，sparse 与非三角形直接报错 | `go test ./pkg/gfx3d -run GLTF -v`（`.gltf`/`.glb` 双容器、Y 翻转与朝向、sRGB 与 alphaMode） |
| 7 | **坐标转换用旋转不用镜像**：`gltfToEngine = RotX(math.Pi)`（det=+1）。glTF +Y 上、+Z 朝观察者；引擎 +Y 下、yaw 0 的轨道相机在 -Z。旋转同时翻 Y 和 Z，模型正立且面向相机；镜像（det=-1）会让叉积反号、所有正面被背面剔除 | 同一批测试；写错过一次，测试直接报 `dot=-1` |
| 8 | **资产 = 代码**：`internal/gltfmk` 生成灯笼 `.glb`（2 028 B，24 顶点/12 三角形/16×16 PNG 木格纹理），`make gltf` 复跑；`go test ./internal/gltfmk` **逐字节**比对仓库里的文件，生成器改了没重跑就红 | `go test ./internal/gltfmk -v` |
| 9 | **demo**：`buildHall` 在 `V3(-2.45,-0.92,1.5)` 放灯笼（scale 1.35）+ 点光（半径 4.6，强度 1.75），`animate` 让强度呼吸；快照新增 `lights`/`gltf`，`SnapshotKeys` 同步 | `{"cmd":"state"}` → `"lights":1,"gltf":1` |
| 10 | **选型结论：不换 Tetra3D**。理由与重估条件写进 `docs/DEPENDENCIES.md` 第四节 | 该节表格 |
| 11 | **基线重拍 3 张**：`diorama`/`diorama-ember`/`diorama-menu`。另外 11 张**逐像素未变**——这是"新管线没有顺手改坏 2D"的证据 | `make visreg` → `14 baselines match` |

左：画家算法（`绘制 1941 · 批次 177`，无灯笼，平色面）；右：z-buffer（`绘制 361 · 批次 1`，
灯笼 + 地面光池，法线平滑）。同一台相机、同一个场景、同一份基线目录。

![P22 前后](../docs/img/p22-3d-before-after.png)

灯笼是 glTF 加载进来的：木格纹理来自 16×16 PNG，暖色光池来自它体内的点光源（4× 放大）。

![灯笼](../docs/img/p22-lantern.png)

### 补：有头是默认，选单是入口（P23.1）

- `fox`（无参数）= `fox menu`：一个 `pkg/ui` 画的窗口列出 5 个 demo，上下键 / 1-5 / 点击选择，
  Enter 进入。窗口截图见本轮实测（`go build -o /tmp/foxprobe ./cmd/fox && /tmp/foxprobe menu`）。
- 选中的 demo 以子进程启动（`go run ./examples/<name>`），自己的窗口、自己的崩溃包。
- 隐藏窗口只能显式：`FOX_HIDDEN=1` 或 `FOX_CAPTURE`，且 `FOX_HIDDEN` 会在 stderr 说明是哪个窗口被藏了。
- 选单模型与像素分离，`cmd/fox/menu_test.go` 5 条：行=demo 表、光标双向绕行、点击命中行矩形、
  6 个 demo 也仍能塞进窗口、空表不 panic。
- 实测：`/tmp/foxprobe run diorama` 打开 `Fox Engine - Diorama` 窗口（3D 大厅 + 菜单），
  `engine: 1 modules ready | logical 480x270 | 60 TPS`。

### 复跑

```bash
export CGO_ENABLED=0
make check              # 61 包 / 639 测试函数 / 48 工具 / 14 基线（doccheck 全对）
make visreg             # 14 张基线一致（3 张 3D 已按新管线重拍）
make headless-check     # 168 条，含 checkDiorama 的 3D 断言
go test ./pkg/gfx3d -run XXX -bench . -benchtime 2s -count 2
#   480x270  1.56–1.61 ms/帧 ；960x540  5.82–6.13 ms/帧
make gltf               # 重新生成 examples/diorama/assets/lantern.glb
```

### 这一期被自己的门禁抓到的错（全部是真错）

- **glTF 用镜像做了坐标转换**：`Y*-1` 让行列式为负，几何法线与作者法线 `dot=-1`，四边形整片被剔除。
  改成 `RotX(π)`。教训不是"注意符号"，是**镜像与旋转在法线上不可互换**。
- **accessor 与 bufferView 双重偏移**：两处 `byteOffset` 都加了，顶点整体错位。
- **gltfmk 盒面绕序写反**：法线朝外但绕序逆时针反了，正面看不见。
- **`Stats.Drawn` 曾以"写到像素"为条件**：被遮挡的三角形不计入，双面立方体少算 2 个。
  改成"进光栅器就算"——`Drawn` 回答的是"光栅器干了多少活"，不是"屏幕上有多少"。
- **深度测试断言写反**：先画的近三角形应当 `occluded==0`，我写成 `>0`，测试红得对。
- **混合里 alpha 被乘两次**：`rf*ta` 之后又乘 `a8`，透明物变成灰雾。统一成"颜色不含 alpha，混合时乘一次"。
- **`make headless-check` 红了一条，追了两轮才发现是陈旧二进制**：检查脚本跑的是
  `dist/fox-headless`，我用 `go run ./internal/headlesscheck` 复跑时没重建它，于是修好了还在红。
  记在这里，因为"修了还是红"最容易被误判成"没修对"。
- **灯笼的闪烁让"房间静止 20 帧"不成立**：一条正确的断言被新功能打破。没有改断言，改的是语义——
  闪烁和余烬共用同一个"房间是活的"开关（关掉余烬，灯也定住）。

### 已知边界

- **没有阴影、没有法线贴图**（D-282/D-283）。点光只有"照亮"，没有"挡住"。
- **glTF 只取 bind pose**：骨骼、动画、相机、灯光都不读（D-283）。角色模型能进来，但不会动。
- **成本随像素线性**：480×270 1.57 ms，960×540 5.98 ms。1920×1080 未测，按像素推算 ≈24 ms/帧，
  因此"全屏 3D 游戏"不是一个可选方向，"3D 嵌在 UI 里"才是。
- **不换 Tetra3D**（D-284）：重估条件是"真要做骨骼角色"或"自研超过 8 ms/帧"。

## ㉗ P23：门禁修复与入口（`v0.23.0-gate`）

这一期不是加功能，是**一次质量检测之后把检测到的东西修掉**，再补一个"怎么把 demo 跑起来"的入口。

### 检测做了什么

`go vet ./...`（干净）、`TODO/FIXME/HACK` 全仓搜索（0 条真标记，7 处命中全是检测器自己的代码）、
一个 AST 体检程序（235 个文件 / 2 466 个函数 / 60 个包）：最长函数、最长文件、无测试的包、
`panic` 位置、参数 ≥6 的函数、`go test -cover` 逐包覆盖率。

### 修掉的（都是真问题）

| # | 问题 | 证据 | 修法 |
| --- | --- | --- | --- |
| 1 | **架构测试的"绿"是测试缓存给的谎**：`internal/archtest` 用 `exec` 跑 `go list` 读世界，Go 的缓存看不见它的答案变了。它连续两期缓存着 `ok`，而树里已经有四条未声明依赖 | 把仓库从 `chats/…/new-chat-4/` 搬到 `~/Desktop/` 之后，缓存失效，`make test` 立刻红 | 新增 `make arch`（`-count=1`）并接进 `make check`；测试注释里写明"别用 `go test ./internal/archtest` 手工跑"（D-288） |
| 2 | **四条未声明的兄弟依赖**：`headless→edit`、`headless→inspect`、`dialogue→script`、`trigger→script` | `layering_test.go:114` 四条报错 | 规则从"一律禁止 + 一条白名单"改成"逐条声明 + 无环"；每条边必须写理由，声明了没人用的边也报错，另加环检测（D-287） |
| 3 | **doccheck 的报错说不清哪一位数字错了**：`line count (.1k) says 0, tree has 1` | 本轮真实碰到 | 报错带组名与原文：`[hundreds] says 1, tree has 5 (claim: "约 52.1k 行 Go")` |
| 4 | **README 的旧数字**：`75 acceptance checks`、`seven committed baselines`、`make test` 说明里"含架构测试" | 手工对账 | 改成 155 / 14 / `make arch` |
| 5 | **CI 上的无头往返从来没跑过，一跑就死**：Linux runner 没有显示，Ebiten 退回 `fbdev`，`failed to open /dev/fb0`。前三次 push 在 `tests` / `layering` 就断了，这一步从没被执行——红叠红把一条坏门伪装成了好门 | `gh run view 49799737724 --log-failed` | 工作流装 `xvfb`，无头步骤包 `xvfb-run -a`；复跑 `49800279693` 九步全绿 |

### 加的入口：`cmd/fox`

```bash
go run ./cmd/fox list                  # 5 个 demo，表驱动，含目录与一句话
go run ./cmd/fox run diorama -menu     # 参数直通 main
go run ./cmd/fox launcher              # ~/Desktop/fox-launcher/：5 个 .command + index.html
```

浏览器不能起进程，所以"HTML 里点一下就跑"做不到；`.command` 是 Finder 双击就执行的等价物
（D-289）。5 个测试守着它：清单指向的目录真实存在、脚本可执行、`sh -n` 能解析、带绝对路径、
跑两遍不产生垃圾、从子目录也能找到模块根、未知 demo 会报错并列出全部候选。

### 补：有头是默认，选单是入口（P23.1）

- `fox`（无参数）= `fox menu`：一个 `pkg/ui` 画的窗口列出 5 个 demo，上下键 / 1-5 / 点击选择，
  Enter 进入。窗口截图见本轮实测（`go build -o /tmp/foxprobe ./cmd/fox && /tmp/foxprobe menu`）。
- 选中的 demo 以子进程启动（`go run ./examples/<name>`），自己的窗口、自己的崩溃包。
- 隐藏窗口只能显式：`FOX_HIDDEN=1` 或 `FOX_CAPTURE`，且 `FOX_HIDDEN` 会在 stderr 说明是哪个窗口被藏了。
- 选单模型与像素分离，`cmd/fox/menu_test.go` 5 条：行=demo 表、光标双向绕行、点击命中行矩形、
  6 个 demo 也仍能塞进窗口、空表不 panic。
- 实测：`/tmp/foxprobe run diorama` 打开 `Fox Engine - Diorama` 窗口（3D 大厅 + 菜单），
  `engine: 1 modules ready | logical 480x270 | 60 TPS`。

### 复跑

```bash
export CGO_ENABLED=0
make check   # fmt / vet / arch / test / doccheck / democheck
make visreg  # 没动渲染，14 张仍然一致
go run ./cmd/fox launcher -out /tmp/fox-launcher && sh -n /tmp/fox-launcher/diorama.command
gh run list -L1   # main 上最后一次：49800279693，九步全绿
```

### 这一期的教训（写进门禁的两条）

1. **测试缓存能给假绿**：凡是测试里 `exec` 出去读外部世界的答案，都要 `-count=1`，否则缓存会一直复读旧的 `ok`。
2. **红叠红能伪造绿灯**：一条流水线的后面几步，只要前面总先断，就永远没人知道它是不是好的。
   排名靠后的门（端到端、脚手架往返）要能被单独点名执行，而不是只靠"整条跑绿"来证明。

### 体检留下的、没修的（诚实清单）

- **5 个文件超过 800 行**（`internal/mcpserver/tools_headless.go` 1 635、`internal/headlesscheck/main.go` 1 446、
  `examples/topdown/game/game.go` 1 181、`examples/diorama/game/world.go` 1 043、`pkg/headless/headless.go` 1 002）。
  前两个是工具表与验收脚本，本身是"平铺的清单"，拆开收益低；后三个是示例世界，拆要先有场景层。
- **最长的四个函数**：`mcpserver.Tools`（339 行，2 条语句，纯字面量）、`headless.handle`（318 行 / 207 条语句）、
  `checkDiorama`（163 行）、`platformer.FixedUpdate`（161 行）。`handle` 是唯一真该拆的（按命令分组）。
- **15 个包没有测试**：其中 7 个是 `main`（`cmd/*`、`examples/*`），`internal/headlesscheck`/`doccheck`/
  `democheck`/`visreg`/`captureall` 是"门禁本身"，靠跑起来验证；`pkg/debug`、`pkg/debugdraw`、
  `pkg/parallax` 之外的 `internal/demos` 是表。
- **覆盖率没有门槛**：`pkg/ui` 62.8%、`pkg/text` 58.7%、`pkg/render` 52.9%，`pkg/gfx3d` 74.8%。
  没有 `-coverprofile` 的 CI 闸门，跌下去不会有人知道。
- **`pkg/physics/box2d` 里有 6 处 `panic`**：是 cgo 绑定的入参校验，属于库边界；但调用方没有统一的
  `Recover` 兜底，一个坏参数会掀掉整个游戏循环。

## ㉘ P24：网络锁步（`pkg/lockstep`）

### 它保证什么

- 两个（最多 8 个）玩家在同一 tick 上收到同一组命令，因此走进同一个世界。
- 输不起延迟时不静默等待：先猜、后改、把改过的重演一遍，并把"改过"这件事记在 `Stats.Rollbacks` 里。
- 真不同步就喊：报 tick 与双方哈希，不假装没事。

### 它不保证什么（写在这里，免得下次当 bug 修）

- 没有大厅、匹配、房间列表、断线重连、NAT 穿透、加密；没有权威端。
- 没有任何 demo 联网：`examples/*` 仍是单机，`pkg/lockstep` 只有测试在用。
- 回放录制没有做（帧日志是它的地基，不是它）。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0
go test ./pkg/lockstep -count=1 -v        # 9 个测试，含真 socket 双端 300 tick
go test -race ./pkg/lockstep -count=1     # 只有 TCP 的两个泵是 goroutine，race 干净
```

对着输出看四件事：

1. `TestPerfectLinkStaysInSync`：`Rollbacks=0`、`Predicted=0`，两端 checksum 相同。
2. `TestLatencyPredictsRollsBackAndConverges`：`Predicted>0` 且 `Rollbacks>0`；最后 10 tick 之前的历史逐 tick 哈希一致。
3. `TestDroppedFramesPredictButNeverDesync`：`WithDrop(n%4==0)` 下 `Desync()` 为 nil，`Ticks` 仍是 400。
4. `TestRealSocketKeepsTwoWorldsTogether`：真 TCP 上跑到 300 tick，两端"最新一个都确认过的 tick"哈希相同。

### 这一期被自己的测试抓到的错（全部是真错）

| 现象 | 真因 | 修法 |
| --- | --- | --- |
| 完美链路两端 checksum 不同 | 模拟器自己不看对端，但"猜"的实现依赖"最后一次听到的命令"，回滚重演时猜出了别的值 | 猜 = 该 tick 之前最近的已确认命令，纯历史函数（D-294） |
| 4 tick 延迟下报 tick 390 不同步 | 校验和发的是刚跑完的 tick，而它可能还带着猜测；修正后哈希被重写，对面收到的是旧值 | 只发 confirmed tick 的哈希，且宣布点单调向后扫（D-295） |
| 真 socket 双端各卡 20 秒 | "deadline 设为 now" 的探测在 Go 里读不出已缓冲的字节 → socket 永不排空 → 两边都卡在写 | 读、写各一个 goroutine + 队列，`Send` 不阻塞（D-296） |
| 真 socket 跑到 3000 tick 偶尔不同步 | 回滚重演沿用了第一次拍的快照，那快照属于"前面猜错"的世界；下一次回滚从它恢复就撤销了修正 | 重演时重拍每一 tick 的快照（D-297） |
| 卡住时同一 tick 被提交两次后不同步 | 覆盖了已经告诉对面的命令 | `Submit` 首写胜，重复只重发（D-298） |

## ㉙ P25：阴影、法线贴图、后处理（`pkg/gfx3d`）

### 它保证什么

- 一盏主光能投影：遮挡物下面的地板变暗，离它远的地板不变。
- 法线贴图能改受光：同一块面，只换贴图里的红/绿倾斜，一边变亮一边变暗；`NormalStrength` 拉到 0 回到无贴图的结果。
- 后处理是逐帧确定的纯函数：暗角压四角不压中心，泛光让亮点旁边的像素变亮，同一世界连画两次逐字节相同。

### 它不保证什么（写在这里，免得下次当 bug 修）

- 只有**一盏**主光投影；点光源不投影。没有级联、没有立方图阴影、没有体积光与软阴影（PCF 3×3 就是全部）。
- 阴影图覆盖整个场景：物体越小，影子越糊；超出包围盒的点一律按"有光"算。
- 后处理没有 HDR：亮部在 8 位缓冲里已经被削顶，`Threshold` 切的是削过的值；泛光是 4 倍降采样盒模糊。
- 法线贴图只吃切线空间图；没有视差贴图、没有细节层、没有高度图。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0
go test ./pkg/gfx3d -count=1 -v -run 'TestNormalMap|TestShadow|TestPost'
go test ./pkg/gfx3d -count=1              # 全包 16 条
make check                                # fmt/vet/arch/test/doccheck/democheck
```

对着输出看四件事：

1. `TestNormalMapTiltsTheLighting`：两个反向倾斜里必须一个变亮一个变暗（不硬编码手性），`strength=1e-6` 与无贴图相差 ≤2。
2. `TestShadowFallsUnderTheOccluderOnly`：箱子旁边的地板至少暗 80，远处地板变化 ≤4。
3. `TestPostVignetteAndBloom`：暗角四角 < 中心且中心 ≥200；泛光让亮点旁边的墙变亮。
4. `TestPostIsDeterministic`：同一世界连画两次，`pix` 逐字节相同。

可视证据：`gfx3d-fx-before.png` / `gfx3d-fx-after.png`（同一场景，后一张开阴影+法线贴图+后处理）。

### 这一期被自己的测试抓到的错（全部是真错）

| 现象 | 真因 | 修法 |
| --- | --- | --- |
| 整片地板只有一道十字亮着，其余全暗 | `lit()` 读深度图时用 NDC 的 y（向上），写图时用屏幕的 y（向下），每个点比的是镜像行 | 取样时把 v 翻转（D-302） |
| 墙的正中间漏一个黑像素（共边三角形缝隙） | 两条边从相反方向计算，浮点误差让该像素被两个三角形同时判为外侧 | 边测试留 1e-9 slack（D-303） |
| 贴了法线贴图毫无变化 | 测试里把光方向写在了墙面所在的平面内（`n·l = 0`），只剩环境光 | 光要有朝向相机的分量；测试改成"两个反向倾斜里必有一亮一暗" |


## ㉚ P25：脚本 VM（`pkg/vm`）——**已退役，见 ㊵**

> 这一节保留为历史：`pkg/vm` 在 R7 被删除（D-384），`go test ./pkg/vm` 不再有效。
> 现在脚本走 `pkg/lua`，验收在 ㊵。

### 它保证什么

- 同一份源码编译两次得到逐字节相同的程序；同一份程序跑两次得到同样的全局量。
- 一个永不 `yield` 的脚本只花掉一帧的燃料（默认 2 万条指令），不会挂住进程。
- 每条运行时错误都带源码行；每个语法错误都是 `*SyntaxError` 并带行号。
- 脚本能做的副作用只有宿主函数：没有宿主名单之外的出口。

### 它不保证什么（写在这里，免得下次当 bug 修）

- 没有函数、闭包、数组/表、`break`/`continue`、模块与字符串库；`yield` 是唯一的并发原语。
- 没有垃圾回收问题（值都是定长结构），但也没有引用类型：字符串拼接会分配。
- 燃料用尽时脚本停在中途，逻辑只推进了一半；要不要原子性由 `yield` 的位置决定。
- 本期没有任何示例使用它：示例在本期被删除，VM 目前只有测试在用。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0
go test ./pkg/vm -count=1 -v      # 17 个测试
go test ./pkg/vm -run TestEndlessLoopGivesTheFrameBack -count=1 -v   # 无限循环只花一帧
```

对着输出看四件事：

1. `TestWhileAndYield`：`while` 里 `yield` 的脚本正好 6 次 `Run` 走完（5 次自增 + 收尾）。
2. `TestEndlessLoopGivesTheFrameBack`：`while (true)` 在 `Fuel=500` 下返回 `OutOfFuel`，`Steps()==500`，且 `Done()` 仍为假。
3. `TestRuntimeErrorsCarryTheLine`：`a / 0` 的报错里同时有 `line 2` 和 `division by zero`。
4. `TestValidateRejectsHandBuiltJunk`：手搓的坏程序（跳出去、常量越界、栈下溢、arity 不符）在运行前就被拒。

### 这一期被自己的测试抓到的错

| 现象 | 真因 | 修法 |
| --- | --- | --- |
| `&&` / `||` 的代码生成一开始是"先算两边再合并" | 那样 `false && boom()` 会 boom，短路在语言里不存在 | 改成跳转式短路，并加 `TestShortCircuit` 数宿主调用次数（D-307） |
| `-7 % 3` 得到 `-1` | 用 `int64` 截断实现取余，负数符号跟着被除数走 | 改用 `math.Mod` 再按除数符号校正，负数也符合直觉 |

## ㉛ P26：网络游戏层（`pkg/netgame`）

`pkg/lockstep` 回答的是"两个（或多个）peer 怎么同意同一个 tick 发生了什么"。这一期补的是它下面那层和上面那层：
一个玩家的一帧意图怎么变成 4 个字节、一个帧循环怎么把真实时间换成 tick、一个房间怎么把人凑齐并分配座位、
三个人怎么在一条星形链路上互相听见。

### 它保证什么

- `Input.Encode` / `DecodeInput`：轴误差不超过 1/127，按钮无损，满行程解回来正好是 1、-1，越界夹紧不环绕，NaN 变 0。
- `Clock.Advance`：一帧的 dt 换成"该跑几个 tick"，`MaxCatchUp=5` 封顶，负数与 NaN 不产生 tick，`Alpha` 永远在 `[0,1)`。
- `Arena`：同一串命令在两个新世界里逐 tick 校验和相同（240 tick）；`Snapshot`/`Restore` 之后的世界不仅哈希相同，
  再跑 10 tick 也逐 tick 相同；截断、版本不符、玩家数为 0 的快照被拒绝。
- `Match`：600 帧之后两个 peer 没有 desync、tick 差不超过 8、stats 有数；"等对面"的 tick 记在 `Owed()` 里，不丢。
- `Room` / `Client`：错码与满员都被**答复**（不是超时），座位号 1..n-1 唯一、按加入顺序，ready 屏障之后再开赛。
- 三人真 socket：房主 + 两个 guest，400 帧输入跑完之后没有任何 peer 报 desync，且三个 peer 在**同一个已确认 tick** 上的哈希一致。

### 它不保证什么（写在这里，免得下次当 bug 修）

- 没有匹配服务（房间码靠人说）、没有 NAT 穿透、没有中继服务器（房主就是中继）、没有加密、没有运行中重连。
- 没有服务端权威模拟：三个人都是"客户端"，房主只转发不裁决，作弊者可以改自己的输入。
- 超过 16 个按钮、比一字节更细的轴、摇杆速度，都不支持。
- guest↔guest 延迟是直连的两倍（星形）；房主掉线整局结束。
- `Room` 不是并发安全的：一个 goroutine 拥有它（监听在内部 goroutine，但 accept/ready/start 是顺序步骤）。
- 没有任何示例联网：`examples/` 仍是单机。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0
go test ./pkg/netgame -count=1 -v        # 8 个测试
go test ./pkg/netgame -count=5 -race     # 真 socket 与大厅，重复跑，带竞态检测
go test -count=1 ./internal/archtest     # netgame -> lockstep 这条边必须被声明
```

对着输出看四件事：

1. `TestInputRoundTripsThroughFourBytes`：0.37/-0.62 这类"不是键盘整数"的值也能原样回来，2/-3 夹到 1/-1。
2. `TestArenaSnapshotRestoresExactly`：两个从同一份快照恢复的世界再跑 10 tick 仍然哈希相同。
3. `TestTwoMatchesStayInSync`：600 帧、单帧延迟的链路上零 desync。
4. `TestThreePlayerMatchOverTCP`：真 socket + 大厅握手 + 房主转发，三个 peer 在同一个已确认 tick 上哈希一致。

### 这一期被自己的测试抓到的错

| 现象 | 真因 | 修法 |
| --- | --- | --- |
| 三人 socket 测试在第 271 帧报 `send queue full, peer is not reading` | 测试用 for 循环把 400 帧（真实时间 6.6 秒）在 30 毫秒里跑完，灌进 socket 的帧数远超任何链路能承载；同时中继把这个 `ErrBacklog` 当成致命错误 | 中继对 `ErrBacklog` 改为丢这一份（输入帧自带冗余，下一条就补回来），测试按 300µs/帧走真实时间（D-313） |
| 测试里顺序调用两个 `Client.Ready` 卡死 5 秒 | `Ready` 是"发送 ready 再等 start"，房主要收齐所有 ready 才发 start；顺序调用是一个自我死锁 | 测试并发调用；这条也写进 `Ready` 的注释 |
| `-race` 报 `Room.started` 数据竞争 | 测试在 goroutine 里跑 `WaitReady`，主 goroutine 同时调 `Session`；房间本身也没有锁 | `Room` 内部加锁、监听器常驻 goroutine、`Session` 在锁内读 `started`；并明确"一个 goroutine 拥有房间" |
| 第三个 peer 加入已满的房间只能等到自己超时 | `Accept` 满员就返回，之后再没人读 listener，"房间满了"被翻译成"网络卡了" | 监听器常驻、满员也回 `deny`（D-312） |
| 快照恢复后的"续跑"对不上 | 测试拿已经跑过 10 tick 的 a 和刚恢复的 b 比——比的是两个不同的时刻 | 换成两份都从快照恢复的世界再比（测试写错，不是引擎错） |

### 能看到什么（两个进程真打）

`cmd/fox-arena` 是这一层唯一的示例：一个窗口一个玩家，房间码是人说的，没有美术。

```sh
# 终端 A
make arena                          # 打印 "room 1A2B3C at 127.0.0.1:51234 — waiting for 1 guest(s)"
# 终端 B
make arena ARENA_ARGS="-join 127.0.0.1:51234 -code 1A2B3C"
```

WASD 或方向键飞，空格开火。两边的窗口画的是同一个世界，因为两边跑的是同一串命令。

没有显示器也能验（这条是本期的实际验收记录）：

```sh
/tmp/fox-arena -host -addr 127.0.0.1:58123 -seconds 3 > host.log 2>&1 &
/tmp/fox-arena -join 127.0.0.1:58123 -code <CODE> -seconds 3 > guest.log 2>&1
```

```
--- host ---
room 506307 at 127.0.0.1:58123 — waiting for 1 guest(s)
everyone is here; starting
host: 180 ticks, hash 8705c7b1eaf2941e
--- guest ---
seated at slot 1 of 2; press Enter when the others are ready
guest 1: 180 ticks, hash 8705c7b1eaf2941e
```

两行哈希相同，是同一句话：两个进程在 tick 180 上处于同一个世界。窗口关掉时若还挂着 desync，
进程以非 0 退出并打印它——脚本能抓到，人不会漏看。

## ㉜ P27：玩家设置（`pkg/settings`）

这是"打磨到商业水准"的第一块：不是加功能，是把一个每个游戏都有、但没人愿意在引擎里写第二遍的东西
做成可信的——读旧文件、修不可信的值、写回去不把文件写坏。

### 它保证什么

- `Default()` 能直接过 `Validate()`（零修复），并且 `Apply` 到一个假窗口时给出的正是默认值。
- 五个字段被改坏（mode/width/height/volume/theme/locale）时各自被修好，且**每个修复都有一条 note**，不是修了不说。
- 尺寸夹进 640×360..7680×4320 且取偶（1281 → 1280）；音量 NaN → 1；未知主题原样留下。
- 旧布局（`fullscreen`/`width`/`height`/`volume`/`muted`/`theme`，无 `version`）升级成功并如实报告；
  `version` 比本 build 高的文件返回 `ErrNewerVersion`；`""`/`{`/`[1,2,3]`/`"x"` 都被拒。
- 保存 → 读回逐字段相等；目录不存在会自动建；写完不留 `.settings-*` 临时文件。
- `Keys()` 与实际写入的 JSON 键**完全一致**（设置页照着它画，两边不许漂）。

### 它不保证什么

- 还没有设置界面：改设置目前靠手改 `~/Library/Application Support/fox-engine/settings.json`。
- 设置只接到了两个入口（`fox menu` 与 `fox-arena`）；`go run ./examples/<demo>` 直跑仍用自己的尺寸。
- 主题名、语言码只是存下来，没有做回退与切换逻辑（那是 UI 层的事）。
- 不改系统音量、不改显示器分辨率、不支持多显示器选择。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0
go test ./pkg/settings -count=1 -v     # 10 个测试
cat "$HOME/Library/Application Support/fox-engine/settings.json"   # 真机上长什么样
```

对着输出看三件事：

1. `TestDefaultPassesValidation`：默认值零修复——一个要修自己的默认值，等于每次启动都在改用户的文件。
2. `TestParseLegacyFileUpgrades`：`{"fullscreen":true,"width":1281,...}` 读成 fullscreen + 1280×720，并且 note 里写着升级过。
3. `TestSaveLoadRoundTrips`：保存的文件读回来逐字段相等，目录里没有残留临时文件。

### 被自己的测试抓到

| 现象 | 真因 | 修法 |
| --- | --- | --- |
| 测试要求"五个字段各有一条 note"，实际只有四条 | 空 `theme`/`locale` 被默默改成了默认值，没有报告：修了不说，等于让玩家怀疑自己的文件 | `Validate` 补上这两条 note，测试保持严格（D-316） |

## ㉝ P28：能走完的界面、能编辑的文本、能闭环的设置

上一期把设置的**数据**做完了，界面上却连一个开关都没有：全屏、垂直同步、分辨率在全仓没有一处实现，
UI 只有 Enter/Space 激活，文本框只能"末尾追加 + 退格"。这一期把这三块补到"一个真人能自己走完"的水准。

### 它保证什么

- **键盘/手柄能走完任何一个界面**：Tab 正向遍历、Shift+Tab 反向、两端回绕；禁用的、隐藏的、被 modal 挡住的
  控件都会被跳过；`Input.Tab` 是方向不是布尔；十字键 = 方向键、A = Enter、B = Esc、肩键 = Tab。
- **焦点看得见**：键盘/手柄移动过焦点后，焦点控件外圈画 2px 强调色环；鼠标一按下环即消失（`FocusRing()` 可测）。
- **Esc 是"返回"而不是"什么都不做"**：先退 modal，再关最前窗口，都没有才交给 `OnCancel`；关窗同时清掉
  指向隐藏控件的焦点（否则下一次回车点到一个看不见的东西上）。
- **文本框是真文本框**：光标按 rune 走、Home/End、Shift+方向选、Delete 向前删、Ctrl/Cmd+A 全选、
  C/V/X 复制粘贴（系统剪贴板可挂钩子）、`MaxLen` 对粘贴同样生效；中文输入法提交的文本与 ASCII 走同一条路。
- **设置闭环**：`fox menu` 里 F10 打开设置页，7 行（窗口模式/分辨率/垂直同步/音量/静音/主题/语言 + 恢复默认 + 关闭），
  **改一项就生效、就落盘**；重开进程读回来还是那一份。F11 在任何 demo 里都能全屏，且会写回设置文件。
- **标题栏不再切字**：窗口标题栏高度跟随字体行高（13px 字体 → 22px 条），五个 demo 的窗口标题都完整。

### 它不保证什么

- 左摇杆不做导航（只接十字键），理由见 D-321；重复导航要等 UI 层有钟表。
- 剪贴板默认只在进程内；`GetClip`/`SetClip` 钩子留给了宿主，示例里还没接系统剪贴板。
- 语言码只存不用：界面上明写了"语言"这一行会存，但引擎没有本地化。
- 设置页只在 `cmd/fox` 的选单里有入口；`cmd/fox-arena` 与五个 demo 直跑还没有入口（F11 有）。
- 主题切换只重画设置页自己；其它界面要重建 scene 才换肤。
- 文本框不横向滚动：文字长过框宽会画到框外（要裁剪/滚动是下一步）。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0
go test ./pkg/ui -count=1 -run 'Tab|Cancel|Ring|Horizontal' -v   # 导航 7 条
go test ./pkg/ui -count=1 -run 'Caret|Home|Shift|Delete|Copy|Paste|Changed' -v  # 文本 11 条
go test ./internal/demohost -count=1 -run 'Page|Mode|Theme' -v    # 设置页 8 条
make check
go run ./cmd/fox menu     # F10 设置 · F11 全屏 · Tab/方向键能走完
```

对着输出看四件事：

1. `TestPageIsFinishableWithTabOnly`：只用 Tab 能把 7 行 + 2 个按钮全走一遍并回绕——这是"手柄玩家能走完界面"的可测版本。
2. `TestPageSavesOnEveryChange`：点一下静音，磁盘上立刻有 `settings.json`，读回来 `muted: true`。
3. `TestShiftArrowSelectsAndTypingReplaces`：Shift 选中 `abc` 后打一个字，整段被替换成 `Xdef`。
4. `TestTabSkipsDisabledHiddenAndModalShadowed`：禁用/隐藏/被 modal 挡住的控件不会被 Tab 停住。

### 被自己的测试抓到

| 现象 | 真因 | 修法 |
| --- | --- | --- |
| 往 `"狐狸"` 后面打字，结果整段变成 `"abcde"`（`TestFieldEditsAtTheEnd` 红） | `Anchor` 的零值是 `0`，被当成"选区从 0 开始"，于是光标在 2 时读出一个 `[0,2)` 选区并被新输入替换 | 用 `Anchor = -1` 表示无选区，`clampCaret` 不把负数夹成 0，`editSel` 先判负（D-322） |
| 已有文字的输入框第一次聚焦后打字，字插到了最前面 | `FocusOn` 直接写 `s.focus`，绕过了 `focusOn` 里的"光标落到末尾" | 三条聚焦路径（`focusOn`/`FocusOn`/`Focused` 默认）统一 `seedCaret`，且只种一次 |
| 设置页按 Esc，窗口没了但页面还在，看起来像卡死 | `Scene.Cancel` 关窗走 `closeWindow` 调窗口的 `Press`，而设置页把"我该退出了"只挂在 `OnCancel` 上，永远轮不到 | 窗口的 `Press` 也置 `closeen = true`，✕ 与 Esc 走同一条路（D-320） |
| 窗口标题被切掉一半 | 主题写死 `TitleHeight = 14`，13px 字体行高 16 | `titleHeight()` = `max(主题, 行高+6)`（D-326） |
| 设置页底部提示里 `↑↓` 画成两个空框 | 字体子集里没有箭头字形 | 提示改用汉字"方向键/左右"，不在 UI 里赌字形存在 |

## ㉞ R1：假闭环收口

上一期把"设置"做成了一个能改、能存、能读回来的界面，但**改完只影响设置页自己**：
音量没接音频系统，Esc 在 platformer/topdown 里仍然是"退出程序"，存档只有一个文件、
玩家看不到也不敢覆盖，键位改不了。这一期把六条断掉的线接回游戏本体。

### 它保证什么

- **音量真的进音频系统**：`demohost.ApplyAudio` 把设置推给每个绑定过的 `audio.System`
  （平方曲线），`Mute` 与滑块互不覆盖；`platformer`/`topdown` 里写死的 `SetSfxVolume(0.7)` 已删除。
- **一套设置页**：`demohost.OpenSettings` 是唯一入口，pause 菜单、F10、`cmd/fox` 都打开它；
  页里多一个"控制"按钮，按下去进键位页，Esc 逐层返回（暂停 → 设置 → 控制 → 游戏）。
- **Esc 统一**：platformer 与 topdown 设 `NoQuitKey`，Esc 打开同一个暂停菜单（继续 / 设置 / 存读档 / 退出）；
  退出走 `Engine.Quit()` 而不是 `os.Exit`，`Close` 会跑、音频设备会关；退出前问一次（默认焦点在"取消"）。
  暂停时 `FixedUpdate` 直接返回 —— 有两个集成测试钉住"暂停中狐狸/玩家一像素都不动，恢复后能继续走"。
- **存档产品化**：1 个自动存档 + 3 个手存档，行上写着时间/场景/游玩时长；自动存档只有读取和删除，
  "我覆盖了检查点"点不出来；旧单文件存档在启动时被复制进第一个空槽并说一句。
- **键位重映射**：8 个动作可在设置 → 控制里改，按下即生效（不需要重启），冲突的键从原动作移走并报出来，
  落盘到 `settings.Bindings`（v2 schema，v1 文件读进来为 nil = 用默认表）。
- **uilab / enchant / diorama**：按键实验室那几页保留（它们就是展品），F10 打开同一套真设置。

### 它不保证什么

- **语言这一行仍然"存而不用"**：真正的本地化是 R2（`golang.org/x/text` + 缺翻译即构建失败的门禁），本轮没做。
- 暂停菜单没有"回主菜单"一行：五个 demo 独立运行没有主菜单，`cmd/fox` 是另一个进程。
- `cmd/fox` 的选单自己管 F10（它是手写的 `ebiten.Game`，不是 engine 模块），没有暂停菜单。
- topdown 的存档没有做（一局就是一局），所以它的暂停菜单里没有"存读档"。
- 手柄不能在**暂停菜单**里改键：捕获读的是键盘边沿，手柄重绑要等 R4 的输入层整理。
- 键位只改键盘，不动手柄映射（`settings.PadBindings` 字段与清理逻辑已就位，界面还没有）。

- **暂停时菜单盖得住一切**：引擎新增 `DrawOrder`，`demohost.Pause` 更新在 1、绘制在 950；
  碰撞线框（900）与 HUD（700）都在菜单下面，F3 文本覆盖层（1000）仍在上面。`topdown-menu`
  基线就是证据：菜单上没有玩家的碰撞框。
- **菜单的字按字体排**：行高由行高算（12px 字 → 20px 行），行宽按最长标签实测；字体按资源
  设计尺寸 12 载入。这张基线可以放大看笔画，不再有半像素重影。
- **菜单对工具可见**：`scene.json` 里有 `world.uiNodes`（名/类型/文本/绝对矩形/焦点），
  一个工具可以按名字算出"设置"这一行的中心点。
- **暂停键本身是一个动作**：两个真游戏都有 `pause`（默认 `Esc`）并出现在重绑页；无头侧
  `hold pause` 一帧就能打开菜单，然后按名字 `click menu.settings` 走进设置页、看见 `settings.volume`。
  这条端到端断言就是"AI 操作器"的最小证明：全程没有一个像素坐标是猜的。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0
go test ./internal/demohost -count=1 -run 'Pause|SavePage|Controls|ApplyAudio|KeysPage|UITree' -v
go test ./pkg/engine -count=1 -run Classify -v
go test ./pkg/ui -count=1 -run Menu -v
go test ./examples/platformer/game -count=1 -run 'Pause|Platformer' -v
go test ./examples/topdown/game -count=1 -run 'Pause|Menu' -v
go test ./pkg/audio ./pkg/settings ./pkg/input ./pkg/save -count=1
make check && make visreg && make headless-check
go run ./examples/platformer        # Esc 暂停 · 设置 → 控制 改键 · 存读档
go run ./cmd/fox menu              # F10 设置（含"控制"）
```

## ㉟ R2：本地化（语言真的能切，缺一条就构建失败）

### 保证

- **两张表、65 个 key、键集完全相等**：`pkg/i18n/assets/i18n/zh.json` 与 `en.json`。分组：
  `action.*`(8)、`controls.*`(6)、`fox.menu.*`(2)、`pause.*`(9)、`save.*`(17)、`settings.*`(23)。
- **界面 chrome 里没有中文字面量**：`internal/demohost/*.go`、`cmd/fox/menu.go` 的非测试代码中文串计数为 0
  （`pkg/ui` 只在注释与测试里出现中文）。每个字符串都走 `i18n.T`。
- **切语言即时生效**：设置页"语言"行给出 `中文` / `English`（各语言自称），选中即 `SetLang` →
  写盘 → 整页按新语言重建；暂停菜单在下一次 `Update` 发现语言变化时重建，焦点仍停在"继续"。
- **磁盘里的语言启动就生效**：`demohost.Run` 统一 `ApplySettings(LoadSettings())`，所有 demo 一处保证。
  `FOX_LOCALE=en` 可在构造之前强制一种语言（截图与工具用，不碰玩家文件）。
- **数字按 locale 走**：`i18n.N(12345)` 在 en 下是 `12,345`，在 zh 下是 `12345`；
  `i18n.T("save.minutes", 90)` 在 en 下是 `90 min`。
- **未知语言回退 zh 且不 panic**：`SetLang("xx-YY")`、`SetLang("")` 都落到 zh；
  `en-US` / `en_GB` / `EN` 都落到 `en`（`language.Match` 之后取 `tag.Base()`）。
- **门禁 `i18ncheck` 三个方向都拦**：代码里用的 key 必须都在 zh 表里、zh 与 en 键集必须相等、
  en 表里不能有没人用的孤儿 key。挂在 `make check`，当前输出 `65 keys in 2 languages, 65 call sites — all match`。
- **控件名不随语言变**：`menu.continue / menu.settings / menu.save / menu.quit`、
  `settings.mode / settings.size / settings.locale / …` 在两种语言下是同一串名字，焦点与无头脚本不受影响。
- **480×270 下设置页完整可见**：7 行 + 重置/控制/关闭 + 状态行全部在窗口内（D-347）；
  英文基线 `docs/img/baselines/settings-en.png` 就是证据，中文同版可复跑。

### 不保证

见 `docs/DECISIONS.md` 三十七节末尾：RTL、复数语法、运行时热更文本、demo 内容与选单摘要不翻译、
控制页只列默认表动作（R4 处理，D-349）。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0

go test ./pkg/i18n -count=1 -v                 # 7 个测试：切语言、区域码、回退、键集、未翻译、数字
go run ./internal/i18ncheck                    # 65 keys / 2 languages / 65 call sites
make check                                     # 全门禁（含 doccheck / democheck / i18ncheck）

# 英文设置页（这就是 settings-en 基线）
FOX_DET=1 FOX_DEBUG=0 FOX_HUD=0 FOX_AUTO=run FOX_SETTINGS=1 FOX_LOCALE=en \
  FOX_CAPTURE=dist/capture-settings-en FOX_CAPTURE_FRAME=30 go run ./examples/topdown
# 中文同版：去掉 FOX_LOCALE=en 再跑一次，两张图只差文字

make visreg                                    # 16 张基线逐像素比对
make headless-check                            # 含 hold pause → menu.settings → settings.volume
```

切语言的真实路径：

```sh
go run ./examples/topdown     # Esc → 设置 → 语言 → English；关闭后重开 demo，界面仍是英文
```

## ㊱ R3：音频总线、ducking、流式音乐、电平表

### 保证

- **六条总线，音量是三层相乘**：`master / music / sfx / ui / voice / ambient`。
  `busVolume(b) = gain[b] × master × duck[b]`，包内每一处 `SetVolume` 都从这里取，
  所以"音乐 50% + 主音量 50% + 被台词压下 0.4"就是 0.1，而不是某处漏乘。
  `PlayOn(bus, name)` / `PlayOnWith` 指定总线；`SetBusGain(bus, v)` 对**正在播的** voice 下一帧生效。
- **主音量与三条推子都由设置驱动**：`settings.MusicVolume/SfxVolume/VoiceVolume`
  （默认 0.5 / 0.8 / 1.0，`Validate` 校验 NaN 与越界，`Load` 对缺字段的老文件回填默认，
  不至于升级后突然静音），`demohost.ApplyAudio` 把它们平方后写进三条总线。
- **ducking 默认开**：`BusVoice` 上有活 voice → `BusMusic` 在 0.1s 内落到 **0.4**，
  台词结束后 0.5s 内升回 1。`SetAutoDuck(false)` 可关；**调用方自己 `Duck` 过的总线不被自动规则覆盖**
  （D-353，`Release` 交还）。
- **流式音乐内存与曲长无关**：`OpenMusic` 只解码 0.5s（88 200 B 环）+ 一个 chunk 的余量。
  测试用 30 秒（5.3 MB 解码量）的文件测"读到第一个 chunk 时源只被读了不到 3 个 chunk"。
  EOF 时 reader 自己回绕，循环不依赖设备长度；`ErrStreamUnsupported` 说清拒绝原因（采样率/位深）。
- **一帧一千次 Play 不会 panic，也不会突破预算**：48 个 slot 封顶，同级只丢（`Dropped` 增长），
  更高优先级抢占（`Stolen` 增长）；`PriorityVoice > PriorityWeapon > PriorityEffect > PriorityUI`。
- **F3 报每一条总线**：`demohost.AudioLines` 给出 `master/music/sfx/ui/voice/ambient`
  各自的 dB（地板 −60，静音显示 `—`）与活跃 voice 数，master 行聚合全部。
- **设置页有音频页**：分页行 `Pages: < Display > / < Audio >`，音频页是
  主音量 / 音乐 / 音效 / 语音 / 静音 五行，全部即时写盘并用同一帧生效。
  英文基线 `docs/img/baselines/settings-audio.png`（480×270）就是证据。

### 不保证

见 `docs/DECISIONS.md` 三十八节末尾：电平表是应用增益而非采样级 RMS、无实时 DSP（混响/低通/压缩）、
无 3D 位置音、流式只走 BGM、duck 只由 voice 自动触发。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0

go test ./pkg/audio -count=1 -v                # 含 bus/duck/stream/burst 四组
go run ./internal/doccheck                     # 799 tests / 17 baselines
make visreg                                    # 17 张基线（含 settings-en / settings-audio）
make headless-check                            # 无头协议 168 条

# 音频页与电平表的真人路径（有声音的机器上）
go run ./examples/topdown
#   Esc → 设置 → Pages: Audio → 拖 Music/Sfx/Voice，M 静音
#   F1 → F3：audio 区每总线一行；按住 V（或手柄 X）听 music 掉到 40% 再回来
```

音频页基线（`settings-audio` 条目的原样命令）：

```sh
FOX_DET=1 FOX_DEBUG=0 FOX_HUD=0 FOX_AUTO=run FOX_SETTINGS=1 FOX_SETTINGS_TAB=audio \
  FOX_LOCALE=en FOX_CONFIG_DIR=dist/capture-config/settings-audio \
  FOX_CAPTURE=dist/capture-settings-audio FOX_CAPTURE_FRAME=30 go run ./examples/topdown
```

流式音乐的真实用法（`examples/topdown` 目前仍用整曲 `PlayMusic`，接口已可直调）：

```go
f, _ := os.Open("bgm.ogg")          // 44.1kHz；循环由 reader 负责
sys.OpenMusic(f, audio.FormatOGG)   // Streamer 后端下内存恒为 ~88KB
```

## ㊲ R4：动画状态机、混合树、FSM 热重载

### 保证

- **谁播什么由数据决定，不由 `if` 决定**：`anim.Machine` 拿一张 `FSM`（节点 + 箭头 + 参数）跑。
  平台示例里没有一行"如果速度大于 40 就播 run"：`Update` 每帧只写 `speed/vy/ground/hurt` 四个参数，
  节点 `idle/run/jump/fall/hurt` 与 13 条箭头全在数据里（`examples/platformer/game/fsm.go`
  与 `assets/anim/player.fsm.json` 是同一张表的两种写法）。
- **参数是三种，按声明解释**：`float` / `bool` / `trigger`。未声明的名字写进去会被拒（`ErrNoParam`），
  `SetAny` 按声明把字符串转成对应的类型——所以无头协议与 MCP 只传字符串也不会写错类型。
- **trigger 只被"赢的那条"吃掉**：同一 tick 多条箭头条件都成立时，取列表**第一条**（列表顺序就是优先级），
  trigger 只在胜出的那条里 `Consume`。两条箭头共用同一个 trigger 时，败者不吃（D-364）。
- **`ExitTime` / `Duration` / `Interrupt` 三件套**：`ExitTime` 要等当前片段播到比例才放行
  （hurt 单帧 3 fps、`ExitTime 0.7` → 约 0.23s 才走得掉），`Duration` 是淡变时长（落到样本权重上），
  `Interrupt` 跳过 `ExitTime` 立即切。`AnyState` 的箭头不看当前节点（受伤从任何状态都能进）。
- **过渡期间的权重互补**：淡变中 `Sample()` 返回两条带权样本，权重和恒为 1，和 `Mixer.Fade`
  同一个曲线（`FadeProducesTwoWeightedSamples` 钉住）；出场的那条**不再发事件帧**。
- **混合树两种**：1D 在 `Points` 的 X 轴上取相邻两点按距离 lerp；2D simple 用三角形重心权重
  （三角形中心三条各 1/3 ± 0.01，边上第三点权重为 0，三角形外用最近点）。
  节点里 N 条片段**同时前进**，所以一条淡出到 0 再淡回来时接着原处播，不会跳帧。
- **FSM 是文件，改完存盘 500ms 内生效**：`player.fsm.json` 被 watch（watch 的是**父目录**，
  编辑器 rename 保存也看得见），坏 JSON **保留旧定义**并把错误显示在 F3（D-362/D-363）。
  `FOX_FSM=` 空值关掉监视（基线抓帧用），`FOX_FSM=/path/x.json` 换一个文件。
- **事件帧跨过渡只触发一次**：`run` 片段的脚步事件在 `idle→run` 淡变中不会因为两条都在播而响两遍。
- **F3 有一段 `[anim]`**：当前节点与已播时长、四个参数、最近 5 条过渡（`fall->hurt hurt->run …`）。
  基线 `docs/img/baselines/platformer-anim.png`（480×270，帧 150，`-f3`）就是证据。
- **无头与 MCP 都能读、都能写**：协议命令 `{"cmd":"anim"}` 读（`state/time/clip/index/fading/params/samples/nodes/arrows/recent`），
  带 `key`/`value` 写参数并补跑一帧；MCP 工具 `fox_anim` 是同一件事的可读版本。

### 不保证

见 `docs/DECISIONS.md` 三十九节末尾：不是骨骼动画状态机（无骨骼/蒙皮/root motion）、
没有子状态机嵌套、2D 只有 simple 重心混合、热重载只重载 FSM 不重载片段与图集。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0

go test ./pkg/anim -count=1 -v                 # 含 sm_test 11 + tree_test 5
go test ./examples/platformer/game -run FSM -count=1   # 热重载 500ms 内到达、坏文件被送达
make check                                     # 824 tests / 49 tools / 18 baselines
make headless-check                            # 含 checkAnim：五节点、四参数、起搏与触发

# 真人路径：看状态机自己跑
FOX_AUTO=run go run ./examples/platformer      # F3 → [anim] 段随狐狸跳/落/受伤变
# 改文件看热重载：编辑 examples/platformer/assets/anim/player.fsm.json
#   把 run 的 speed 阈值从 40 改成 0 → 500ms 内狐狸不再跑而是滑行
FOX_FSM=examples/platformer/assets/anim/player.fsm.json go run ./examples/platformer

# 无头：读状态机
go run ./cmd/fox-headless -game platformer -auto run
#   {"cmd":"anim"}
#   {"cmd":"anim","key":"hurt","value":"fire"}
```

基线单张重拍：

```sh
FOX_DET=1 FOX_DEBUG=0 FOX_HUD=0 FOX_AUTO=run FOX_FSM= \
  go run ./examples/platformer -capture dist/cap-anim -capture-frame 150 -f3
```

## ㊳ R5：着色器、离屏目标、多 pass 链

### 保证

- **一个精灵能挂一段 Kage**：`Sprite.Shader` 加 `Sprite.Uniforms`，renderer 走
  `DrawTrianglesShader`（传**整张纹理**、源坐标是**绝对像素**，D-366）。未知名/编译失败不静默：
  `ShaderFallback` 计数器 +1 后按普通 `DrawImage` 画，画面退化成"没有效果"，而不是消失。
- **一帧能先画进离屏图**：`Renderer.Target` 非 nil 时整批画进它（D-367）；`render.Target` 负责
  尺寸、`Allocs()` 计数、`Clear/DrawTo/Release`，`Resize` 同尺寸不重分配（D-368）。
- **一条链**：`Chain.Add(Pass)` + `Apply(dst, src, w, h)`，两池 ping-pong、`Half` 半分辨率、
  `Additive` 加法混合（`BlendAdd`）；某 pass 失败只 `Fails++` 并保留上一张好图。
  现成配方：`Full(name, uniforms)`、`Bloom(threshold, radius)`（bright→4 次 blur）。
- **11 个内置程序**（`pkg/shader`）：6 个精灵效果 `dissolve/outline/wave/scanline/grayscale/radial`，
  5 个后处理 `bright/blur/vignette/chromatic/crt`。全部 `//kage:unit pixels`、无循环，
  `TestBuiltins` 把 11 个**真编译**一遍当门禁（D-369）。懒编译、同名同源缓存（`CompileCount` 可断言）。
- **坐标系是内建的**：几何用 `dst` + `imageDstOrigin()/imageDstSize()`，采样用 `src` +
  `imageSrc0At(src)`，跟 device scale（macOS 实测 2）和图集偏移都无关（D-370）。
  后处理 pass 一律输出**不透明** alpha（D-371）。
- **三个 demo 各接一种用法，全部默认关**（D-368）：
  - `topdown`：世界 → 目标 → `radial`（跟着狐狸的视锥遮罩）+ `vignette` → 屏幕，`FOX_VISION=1`；
    F3 有 `post vision passes 2 frames N fails 0` 一行。
  - `platformer`：狐狸死亡用 `dissolve` 精灵效果（0.35s 烧掉再重生），`FOX_DISSOLVE=0..1` 可强制。
  - `diorama`：陈列室 → 目标 → `Bloom(0.5, 3.0)` → 屏幕，`-bloom` / `FOX_BLOOM=1`。
- **基线**：新增 `docs/img/baselines/topdown-vision.png`（帧 70）、`platformer-dissolve.png`（帧 200）、
  `diorama-bloom.png`（帧 20），三张都是 480×270。旧 18 张**一个字节没动**。
  `topdown-vision` 的像素证据：中心 `(26,24,34)` 与基线一致、左上角 `(9,8,11)`，遮罩落在该落的地方。
- **可观测**：renderer 的 `Shaded`/`ShaderFallback`、`Chain.Fails`、`Target.Allocs()` 都是公开计数；
  MCP 工具 `fox_shader` 能 `list/get/compile/check`（不需要跑游戏）。

### 不保证

见 `docs/DECISIONS.md` 四十节末尾：没有 shader 热重载、没有渲染图自动排序、没有 3D/HDR 后处理、
`blur` 是单方向 5 tap、没有 DOF/SSAO/体积光、Kage 内置程序都不带循环。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0

go test ./pkg/shader -count=1 -v        # 含 TestBuiltins：11 个程序全部真编译
go test ./pkg/render -count=1           # Target/Chain 的分配与失败语义
go test ./pkg/render -run XXX -bench . -benchtime 200x   # 链的基准：1 pass vs bloom
make check                              # 835 tests / 50 tools / 11 providers / 21 baselines
make visreg                             # 21/21

# 真人路径（每个都能看到效果）
FOX_VISION=1 FOX_AUTO=run go run ./examples/topdown      # 狐狸周围亮、边缘暗
FOX_DISSOLVE=0.55 FOX_AUTO=run go run ./examples/platformer   # 狐狸被烧掉一半
go run ./examples/diorama -bloom                          # 雕像发光

# 单独重拍一张基线
go run ./internal/captureall -out dist/capture-visreg -only topdown-vision -quiet
cp dist/capture-visreg/topdown-vision/frame.png docs/img/baselines/topdown-vision.png
```

## ㊴ R6：2D 光照（2D lighting）

**交付**：`pkg/light`（`Light`/`Map`/`Composite`/`NormalTile`）；`pkg/shader` 新增 `Blends` 组
（`multiply` + `light2d`）；topdown 的随身灯 + F3 光照面板；diorama 的主灯 + 平铺法线图；
两张新基线。

### 保证

- **点光在半径内单调衰减、半径外恰好为 0**：`Attenuation(t)` 与 `light2d` 里同一个 `(1-t)²`，
  `TestAttenuationIsMonotoneAndZeroAtTheRim` 逐 1% 步长断言不回涨、`t=1` 与 `t>1` 都是 0。
- **光图不会每帧泄漏**：`TestMapDoesNotAllocatePerFrame` 跑 30 帧 `Clear`+`Draw`，`Allocs()` 不动；
  同样的尺寸调 `Resize` 不重分配。
- **合成能做、会拒绝**：`TestCompositeRefusesNil` 对三个 nil 里任何一个返回 `ErrNilImage`；ambient
  超出 0..1 被钳制而不是被拒（它是一个旋钮，不是一个契约）。
- **法线图平铺**：`TestNormalTileTilesAndIsUnitLength` 断言 64×64 的图里 `x` 与 `x+16`、
  `y` 与 `y+16` 逐字节相同（横竖都不漏缝）、alpha 全 255、z 分量始终朝观察者；`depth=0` 是纯平的
  `(128,128,255)`。
- **有环境光兜底**：`checkLights`（`internal/headlesscheck`）跑真隐藏窗口抓两帧，比较 30×30 tile
  的均值——最亮 tile > **右上角** tile × 1.8；开灯后该角 < 关灯时 × 0.92；角落仍 > 关灯时 × 0.25
  且 > 1（不是全黑）。取右上角而不是四角，是因为底部一溜是按键提示条、画在合成之后（D-378）。
  这两帧带的是 `FOX_LIGHTS=1`，由 `internal/demos` 的 `Build` 转发（同一个 env 名，D-378）——
  转发之前这里比的是"灯关 vs 灯关"，四条断言里三条是空转。
- **关灯就是没开过**：同一段 `checkLights` 再跑一遍"灯关"，`sameTiles` 逐 tile 精确比较，
  与第一次关灯完全一致；21 张旧基线里 topdown/diorama 两张在 R6 之后仍然逐像素通过。
- **可观测**：topdown 的 F3 有 `light on  map 240x135  ambient 0.50` / `lights 2  drawn 2
  cost 0.21ms  fails 0`；`Map.Cost()`/`Drawn()`/`Fails()` 都是公开数字。
- **性能**：`BenchmarkMap64Lights`（1280×720 场景、640×360 光图、64 盏点光）在这台 M4 上
  **32µs/op、407 allocs**；`BenchmarkComposite` **0.96µs/op**。计划的目标是 ≤2ms，实测低两个数量级
  ——注意 benchmark 没有 GPU 上下文，这个数应读作上限，真实数字在 F3 上。

### 不保证

见 `docs/DECISIONS.md` 四十一节末尾：没有阴影投射（灯会穿墙）、没有逐 sprite 法线、衰减不是
inverse-square、没有烘焙/脏区、`Spec` 高光没有 demo 在用、enchant 没接光照（改成了 topdown）。

### 复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0

go test ./pkg/light -count=1 -v          # 衰减 / 光图 / 合成 / 法线平铺
go test ./pkg/shader -count=1            # 含 Blends 两个程序的真编译
go test ./pkg/light -run XXX -bench . -benchtime 200x    # 64 灯 vs 单次合成
make check                               # 842 tests / 50 tools / 11 providers / 23 baselines
make visreg                              # 23/23
make headless-check                      # 含 checkLights 的四条像素断言

# 真人路径（默认关灯，所以要显式开）
FOX_LIGHTS=1 FOX_AUTO=run go run ./examples/topdown     # 狐狸身上有暖光，四角是冷色环境光
go run ./examples/diorama -lit                          # 雕像被一盏主灯照亮，地板有起伏

# 单独重拍一张基线
go run ./internal/captureall -out dist/capture-visreg -only topdown-lights -quiet
cp dist/capture-visreg/topdown-lights/frame.png docs/img/baselines/topdown-lights.png
```

---

## ㊵ R7：Lua 模块（隔离、预算、失败不拖死游戏）

### 它保证什么

- **模块之间看不见彼此**：A 的全局量、`_G`、甚至被 A 改坏的 `string.format`，B 都看不到也用不到（`TestModulesCannotSeeEachOther`）。
- **脚本碰不到文件、进程、模块加载**：`os`/`io`/`package`/`require`/`debug`/`dofile`/`load`/`loadfile`/`collectgarbage` 在它的环境里**不存在**（`TestSandboxHasNoEscapeHatches`）。
- **权限是创建出来的**：`module.json` 写 `api: ["log"]`，那 `fox.warn`、`fox.emit` 就是 `nil`；写一个不存在的 api 名，模块在加载时就被拒绝并说明"known: …"（`TestAPIWhitelistIsEnforced`、`TestUnknownAPIIsRefused`）。
- **死循环只杀它自己**：预算 10 万条指令（实测 6.6ns/指令），超了模块被停用、错误写进面板，帧继续走；同一个脚本**每次都停在同一处**（`TestBudgetIsDeterministic` 连跑 3 次比对 `state.n`）。
- **递归不会炸进程**：无限递归变成 `stack overflow` 错误并被停用（`TestDeepRecursionIsAnErrorNotACrash`）。
- **坏文件不夺走好行为**：语法错误的 `Reload` 保留旧的 `update`，`state` 表原样留着（`TestReloadKeepsWorkingCodeOnSyntaxError`）。
- **demo 里真的有脚本在跑**：无头侧 5 条断言（模块数 = 2、每帧被调、`emit` 落地、默认关闭、世界照常跑）。

### 它不保证什么

- **不是内容格式**：关卡、实体、数值仍写在 Go 里（你拍板"这个没事"）。Lua 只决定行为。
- **没有脚本内存上限**：`SetMx` 是个 `os.Exit(3)` 的陷阱（D-381），不调用。堆由引擎的预算和栈深间接兜住。
- **没有沙箱逃逸的数学保证**：白名单 + 不注册危险库 + 独立环境是工程手段，不是形式化证明；Lua 5.1 的 `getmetatable`/字符串元表仍在环境里。
- **没有按需编译的缓存**：每次 `Reload` 重新 `Load` 一遍源码（模块只有几 KB）。

### 怎么复跑

```sh
cd /Users/frank515/Desktop/fox-engine
export CGO_ENABLED=0

go test ./pkg/lua -count=1 -v                 # 13 条：沙箱 / 隔离 / 白名单 / 预算 / reload
go test ./pkg/lua -run XXX -bench Runaway -benchtime 2000x   # 一条指令多少钱（预算怎么定的）

make headless-build && go run ./internal/headlesscheck -only lua
#   ok  lua: off by default, so a baseline sees no scripts
#   ok  lua: the demo's two modules load
#   ok  lua: modules are called every frame
#   ok  lua: fox.emit reaches the game
#   ok  lua: the world keeps running with scripts on

# 真人路径：默认关，所以显式开
FOX_LUA=1 FOX_AUTO=run go run ./examples/topdown    # 每 3 秒从脚本里冒出一个箱子；F3 的 lua 一栏有 calls/ms
```

面板长这样（F3 → `lua`）：

```
modules 2  stack 0
beat     second ok    calls 10      0.01ms  api log
demo     frame  ok    calls 602     0.02ms  api emit,rand,log
```

---

## ㊶ R8：发行链路（一个能双击的包）

### 它保证什么

- **`make app` 产出一个能双击的 `dist/Fox.app`**：`Contents/MacOS/fox`、`Contents/Info.plist`（`CFBundleIdentifier=com.frank515.fox`、版本、图标、`NSHighResolutionCapable`、`FoxCommit`/`FoxBuildDate`）、`Contents/Resources/{game.pak, icon.icns, modules/}`；`codesign --verify` 通过（ad-hoc）。
- **资源不依赖工作目录**：从 `/` 启动打的包仍然读到自己 `Resources/game.pak` 与 `Resources/modules`（实测 `assets: …/Contents/Resources/game.pak (15 files, packed)`、`lua info: demo: one crate every 3s`）。这是本节唯一真正重要的保证：**终端里能跑 ≠ 双击能跑**。
- **版本可问**：`Fox -version` → `Fox v0.24.0-ui-13-gf041b33-dirty f041b33 2026-12-16 go1.25.2 darwin/arm64`；同一字符串由 `make version` 输出，来自 `git describe --tags`，不是手写的常量。
- **崩溃与日志有落点**：`~/Library/Application Support/Fox/crash/<game>-<nanostamp>/`、`~/Library/Logs/Fox/fox.log`（保留 3 份，开档时轮转；`keep=1` 不留 `.1`——`TestOpenLogRotatesAndKeepsTheTail`）。
- **`make dmg`** 产出 14 MB 的 `dist/Fox.dmg`（内含 `Fox.app` 与指向 `/Applications` 的链接）；`make notarize` 在缺三个 secret 时**跳过**，不红。
- **打包这件事每天被机器检查一次**：nightly 的 `bundle` 作业跑 `make app dmg`，再 `cd /` 冒烟一次，产物作为 artifact 上传（D-392）。

### 它不保证什么

- **不是可分发包**：ad-hoc 签名在别人机器上第一次要右键 → 打开（或 `xattr -dr com.apple.quarantine`）。真公证需要付费账号，还没买。
- **只有一个示例被打包**：`.app` 里装的是 topdown。别的 demo 仍靠 `go run`；`fox-launcher` 的 `.command` 是它们现在的入口。
- **没有差分更新、没有崩溃上报**：崩溃包只落在本机，不上传（D-389 的反面：不联网）。
- **没有 Windows / Linux 包**：`internal/appbundle` 在非 darwin 上直接报错，`appdir` 退回 XDG 路径但没人真的在那里打过包。

### 怎么验（不要声音）

```bash
export CGO_ENABLED=0
make version            # Fox v… <commit> <date> go… darwin/arm64
make icon               # dist/icon.icns (10 slots)
make app                # dist/Fox.app + codesign --verify
make dmg                # dist/Fox.dmg

# 从 / 跑，证明资源来自包内而不是 cwd；静音 + 隐藏窗口
cd / && FOX_NO_AUDIO=1 FOX_HIDDEN=1 FOX_CAPTURE=/tmp/smoke FOX_CAPTURE_FRAME=45 \
  /Users/frank515/Desktop/fox-engine/dist/Fox.app/Contents/MacOS/fox -lua
ls /tmp/smoke            # frame.png + scene.json

dist/Fox.app/Contents/MacOS/fox -version
ls ~/Library/Logs/Fox/          # fox.log（抓帧运行不写）
```

`Info.plist` 里该有的键（`internal/appbundle` 的 `plistFor`）：

```
CFBundleExecutable fox        CFBundleIdentifier com.frank515.fox
CFBundleShortVersionString    v0.24.0-ui-13-gf041b33-dirty
CFBundleVersion               f041b33
CFBundleIconFile              icon.icns
NSHighResolutionCapable       true
FoxCommit / FoxBuildDate      可追溯字段
```

---

## ㊷ R9：运行时保障（内存面板、soak、稳定性表、Windows 编译）

### 它保证什么

- **F3 有内存一栏，且是内建的**：打开 F3，`[mem]` 段在任何游戏里都在（`heap`/`sys`、`obj`/`gc`/`pause`、`stack`/`goroutines`），不需要游戏注册；F3 关着时零成本（不调 `ReadMemStats`），`Frozen` 时三行照样在但没有数字（基线不会因机器不同而红）。
- **"漏没漏"是可计算的**：`meminfo.Trend` 用最近 8 个样本的斜率，跳过启动台阶；`+0 KB/千帧` 与 `+40 KB/千帧` 是两种命运，而一张快照分不出来。
- **`make soak` 会红**：五个 demo 各 3000 帧，每 250 帧强制 GC 后采样，斜率超 24 KB/千帧或 2000 对象/千帧就失败。实测全部通过（`diorama` 稳态 184 MB、斜率负值——3D 缓冲是常驻不是泄漏）。
- **`mem` 命令可信**：`headlesscheck` 断言"强制回收后不大于回收前"（否则说明命令在返回缓存）与"回答了"、"还在跑之后还回答"。
- **没有包是未分类的**：`stabilitycheck` 在 `make check` 里跑，43 个 `pkg/*` 全部有级别（27 Stable / 15 Beta / 1 Experimental），表里出现不存在的包也红。
- **Windows 至少能编译**：`GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...` + 五个 demo + `go vet` 全绿（本机实测，CI 同命令）。这抓到了一个真问题：`internal/captureall` 的 `syscall.Setpgid`/`Kill` 让整个仓库在 Windows 上编译不过（`kill_unix.go`/`kill_windows.go` 拆开修好）。

### 它不保证什么

- **不保证 Windows 能跑**：只是编译通过。没人用 Windows 玩过 Fox，`docs/STABILITY.md` 明说。
- **不保证"不卡"**：soak 只看内存。帧时间漂移是 `visreg` 与 `playtest` 的事，它们看的是不同的问题。
- **不保证内存预算**：阈值是泄漏探测器不是预算表；`diorama` 的 184 MB 稳态没有超标，但它对一个 480×270 的陈列室来说不算小，这就是 3D CPU 光栅的现状。
- **不保证稳定性表是对的**：`stabilitycheck` 只查完整性；一个包该是 Stable 还是 Beta 是人的判断。
- **不保证"灌命令"也能读到同样的内存**：`mem` 的读数与客户端节奏有关（D-401）。发一条读一条时 `diorama` 3000 帧稳态 184 MB 不涨；把同一批命令一次性塞进 stdin，Ebiten 的图形命令队列不被排空，读数按 0.75 MB/帧线性涨（实测 2304 MB）。soak、`headless.Client`、`headlesscheck` 全是发一条读一条，所以它们看到的是前者；一个自己管道灌命令的脚本看到的是后者，且**不是引擎泄漏**。

### 怎么验（不要声音）

```bash
export CGO_ENABLED=0
make stability                      # stabilitycheck: 43 packages — 27 stable, 15 beta, 1 experimental
make headless-build
go run ./internal/headlesscheck -only mem -parity=false   # 5 条断言
make soak                           # 12 秒，5 行 ok/LEAK
make check-windows                 # GOOS=windows 的 build + vet + 五个 demo
```

F3 面板（`-overlay` 打开后 `overlay` 命令）：

```
FPS  60.0   steps 1
...
[mem]
heap 38.2 MB   sys 71.4 MB
obj 21k   gc 14   pause 0.31 ms
stack 1.1 MB   goroutines 9
[world]
...
```

---

## ㊸ 三期：《余烬擂台》三期出口（三张图、两套火、Boss 二阶段、记录本、p99、发行物）

### 它保证什么

- **三张地图是真的三张，不是一张换色**：`maps.go` 里 `arenas` 是三条 `arenaDef`，房间半宽 7.4 / 9.6 / 5.6，环境光 `.42/.30/.47`，地板瓦片 4.75/6.2/3.6，相机距离 8.8/12.4/7.2，火盆 6/8/4 个，波次表各写各的（`0.5,32,88,146,205` / `0.5,38,98,156,220` / `0.5,30,82,134,186`）。`sim.go`/`world.go` 里包级的 `arenaHalf`、`brazierSpots` 全删了，边界、出生半径、Boss 出生点、波次全部读 `w.def`。
- **三张图一眼能分开**：三元色板 ring 暖灰、hall 冷青灰、tomb 暖砂岩；`hall` 泛粉的**真凶**是每个火盆脚下那张 4.8 单位的加法暖色光池（8 个铺满地面），不是 3D 灯——所以有了 `poolScale`，`hall` 缩到 0.8。
- **两套火形态是可玩的取舍**：`池`（半径 2.7、地面燃烧 9 秒、伤害满额）落一个；`墙`（半径 1.5、寿命 4.6、燃烧 ×1.45）沿瞄准法线一次落三个（`-1.4/0/+1.4`）。`R` 切，`Y` 也是（手柄）。火池上限从 8 扩到 12，`emberTable()` 的 `form` 行进了动作表、回放位（`bitForm`）和校验和（`i(p.form)`）。
- **Boss 二阶段不是"血少了跑快点"**：进二阶段立刻转 12 发固定角度的灰潮环（`ashRing`，`ashShots=12`、`ashShotSpeed=4.6`、`ashShotLife=0.95`、起手 `ashTelegraph=0.55`），角度固定所以缺口固定——**能学会**是设计，不是巧合；熄灭周期从 2.9 秒拉长到 3.9（`bossSnuffCD2`）。`slotShots` 从 8 扩到 16，否则 12 发里 4 发画不出来。
- **一局结束会留下东西**：`records.go` 写 `~/Library/Application Support/Fox/ember/records.json`（`FOX_RECORD_DIR` 可改），字段 `Runs/Wins/BestTime/BestKills/BestWave`；写 `.tmp` 再 rename；坏文件只 log 不 fatal；死亡页/胜利页/标题页都印这行，破纪录再印一行「新纪录」。`retryWave` 清 `noted`，否则一个会话只有第一次死亡入账。
- **手柄能走完整个环**：Start（`StandardGamepadButtonCenterRight`）开暂停——**不是 B**，B 在游戏里是冲刺，用 B 开暂停会让每次冲刺都弹菜单；`Pause` 是 `ui.Input` 的独立字段（注释里写了为什么和 `Cancel` 分开）；`in.Cancel` 在开菜单那一帧要清掉，否则菜单当帧就被自己关掉。死亡页 `Y` 看回放，和 `V` 等价。`TestEveryVerbIsBound` 对每个动词同时断言"有键"和"有手柄键"。
- **帧预算有数字，不是形容词**：`perf.go` 采 2000 帧，报 p50/p95/p99/max；实测 `map 1, seed 7, 1200 帧`：**p50 5.88 ms / p95 6.72 ms / p99 9.93 ms / max 22.82 ms**，对 60 Hz 的 16.6 ms 有余量。
- **发行物是三个文件**：`make build` 只产 `dist/ember`（终端可跑，18.6 MB）；`make app` 产 `dist/Ember Ring.app`（`Contents/MacOS/ember` + `Resources/{dcss,fonts,icon.icns}`，先拷资源再 `codesign`）；`make dmg` 产 `dist/Ember Ring.dmg`。`.app` 从 `cwd=/` 实机跑通过——抓帧里能看到素材与中文 HUD，说明 `dcss` 与字体都从包内 `../Resources` 找到了。
- **三十秒宣传片是自剪的**：`-movie <dir>` 让 `direct()` 按 `movieBeats` 五段（0s/7.5s/15s/21.5s/27.5s，含一次人工触发的 Boss 二阶段与胜利页）导一遍，`writeFrame` 每帧回读 480×270 RGBA 落盘；`tools/mktrailer.swift` 用 AVFoundation 编码 H.264、最近邻 ×4 到 1920×1080、12 Mbps。成片 `dist/Ember Ring 预告.mp4`：900 帧 / 30 fps / 20.5 MB。

### 它不保证什么

- **没有真手柄插在机器上跑过**：本节的手柄证据是绑定表断言 + 模拟 `Pause` 输入 + 代码路径，不是"拿 xbox 手柄打了一局"。标准布局之外的第三方手柄没适配，也没测。
- **p99 是一个房间一次运行的数字**：`map 1` 是最重的房间（8 火盆 + 双灯光系统），但一个 seed 一个样本，不是分布；`max 22.82 ms` 说明**存在**掉一帧的帧，p99 只是说 99% 的帧在预算内。
- **`-movie` 的帧时间不能当预算**：那条路径每帧 `ReadPixels` 回读 + 写 518 KB，p50 会到 ~126 ms/帧，900 帧要 1 分 53 秒。这是工具开销，不是游戏帧预算。
- **宣传片没有音轨**：`frames.rgba` 只有像素；配音/配乐是另一条活，现在没有。
- **DMG 没公证**：ad-hoc 签名，别人机器上第一次要右键 → 打开。`make notarize` 缺凭据就跳过（不红），这条从 R8 起没变。
- **三张图没有难度曲线承诺**：波次是拍的，`hall` 更宽更好逃、`tomb` 更小更挤，但"哪张该在第几关"没有数值验证。

### 怎么验（不要声音）

```bash
export CGO_ENABLED=0 FOX_NO_AUDIO=1

# 三张图 + 两套火形态，各抓一帧（产物 frame.png 480×270 + scene.json）
for m in 0 1 2; do
  FOX_CAPTURE=/tmp/m$m FOX_CAPTURE_FRAME=330 go run ./examples/ember -auto -seed 7 -map $m
done
FOX_CAPTURE=/tmp/f1 FOX_CAPTURE_FRAME=330 go run ./examples/ember -auto -seed 7 -form 1

# 帧预算（非 movie 口径！）
FOX_PERF=1 FOX_CAPTURE=/tmp/pf FOX_CAPTURE_FRAME=1200 \
  go run ./examples/ember -auto -seed 7 -map 1
# ember perf: frames=1200 window=1200 p50=5.88ms p95=6.72ms p99=9.93ms max=22.82ms

# 记录本（不碰真目录，走 FOX_RECORD_DIR）
go test ./examples/ember/game/ -run 'Record|NoteResult|Verb'
FOX_RECORD_DIR=/tmp/rec go run ./examples/ember -auto -seed 7 -limit 400   # 跑完看 /tmp/rec/records.json

# 发行物
make build && make app && make dmg
cd / && FOX_CAPTURE=/tmp/apptest FOX_CAPTURE_FRAME=100 \
  "/Users/frank515/Desktop/fox-engine/dist/Ember Ring.app/Contents/MacOS/ember" -auto -seed 5
dist/ember -version

# 宣传片（约 2 分钟抓帧 + 3 分钟编码）
make trailer       # dist/Ember Ring 预告.mp4
```

---

## ㊹ 打磨：《余烬擂台》的手感与美术一遍

### 它保证什么

- **按早了的键不会消失**：`bufferWindow = 0.14s`。攻击/冲刺/投火按下时先记一笔，动作可用时再兑现；窗口过期就作废（`TestPressDuringRecoveryStillSwings` / `TestBufferExpires`）。这是"游戏吃了我的输入"这类抱怨最常见的来源，而它在截图上完全看不出来。
- **挥砍有方向**：起手时承诺一步 0.22 单位的前冲（`lungeDist`），在 wind-up 的前几帧花完。挥砍从此是"踏进去"而不是"原地放动画"，代价是这一下必须承担。
- **顿帧按受击者分级**：虫子 0.06 / 猎犬 0.075 / 守卫 0.085 / Boss 0.11 秒，击杀额外 +0.03。取 **max 不累加**——同一帧打中两个不能把游戏冻两倍久（`resolveSlash`）。
- **冲刺有拖尾**：0.16 秒的冲刺在这个尺度上只有约六个像素，没有痕迹就像瞬移；起手时在身后撒 5 颗火花，方向与位移相反。
- **死亡有尸体**：`mobFade = 0.26s`。被杀的单位会膨胀到 1.45 倍、抬升 0.5 单位、按 `k²` 淡出，然后消失（`TestKillLeavesABodyToDissolve` 盯住"fade 必须归零"，否则尸体会永久留在场上）。击杀帧直接消失是战斗里最廉价的一种观感。
- **相机不甩头**：lead（前视量 0.55）从"等于朝向"变成"7.5/s 追向朝向"，转向时相机在约 0.13 秒里滑过去而不是瞬切；滞后值存在 `World.lead`（进模拟步，不进校验和，因为它不参与任何分支）。
- **火会烧地**：每片火下面压一张 alpha 混合的深色 quad（`scorchTexture`：中部烟黑、边缘余温、五瓣不规则边），半径 1.95×火半径，1.1 秒内变深、临灭 1.4 秒淡出。这条管线只有加法 quad 不能减光，暗色 alpha 是唯一能"把地板弄脏"的手段。
- **形状与尺寸有一处真源**：`mobSize(kind)` 从 `syncActors` 里提出来，五个种类的高度只写一遍。

### 它不保证什么

- **按住攻击不会连续挥砍**：缓冲只记住"按下的那一瞬间"，攻击是 tap 动词。想要按住连击需要自动重复，那是另一套设计（会改变回放掩码的含义）。
- **烧痕不是光照**：它是一层固定的暗色覆盖，不随房间环境光变化，也不接受阴影贴图。近距离看是一张贴图，不是被烤过的材质。
- **溶解没有碎块**：只有缩放 + 抬升 + 淡出，没有碎片粒子（火花是击杀瞬间那一撮，跟溶解是两回事）。
- **相机滞后是全局的**：0.13 秒的拖拽在连续快速转向（键盘左右横跳）时会读成一点点"漂"，这是滞后的代价，不是 bug。
- **没有帧率无关性测试**：缓冲、lead、溶解都用 dt 计算，但只在 60 Hz 下实测过。

### 怎么验（不要声音）

```bash
export CGO_ENABLED=0 FOX_NO_AUDIO=1

go test ./examples/ember/game/ -run 'Press|Buffer|Kill|Dissolve'

# 手感不许改变确定性：三局 bot 对打，最长一局自动重放自校验
go run ./examples/ember -duel 3 -limit 45      # replay: verified 2786 ticks

# 火焰烧痕/溶解/拖尾出现在画面上
FOX_CAPTURE=/tmp/g0 FOX_CAPTURE_FRAME=330 go run ./examples/ember -auto -seed 7 -map 0
FOX_CAPTURE=/tmp/g1 FOX_CAPTURE_FRAME=520 go run ./examples/ember -auto -seed 7 -map 0 -form 1
```

---

## ㊺ 打磨：相机亚像素 + "背景不是一张缓冲帧"（引擎级）

### 它保证什么

- **相机只走整像素，余数交给呈现层**：`gfx3d.SubPixel`（`subpixel.go`）。每帧按目标平面换算出一像素有多少世界单位（`wpp = 2*dist*tan(fov/2)/viewH`），把相机的累计位移分解成整像素与余数：相机位置减掉余数对应的世界位移，余数（∈[-0.5,0.5] 像素）返回给调用方。
- **整帧平移落在设备像素上，不重采样**：`engine.Screen` 新增 `OffX/OffY`，`Present` 里 `Translate(OffsetX + OffX*Scale, …)`。480×270 的画布按整数倍 `FilterNearest` 放大，因此 0.33 逻辑像素的偏移就是 1 个设备像素的位移——画面在动，但一个像素都不会被插值糊掉。**整帧双线性重采样是错的**（做过对照：文字和地砖全糊），所以只能这样做。
- **为什么需要它**：狐狸步速约 1.4 逻辑像素/帧，相机连续移动但画面只能落在整像素上，于是每帧前进 1、1、2、1、2 个像素——眼睛读到的是"抖动"，不是"速度"。亚像素呈现把"抖动"变成了"匀速滑动"。
- **一次一帧，只走一次**：`World.camera()` 拆成 `stepCamera()`（写）与 `camera()`（读），`update()` 末尾只调一次（重放结束分支提前 return，不重复走）；`resetRun()`/`setArena()` 里 `sub.Reset()`，否则传送到新房间时那一帧会带着旧的余量抖一下。
- **背景不是一张缓冲帧**：房间多了四层不同尺度的东西——跨整间屋子的 `grimeTexture`（3 倍频 fbm 污垢，铺满 `half*2+0.8`，专门用来打破地砖的 4.75 次重复）、中央的 `emblemTexture`（外环 + 内环 + 12 个刻度 + 4 条辐条，加法混合，随光池明暗而不是硬贴在地板上）、墙顶的压顶石（`coping.*`，`Box` 顶在墙头，墙从此有厚度和上边缘）、16 块碎石（`Taper` 三棱石 + 每块一张接触阴影 `texScorch` 暗色 quad，避开房间中心 2.2 半径）。
- **石头不再被 3D 灯吃掉**：碎石的材质改成 `Unlit` + 中灰 tint。只受 3D 点光的石头在房间中央只剩环境光，出来是纯黑剪影（看着像地板上的洞）；改成"自带亮度、交给 2D 光图去乘"之后，靠近火盆变暖、远离火盆变暗，同一块石头在画面里是活的。
- **修掉一个真的看不见的 bug**：`pillar.*` 一直是 `Scale: (1,-1,1)`——`Taper` 的顶面在 `y=-h`（本来就朝上），再翻一次就整根柱子沉到地板底下。三张图的 6/8/4 根柱子从来没画出来过。去掉翻转后柱子才立起来。
- **地贴必须双面**：`Quad` 铺平之后背面朝上，默认背面剔除会把 grime/emblem 整个剔掉（这就是徽记"加了但看不见"的真正原因，不是亮度和高度的问题）。

### 它不保证什么

- **不解决画面精度**：整帧仍只有 480×270。实测 `gfx3d` 画 480×270 是 1.81 ms/op、960×540 是 6.51 ms/op，而整帧已经是 p50 5.88 ms——2 倍内部分辨率在 16.6 ms 的预算里放不下，所以这条路只能是"更平滑"，不可能是"更清晰"。
- **整帧平移，包括 UI**：HUD 和横幅跟世界一起移动，最多 0.5 逻辑像素（3 倍放大下 1.5 个设备像素）。字会有极轻微的呼吸感，这是单帧缓冲的代价；要彻底分开得把世界先渲进离屏图再合成。
- **视差误差在半像素量级**：近处和远处以同样的亚像素量平移，0.5 像素内这条相机上的误差小于 0.1 像素，低于一个像素能表达的最小差异。
- **柱子立起来了，但没有投影**：只有 2D 光图，没有阴影贴图。碎石有接触阴影，柱子和墙没有。

### 怎么验（不要声音）

```bash
export CGO_ENABLED=0 FOX_NO_AUDIO=1

# 亚像素：偏移不超过半个像素，相机 + 偏移永远等于请求的相机，偏移至少有 5 个不同取值
go test ./pkg/gfx3d -run SubPixel -v

# 画面：两张基线（原来是空地砖，现在有污垢、徽记、压顶石、碎石、立起来的柱子）
FOX_CAPTURE=/tmp/p0 FOX_CAPTURE_FRAME=190 go run ./examples/ember -auto -seed 7 -map 0
make visreg        # 26 baselines match
```

---

## ㊻ 文本层：汉字为什么会糊，以及怎么止住

### 它保证什么

- **用设计字号，不缩放**：Fusion Pixel 是 12px 的脸（`fusion-pixel-12px-sc.ttf`）。`Examples/ember` 之前用 11 号，等于把轮廓整体缩了 11/12——**每一个汉字的边缘都落在两个像素之间**，而着色器（shaper）永远开着抗锯齿，于是笔画被摊成灰色。同一句「光会咬人」：11 号下图里的「口」已经碎掉，「会」的横竖连不上；12 号下是干净的 12px 像素字。这不是渲染后端的问题，是字号没对准设计值。
- **单行文本落在整像素上（`Font.Snap`，默认开）**：居中和右对齐以前是交给 shaper 的 `AlignCenter/AlignEnd` 去算的，基准点因此经常落在半像素上——一个字都还没画，整串已经虚了。现在 `DrawAlign` 自己量宽、自己减半、再 `math.Round`，然后把对齐方式改成左对齐交给 shaper。多行块保留 shaper 的对齐（块的 x 是块的边，不是基线）。
- **HUD 文字有 1px 暗边（`Font.Shadow`）**：字压在会动、有噪点的地板上，就算像素完美也读成模糊。阴影先画一遍 `(x+1, y+1)`，再画正面；`ember` 里设成 `RGBA{0,0,0,190}`。
- **所有示例一起变清楚**：`Snap` 在 `LoadBytes` 里默认打开，所以 `uilab`/`enchant`/`sokoban`/`platformer` 和暂停菜单的文字也走在整像素上（这四类画面本来就落在整数坐标，26 张基线里只有 `ember` 两张真的变了像素）。

### 它不保证什么

- **不换字体、不做字形替换**：仍是一个 12px 的脸，没有 24px 的标题脸。`sokoban` 的 24 号大字是同一张脸放大——**放大就是糊**，那是一处待改的地方。
- **不做字距/断行优化**：`DrawBlock` 仍是按宽度硬换行，中文没有避头尾。
- **阴影只有一个方向**：`(+1,+1)`，没有描边（四向）。压在纯黑区域上的白字会少一点厚度。
- **`Snap` 会让缓慢滚动的文字跳**：它按整像素取整，滚动条一类的动画文字要显式关掉。

### 怎么验（不要声音）

```bash
export CGO_ENABLED=0 FOX_NO_AUDIO=1

# 两张 ember 基线：HUD 与横幅的汉字应该是实心笔画 + 1px 暗边
make visreg        # 26 baselines match

# 放大看：把 480x270 的帧裁一块放大 6 倍，笔画应当是纯色方块而不是灰阶渐变
FOX_CAPTURE=/tmp/tt FOX_CAPTURE_FRAME=190 go run ./examples/ember -auto -seed 7 -map 0
```

---

## ㊼ 光照模型：地灯房间的墙为什么是黑的，以及引擎为此改了什么

这一条不是「又加了个特效」，是**开发过程中卡住的四处摩擦**，判定后落在引擎里。逐条写清「症状 → 根因 → 改了哪 → 没改哪」。

### 它保证什么

- **垂直面拿得到点光（`DefaultWrap = 0.2`）**：光栅器原来只有纯 Lambert，`n·L` 一旦 ≤0 就是零。房间的灯放在地上（`y≈0.25`），墙和柱子的法线是水平的，`n·L` 恰好≈0 —— 于是**只有地灯的房间，墙永远是黑的**，只能一个个把材质改成 `Unlit` 绕过去（碎石就是这么救的）。现在 `shader.light` 走 `(n·L + wrap) / (1 + wrap)`：正对灯的面仍然恰好是 1，与灯齐平的面拿 `wrap/(1+wrap) ≈ 0.17`，背对灯的面仍然是 0。一个加法，没有 SH，没有 deferred —— 480×270 的软光栅放不下那些。
  - **为什么是 0.2 而不是更大**：0.45 先试过，`diorama-lit` 里那盏贴着雕像胸口的小灯把狐狸**每一面都照亮成同一片橙**，体积感直接没了（对照旧基线有明显的明暗分层）。wrap 是「交界处软一点」，不是第二盏灯。
  - 每张 `World` 可以改：`World.Wrap`（0 = 用默认，负数 = 关掉，>1 截到 1）。
- **环境光有方向（`World.Hemisphere`，0..1）**：环境光原来是一个常数，地板和天花板一样亮，房间读起来是平的。现在按法线朝上/朝下倾斜：`a *= 1 - hemi*(0.5 + 0.5*n.Y)`（`+Y` 向下，所以朝下的面吃亏）。ember 用 0.45：地板比墙亮一档，墙比朝天面亮一档，不改任何材质就出现层次。
- **平坦基本体默认双面（`Mesh.TwoSided`）**：`Quad`（铺地徽记、贴花）和 `Plane` 的法线朝一个方向，铺平之后从相机这侧看正好是背面，**被剔除而且不报错**——「加了但看不见」为这个折腾过两轮。现在 `Quad`/`Plane` 构造时就带 `TwoSided=true`，`render.go` 的剔除条件是 `Mat.DoubleSided || Mesh.TwoSided`。单面的 `Box`/`Taper` 不受影响，背面剔除仍然省一半填充。
- **「这个道具到底在不在房间里」可以问了（`World.Audit`）**：`Object.AABB()`（billboard 用保守 footprint，mesh 走 8 个角点过 `Model()`）、`Object.MeshBounds()`、`World.Audit(lo, hi) []string` 一次列出所有「在房间盒子里、可见、有几何」却从没被画到的对象名。ember 的 `place()` 现在维护 `Hidden`（不可见就置位），`buildRoom()` 末尾把 `fx.*`/`actor.*` 整批隐藏，`TestEveryRoomDrawsEveryProp` 对三个竞技场各跑一遍 `Audit` 要求返回空——**六根柱子沉到地板下这件事，是靠这个才在测试里定住的**（原来是靠抓帧肉眼发现）。
- **基线只领「真的动了」的那几张（`make visreg-update`）**：`make baseline` 会把 26 张全重写，没人想动的那张也一起被偷偷祝福了。`internal/visreg -table -update` 只覆盖比对失败的，并把清单打出来当评审记录（`make visreg-update` 包了 captureall）。

### 它不保证什么

- **不是 PBR，不是 GI**：没有金属度/粗糙度，没有遮蔽，wrap 不是真的次表面散射。
- **没有分层缓冲**：世界、HUD、文字还在同一张 480×270 上。所以 `SubPixel` 平移整帧时 HUD 会跟着抖一个设备像素；`Post.Bloom` 也没法只作用在世界层。**这条判定为值得改、但没在本轮改**：它要的是「presenter 支持两层 + UI 按设备分辨率绘制」，牵动 `engine.Screen` 的呈现路径和所有 26 张基线，风险远大于今天这四处。
- **`Taper` 的锚点没动**：底面在 `y=0`、顶面在 `y=-h`，而 `Box` 是居中——不一致是真的，ember 的柱子为此带了个 `Scale(1,-1,1)`。**判定为值得改，但不该在这一轮改**：改锚点等于改所有现存几何的语义，要连带重调 ember 的柱子高度再重拍基线，属于单独一件事。
- **点光仍有半径硬截断**：`DefaultLightRadius = 6`，超出就是 0，没有平滑衰减到零的带宽，所以远处地面会出现一圈可辨认的边界。

### 怎么验（不要声音）

```bash
export CGO_ENABLED=0 FOX_NO_AUDIO=1

go test ./pkg/gfx3d -run 'Wrap|Hemisphere|TwoSided|Audit'   # 4 条光照/剔除/审计单测
go test ./examples/ember -run EveryRoomDrawsEveryProp        # 三个房间没有一个隐形道具
make visreg                                                  # 26 baselines match

# 肉眼对照：diorama-lit 的雕像应当还有暗面，ember 的墙应当读得出光
go run ./internal/captureall -only diorama-lit,ember -out /tmp/light
```

---

## ㊽ 只剩一款游戏：删掉七个 demo，把两处「知道该改但不敢动」改掉

上一轮（㊼）末尾写下了两条判定为「值得改、留到单独一轮」的事：世界和 UI 共用一张 480×270
缓冲，以及 `Taper` 与 `Box` 锚点不一致。用户这一轮的要求是把它们连同「七个 demo 换成一个」
一起做完。三条都动了引擎本身，不是只动游戏。

### 它保证什么

- **只有一个示例，而且它是一款游戏**：`examples/{crates,diorama,enchant,platformer,sokoban,topdown,uilab}`
  全部删除（`git tag demos-freeze` 保留最后一个含它们的提交），`examples/ember` 留下。连带清掉
  只为它们存在的东西：`cmd/fox`（选单：只有一个游戏就没有「选」）、`internal/gltfmk`（它的产物
  是 diorama 的 `lantern.glb`）、`internal/playtest`（判定逻辑是 topdown 专属的）、
  `internal/headlesscheck/{diorama,lights,lua}.go`、Makefile 里 30 多个 demo 专属 target、
  `docs/img/baselines/` 里 23 张 demo 基线。字体从 `examples/topdown/assets/fonts/` 上移到
  `assets/fonts/`——示例可以死，字体是仓库级资产。
- **两层 presenter（`engine.Screen`）**：`Buf` 是世界层，`UI` 是界面层，`Compose()` 是两者的
  合影，`LayerOffset(fractional bool)` 是唯一的呈现策略。
  - 世界层拿**亚像素余量**（`OffX * Scale`）：相机连续移动时整帧按设备像素滑动，这是「不跳格」。
  - 界面层只拿**整数居中偏移**：不管相机在哪，文字落在同一批设备像素上，这是「不抖」。
  - 顺带解决第二件事：`Post.Bloom` 作用在 `Buf` 上，HUD 根本不在那张图上，所以 Bloom 再也
    不可能把数字一起点亮。
  - 模块用 `engine.InterfaceLayer`（一个方法 `OnInterface() bool`）声明自己属于哪层，`Draw`
    的签名没变；没实现的模块行为与从前一模一样。`demohost.Pause` 实现了它——暂停菜单是读的，
    不是看的。
- **基本体只有一个锚点**：`Taper` 改成和 `Box` 一样**三轴居中**。于是「把一个高 h 的东西立在
  地上」在全部基本体里都是 `y = -h/2`，ember 里那个为了把碗口朝上而存在的 `Scale(1,-1,1)`
  消失了。新测试 `TestSolidsShareOneAnchor` 把这条语义钉住：等高的 box 与 taper 放在同一个 y
  上必须占同一段世界坐标，且立在 `-h/2` 时正好触地。
  - 火盆碗口顺带修好了一个真问题：镜像的 `Scale(1,-1,1)` 会把绕序一起翻过来，那只碗其实一直在
    画自己的**内壁**（D-421 对法线做过补救，但几何本身是反的）。现在是「底部宽、口部窄」的
    taper，轮廓不变，正反面正确。
- **删 demo 顺手抓出两个真 bug**（都是「只有一条验收线时才看得出来」的那种）：
  - **上下键是反的**：`move.up` 让 z 增加，而相机在 -Z 看向 +Z，z 增加是朝镜头走。代码里读不
    出来，`headlesscheck` 的「按住 up，读回 z」一读就露。已改（含 bot 的同一套映射）。
  - **`Reset` 漏了相机前瞻**：`lead` 是相机状态不是局面状态，重置时没清，于是「同一个种子重放
    到第 120 帧」的摘要和全新一局不同。已改。

### 它不保证什么

- **删 demo 是有代价的，代价是覆盖面**：`headlesscheck` 从 155 条检查缩到 15 条（+1 条 parity），
  丢掉了 ui / chat / story / edit / inspect 这些**只有旧 demo 才驱动得到**的检查。`pkg/ui`、
  `pkg/dialogue`、`pkg/script` 仍然有单测，但「它们在真实画面里能被点」这件事，现在没有验收线
  为它作证。要补，就得让《余烬擂台》真的用上这些包，或者写新的验收宿主——不是顺手的事。
- **不是分层渲染，是分层呈现**：两层都是 480×270 的逻辑分辨率，界面层不做「按设备分辨率绘制」。
  所以 4x 窗口下 HUD 仍然是 3 像素一块的像素字，只是**不抖**。真要清晰就得让 UI 层按 scale 绘制，
  那会牵动 `pkg/text` 与全部 UI 度量。
- **`present` 的边界**：世界层带小数偏移，边缘会露出 1 设备像素宽的背景条（`Present` 先
  `dst.Fill(Background)`，所以是黑边不是残影）。不修，因为它只在窗口宽高比不是 16:9 时出现。

### 怎么验（不要声音）

```bash
export CGO_ENABLED=0 FOX_NO_AUDIO=1

go test ./pkg/gfx3d -run 'Anchor|Taper'        # 锚点语义与锥体两端的位置
go test ./pkg/engine -run 'Layer|Interface'    # 两层各自的呈现偏移（纯函数，无需窗口）
make headless-build && go run ./internal/headlesscheck   # 15 条 + parity:ember 逐字节一致
make check                                     # 完整门禁
make visreg                                    # 3 baselines match
```

---

## ㊾ 非像素风格：把「选择题」还给引擎

一句话：这一轮用户的需求只有八个字——「支持非像素风格，不要过度局限」。答案是：像素风格从来
不是引擎的能力边界，它只是**四个地方写死的默认值**，而当时没有任何一处能说得出口。

### 它保证什么

- **`engine.Style` 是一等选项**，落在 `Config.Style`：`StylePixel`（零值，旧行为）与
  `StyleSmooth`。呈现策略仍是纯函数，只是多了一个分数版：`FitCanvasFloat` 让 1280×720 的画布
  在 1600×1000 的窗口里是 1.25x 而不是「1x + 黑边」；`Screen.ScaleF` 记录真实倍率，`Scale` 只是它
  的整数副本，`ToLogical` 在分数缩放下**向下取整**（画布左边的点击不能读成第 0 列）。
- **采样是三个子系统各自的字段**，默认全部最近邻：`render.Renderer.Filter`、
  `tilemap.Renderer.Filter`、`gfx3d.World.Filter`；`Screen.Filter` 用 `FilterAuto` 跟着 Style
  走，也可以被显式钉成 `Nearest` 或 `Linear`。两条轴分开，是因为「画布怎么上屏」和「一张贴图
  怎么采样」是两个问题——只改前者会让画面「糊了一层再切格子」。
- **3D 层可以超采样**：`gfx3d.World.Sample = 2` 让光栅器在 2 倍尺寸上出图再降采样，几何斜边
  与光照过渡都是**平均出来的**，不是插值猜的。`SampleFactor()` 夹在 1..`MaxSample`(4)。
  默认 0/1，所以 3 张基线逐像素不变。
- **游戏里能看见**：`FOX_STYLE=smooth` 让《余烬擂台》用平滑呈现 + `Sample=2` 出图，同一帧的
  墙/柱斜边从台阶变成连续过渡（见 `docs/img/style-pixel-vs-smooth.png`，左像素右平滑，4x）。

### 它不保证什么

- **不做「按设备分辨率绘制 UI」**（D-428）。`StyleSmooth` 下界面层仍是画布分辨率，所以
  「480×270 画布 + 平滑」得到的是**柔和的像素画**，不是高清矢量。想要后者，换画布分辨率。
- **超采样有明码代价**：3D 填充 ×4；`Post` 的 bloom 半径与抖动格按帧缓冲像素计，所以超采样下
  它们在屏幕上细一倍。测过、写在 D-427 里，不改。
- **不是「一键换画风」**：美术仍是像素的，开了平滑只是让它柔。真正的非像素项目要自带高分辨率
  素材并把 `Snap` 关掉（`render.Renderer.Snap` 从一期就是这个开关）。

### 怎么验（不要声音）

```bash
CGO_ENABLED=0 FOX_NO_AUDIO=1 make shot        # 像素：dist/capture/frame.png
CGO_ENABLED=0 FOX_NO_AUDIO=1 make shot-smooth # 平滑：dist/capture-smooth/frame.png
FOX_STYLE=smooth make run-smooth              # 窗口里直接看
go test ./pkg/engine -run 'FitCanvasFloat|SampleFilter|SmoothStyle|ToLogicalFloors'
go test ./pkg/gfx3d -run 'SampleIsOffByDefault'
make visreg                                   # 3/3 不变：像素路径一动没动
```
