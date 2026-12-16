# 无头模式（headless）：给引擎装一个没有窗口的运行方式

无头模式（headless mode）是同一个游戏在世界里跑，但不开窗口、不等人按键：命令从标准输入进来，帧从标准输出或文件出去。它存在的理由只有一条——**AI 和 CI 没有眼睛**。一个模型看不见窗口，就没法判断"这一帧对不对"；一个人也没法把"第 200 帧长什么样"写进断言。无头模式把这件事变成可以脚本化、可以逐字节比较的东西。

这条路走通之后，引擎的每条改动都有了闭环：

```
改代码  ->  make test（逻辑）  ->  make headless-check（像素 + 输入 + 可复现）
```

---

## 一、先定路线：为什么是"隐形窗口 + 真 game loop"

做无头，有三条路，差别在"能不能拿到像素"：

| 路线 | 逻辑 | 像素 | 结论 |
| --- | --- | --- | --- |
| 纯逻辑（只跑 Update） | ✅ | ❌ | 测不了渲染，等于测了半个引擎 |
| 纯像素（自己重画一遍） | ❌ | 假像素 | 画出来的不是玩家看到的那张，没有意义 |
| **隐形窗口 + 真 game loop** | ✅ | ✅ | **选它**：像素就是窗口版那台渲染器吐出来的同一块画布 |

这条路线有两个前提，都实测过（Go 1.26 / Ebiten v2.10.7，macOS）：

- `ebiten.NewImage` 在窗口创建前就能用，所以逻辑层的离屏画布不依赖显示设备；
- `img.ReadPixels` 在 game loop 启动**之前**调用会 panic（`ui: ReadPixels cannot be called before the game starts`），所以**必须在 loop 里**抓帧——这就是"真 loop"不可替代的原因；
- `ebiten.SetWindowVisible(false)` 存在于 v2.10，窗口可以不出现而 loop 照跑。

诚实说明它的边界：它**要求一个能创建图形上下文的会话**（macOS 上就是登录的桌面用户）。纯 SSH 无显示的容器里跑不了——那种环境要的是"纯逻辑无头"，不是这一层。

---

## 二、四层结构

```
pkg/engine        Prepare() / Step(dt) / Render() / Buffer()   ← 手动步进（库能力）
pkg/headless      World 接口 + Request/Reply + Session + Client ← 协议与会话（不碰窗口）
cmd/fox-headless  隐形窗口宿主，JSON lines over stdio           ← 独立进程
internal/mcpserver tools_headless.go：25 个 fox_headless_* 工具 ← 给 AI 的手
```

分层不是装饰：`pkg/headless` 只依赖 Ebiten 和标准库，**不 import `pkg/render`**（引擎子系统之间互不引用，由 `internal/archtest` 守着），也不 import `examples/`（所以 `examples/*` 被拆成 `main.go` + 可 import 的 `game/` 子包，窗口版和无头版共用同一套模块）。

### 1. `pkg/engine`：把主循环拆成可以手摇的三步

游戏循环原本是一个 `ebiten.Game` 实现。现在它是一层薄适配：

```go
e.Prepare()            // 幂等：Init 一次，之后重复调用无副作用
n, err := e.Step(raw)  // 喂一个真实帧间隔，跑 0..MaxSteps 个固定步，返回跑了几个
img := e.Render()      // 清屏 → 所有 Drawer → 返回 480×270 的逻辑画布
```

- `dt <= 0` 视为"跑一个固定步"，方便脚本说"再来一帧"；
- `cfg.Deterministic` 为真时喂的是常量 `FixedStep`，于是**帧号 → 画面**是函数关系；
- `Step` 会记录本帧的 fixed 步数，`Reply.Steps/Ran` 就是从这来的。

### 2. `pkg/headless`：一行一条 JSON 的协议

```go
type World interface {
	Name() string
	Step(dt float64) (int, error)          // 必须"步进 + 渲染"，见下文陷阱
	Snapshot() (any, error)                // 给 "state"
	Sprites() []Sprite                     // 给 "sprites"
	Frame() (*ebiten.Image, error)         // 给 "frame"
	SetAction(name string, down bool) error
	Actions() []string
	Reset()
}
```

可选接口 `Sized`（`Size() (int, int)`）：实现了，`hello`/`ping` 就能直接回答"一帧多大"，不用先画一帧。

