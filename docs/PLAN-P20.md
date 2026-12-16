# P20 设计：动画混合、事件帧、关卡脚本/触发器、对话

> 状态：**分析稿**（开工前先定形）。四套系统一起做，因为它们是一条链：
> 触发器问"发生了什么" → 关卡脚本决定"接下来发生什么" → 对话是脚本里最常用的一种动作 →
> 对话的表现依赖动画（点头、说话帧）与事件帧（说到哪句时抬手）。
> 先做"动画层"是因为它是另外三者的地基；最后做对话 UI 是因为它最外露、最容易返工。

---

## 一、先盘现状（不猜，按代码）

| 已有 | 位置 | 说明 |
| --- | --- | --- |
| 动画事件帧 | `pkg/anim/anim.go`（`Event{Frame,Name}`、`Clip.At`、`State.Update` 返回事件名） | P18 做的。**只在进入帧触发**，跨帧、循环回绕分段处理；`done` 后不再触发 |
| 动画示例 | `examples/platformer/game/game.go` | 只有 `idle` / `run` 两个 clip；`run` 在帧 1/3 挂 `step`，落地时生成尘雾 |
| 场景转场 | `pkg/scene` | 淡出→换资源→淡入；`levelDef` 在 `examples/platformer/game/terrain.go` 里是**程序化**的 |
| UI 底座 | `pkg/ui` | `Label` 自动换行 + 富文本、`List` 虚拟化滚动、`Sprite`（头像）、`Window`（可拖） |
| 存档 | `pkg/save`（`Codec` 版本 + 迁移链） | platformer 已到 v2，加 flag 就是 v3 |
| AI 接口 | `pkg/headless`（23 命令）、`internal/mcpserver`（42 工具）、`scene.json`（`SnapshotKeys` 断言） | 任何新系统**必须**在这里可见、可控，否则等于没法验 |
| 触发器 / 对话 / 关卡脚本 | **不存在** | 全仓没有 `trigger`/`dialogue`/`script` 包，也没有任何对象层加载 |

结论：**动画有一半（事件），另外三套是零**。所以顺序不是"按用户列的先后"，而是按依赖：
混合与事件 → 脚本原语与触发器 → 对话 → 示例与验收。

---

## 二、四套系统的"实践标准"（业界怎么做，我们取哪一条）

### A. 动画事件帧：缺的是"参数"和"可观测"，不是机制

现状的 `Event{Frame, Name}` 有一个硬伤：名字是唯一信息。`step` 想区分左右脚、
`spawn` 想说"生成一支箭"、`hit` 想说"伤害 3"，只能编码进名字（`step_left`），
或者让游戏自己再查当前帧——后者正是事件帧要消灭的东西。

实践做法（Godot `Animation` 的 call-method track、Unity 的 `AnimationEvent`）都是
**时间点 + 名字 + 参数**。我们不需要"调用任意函数"（那是脚本 VM，见非目标），
需要的是"名字 + 一个字符串参数"，由游戏自己解释：

```go
type Event struct {
    Frame int
    Name  string
    Arg   string // "left" / "arrow" / "3"; 空表示不带参数
}
```

`State.Update` 目前返回 `[]string`，改成 `[]Event`（示例里 `for _, ev := range …`
的地方最多 3 处，改起来便宜）。同时补两件"可验证"的事：

1. **加载期校验**：`Set.Validate() error` —— 事件帧越界、空名、同一帧同名重复，
   一次性报出来，而不是运行到那一帧才发现没反应。
2. **场景里露出来**：`scene.json` 增 `world.anim_events[]`（**上一帧**触发的事件名）。
   AI 能断言"第 37 帧真的触发了 hit"，而不是靠肉眼看尘雾。

### B. 动画混合：三条路，只有两条适合像素画

| 做法 | 是什么 | 适合像素画吗 | 结论 |
| --- | --- | --- | --- |
| 骨骼/网格混合 | 两套骨骼按权重插值 | 需要骨骼，我们没有 | 不做 |
| **交叉淡入淡出（crossfade）** | 同时画两个 clip，按 alpha 过渡 | 剪影相近时好（idle↔run）；剪影差时是"鬼影" | **做，但默认时长为 0**，只给同剪影切换用 |
| **参数混合（blend 1D）** | 按速度/血量在若干 clip 里选一个，不混像素 | 非常适合：走↔跑的切换点就是阈值 | **做** |
| **叠加层（overlay/layer）** | 基础层（腿）+ 覆盖层（上半身/表情/武器） | 适合，但要两套图 | 做 API，示例先用"眨眼/受击闪"证明 |

