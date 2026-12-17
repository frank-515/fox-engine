# 把 Fox Engine 集成进你的游戏

Fox Engine 有两种用法，两条路都通：

| 路线 | 适合 | 怎么做 |
| --- | --- | --- |
| **A. 当库 import** | 游戏是独立仓库/独立 Go module，不想把引擎源码拷进自己仓库 | `go.mod` 写 `require` + `replace`（或 tag），`import "github.com/frank-515/fox-engine/pkg/..."` |
| **B. 模板仓库起步** | 想和引擎在同一个仓库里一起改、一条 `make check` 跑全部门禁 | `git switch -c mygame main` → `go run ./cmd/fox-new -name mygame` |

引擎的公开面是 **`pkg/`**。`internal/` 是本仓库自己的工具（门禁 `doccheck`/`visreg`、打包 `appbundle`、
商店素材 `storeart`、示例注册表 `internal/demos`），Go 也不允许外部 module import 它们。

---

## A. 外部项目 import 引擎

### 1. 建 module，指向引擎仓库

```bash
mkdir mygame && cd mygame
go mod init example.com/mygame
```

`go.mod`：

```
module example.com/mygame

go 1.25.2

require github.com/frank-515/fox-engine v0.0.0

// 本地开发：指向你 clone 的 fox-engine（在 main 分支上）。
// 引擎推送并打了 tag 以后，删掉这行，把上面的版本改成 tag 即可。
replace github.com/frank-515/fox-engine => ../fox-engine
```

然后 `go mod tidy`。引擎已推送时也可以直接
`go get github.com/frank-515/fox-engine@main`（或某个 commit）。

### 2. 最小程序

一个游戏只需要一个 `demohost.Game`：一个拥有 `*engine.Engine` 的 struct，实现下面 8 个方法。
完整的骨架照抄 `examples/hello/game/game.go`（约 200 行，一个方块四个动作）：

```go
type Game interface {
	Name() string                        // 游戏名，出现在 headless 的 ping 回复和报错里
	Size() (int, int)                    // 逻辑画布尺寸，例如 480×270
	Advance(dt float64) (int, error)     // 走一步并画一帧到 Buffer
	Buffer() *ebiten.Image               // 上一帧画布
	Snapshot() (any, error)              // 场景文档（JSON-able），工具读它
	SetAction(name string, down bool) error // 按下/松开一个动作（无头驱动用）
	Actions() []string                   // 支持的动作名
	Reset() error                        // 回到初始状态
}
```

`main.go` 的入口形状（和 `examples/hello/main.go` 一样）：

```go
func main() {
	cap := demohost.DefineCapture(30) // -capture / -capture-frame 等标志由它注册
	flag.Parse()

	w, err := mygame.NewWorld(mygame.Options{
		Deterministic: cap.Deterministic(),
		Auto:          demohost.EnvBool("FOX_AUTO_BOOL", false),
	})
	if err != nil {
		log.Fatal(err)
	}
	if m := cap.Module(w, demohost.WithSettle(0.2)); m != nil {
		w.Add(m) // 抓帧模块：到第 N 帧拍一张 + 写 scene.json
	}
	if err := w.Run(); err != nil { // 里面有 *engine.Engine，Run 开窗跑主循环
		log.Fatal(err)
	}
}
```

### 3. 按需 import 哪些包

依赖是按包编译的：只 import 你用的包，不会把没用到的子系统编进二进制。

| 你要做的事 | import |
| --- | --- |
| 主循环、模块、逻辑画布 | `pkg/engine`（+ `pkg/core` 的 `Vec2`/`Rect`/事件） |
| 2D 绘制队列 / 相机 / 着色器 / 光照 | `pkg/render`、`pkg/camera`、`pkg/shader`、`pkg/light` |
| 3D CPU 光栅（z-buffer、光照、阴影、glTF/OBJ） | `pkg/gfx3d` |
| 输入映射（键、手柄、重映射） | `pkg/input` |
| UI 控件、文本、本地化 | `pkg/ui`、`pkg/text`、`pkg/i18n` |
| 音频（总线、优先级、ducking、流式音乐） | `pkg/audio` |
| 存档 / 设置 / 回放 | `pkg/save`、`pkg/settings`、`pkg/replay` |
| 物理（AABB 或 Box2D） | `pkg/physics`、`pkg/physics/box2d` |
| 动画、粒子、打击感 | `pkg/anim`、`pkg/particles`、`pkg/feedback` |
| 脚本、触发器、对话 | `pkg/script`、`pkg/trigger`、`pkg/dialogue`、`pkg/vm` |
| **无头测试、抓帧、暂停/设置/存档页** | **`pkg/demohost`**（+ `pkg/headless` 的协议类型） |
| **Steam 成就 / 云存档 / 排行榜** | **`pkg/steam`**（`-tags steam` 时动态加载 Steamworks，没库自动 noop 兜底） |
| 崩溃包、调试浮层 | `pkg/crash`、`pkg/debug` |