可选接口 `Hierarchical`（`Hierarchy() (Hierarchy, error)`）：实现了，`hierarchy` / `pick` 就能回答"这一帧是
怎么叠出来的、这个像素底下是谁"。**故意做成可选**：世界可以无头但不必可解释，一个只有菜单、没有绘制顺序的
世界拒绝这个命令比编一份假的层级要好。

**为什么不用 `json.Decoder` 读命令流**：解码器遇到语法错误后可能不再消费后面的字节，于是下一条完整命令被当成坏行的尾巴吞掉，甚至把 `quit` 也吞掉，服务端就吊在那里。这里用 `bufio.Reader.ReadBytes('\n')` 逐行读、逐行 `json.Unmarshal`，坏行只坏它自己。

**为什么 `handle` 用具名返回值**：`defer recover` 只有在函数有具名返回值时才能改写"将要返回的东西"。用匿名返回值时，一个 panic 会被吞成一条空回复，调用方看到的是"成功但什么都没有"。

### 3. `cmd/fox-headless`：宿主

| flag | 默认 | 说明 |
| --- | --- | --- |
| `-game` | `platformer` | `platformer` / `topdown` / `uilab` / `enchant` / `diorama` |
| `-menu` | false | diorama：从标题页开始（不是展厅） |
| `-exhibit` | `fox` | diorama：`fox` / `crate` / `ember`，开局选中的展品 |
| `-auto` | false | 让游戏自己走（demo 内置的自动驾驶） |
| `-tps` | 60 | loop 频率；`0` = 不限速 |
| `-visible` | false | 调试时把窗口显示出来 |
| `-quiet` | false | 关掉 stderr 的逐条日志 |
| `-assets` | demo 默认 | topdown 素材目录 |
| `-hud` | true | topdown 的 HUD 面板 |
| `-overlay` | false | 开局就开 F1/F3 调试浮层（浮层文字同时进 `scene.json` 的 `debug[]`） |

两个不显眼但关键的点：

- **命令排空**：`Update` 里把队列里所有待执行命令一次做完。所以 `step 600` 花几十毫秒，而不是等 10 秒的 60 次 tick。
- **无头必须关掉三样东西**：热重载（`fsnotify` 会带来 nondeterminism 和文件句柄）、声卡（CI 上没有设备）、帧时间 overlay（它打印墙钟数字，每帧都不同）。demo 的 `WorldOptions` 里这些开关都是显式的。

### 4. 两个 demo 变成库

`examples/platformer/game/` 和 `examples/topdown/game/` 是 `package game`，`main.go` 只剩 flag 解析和 `game.NewWorld(...)` + `w.Run()`。窗口版、抓帧钩子、无头宿主用的是**同一个 `NewWorld`**——这是"无头帧等于窗口帧"的结构性保证，而不是靠两套代码凑出来的巧合。

---

## 三、命令

一条命令一行 JSON；回复也一行。`id` 缺省由客户端分配，回复带着同一个 `id`。

