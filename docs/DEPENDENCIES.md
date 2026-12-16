# 第三方依赖盘点（Dependency audit）

- 日期：2026-12-16
- 阶段：P6–P9（`v0.9.0-systems`）；上一版是 P5.5（`v0.8.0-ecosystem`）
- 触发：用户要求「重复检查、完善一下，看还需要引入什么第三方依赖，选择较好的那批引入，把集成系统做好。很多别的引擎都有的，我们不能少」

这份文档回答三个问题：**现在依赖了什么**、**这一轮新引入了什么以及为什么**、**评估过但没引入的是什么以及卡在哪里**。
以后要加依赖，先在这里加一行，再写代码。

---

## 一、现有依赖（9 个直接依赖）

| 模块 | 版本 | 用来做什么 | 在哪用到 | 谁决定的 |
| --- | --- | --- | --- | --- |
| `hajimehoshi/ebiten/v2` | v2.10.7 | 窗口、绘制、输入、`audio` 子包 | 全引擎 | 问卷第一轮（既定技术栈） |
| `golang.org/x/image` | v0.45.0 | 字体度量、字形缓存 | `pkg/text` | 同上 |
| `yohamta/donburi` | v1.15.8 | ECS 内核（实体/组件/世界） | `pkg/ecs` | 问卷第一轮：用现成库，接近 Unity 写法 |
| `ebitenui/ebitenui` | v0.7.3 | 控件（按钮/面板/文本/焦点） | `pkg/ui` | **本轮**（问卷第三轮已选，本轮首次真正接入） |
| `lafriks/go-tiled` | v0.15.0 | 解析 Tiled `.tmx` | `pkg/tilemap` | **本轮** |
| `hajimehoshi/go-mp3` | v0.3.4 | 解 MP3 | `pkg/audio` | **本轮** |
| `jfreymuth/oggvorbis` | v1.0.6 | 解 OGG Vorbis | `pkg/audio` | **本轮** |
| `fsnotify/fsnotify` | v1.10.1 | 监听素材目录变化 | `pkg/assets`（`Watcher`） | P5.5 |
| `oliverbestmann/box2d-go` | v0.1.1 | 真刚体：堆叠、斜坡、关节、碰撞回调 | `pkg/physics/box2d` | **本轮 P9**（用户选型批准） |

传递依赖（不直接 import，记录以备排查）：`ebitengine/oto/v3`、`jfreymuth/pulse`（oto 的 Linux 后端）、
`frustra/bbcode`、`golang.org/x/exp`（ebitenui 的）、`go-text/typesetting`（Ebiten 的排版器）、`golang.org/x/sync`。

## 二、本轮实际接入的四批（附"为什么是它"）

### 1. 音频解码：`go-mp3` + `oggvorbis`

- 痛点：P5 只解 16-bit WAV。一个 20 秒的 BGM 是 700KB，`make pak` 里 96% 是字体、剩下的全是这个 BGM。
- 做法：`pkg/audio/decode.go` 加魔数嗅探（`Sniff`）+ 分派解码（`Decode`），`LoadClip` 按内容而不是扩展名决定格式。
- 效果：示例 BGM 从 `bgm.wav`（705KB）换成 `bgm.ogg`（35KB），体积降到 1/20；三格式共存，正好证明嗅探在工作。
- 为什么不引 `oto` 的解码器：`oto` 已经在依赖树里（Ebiten 的传递依赖），但它的解码 API 绑定播放器生命周期；
  我们要的是"一段字节 → 一段 PCM"，这两个库各 300 行、零状态，测试里可以直接断言采样。

### 2. 热重载：`fsnotify`

- 痛点：`Poll()` 是 0.25s 轮询 + 两次 `Stat`，改完文件最多等 250ms，且空闲时也在做系统调用。
- 做法：`pkg/assets/watch.go`，`(*Loader).Watch()` 返回 `*Watcher`；递归注册目录，60ms 去抖，只重载已加载项。
- 效果：单测实测 **写入 → 重载 61ms**（就是去抖时间）；示例日志 `assets: watching … with fsnotify`。
- 为什么不只留一条路：`.pak` 不可监听（`ErrNoWatch`），`FOX_HOT=poll` 保留给网络盘和古怪的文件系统。

### 3. UI：`ebitenui`

