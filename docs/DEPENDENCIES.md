# 第三方依赖盘点（Dependency audit）

- 日期：2026-12-16
- 阶段：P5.5（`v0.8.0-ecosystem`）
- 触发：用户要求「重复检查、完善一下，看还需要引入什么第三方依赖，选择较好的那批引入，把集成系统做好。很多别的引擎都有的，我们不能少」

这份文档回答三个问题：**现在依赖了什么**、**这一轮新引入了什么以及为什么**、**评估过但没引入的是什么以及卡在哪里**。
以后要加依赖，先在这里加一行，再写代码。

---

## 一、现有依赖（8 个直接依赖）

| 模块 | 版本 | 用来做什么 | 在哪用到 | 谁决定的 |
| --- | --- | --- | --- | --- |
| `hajimehoshi/ebiten/v2` | v2.10.7 | 窗口、绘制、输入、`audio` 子包 | 全引擎 | 问卷第一轮（既定技术栈） |
| `golang.org/x/image` | v0.45.0 | 字体度量、字形缓存 | `pkg/text` | 同上 |
| `yohamta/donburi` | v1.15.8 | ECS 内核（实体/组件/世界） | `pkg/ecs` | 问卷第一轮：用现成库，接近 Unity 写法 |
| `ebitenui/ebitenui` | v0.7.3 | 控件（按钮/面板/文本/焦点） | `pkg/ui` | **本轮**（问卷第三轮已选，本轮首次真正接入） |
| `lafriks/go-tiled` | v0.15.0 | 解析 Tiled `.tmx` | `pkg/tilemap` | **本轮** |
| `hajimehoshi/go-mp3` | v0.3.4 | 解 MP3 | `pkg/audio` | **本轮** |
| `jfreymuth/oggvorbis` | v1.0.6 | 解 OGG Vorbis | `pkg/audio` | **本轮** |
| `fsnotify/fsnotify` | v1.10.1 | 监听素材目录变化 | `pkg/assets`（`Watcher`） | **本轮** |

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

## 三、评估过但这一轮不引入

| 候选 | 用途 | 结论 | 理由 |
| --- | --- | --- | --- |
| `oliverbestmann/box2d-go` v0.1.1 | 真刚体物理 | **暂不接入**（选型保留） | 24 万行 Box2D v3 机械移植；现有 `pkg/physics` 是 AABB + 六层的具体 struct，示例依赖"轴分离滑动"。接入要先抽 `World` 接口 + 胶水 + 接受行为变更，是独立一期（D-117） |
| `LDtk` 解析器（社区若干） | 关卡编辑器 | 不做 | 用户已选 Tiled 路线（问卷第三轮"用社区现成 Go 解析库"），同时支持两种地图格式没有收益 |
| `hajimehoshi/ebiten/examples/...` 各类 | 示例 | 不引 | 直接抄算法，不引包 |
| `spf13/pflag` | 更好的命令行 | 不做 | 示例只有 4 个 flag，标准库 `flag` 够 |
| `rs/zerolog` / `slog` | 结构化日志 | 不做 | 日志是给人看的，`log.Printf` 带前缀已经够；MCP 拿数据走 `scene.json` 而不是日志 |
| `BurntSushi/toml` | 配置 | 不做 | 单一 `manifest.json` 已定（D-084） |
| `tdewolff/minify` 等打包器 | 素材压缩 | 不做 | `.pak` 已经是 zip（deflate），再压一层是重复 |
| `gonum` | 数学 | 不做 | `pkg/core.Vec2` 只有 4 个方法，引入一个科学计算库换不来什么 |

## 四、边界与取舍

- **`CGO_ENABLED=0` 是硬约束**：本机 CLT 链接器比 SDK 旧，带 cgo 直接 `ld: tapi error`。所以任何需要 cgo 的库（真 box2d C 绑定、某些音频后端）一律不选。
- **不许兄弟子系统互引**（archtest 规则三）：这是为什么 `pkg/ui` 收 `text/v2.Face` 而不是 `*text.Font`，
  为什么 `pkg/tilemap` 收 `View` 而不是 `*camera.Camera`。看似绕，实际上每个包都能单独测。
- **每加一个直接依赖，必须有**：一个包、一组单测、一节文档、一条 DECISIONS 记录。
- **依赖总数控制在 10 个以内**：现在 8 个。下一个候选应该是 `box2d-go`（独立一期），而不是再堆工具库。
