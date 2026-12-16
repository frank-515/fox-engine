# AI 操作器（the AI operator）

这个引擎没有可视化编辑器，也不打算有拖拽式的。原因不是省钱，是**目标用户**：改这个引擎的人是 AI
（和用 AI 的人）。一个给人看的编辑器需要鼠标、面板、撤销栈、保存对话框；一个给 AI 用的"编辑器"需要的是
**能读的字、能写的路径、能验的规则**。这两件事的交集只有一小块，而那块刚好是引擎已经有的东西。

所以这条路线叫"AI 操作器"（AI operator）：**四个环，每个环都用同一份运行时**——同一个世界、同一帧、
同一份数据。没有"编辑器模式"，没有"导出再导入"。

| 环 | 问题 | 通道 | 无头命令 | MCP 工具 |
| --- | --- | --- | --- | --- |
| 看得见 | 现在画面上是什么？ | 绘制列表 / 层级 / 控件树 / 像素 | `sprites` `hierarchy` `ui` `frame` `shot` | `fox_headless_sprites` `fox_headless_hierarchy` `fox_headless_ui` `fox_headless_frame` `fox_headless_shot` |
| 有话说 | 这个世界自己怎么描述自己？ | F1/F3 分区文本 | `overlay` | `fox_headless_overlay` |
| 摸得着 | 改一个活着的数字会怎样？ | 反射检视树 + 撤销栈 | `inspect` `get` `set` `call` `undo` | `fox_inspect` `fox_get` `fox_set` `fox_call` `fox_undo` |
| 改得动 | 改**内容文档**会怎样？ | `pkg/edit`：路径 + 动词 + 校验 | `edit` | `fox_edit` |
| 死得明白 | 它为什么死的？ | `pkg/crash` 崩溃包 | —（宿主自动写） | `fox_crash` |

## 一、F3 浮层：世界自己写的检查表

`pkg/debug` 的浮层是**分区**（`Section{Title, Lines func() []string}`），不是字符串：每个分区是一个闭包，
被画的这一帧才求值，所以面板上的数字和世界里此刻的数字是同一个数字，不存在"上次 push 的那一帧"。

- **F1** 显隐，**F3** 展开细节。两个键各管一件事，比一个键轮播三态好按。
- 面板用 Ebiten 内置位图字体，**故意不用**游戏字体：字体坏掉的时候正是最需要调试面板的时候。
- `Dump()` 返回面板文本。无头侧读它（`overlay` 命令），所以"面板上写了什么"不需要 OCR，也没有"截图
  识别失败"这种失败模式。

platformer 现在注册了四段：`world`（关卡、狐狸坐标与速度、刚体数、是否着地）、`zones`（此刻在哪些 zone
里、已经触发过哪些）、`actors`（每个道具的名字与坐标）、`docs`（三个内容文档各有多少值、是否脏）。

```bash
fox overlay visible=true details=true     # 面板开、细节开，回文本
fox overlay                              # 只读：shown / detail / lines
```

- **不给 `-f3` 就隐藏**，所以给平台关加浮层没有动任何一张老基线（14 张逐字节一致）。
- 浮层**不进视觉基线**：面板第一行是 FPS 与各阶段毫秒，那是墙钟数字，每跑一次都不同。把它钉成基线等于
  钉住"这一跑有多快"。要证明它画出来了，用 `docs/img/f3-panel.png`（`-f3` 抓的一张）和 `overlay` 的
  文本断言，这两样各自可复跑，且都不会因为机器快慢而红。

## 二、`pkg/edit`：内容文档的读写

**为什么是文档，不是场景树**：场景树是"这一帧的实例"，一帧后就没了；关卡与对话是**文件**。给 AI 一个
能改场景树但不能改文件的接口，等于让它每改一次都要人来落盘。

```go
type Doc struct {
    ID       string                       // "platformer/zones"
    Doc      string                       // 一句话说明：这个文档里是什么
    File     string                       // 落盘路径（空 = 只读文档）
    Root     func() any                   // 取当前树
    Validate func(tree any) error         // 游戏自己的装载器
    Apply    func(tree any) error         // 把新树装回活世界
}
```

三个 `Doc` 就够一个关卡游戏：`platformer/zones`、`platformer/dialogue`、`platformer/actors`。

### 路径语法

`levels.hills[1].pos[0]`——点走 map/struct 字段，方括号走数组下标。只有这一种语法，没有 XPath、没有通配。

### 动词

| 动词 | 做什么 | 落盘 |
| --- | --- | --- |
| `list` | 所有文档：id、说明、值个数、是否脏 | — |
| `get` | 路径 → 值 | — |
| `set` | 路径 ← JSON 文本 | 否 |
| `insert` / `delete` | 往数组里插/删 | 否 |
| `save` | 写回 `File` | **是** |
| `revert` | 丢掉改动，重读 `File` | 否（读） |
| `json` | 整个文档 | — |

`get` 只读、`set` 之后 `dirty` 变真、`save` 之后又变干净。**改动默认不落盘**：改一版、看一眼、不满意
就 `revert`，这套流程要求"看一眼"比"落盘"便宜。

### 三条不妥协的规则

1. **类型不许变**。`set` 的值是 JSON 文本，`140` 是数字、`"140"` 是文本，而**字段原本的类型决定哪个合法**：
   往一个数字里写文本被拒（`this holds a number, not text`）。放宽这一条，第一个受害者是存档与资源加载器
   ——它们对类型很认真。