| 命令 | 参数 | 回复要点 |
| --- | --- | --- |
| `hello` | — | 版本、游戏名、逻辑尺寸、可用 action、可用命令 |
| `ping` | — | 同 `hello` 的精简版，用来探活 |
| `step` | `n`（默认 1）、`dt`（默认 0 = 一个固定步） | `ran`（真的跑了几帧）、`ms`、`steps`（累计固定步） |
| `input` | `action`、`down`（必填） | 按住/松开，不推进时间 |
| `press` | `action` | **排队一个"点按"**：下一帧按下、该帧结束松开 |
| `hold` | `action`、`n` | 按下 → 跑 n 帧 → 抬起（失败也抬起，避免卡键） |
| `state` | — | `Snapshot()` 的 JSON（相机、玩家、计数器……） |
| `sprites` | `limit`、`all` | 上一帧的绘制列表：名字、层、排序键、位置、`world` 与 `screen` 两套包围盒、是否被剔除 |
| `hierarchy` | — | 相机 + 分层统计 + 按**绘制顺序**的节点：`order`、`layer`、`world`、`screen`、`culled` |
| `pick` | `x`、`y`、`limit`（默认 8） | 画布点 → 名下的节点，**最上面先**；`count` 是全部命中数，`hits` 被 `limit` 截断 |
| `ui` | `limit`（默认 64） | 控件列表（按绘制顺序）：`name`、`kind`、`parent`、`depth`、`rect`、`text`、`value`、`scroll`、`focused`、`hovered`、`enabled`、`focusable` |
| `click` | `x`、`y` | 在画布点上按一下 → `hit`（吃下这一点的控件名，空 = 点空）、`hitValue`（点完的新值）、`focused`；**自动步进一帧** |
| `hover` | `x`、`y` | 只移指针不按下 → `hit`（指针下是谁）；也步进一帧，让高亮进画面 |
| `drag` | `x`、`y`、`x2`、`y2` | 按住 → 移几帧 → 松开；`hit` 是**接住落下**的控件，`hitValue` 是它落下后的值 |
| `scroll` | `x`、`y`、`dy` | 在该点滚滚轮（`dy` 为正值 = 向下，跟鼠标一致）；`hit` 是滚动后指针下的控件，`hitValue` 是它的新状态 |
| `type` | `text` | 把**字符本身**送进当前有焦点的输入框（不是键名：中文、emoji 直接打字）；`hit` 是指针下的控件（打字前刚点过那个字段，所以通常是它） |
| `talk` | `target`（可省） | 打开最近的对话，或 `target` 指定的那个（`"owl"`）；回复 `dialogue`：`open`、`script`、`node`、`speaker`、`text`（**当前可见**的字符）、`typing`、`choices` |
| `advance` | — | 说话键再按一次：先补完打字机，再前进；节点在等选择时**拒绝**（替玩家回答问题是错的） |
| `choose` | `index`（0 起） | 按 `dialogue.choices` 的下标作答；和 `ui` 里的 `dlg.choice.N` 同一个编号。选择不是前进，打字中也能选 |
| `mem` | `gc`（可选） | 内存读数：`mem` 里是 `heapAlloc`/`heapSys`/`heapObjects`/`stackInuse`/`gcCount`/`pauseMs`/`goroutines`。`gc:true` 先强制回收再读（soak 要"活对象"，不要"还没回收的垃圾"）；默认不回收，因为一个改变被测量帧的命令没法信 | 另外：**这个数字只对「发一条、读一条」的客户端成立**（D-401）。把一整批命令一次性灌进 stdin、中间不等回复，Ebiten 的图形命令队列就不会被排空，同一份二进制的 `heapAlloc` 会按 0.75 MB/帧线性涨（`diorama` 3000 帧实测 2304 MB，而同样 3000 帧发一条读一条是 184 MB 且不涨）。读数只跟一条 `step` 里连跑多少帧有关（100 帧 84 MB、250 帧 185 MB、1000 帧 648 MB），所以 `step n` 的 `n` 不要超过 250。
| `overlay` | `visible`、`details`（都可省） | 读或拨 F1/F3 调试浮层：省参数 = 只读（`overlayShown`/`overlayDetail`/`overlay[]`）；给了开关就改，改完补跑一帧让文字与本帧一致；demo 没编进浮层时**改**会报错，**读**答"隐藏、0 行" |
| `anim` | `key`、`value`（都可省） | 动画状态机：省参数 = 只读（`anim`：`state`、`time`、`clip`、`index`、`fading`、`params[]`、`samples[]`、`nodes[]`、`arrows[]`、`recent[]`）；给了 `key`/`value` 就写参数（数值与 `true`/`false` 按声明解释，其余当 trigger 拉一下），并补跑一帧让箭头真的走 |
| `inspect` | — | 活状态的检视树：`tree[]`（类型、名字、字段）+ `paths[]`（可写的路径）+ `undoDepth` |
| `get` | `key`（路径） | 活状态里某个字段的值；路径错**报错并列出同级字段**，不回 null |
| `set` | `key`、`value` | 改活状态；`value` 是字符串（`"140"`），类型按字段本身的类型解；可 `undo` |
| `call` | `key`、`value`（动作名）、`arg` | 在活状态的对象上执行一个动作（`cam.spin`、`light.next`……），返回它回的值 |
| `undo` | — | 撤销上一次 `set`/`call`：`undone`（路径）、`undoneOK`、`undoDepth` |
| `edit` | `arg`（动词）、`key`（文档 id）、`path`、`value`（**JSON 文本**）、`index` | 内容文档的读写：`list`/`get`/`set`/`insert`/`delete`/`save`/`revert`/`json`；回复 `docs[]`、`doc`、`field`、`path`、`text` |
| `shot` | `script`、`clip`、`path` | 先跑一段脚本，再抓那一帧；`clip` 裁剪放大，`ran` 报告跑了几步 |
| `diff` | `path`、`out` | 和磁盘上的 PNG 比：`changed/total/ratio/maxDelta/box`，`out` 写出把差异标红的图 |
| `frame` | `path` | 写 PNG；路径语义见下 |
| `actions` | — | 可用 action 列表 |
| `reset` | — | 回到第 0 帧（重建世界） |
| `quit` | — | 优雅退出 |

