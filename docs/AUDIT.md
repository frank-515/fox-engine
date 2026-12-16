# 启动链路与生命周期审计（v0.12.0）

- 日期：2026-12-16
- 范围：从 `main()` 到 `engine.Run()`，从模块 `Init` 到进程退出，以及 `Reset` / 热重载 / `.pak` / 音频这些会**持有资源**的路径。
- 方法：**读源码 + 复跑命令**。每条结论都有一条能重复执行的命令，或者一个曾经失败、修好后才通过的测试。
- 结论：发现 11 条问题，修掉 10 条，1 条降级为"不修但要写清楚"。修完后 `go vet` 干净、`go test ./...` 31 包全绿（357 个测试函数）、`headlesscheck` 48 条全过、`make race` 全绿。

---

## 一、发现的真问题（按严重度）

| # | 问题 | 严重度 | 后果 |
| --- | --- | --- | --- |
| A1 | 引擎**没有关闭钩子**：`Module` 只有 Init / Update / Draw，`Run()` 直接 `return ebiten.RunGame(...)` | 高 | `.pak` 句柄、fsnotify watcher、音频 voice 在任何退出路径都不释放 |
| A2 | **正常退出被当成错误**：`Run()` 原样返回 `ebiten.Termination`，`main` 里 `log.Fatal(err)` | 高 | 每次按 Esc / 关窗都打印 "Termination" 并以**退出码 1** 结束，玩家看起来像崩溃 |
| A3 | **音频 player 泄漏**：每个 voice `Play()` 时 `ctx.NewPlayer()`，`Stop()` 只 Pause + Rewind，从不 Close | 高 | 射手每秒约 10 发 → 每分钟约 600 个 player 连同解码缓冲留在内存里 |
| A4 | **fsnotify watcher 泄漏**：`g.watch` 全项目没有 Close 调用点，`Reset()` 直接 `*w = *fresh` | 高 | 每次"重开一局"漏 1 个 goroutine + 1 个目录句柄（实测 5 次 reset：4 → 14） |
| A5 | **晚加模块导致全员重复 Init**：`Add` 在已 prepare 后把 `prepared=false`，下一次重跑**所有** Init | 中 | 音频设备被开两次、watcher 被开两次，且第一次那套再没人关 |
| A6 | **Init 失败每帧重试**：`prepare()` 每次调用都重新 classify + 重新跑全部 Init | 中 | 坏模块每帧开一次半截资源，日志被刷爆 |
| A7 | **模块 panic 直接炸进程** | 中 | 玩家看到 stack dump，存档没机会 flush，崩溃前没有任何清理 |
| A8 | `Render()` 吞掉 Prepare 错误返回 nil | 低 | 调用方（`gameLoop.Draw`、capture、headless frame）拿到 nil 而不知为何 |
| A9 | Escape 被引擎硬编码为退出 | 低 | 有暂停菜单的游戏只能绕开（俯视示例改用 F3，注释里记着这笔账） |
| A10 | `pkg/pak.Open` **无体积上限**：整个包 `io.ReadAll` 进内存 | 中 | 声明大小不受限的条目（zip 炸弹、截断下载）能吃光内存 |
| A11 | `-race` "不可用" | 否（误判） | 见第三节：`make race` 本来就是好的，是裸跑 `go test -race` 少了 SDK 参数 |

## 二、修法（每条都带测试）

### A1 + A5 + A6 + A7：模块契约补上 Close，错误改成粘性

- `pkg/engine/module.go`：新增**可选**接口 `Closer interface{ Close() error }`，模块契约注释里写明 `Close once, when the engine stops — in reverse Init order`。
- `pkg/engine/engine.go`：
  - 新增字段 `inited map[string]bool`（按名字，`classify` 已保证唯一）、`order []Module`、`prepErr`、`failErr`、`closed`。
  - `prepare()`：`prepErr` 粘性；已 Init 的模块**跳过**（修 A5）；Init **之前**就把模块记进 `inited`/`order`（失败的模块也记，保证 Close 能触达，且不会被重试，修 A6）。
  - 新增 `Close() error`：按 `order` 逆序调用 `Closer`，错误用 `errors.Join` 汇总（一个卡住不阻止其它），幂等，最后 `bus.Reset()`。
  - 新增 `Err() error` 与 `errClosed`；`Step` 在 closed 时返回 `errClosed`，`failErr` 非空时直接返回。
  - `Step`/`Render` 在非 `CrashOnPanic` 时 `defer recover` 成 `failErr`（`Step` 用具名返回值才能改写，这是 Go 的语义细节，注释里写了）。
- `pkg/engine/config.go`：`CrashOnPanic`（零值 = 恢复）、`NoQuitKey`（修 A9）。
- `pkg/core/bus.go`：新增 `Bus.Reset()`，清 handler + 队列，免得关闭后还有闭包被迟到的 Flush 调到。

### A2：Termination 是"玩家走了"，不是"出错了"

`Run()` 里 `errors.Is(err, ebiten.Termination) → nil`，再 `Close()`，Close 的错误只在 err 为 nil 时才顶上来。

### A3：voice 也能交还资源