### 4. `pkg/demohost`：宿主胶水

`demohost.New(game)` 把任何实现了 `Game` 的 struct 包成 `headless.World`：
无头协议（stdio 上的 JSON lines）、抓帧（`-capture`）、暂停页、设置页、存档页、键位页都在这一个包里。
你的游戏只要实现 `Game`，就白拿这些：

- `demohost.New(g)` → `*Host`，直接交给 `pkg/headless` 的服务器或命令宿主；
- `demohost.UIHost`：游戏有自己的 `ui.Scene` 时，额外获得控件拾取/点击/拖动/滚轮命令；
- `demohost.DefineCapture(defaultFrame)`：注册 `-capture`、`-capture-frame`、`-capture-scale` 标志；
- `demohost.EnvBool`：统一的 `FOX_*` 布尔环境变量拼写；
- `demo` 自己的 `Run()` 还是自己写（`engine.Run()`）。

### 5. `pkg/steam`：Steam 成就

```go
import "github.com/frank-515/fox-engine/pkg/steam"

st := steam.Open(appID)          // 默认构建返回 noop（Available()==false），永远不 panic
if st.Available() {
	st.Unlock("ACH_WIN_ONE_GAME")
	st.SetStat("STAT_KILLS", 42)
	st.RunCallbacks()             // 每帧调用
}
```

带 `-tags steam` 构建时才编译 purego 动态加载后端（读 `steam_api64.dll`/`libsteam_api.dylib`/`libsteam_api.so`），
库里找不到 Steam 时自动退回 noop。所以同一份代码：开发机不装 Steam 也能跑，上 Steam 时换 tag 重编即可。

### 6. 验证你的外部 module

```bash
go build .
go build -tags steam .
```

（上面两条命令在改完 `pkg/demohost`、`pkg/steam` 提升之后都实测过，均能编过并运行。）

---

## B. 模板仓库起步

```bash
git switch -c mygame main
go run ./cmd/fox-new -name mygame          # 生成 examples/mygame/{main.go,game/game.go} 并在注册表插一行
# ……写游戏……
# internal/demos/demos.go 的 shots 表加一行基线，make baseline 收下第一张图
make check                                 # fmt/vet/arch/test/doccheck/democheck/i18ncheck/stability 全过
```

模板上的 `examples/hello` 就是最小示例：一个 480×270 方块，四个动作，`make run` 能玩，
`make shot` 出一帧。分支规则、同步引擎的 merge 流程、常冲突文件，见 `docs/WORKFLOW.md`。

---

## 版本与 tag 约定

- 根 module 路径是 `github.com/frank-515/fox-engine`，`main` 分支即引擎库。
- 引擎 tag 打在 `main` 上：`v0.x.y`（引擎还在 0.x，`v1.0.0` 留给 API 冻结）。
- 游戏 tag 打在各自游戏分支上并带名字前缀：`splinter/v1.0.0-rc3`、`ember/v0.1.0`，
  不和引擎的 `vX.Y.Z` 抢命名空间。
- 没打 tag 之前：`go get github.com/frank-515/fox-engine@main` 或指定 commit；
  本地 `replace` 永远可用。

## 出问题时先看哪里

- `docs/STABILITY.md`：每个 `pkg/` 的稳定级别——Stable 的包签名只加不改，Beta 的可能会扩。
- `docs/SUBSYSTEMS.md`：每个子系统 API 的详细说明。
- `docs/HEADLESS.md`、`docs/MCP.md`：无头协议与 AI 开发桥。
- `make check` 红在哪一行：按报错提示改，`doccheck` 会点名到文件和行号。