### UI 命令为什么和精灵分开

控件不是精灵：它没有世界坐标、没有排序键，它存在的意义是**被点**。把它塞进 `hierarchy` 只会让"这个矩形是
墙还是按钮"变成猜谜。所以控件有自己的命令和字段（`pkg/headless/ui.go`），世界只要实现可选接口
`Interactive`（`UINodes` / `UIClick` / `UIHover`）就自动获得这三条命令，实现 `Dragger`（`UIDrag`）、
`Scroller`（`UIScroll`）、`Typer`（`UIType`）再各得一条；没实现的世界**明确报错**
（"this world has no UI layer"），而不是回一个空列表——空列表会被误读成"这个界面没有控件"。

`drag` 和 `scroll` 各自也算一帧，理由同上：它们都是为了"做完这个手势，看一眼画面"。`type` 也是：一帧的
字符输入才等于用户真的敲了一下。

`type` 送的是**字符串**而不是键名，因为它走的是 `ebiten.AppendInputChars` 那条路——键盘布局、IME、死键、
Shift 组合都在宿主那一侧解好了，无头侧只负责"这些字符出现了"。要测"按住了某个物理键"属于 `input` 动作层，
不在这条命令里（见 D-221）。世界实现可选接口 `Typer`（`UIType(s string) error`）就获得这条命令。

### 对话为什么是一条命令，不是"点按钮"

一个分支对话要跑通，需要三件事：**现在屏幕上是什么**、**按一下说话键**、**选第几个**。前两件可以硬用 `click` + `ui` 拼出来，但拼出来的不是玩家那套语义：`ui` 只告诉你有几个按钮，不告诉你这条线**还在打字**（玩家看到的前三个字，和一个测试读到的整段，是两件事），也不告诉你"这个节点在等选择，所以说话键此刻应该被拒绝"。

所以对话走可选接口 `Dialoguer`（`Dialogue()` / `DialogueTalk(target)` / `DialogueAdvance()` / `DialogueChoose(i)`），和 `Interactive` 一个模式：实现了就有这三条命令，没实现就明确报"this world has no conversations"。它和控件层是两条平行通路，**不互相依赖**：`pkg/dialogue` 不认识 `pkg/ui`，盒子由游戏自己拼；一个没有 UI 层的游戏照样能有无头可驱动的对话。

三条命令的每一次回复都**先步进一帧**再读状态，理由和 `click` 一样：打字机是按帧走的，"talk 之后立刻读"会读到第 0 个字符。

### 树形 dump：`parent` 与 `depth`

`ui` 回复是**先序遍历**（父在子前，同级按绘制顺序），所以 `parent`/`depth` 足以还原整棵树：一个浮动窗口
是 `depth 0` 的 `window`，它的槽位是 `depth 1`、`parent` 指回窗口名。这样 AI 读到的不是"一屏矩形"，而是
"哪个控件属于哪个窗口"，拖窗口会带着子节点一起动，这件事在数据里就是 `rect` 全变。

`scroll` 是列表被滚过多少行，与 `value`（选中第几行）**分开**：滚轮只动视图不动选择，二者混在一个字段里，
"滚了一下"和"换了一个"就分不清了。

`click` 自己步进一帧，是因为最常见的序列是"点一下开面板 → 截图"。让调用方自己补 `step 1` 也行，但那样
每换一个 demo 就要重新猜"点完要不要等一帧"，而这正是 `shot` 已经解决过的时序问题。

### 三个语义细节

**`press` 为什么需要一个队列。** 输入映射是**轮询式**的：`Update` 里问"这一帧 `JustPressed(jump)` 吗"。如果 `SetAction(true)` 紧跟 `SetAction(false)` 都发生在两次采样之间，游戏什么都没看见——第一版就是这样，`press jump` 之后狐狸纹丝不动。现在 `press` 把 action 放进 `pending`，`step` 的**第一帧**按下、该帧结束松开：刚好一帧的"按下"，正是 `JustPressed` 的定义。