- `pkg/audio/audio.go`：新增可选 `Closer`（voice 级）+ `closeVoice(v)` 辅助 + `System.Close()`；**每个丢弃点**都关（`Update` 剪枝、`pruneSfx`、`StopAll`、`PlayMusic` 换曲、淡出到 0），并把切掉的尾部元素置 nil。
- `examples/topdown/game/audio_ebiten.go`：`ebitenVoice.Close()` 真的 `p.Close()`。

### A4：world 必须能真正关闭

- `examples/topdown/game/game.go`：`game.Close()`（关 watcher、`hotMode` 回落 `"poll"`、`au.Close()`），使 `*game` 成为 `engine.Closer`。
- `examples/topdown/game/world.go`：`World.Close()` = `eng.Close()` + **显式 `g.Close()`**（关键：watcher 由 `newGame` 而非 Init 创建，未 step 过的 world 引擎 `order` 是空的）+ `closeSrc()`；`Reset()` 先 `_ = w.Close()` 再重建。
- `examples/platformer/game/world.go`：`Close()`、`Reset()` 先关；`examples/platformer/main.go`：`defer w.Close()`。

### A8：不修，但改成可查

`Render()` 仍返回 nil（API 形状不动），但 `Err()` 现在能告诉你为什么。这一点写进第四节。

### A10：pak 加体积上限

`pkg/pak/pak.go`：`MaxEntryBytes = 256 MiB`、`MaxTotalBytes = 1 GiB`；先按 `f.UncompressedSize64` 免费拒一次，**再**用 `io.LimitReader` 兜住"声明撒谎"的情况，读完二次校验真实长度。错误信息带可读的 MiB。

---

## 三、A11 的澄清：`-race` 没坏，是命令少了参数

裸跑 `CGO_ENABLED=1 go test -race ./...` 在本机链接失败，报 `tapi error: malformed file`（CommandLineTools 的 `libSystem.tbd` 比链接器新）。`Makefile` 早就为这件事准备了 `SDKROOT` + `-isysroot` + box2d 的 `checkptr=0`：

```bash
make race        # 实测：31 个包全 ok，无 DATA RACE
```

所以这不是缺陷，是"别绕开 Makefile"。已写进 README 的验收段与本文档。

---

## 四、刻意不修的（写清楚比偷偷改更重要）

| 项 | 为什么留着 |
| --- | --- |
| `Render()` 在 Prepare 失败时返回 nil | 改成返回 error 要动所有 Draw 调用点（Ebiten 的回调没有 error 通道）。`Err()` 已经能答"为什么黑屏"，再等真有人需要"边画边报错"时再说 |
| `Screen.ToLogical` 对负坐标用截断除法 | 只影响"窗口比画布小的那一刻"边框拾取，差 1 像素。修它要引入"取整方向"策略，为一个像素不值得 |
| 存档没有 version 字段 | 现在只有两个 demo 用，格式还没稳（v0.x 不承诺兼容）。加 version 的时机是"第一次有人读懂旧档" |
| 俯视示例在 `newGame` 而不是 `Init` 里启动 watcher | 设计味道，但 `newGame` 失败要能回滚（它做到了）；现在由 `World.Close` 显式兜住，泄漏已经堵死。真要改是"把 watcher 变成模块"，留到需要多场景共存时 |

---

## 五、复跑（macOS，仓库根）

```bash
CGO_ENABLED=0 go vet ./...                # 干净
CGO_ENABLED=0 go test ./...               # 31 包，357 个测试函数
make race                                 # 同上，带竞态检测
CGO_ENABLED=0 go build -o dist/fox-headless ./cmd/fox-headless
CGO_ENABLED=0 go run ./internal/headlesscheck   # 48 条，含窗口字节级 parity
```

只看生命周期的那几条：

```bash
CGO_ENABLED=0 go test ./pkg/engine/ -run 'Close|Panic|Late|InitError' -v
CGO_ENABLED=0 go test ./pkg/audio/ -run 'Close|Prune|Finished' -v
CGO_ENABLED=0 go test ./examples/topdown/game/ -run 'Reset|Close' -v
CGO_ENABLED=0 go test ./pkg/pak/ -run 'Oversized' -v
```

## 六、证据（为什么说这些 bug 是真的）

- **A4 的 goroutine 计数**：把 `World.Close` 改回"只关 closeSrc"，`TestResetReleasesTheWatcher` 立刻失败，报
  `goroutines grew from 4 to 14 after 5 resets` —— 每次 reset 漏 2 个（watcher 循环 + fsnotify 事件协程）。修好后同一测试稳定通过。
- **A2 的退出码**：`checkCleanExit` 直接 `quit` 后读 `ProcessState.ExitCode()`，要求 0。改之前是 1。
- **A5/A6 的重复 Init**：`TestLateModuleInitsOnlyItself`、`TestInitErrorIsStickyAndClosesTheBrokenModule` 数的是 `Init` 被调用了几次。
- **A7 的 panic**：`TestPanicBecomesStickyErrorAndStillCloses`（Update）与 `TestDrawPanicIsRecoveredToo`（Draw），并要求 panic 后 `Close` 仍然跑。
- **A10**：`TestOpenRefusesAnOversizedEntry` 造一个 300 MiB 全零条目（压缩后极小），要求 Open 在**读完之前**就拒绝。
- **A1 的顺序**：`TestCloseRunsInReverseInitOrder` 断言日志正好是 `init:a,init:b,init:c,close:c,close:b,close:a`。