2. **拼错的路径必须喊**。`levels.hills[1].pos[0]` 写成 `pos[0]x` 不返回 0，而是报错并**列出同级字段**
   （`no field "oncee"; have id, rect, once, then`）。"键名打错静默返回零值"是这个仓库明确要消灭的一类
   陷阱（与 ㉒ 的 `Snapshot()` 结构化同源）。
3. **先校验，再换树，装不回去就回滚**。顺序是 copy → `Validate` → 换树 → `Apply`；`Validate` 用游戏自己的
   装载器（`trigger.Load`、`dialogue.LoadBook`、`actorsFromTree`），所以"能过 `edit`"和"能过启动"是同一条
   标准。`Apply` 失败时回滚到旧树并重跑一次 `Apply`，错误文案是 `"%s: applied nothing: %w"`——半装上的世界
   比没装更坏。

一段真实的核对（`make headless-check` 的 `edit:` 那 11 条就是这段）：

```
edit list
  platformer/zones     — zones the fox can walk into: rect [x,y,w,h], once, when, then, 39 values, clean
  platformer/dialogue  — conversations: scripts, nodes, choices, conditions, 60 values, clean
  platformer/actors    — props per level: name, pos [x,y], size [w,h], script, tint [r,g,b], 36 values, clean

edit get platformer/actors levels.hills[1].pos[0]
  platformer/actors · levels.hills[1].pos[0] = 300

edit set platformer/actors levels.hills[1].pos[0] 240
  platformer/actors · levels.hills[1].pos[0] = 240  [dirty]

shot  →  diff（与改前那帧比：changed 1124 / total 129600）

edit revert platformer/actors
  platformer/actors  (clean)
```

注意最后一步不是"改回去"，是"文件赢"：`revert` 重新读盘，所以它证明了改动**从来没有**落在文件上。

### 文档怎么接到世界上

`Apply` 是每个游戏自己的事，接口只规定方向。platformer 的 `zones` 重建 `trigger.Runner` 之后调
`Restore(fired)`——把"已经触发过的 zone"原样搬过去。少这一句，把一块 zone 加宽 10px 就会让风再吹一次，
而玩家根本没动。这是"改内容"与"改状态"必须分开的证据。

## 三、崩溃包：死了要留下现场

`pkg/crash` 在 `dist/crash/<game>-<UTC 纳秒>/` 里写四件东西：

| 文件 | 内容 |
| --- | --- |
| `report.json` | 时间、游戏、Go 版本、OS/Arch、阶段（`step`/`render`/`command`）、panic 文本、note、最后 32 条请求、是否有 scene/frame/stack |
| `stack.txt` | panic 的栈（`recovered` 的 panic 才带） |
| `scene.json` | 世界在那一步的快照（`Snapshot()`），能取就取 |
| `frame.png` | 最后一帧（`PresentationMode` 之外抓不到就没有，`hasFrame` 会诚实地是 false） |

`Guard` 只对**真崩溃**（`recovered panic`）写包，普通错误不写：`errors` 是游戏逻辑的一部分（关卡没找到、
存档坏了），把每个 error 都变成一个目录，等于让人从此不看目录。

宿主侧两处都接上了：

- **窗口**：`internal/demohost` 用 `crash.Guard` 包住整个生命周期。
- **无头**：`cmd/fox-headless` 在 `OnFail` 里判 `crash.IsCrash(err)` 才写，并附上最近 32 条请求
  （`tailRequests()`），因为无头的"现场"就是命令序列——没有它，`scene.json` 只说"现在在哪"，不说
  "怎么走到这的"。

读路径是 `crash.List` + `fox_crash`：按目录名倒序（＝时间倒序），一条 bundle 一行，空列表就是"没死过"，
这是正常答案而不是错误。

## 四、边界（诚实的一节）

- **只有 platformer 有文档**。uilab / enchant 的界面布局还在代码里，`edit` 对它们报
  `has no documents`。UI 文档化要先解决"布局是代码算出来的"这件事（锚点/行流跑完才是矩形），现在没做。
- **`edit` 没有撤销栈**。活状态的 `set`/`call` 有（`undo`），文档编辑没有：`revert` 是"回到文件"，
  不是"回到上一步"。理由是文档的版本管理属于 git，引擎再存一份历史只是第二个真相来源。
- **没有拖拽**。拖拽的本质是"把鼠标位移翻译成两次 `set`"，而 AI 直接给两次 `set` 更快、更准、可复跑。
  真要拖，用 `drag` 命令拖 UI 控件（那是真的手势），不要给关卡加第二种编辑模型。
- **`edit` 不创建新实体**（`insert` 只往已有数组里插，用的还是同形状的值）；新建关卡还是写代码。
- **uilab / enchant 没有接 F3**，所以 `overlay` 对它们是"隐藏、0 行"。

## 五、复跑

```bash
make headless-check      # 155 条：确定性、输入、帧、层级/拾取、控件、对话、edit 11 条 + inspect 7 条
go run ./internal/doccheck   # 工具表与命令表逐条对账（缺一行就红）
make visreg              # 14 张基线（F3 不进基线，理由见上）
```

`fox_edit` / `fox_crash` 的 MCP 端已用真实会话核对过（`tools/list` 47 个、`edit` 三个文档、类型拒绝、
`revert` 回干净、`fox_crash` 读出 bundle 的 panic 与最后命令）。