**`frame` 的路径规则。** 以 `.png` 结尾（大小写不敏感）就是那个文件；其他一切（空、以 `/` 结尾、已存在的目录、一个裸名字）都当成抓帧目录，写 `frame.png` + `scene.json`。和 `FOX_CAPTURE=dir` 的产物一致，所以两边的帧可以直接比字节。

**`scene.json` 只有一个形状。** 抓帧目录里的 `scene.json` 是五个示例共用的一份文档（`internal/demohost`
的 `Document`）：

```json
{
  "game": "platformer",          // hello 里的游戏名
  "frame": 30,                   // 这张图来自第几帧
  "screen": {"w": 480, "h": 270, "scale": 3},
  "ui": [ /* 只有带控件的游戏才有，形状同 ui 命令 */ ],
  "camera": { ... },             // 以下是 Snapshot() 的字段，**平铺在顶层**
  "world":  { ... }
}
```

快照字段平铺、不裹进 `"state"`，是因为验收文档里已经写着 `scene.json["world"]["level"]` 这种读法（`docs/ACCEPTANCE.md`、
`docs/ASSETS.md`），而"文档里的路径突然读不到"正是这一期要消灭的静默失败。保留键 `game`/`frame`/`screen`/`ui`
优先：快照里出现同名字段会被忽略，信封不会被数据伪造（有单测）。

**`hierarchy` 为什么要两个矩形。** `world` 是游戏自己的坐标（AABB，包围盒），推理关卡、算距离用它；
`screen` 是把相机、pivot、旋转、整数吸附全算进去之后的画布坐标，点选用它。平台示例开局相机跟随，
同一个精灵可以是 `world [231,224,16x16]` / `screen [263,224,16x16]`——两者差 32 像素，谁也别拿另一个凑合。

`screen` 在 `pkg/render` 里算：那是唯一拿得到"最终矩阵"的地方，在 blit **之前**用同一份 `op.GeoM` 求外接矩形。
旋转精灵取外接矩形是刻意的——点"狐狸中间"不该落进两条腿之间那 1 像素缝里。被剔除的精灵没有最终矩阵，
用相机矩阵投影 `world bounds` 近似，保留"它本来会出现在哪"。

**`click` 为什么不是 `pick` + `input`。** 鼠标在引擎里是三个边沿：按下、按住、抬起。按钮在**抬起**时触发
（这样按错了可以把指针拖走再松手）；滑块在**按下**时就抓住并跟随指针。把这对语义塞进 `input`（只有
action 名、没有坐标）根本表达不了，所以 `click` 是一条独立命令，世界把"按下 + 抬起"一次性交给场景，
场景按控件的规矩决定什么时候触发。悬停则只移动指针。

**`pick` 为什么最上面先。** 渲染器按绘制顺序记录，最后画的就是最前面的。所以 `hits[0]` 是"你在这个像素上
看到的东西"，`hits[len-1]` 是最底下的背景。被剔除的节点**不参与拾取**：它没画到屏幕上，点它等于点空气。

**`shot` 的脚本为什么复用 `Request`。** 只允许 `step` / `press` / `hold` / `input`，其它一律报错。这样
"按一下跳、等 6 帧、截图"是**一次调用一条时间规则**，不受客户端往返抖动影响——分开发三条命令，中间隔多久
取决于网络，抓到的帧就对不上了。被拒绝的 verb 里最要紧的是 `quit`（脚本不该能关掉宿主）和 `frame`
（截图只发生在最后，避免一段脚本写出一堆中间帧）。

**`clip` 的放大是最近邻。** 像素画放大必须脆：插值会凭空造出源图里没有的颜色，然后你就开始对着一个
不存在的中间色怀疑素材。`MaxClipScale=16`，越界报错而不是静默裁到边界。

**`step` 有上限。** 默认 200000 帧，超了直接拒绝且**不推进世界**。一个从 stdin 来的 `n: 1e9` 不应该把机器锁死。

---

## 四、怎么用

### 手工敲

```bash
make headless                      # 构建 + 启动宿主（platformer，自动走）
{"cmd":"step","n":180}             # 走到第 180 帧
{"cmd":"press","action":"jump"}    # 排队一次跳跃
{"cmd":"step","n":6}               # 让它跳起来
{"cmd":"state"}                    # 看玩家在哪、有没有落地
{"cmd":"frame","path":"dist/shot"} # 写 dist/shot/frame.png + scene.json
{"cmd":"quit"}
```