所以 `pkg/anim` 增一个 `Mixer`（`State` 保留，单人动画继续用它）：

```go
type Mixer struct { /* base *State; fade; queue []string */ }

m.Play("attack")                  // 硬切（= 今天的行为）
m.Queue("idle")                   // 当前非循环 clip 播完再切（连招/收招的正解）
m.Fade("idle", 0.08)              // 交叉淡入：返回两个采样，渲染侧按 Weight 画两次
m.Blend1D(speed, []Band{          // 参数混合：不混像素，只选 clip
    {Clip: "idle", UpTo: 5},
    {Clip: "walk", UpTo: 60},
    {Clip: "run",  UpTo: math.Inf(1)},
})
m.Layer("blink", 1.0)             // 覆盖层：自己的 clip、自己的事件
frames := m.Sample()              // []Frame{Clip, Rect, Weight, Layer}
events := m.Update(dt)            // 两条轨道的事件都收，带轨道名
```

三条硬规则（要写进测试）：

- **出场的那条不再产生事件**：`Fade("idle")` 之后，`attack` 的 `hit` 不能再补发一次。
  否则"切走后还砍了一刀"。
- **事件按轨道名去重**：同一个 `step` 同帧在两个轨道都触发时，只报一次（`Track` 字段区分来源）。
- **`Update` 的结果与帧率无关**：30fps 与 60fps 跑同一段脚本，事件序列逐条相同。
  这是给 `-race`/回放留的地基，也是"确定性"的第三个维度（前两个是画面、物理）。

### C. 关卡脚本 / 触发器：不要做 VM，做"数据 + 回调"

常见误区是写个解释器（`if`/`while`/变量），三周后变成一个没调试器的语言。
实践里 2D 游戏 95% 的需求是四件事：

1. **进入某区域** → 做点什么（一次性 / 每次）
2. **满足某条件**（有钥匙、清完怪、对话看过）→ 开门、切关
3. **按顺序演一段**（顿一下、镜头移、说话、再开门）—— 这是"关卡脚本"
4. **可存可读**（flag 进存档，读档后门还是开的）

所以拆成两个包：

```
pkg/script     条件与动作的"词汇表"（纯逻辑、可 JSON、无 IO）
pkg/trigger    区域 + 边沿检测 + 一次性 + 稳定顺序（纯逻辑）
```

`pkg/script` 的形状（**引擎定义语法，游戏定义含义**）：

```go
// 条件
type Cond struct {
    Flag *string   `json:"flag,omitempty"`   // flag 为真
    Not  *Cond     `json:"not,omitempty"`
    All  []Cond    `json:"all,omitempty"`
    Var  *Cmp      `json:"var,omitempty"`    // name op value
}
// 动作
type Action struct {
    Do    string          `json:"do"`              // "set" / "add" / "say" / "spawn" / "goto" / "sfx" / "shake"
    Flag  string          `json:"flag,omitempty"`
    Var   string          `json:"var,omitempty"`
    Num   float64         `json:"num,omitempty"`
    Text  string          `json:"text,omitempty"`  // say 的脚本 id / spawn 的 prefab 名
    At    []float64       `json:"at,omitempty"`
}
```

引擎只认识 `set/add`（改 `Env` 里的 flag/var）与 `say`（交给 `pkg/dialogue`）；
`spawn/goto/sfx/shake` 交给游戏的 `Handler` 接口——和 `pkg/audio` 的后端、
`pkg/scene` 的 `Loader` 是同一个套路：**库不碰游戏，游戏实现三个方法**。

```go
type Handler interface {
    Say(id string) error          // 打开对话（由 pkg/dialogue 实现，游戏可换成字幕）
    Spawn(prefab string, at core.Vec2) error
    Goto(level string) error
    Sfx(name string)               // 可选
}
```

触发器本身：

```json
{
  "zones": [
    {"id": "gate", "rect": [640, 120, 32, 80], "once": true,
     "when": {"flag": "hasKey"},
     "then": [{"do": "say", "text": "gate_open"},
              {"do": "set", "flag": "gateOpen"},
              {"do": "spawn", "text": "spark", "at": [656, 100]}]}
  ]
}
```

