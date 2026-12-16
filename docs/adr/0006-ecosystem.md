# ADR 0006 — 生态期：把「别的引擎都有」的六件事补齐，且不撑破分层

- 状态：已采纳
- 日期：2026-12-16
- 阶段：P5.5（`v0.8.0-ecosystem`）

## 背景

P1–P5 之后，引擎能跑、能打、能抓帧，但和"一个能用的引擎"相比缺六件事：

1. 素材只能读 WAV（BGM 700KB）；
2. 热重载靠 0.25s 轮询；
3. 没有 UI 层（暂停菜单都做不了）；
4. 没有地图格式支持（地面是代码画的网格）；
5. 没有第三方依赖的账本，加库全凭感觉；
6. 音频后端只吃单声道。

用户的指令是："重复检查、完善一下，看还需要引入什么第三方依赖，并且选择较好的那一批引入进去，把它们的集成系统做好。像很多别的引擎都有的，我们不能少。"

## 决定

### 1. 一次审计、一份账本，先写文档再加库

新增 `docs/DEPENDENCIES.md`：8 个直接依赖逐行写明「做什么、在哪用、谁决定的」，评估过但没引的 8 个候选也逐行写明理由。
规则：**加依赖必须先加一行**。

### 2. 四个"整包"接入，每个都有测试和可见证据

| 缺口 | 引入 | 落在 | 证据 |
| --- | --- | --- | --- |
| 多格式音频 | `go-mp3` + `oggvorbis` | `pkg/audio/decode.go` | 7 类嗅探 + 三格式解码单测；示例 BGM 705KB → 35KB |
| 实时热重载 | `fsnotify` | `pkg/assets/watch.go` | 3 个单测，写入→重载 61ms |
| UI | `ebitenui` | `pkg/ui` | F3 暂停菜单截图 + `world.ui` 字段 |
| 地图 | `go-tiled` | `pkg/tilemap` | 10 个单测（几何/图集/翻转/剔除） |

### 3. 每个接入都"只做一层"，把框架挡在包边界外

- `pkg/audio` 对外只有 `Sniff/Decode/LoadClip/Format`，go-mp3 与 oggvorbis 的名字不出现在 API 里。
- `pkg/assets` 对外只有 `Watch() (*Watcher, error)` + `Changes() <-chan []Change`，fsnotify 的类型不出现。
- `pkg/ui` 对外是 `UI` + `Menu`，ebitenui 的类型只在 `EbitenUI()` 这个逃生口后面，且允许 `Root()` 返回 `*widget.Container`（要加控件就得给类型）。
- `pkg/tilemap` 对外全是自己的 `Map/Set/Layer/Object`，加载完 go-tiled 就从视野里消失。

理由：框架升级是最常见的破坏源。把类型关在包里，升级只改一个文件；把类型摊到 API 上，升级要改整个游戏。

### 4. 分层规则不让路：宁可绕，也不互引

`pkg/ui` 需要字体，但 `pkg/ui` 不能 import `pkg/text`（兄弟子系统规则）。三个选项：

- 破例允许 `pkg/ui → pkg/text`：archtest 从此有例外，下次就有第二个。
- 把字体类型移到 `pkg/core`：`pkg/core` 就不再有"零依赖"这个卖点（它是唯一可以给任何包用的地基）。
- **让调用方传 `text/v2.Face`**：`pkg/text.Font` 加一个 `Face()`。

选了第三个。`pkg/tilemap` 同理：收 `View{X,Y,W,H,Zoom}` 而不是 `*camera.Camera`。

### 5. 示例只做"证明"，不做"演示大全"

- 暂停菜单三行：继续 / 静音 / 退出。不加设置页、不加音量滑条、不加存档。
- 地图包**不在示例里接地面**：`examples/topdown` 的地面是程序化网格，正好当"没有地图也能跑"的对照；
  地图的第一次真实使用留给横版示例（P6），那时它才有非它不可的理由。

## 后果

- 好：六个缺口补齐，依赖仍然只有 8 个；`make check` 时长从 ~12s 到 ~14s（s 级）。
- 好：`pkg/ui` 和 `pkg/tilemap` 都能在无窗口环境下跑测试（除了真正 Draw 的那几行）。
- 代价：`pkg/ui` 的 API 表里出现了 `*widget.Container` 和 `*widget.Button`。这是刻意的：包装到"一个控件都用不了"的程度等于没接。
- 代价：`pkg/assets` 有两条热重载路径（watch / poll）。用 `hotMode` 字段让 HUD 明说现在走哪条，避免"看起来在重载其实没有"。
- 遗留：`box2d-go` 只做了选型，没接；`go mod tidy` 已经把它从 `go.mod` 移除，需要时一条 `go get` 回来。