### 脚本里（Go）

```go
cmd := exec.Command("dist/fox-headless", "-game", "platformer", "-auto")
stdin, _ := cmd.StdinPipe()
stdout, _ := cmd.StdoutPipe()
cmd.Start()
c := headless.NewClient(stdout, stdin)

c.Call(headless.Request{Cmd: "step", N: 200})
rep, _ := c.Call(headless.Request{Cmd: "frame", Path: "dist/shot"})
fmt.Println(rep.Hash, rep.Width, rep.Height, rep.Bytes)
```

`headless.Client` 按 `id` 对齐请求和回复（超时后迟到的旧回复会被跳过，而不是错配给下一条命令）；`Raw(line)` 用来故意发一条坏行，证明它被回答而不是被吞掉。

### 给 AI（MCP）

`internal/mcpserver/tools_headless.go` 暴露 29 个工具，一个回合大概长这样：

```
fox_headless_start   game=platformer auto=true     # 起子进程（必要时先 go build）
fox_headless_step    n=180                         # 快进到有问题的那一帧
fox_headless_press   action=jump                   # 点一下
fox_headless_step    n=6
fox_headless_state                                 # 玩家 y 变了吗？grounded?
fox_headless_frame   path=dist/ai-shot             # 内联返回 PNG，模型直接看见
fox_headless_sprites limit=8                       # 谁在画、谁被剔除
fox_headless_hierarchy                             # 相机 + 分层 + 按绘制顺序的节点
fox_headless_pick    x=264 y=232                   # 这个像素底下是谁（最上面先）
fox_headless_ui                                    # 界面控件：名字、矩形、状态、焦点
fox_headless_click   x=112 y=39                    # 点一下"图像"页签，报告吃下这一点的控件
fox_headless_hover   x=100 y=82                    # 只悬停，不按下
fox_headless_shot    script=[press jump, step 6] clip={x:0,y:180,w:80,h:60,scale:3}
fox_headless_diff    path=/tmp/ref1/frame.png out=/tmp/diff.png
fox_headless_stop
```

`fox_headless_frame` 默认把图**内联**返回（base64 PNG，作为 image content block），因为模型看不见文件路径。

工具侧的安全边界：`start` 是单例（第二次 start 会先停旧的）；子进程 `cmd.Dir` 固定在仓库根，环境里带 `FOX_HEADLESS=1`；stderr 留最后 16 KB 用于报错；`stop` 先发 `quit`，5 秒不退再 `Kill`；每次调用 120 秒上限。**不提供任意 shell**，和 MCP 桥的其余部分同一条规矩。

---

## 五、验收

```bash
make headless-check        # 75 条，需要能开窗口（最后三条要和窗口版比像素）
make headless-check-fast   # 59 条，跳过窗口对比
```

实跑输出（2026-12-16）：

```
ok    protocol: ping answers
ok    protocol: reports the game
ok    protocol: reports the 480x270 screen
ok    protocol: advertises keys
ok    protocol: advertises commands
ok    determinism: frame 200 is byte-identical across processes
ok    reset: rewinds to frame 0 and replays to the same digest
ok    input: a tap lifts the player
ok    input: the tap is released, so the player is airborne then lands
ok    input: gravity brings the player back down
ok    input: hold is stronger than a tap
ok    sprites: the list is non-empty
ok    sprites: every entry is named
ok    sprites: culling is visible in the data
ok    sprites: limit trims the list
ok    hierarchy: the world describes its frame
ok    hierarchy: nodes are in draw order
ok    hierarchy: drawn + culled equals the sprite count
ok    hierarchy: visible nodes all carry a screen rect
ok    hierarchy: layers read bottom to top
ok    hierarchy: the camera comes with the frame
ok    pick: the point under the fox answers
ok    pick: the fox is the topmost hit at its own centre
ok    pick: the reply counts every hit, not just the listed ones
ok    pick: a far corner is not the fox
ok    shot: the script runs and the frame is written
ok    shot: the clip is magnified to 160x120
ok    shot: the tape advanced the world
ok    shot: the state in the reply is the frame that was photographed
ok    shot: a clipped frame is not the whole frame
ok    diff: comparing a frame with itself works
ok    diff: an untouched frame is identical
ok    diff: comparing after a jump works
ok    diff: the jump changed pixels
ok    diff: the change is localised to a box
ok    diff: a diff image is written on request
ok    frame: a file path writes that PNG
ok    frame: a directory path writes frame.png
ok    frame: a directory path also writes scene.json
ok    frame: a digest identifies the picture
ok    errors: an unknown command is reported
ok    errors: a broken line does not kill the session
ok    errors: the world keeps running afterwards
ok    exit: quitting is a normal end, not a failure
ok    reset: twenty resets leave the same frame as a fresh world
ok    ui: the screen lists its widgets
ok    ui: the active tab has the keyboard focus
ok    ui: no two controls overlap
ok    ui: clicking a tab reports the tab
ok    ui: clicking a tab moves the keyboard focus there
ok    ui: clicking an option row changes its value
ok    ui: a click on empty space is a miss, not a failure
ok    ui: hover reports the widget under the pointer
ok    ui: reset opens the confirmation dialog
ok    ui: the page behind a dialog cannot be clicked
ok    ui: the dialog closes on cancel
ok    ui: cancelling leaves the page as it was
ok    ui: a sprite-only world refuses to list widgets
ok    parity:platformer: frame 200 is byte-identical to the window
ok    parity:topdown: frame 72 is byte-identical to the window
ok    parity:uilab: frame 20 is byte-identical to the window
all checks passed
```