**顺序与确定性**：每帧按 `id` 字典序求值（不是 map 遍历顺序），边沿只在
"上一帧不在、这一帧在"时触发；`once` 用 flag 记忆（进存档）。

**为什么地形不一起数据化**：platformer 的地形是程序化的（`terrain.go` 里 40 行代码生成
两关的坡与平台），把它搬进 JSON 会让"改一个坡"从改一行数变成改一个文件 + 一个加载器，
收益不对等。**触发器/对话走 JSON，地形保持代码**——这条边界要在文档里写清，否则下一个人会以为漏了。

### D. 对话：数据是图，表现是盒子，存档只记"看过哪段"

`pkg/dialogue`：

```go
type Script struct { ID string; Start string; Nodes []Node }
type Node struct {
    ID       string
    Speaker  string
    Portrait string        // Sprite 的图集 key，空则无头像
    Text     string        // 支持 {name} 变量与换行；换行由 pkg/text 负责
    When     *script.Cond  // 不满足则跳过这个节点
    Set      []script.Action
    Choices  []Choice
    Next     string        // 无选择时的下一节点
}
type Choice struct { Text, Next string; When *script.Cond }
```

运行时：

```go
r := dialogue.NewRunner(scripts, env)
r.Start("gate")
r.Node()        // 当前节点（带变量替换后的文本）
r.Reveal(dt)    // 打字机：cps 固定 → 同一 dt 序列得到同一可见子串
r.Skip()        // 立刻显示全文（第一次按键 = 跳过，第二次 = 下一句）
r.Choose(i)     // 选项：越界/不满足条件 → error，不静默
r.Done()
```

三个实践细节：

- **打字机用"可见字符数"而不是"时间"当状态**：`Reveal(dt)` 累加 `cps*dt` 取整，
  取整后的字符数才是可断言的（否则每次截图差半个字）。
- **中文按 rune 切**，不按 byte——切半个汉字是方块，和缺字长一样，会被误判成字体问题。
- **UI 用现有控件拼**，不新增 Kind：底部 `Window`（无关闭框）+ 左 `Sprite` 头像 +
  `Label` 正文 + `List` 选项。节点命名 `dlg.text` / `dlg.choice.0`，
  于是无头的 `click {"name":"dlg.choice.1"}` 直接能点，MCP 不用新增"对话专用"工具。

存档：只存 `seen["gate"]=true` 与 `flags`，**不存"第 12 个字"**。
读档回到对话开头是行业常态（半句话没有意义），但"看过哪段"必须记住，否则每次进门都重播。

---

## 三、跨系统的三件事（比四个功能本身更容易翻车）

1. **共享词汇表**：`pkg/script` 不能 import `pkg/trigger` 或 `pkg/dialogue`（分层测试会红）。
   依赖方向是 `dialogue → script`、`trigger → script`，两者互不认识；连接点是游戏的 `Handler`。
2. **AI 可观测性**（每个系统都要有，缺一个就等于半成品）：

   | 系统 | `scene.json` | 无头命令 | MCP |
   | --- | --- | --- | --- |
   | 动画 | `world.anim`、`world.anim_frame`、`world.anim_events[]` | 已有 `state` 够用 | 已有 `fox_headless_state` |
   | 触发器 | `world.zones{near[], fired[]}` | 新增 `zones` 查询 | `fox_zones` |
   | 对话 | `world.dlg{id, node, text, choices[]}` | 新增 `advance` / `choose` | `fox_dialogue` / `fox_dialogue_choose` |

   新命令 2 条、新工具 3 个 → `doccheck` 的数字要跟着改（23→25、42→45）。

3. **存档 v3**：`flags map[string]bool`、`vars map[string]float64`、`seen map[string]bool`。
   迁移 v2→v3 不是空操作：老存档没有这三个字段，读出来要**初始化成空 map 而不是 nil**
   （nil map 写入 panic，这是最经典的一类"新版本一读老存档就崩"）。

---

## 四、分期与验收（每期独立可交付）