- 痛点：HUD 是手写 `text.Draw`，做不了"暂停菜单"——按钮要状态、要焦点、要命中测试，手写就是重造一个控件库。
- 做法：`pkg/ui` 只回答三个问题：谁来拥有主题（引擎）、逻辑分辨率怎么进（`Config{Width,Height}`）、模态怎么暂停世界（游戏自己调 `game.paused`）。
  - `ui.New` 从 ebitenui 的 basic-dark 主题出发，把**所有字体槽**换成游戏自己的面（中文像素字体），一次换、十四处生效。
  - `NewMenu(title, items)` 给一个有键盘高亮的居中面板：`Move` / `Confirm` / `Show` / `Hide`，鼠标和键盘共享同一个高亮，不会互相打架。
- 效果：示例 F3 暂停菜单，三行（继续/静音/退出），背后世界真的停住，`scene.json` 多了 `world.ui = "open 0/3"`。
- 分层代价：`pkg/ui` 不能 import `pkg/text`（兄弟子系统规则），所以它收的是 `text/v2.Face`；`pkg/text.Font` 为此加了 `Face()`。

### 4. 地图：`go-tiled`

- 痛点：`.tmx` 是 Tiled 的原生格式，社区解析器成熟；自己写解析器等于重新发明 XML 里那堆翻转位。
- 做法：`pkg/tilemap` 把 `*tiled.Map` **一次性**转成纯数据（`Map` / `Set` / `Layer` / `Object`），
  之后引擎里再没有 go-tiled 的类型；渲染器 `Renderer` 收 `View{X,Y,W,H,Zoom}`，自己做剔除。
- 效果：10 个单测覆盖几何、图集切分、翻转位、对象属性、范围剔除；`Drawn/Culled` 计数可以直接进调试面板。
- 已知边界：外部 `.tsx` 只能走 `LoadFS`（需要文件系统），`LoadTMX(bytes)` 只支持内嵌图集。

## 二·五、本轮（P9）新接入的一个：`box2d-go`

- 为什么现在接：用户明确点名 ⑤「刚体物理（box2d）」并给了选型 `oliverbestmann/box2d-go`，要求"P5 做好"。上一版把它列在"暂不接入"，这一版把它划掉。
- **决定性优点：它是纯 Go**。ccgo 把 Box2D v3 的 C 源码机械翻成 Go，`grep -rn 'import "C"'` 在包内无命中，所以 `CGO_ENABLED=0` 也能编——这条硬约束（见第四节）没被破坏，是本轮唯一能接它的原因。
- 包名是 `b2`，导入路径是模块根，版本 v0.1.1。
- 接入形态：**接口包住**（问卷第二轮"用接口包住（PhysicsWorld / Body）"）。契约在 `pkg/physics/rigid.go`（`RigidWorld` / `Rigid` / `RigidDef` / `RigidContact`），实现在 `pkg/physics/box2d`。这样 `pkg/physics` 的 AABB 空间（横版手感）与刚体世界（堆叠/物理解谜）可以并存，游戏按玩法挑一个，不需要二选一。
- 代价与坑：
  - 圆心定位 ≠ AABB 空间的左上角定位，Y 轴不翻转（正重力向 +Y = 屏幕向下）。两条都写在包注释第一段。
  - `-race` 会打开 checkptr，而它的 unsafe 指针算术会被判非法 → `make race` 只给这一个包 `-d=checkptr=0`。
  - `b2.Body.IsValid()` 返回 `uint8`（不是 `bool`），`b2.DefaultBodyDef()` 的字段叫 `Type1`（不是 `Type`）。
- 实测：300 箱 180 步，`BenchmarkStep300` **0.574 ms/步**；再加 1000 子弹 **2.714 ms/步**（帧预算的 3.4% / 16%）。
- 验证台：`examples/crates`（不是第三个示例游戏，是物理沙盒；`FOX_WIRE=1` 开求解器线框）。

## 三、评估过但这一轮不引入