最硬的三条是最后三条：`go run ./examples/platformer` 用 `FOX_CAPTURE` 抓第 200 帧，无头宿主 `step 200` 再 `frame`，两张 PNG **逐字节相同**（不是"像素差不多"）。这意味着无头模式不是"另一个渲染器"，就是那个渲染器。

---

## 六、踩过的坑（都在代码注释里，这里汇总）

1. **每一步都必须渲染。** 最初让 `Step` 只模拟、`Frame()` 才渲染，结果模块在 `Update` 里 `Push` 精灵、`Renderer` 在 `Draw` 里排序并 `Reset` 队列，于是"步进了但不画"会把 200 帧的精灵全堆在队列里：`renderer.queued=4000`，画面上是狐狸的残影。**现在 `Step` 每帧都 `Render()`**，代价是每帧一次清屏+排序，收益是状态和画面永远同步。
2. **时钟会丢步。** `1/60` 在二进制里不精确，`accumulator < FixedStep` 这种判据会让 70 帧只跑出 59 个固定步，于是"帧号 → 状态"不可复现。`pkg/core` 加了 `stepEpsilon = 1e-9`，并有测试钉住"5000 帧每帧恰好 1 步"。
3. **顿帧会让"帧数 ≠ 步数"。** topdown 有 hitstop，它冻结时钟，所以 `step 72` 可能只跑了 60 个固定步。这不是丢步，是设计；断言要写成"帧号"而不是"步数"。
4. **HUD 的零值别自作聪明。** 有一版在 `NewWorld` 里写了"`!HUD && !Menu` 就强制开 HUD"的兜底，覆盖了显式的 `FOX_HUD=0`，导致 38% 的像素差。现在零值就是"不画"，需要画的调用方显式传 true。
5. **分层会咬人。** `pkg/headless` 一开始直接返回 `render.SpriteInfo`，撞上"子系统不互引"。现在协议有自己的 `Sprite`（字段同名），demo 里做一次转换。类型重复是刻意付的价。
6. **`CGO_ENABLED=0`。** macOS 上某些 Command Line Tools 的链接器比 SDK 老，cgo 链接会报 `tapi error: malformed file`。所有 `go build/test` 都关 cgo（`make race` 例外，它需要 cgo，见 Makefile 注释）。

---

## 七、还没做的

- **录像回放**：命令流本身就是一份"输入录像"，`step` + `input` 的 JSON 行可以直接当 replay 文件重放。这件事**现在就能做**（无数值不稳定），只是还没有 `fox_headless_replay` 这样的封装。
- **纯逻辑无头**（无图形上下文）：需要把 Ebiten 从逻辑层彻底剥离（渲染走接口后端）。这是另一个量级的工程，且只有在"CI 跑在没有显示器的容器里"成为刚需时才值得做。
- **多实例并行**：宿主是单进程单世界。要并行跑 8 个暴力测试，得在启动器层面起 8 个进程——协议本身没问题（每个进程一条管道），只是没有封装。