| 期 | 内容 | 验收（可复跑） | 估 |
| --- | --- | --- | --- |
| **P20.1** | 事件带 `Arg`、`Set.Validate`、`Mixer`（Play/Queue/Fade/Blend1D/Layer）、`scene.json` 露事件 | `go test ./pkg/anim` 新增 ≥12 条：出场不补发事件、按轨道去重、30/60fps 事件序列相同、Blend1D 边界、Queue 只在 done 后切 | 1.5d |
| **P20.2** | `pkg/script`（Cond/Action/Env）+ `pkg/trigger`（zone/边沿/once/顺序）+ JSON 加载 | 纯逻辑测试 ≥20 条：同帧进出、once 只触发一次、id 顺序稳定、坏 JSON 指名行 | 2d |
| **P20.3** | `pkg/dialogue`（Script/Node/Choice/Runner/打字机/变量）+ UI 盒子 + 无头 `advance`/`choose` + MCP | `make headless-check` 新增 10 条：点选项、跳过打字、条件选项不出现、读档不重播 | 2d |
| **P20.4** | platformer 接真内容：NPC 狐狸 + 木牌 + 钥匙 + 门 + 两段带选择的对话；第二关入口改成 trigger 切场；存档 v3 | `make visreg`（新增 2 张基线：对话中、门开）；`make playtest` 仍过；AI 用 MCP 走完"拿钥匙→开门→对话选第二项"全流程 | 2d |

合计约 **7.5 天**，四期都能单独合入、单独回滚。

### 每一期都必须回答的三个问题

1. **它坏了会怎样？**（错误信息指名 id / 行号 / 帧号，不静默）
2. **AI 怎么知道它坏了？**（`scene.json` 字段 + 一条无头断言）
3. **老存档/老示例会崩吗？**（迁移测试，不是"应该不会"）

---

## 五、非目标（写明，免得越做越大）

- **不做脚本 VM**：没有 `if/while/表达式求值`，条件只有 flag/var/AND/NOT。真需要逻辑写在游戏里。
- **不做骨骼/网格变形**：像素画混合只有"选 clip + alpha 淡入 + 叠加层"三种。
- **不做对话编辑器/剧情图可视化**：JSON 手写 + 测试兜底；编辑器是独立产品。
- **不做配音/口型/字幕时间轴**：音频已有优先级混音，对话先只有文字。
- **不做网络同步**：确定性只保证"同输入同结果"，不是 lockstep。

## 六、风险与对策

| 风险 | 现实后果 | 对策 |
| --- | --- | --- |
| 像素画 crossfade 出鬼影 | 看起来像 bug | 默认 `Fade(…,0)`；文档写"只给同剪影用"；基线图里放一张淡入中间帧当证据 |
| 触发器顺序不稳 | 同一关两次跑结果不同 | 按 id 排序 + 单测固定顺序；`once` 状态进存档 |
| 对话阻塞输入 | 无头跑 playtest 卡死 | 对话不吞 `Step`，只吃动作；playtest 遇到 `dlg.open` 自动选第一项（写进 runner，不写进游戏） |
| 新存档字段是 nil map | 老存档一写就 panic | v3 迁移里初始化空 map，并写一条"v2 文件读进 v3"的测试 |
| 事件参数变成"字符串汤" | `arg` 拼错不报错 | 示例里用常量；`Set.Validate` 只查结构性错误，语义错误靠测试 |

---

## 七、拟议决定（进 `DECISIONS.md` 前先在这里过一遍）

| # | 决定 | 一句话理由 |
| --- | --- | --- |
| D-254 | 事件带 `Arg string`，不带 `map[string]any` | 一个字符串够用；any 会把类型错误推迟到运行时，而事件是"每帧都可能触发"的路径 |
| D-255 | `Mixer` 与 `State` 并存，不替换 | 单人动画（90% 的实体）用 `State` 更省；只有玩家/NPC 需要混合 |
| D-256 | crossfade 默认 0 秒 | 像素画的淡入是鬼影；要好效果得同剪影，那由调用方显式开口 |
| D-257 | 触发器按 id 排序求值 | map 遍历顺序是随机的，随机 = 不可复现 = 不可测 |
| D-258 | 条件只有 flag/var/AND/NOT | 够 2D 关卡用；多的逻辑属于游戏代码，不属于数据 |
| D-259 | 对话 UI 只用现有 Kind 拼 | 新增 Kind 意味着新的拾取/滚动/主题分支；盒子 = Window+Sprite+Label+List 已经够 |
| D-260 | 地形继续程序化，只有触发器/对话数据化 | 改坡的收益/成本不对等；这条边界要写在 STATUS 里 |