| 候选 | 用途 | 结论 | 理由 |
| --- | --- | --- | --- |
| ~~`oliverbestmann/box2d-go`~~ | 真刚体物理 | **已接入**（P9） | 见第二·五节：纯 Go、无需 cgo，接口包住，与 AABB 空间并存 |
| `LDtk` 解析器（社区若干） | 关卡编辑器 | 不做 | 用户已选 Tiled 路线（问卷第三轮"用社区现成 Go 解析库"），同时支持两种地图格式没有收益 |
| `hajimehoshi/ebiten/examples/...` 各类 | 示例 | 不引 | 直接抄算法，不引包 |
| `spf13/pflag` | 更好的命令行 | 不做 | 示例只有 4 个 flag，标准库 `flag` 够 |
| `rs/zerolog` / `slog` | 结构化日志 | 不做 | 日志是给人看的，`log.Printf` 带前缀已经够；MCP 拿数据走 `scene.json` 而不是日志 |
| `BurntSushi/toml` | 配置 | 不做 | 单一 `manifest.json` 已定（D-084） |
| `tdewolff/minify` 等打包器 | 素材压缩 | 不做 | `.pak` 已经是 zip（deflate），再压一层是重复 |
| `gonum` | 数学 | 不做 | `pkg/core.Vec2` 只有 4 个方法，引入一个科学计算库换不来什么 |

## 四、3D 后端选型：Tetra3D 评估结论（2026-12-16）

上上期把这一条留成"待定"：Tetra3D 实测能在 `Ebiten 2.10.7 + CGO_ENABLED=0` 下编译并画进任意矩形，
一次能给**深度测试 + glTF + 骨骼 + 雾**。这一期不靠印象，靠数字和已完成项来定。

| 维度 | Tetra3D | 自研 `pkg/gfx3d`（本期后） |
| --- | --- | --- |
| 深度测试 | 有（OpenGL 深度缓冲） | 有（CPU z-buffer，逐像素，`Occluded` 计数可断言） |
| glTF | 有（含骨骼动画） | 有几何 + 材质（`RotX(π)` 换轴，无骨骼动画） |
| 骨骼动画 | 有 | **没有** |
| 雾 / 光照 | 雾、方向光 | 环境 + 平行 + 点光源，无阴影、无雾 |
| 与 2D 的关系 | 场景图接管相机与绘制 | 同一个 `Draw(dst, rect, cam)`，与 2D 共用画布，能画进 UI 的 110×94 格 |
| 视觉基线 | 3 张 3D 基线全重拍 | 3 张 3D 基线重拍（本期已做，属预期） |
| 可测性 | 依赖 GPU 读回 | 帧缓冲在 CPU 上，单测直接读像素；`go test ./pkg/gfx3d` 不弹窗 |
| 帧成本 | 未测（GPU） | **1.57 ms/帧**（480×270，满屏地面 + 点光源） |
| 依赖数 | +1（并把它拖进渲染路径） | 0 新增 |

结论：**不换**（D-284）。理由是"缺的那一项"与"要付的代价"不对等：Tetra3D 唯一比自研多的是骨骼动画，
而骨骼动画要求顶点阶段先支持蒙皮，换库并不能省掉这一步；反过来，换库会把相机、对象、绘制路径全部改签到
别人的场景图里，2D 与 3D 共画布、UI 内嵌 3D、CPU 可测这三条会一起丢。

重估条件（写下来，避免下次再凭感觉）：
1. 真要做**带骨骼的角色**，且确定不自己在顶点阶段做蒙皮；
2. 或者自研光栅在目标分辨率上超过 **8 ms/帧**（当前 1.57 ms，480×270 提高 4 倍分辨率才会接近）。

## 五、边界与取舍

- **`CGO_ENABLED=0` 是硬约束**：本机 CLT 链接器比 SDK 旧，带 cgo 直接 `ld: tapi error`。所以任何需要 cgo 的库（真 box2d C 绑定、某些音频后端）一律不选。
- **不许兄弟子系统互引**（archtest 规则三）：这是为什么 `pkg/ui` 收 `text/v2.Face` 而不是 `*text.Font`，
  为什么 `pkg/tilemap` 收 `View` 而不是 `*camera.Camera`。看似绕，实际上每个包都能单独测。
- **每加一个直接依赖，必须有**：一个包、一组单测、一节文档、一条 DECISIONS 记录。
- **依赖总数控制在 10 个以内**：现在 9 个（`box2d-go` 已接入）。下一个候选要么替换现有依赖，要么先证明"没有它做不了"，
  否则宁可自己写 300 行——`pkg/save`、`pkg/anim`、`pkg/scene`、`pkg/parallax` 四个包加起来 900 行，比任何一个库都小，且没有 API 兼容包袱。
