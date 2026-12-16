# 玩法层：预制体、属性、粒子、打击感、音频

第五期（`v0.7.0-gameplay`）加的不是"一个射击游戏"，而是五个**纯逻辑包**：它们不 import Ebiten、
不需要窗口、单测就能跑完。示例 `examples/topdown` 是这五个包的第一个使用者，不是它们的宿主。

| 包 | 一句话 | 测试 |
| --- | --- | --- |
| `pkg/prefab` | 实体模板 = 代码构造器 + JSON 覆盖数值 | 10 |
| `pkg/attr` | 具名属性 + 变化订阅（血量归零走事件） | 9 |
| `pkg/particles` | 确定性粒子池（超限丢最旧，帧率无关） | 11 |
| `pkg/feedback` | 顿帧 / 受击闪白 / 伤害飘字 | 9 |
| `pkg/audio` | WAV 解码 + 混音 / 淡变 / 静音 | 18 |

设计原则只有一条：**引擎提供零件和顺序，游戏决定数值和组合**。所以 `Hitstop` 不知道什么是"被打中"，
`attr` 不知道什么是"死"，`audio` 不知道什么叫"BGM 换场景"——它们只知道自己的抽象。

## 一、一次命中经过哪里

```
[physics]  FixedUpdate
   └─ 接触对 (Bullet, Solid) Enter
        └─ game.hit(bullet, crate)
             ├─ game.damage(crate, prefab.bullet.damage)
             │    ├─ Vitals.Set.Add("hp", -1)          ← pkg/attr
             │    │    ├─ 值真的变了 → 复制订阅表 → 逐个回调
             │    │    └─ 订阅者看到 hp<=0 → core.Publish(Died{Kind:"crate"})
             │    ├─ fx.Burst(7 个火花)                 ← pkg/particles
             │    ├─ nums.Add("-1")                     ← pkg/feedback
             │    ├─ Flash.Trigger(0.09s)               ← pkg/feedback
             │    ├─ hitstop.Trigger(0.05s)             ← pkg/feedback
             │    ├─ cam.Shake(2.0, 0.10s)              ← pkg/camera
             │    └─ au.Play("hit")                     ← pkg/audio
             └─ despawn(bullet)                         ← pkg/ecs（延迟销毁）

[engine] Flush（一帧一次，所有 Update 之后）
   └─ 投递 Died
        └─ game.onDied
             ├─ fx.Burst(22 个碎片) / au.Play("break")
             ├─ hitstop.Trigger(0.09s) / cam.Shake(4.0, 0.22s)
             ├─ despawn(crate)
             └─ core.Publish(HitCrate)  → 下一帧 Flush 里计数 +1

[render] Draw
   ├─ 世界精灵（含闪白方块、火花、飘字）→ pkg/render 统一排序 + 剔除
   └─ HUD（祖先在 HUD 层，飘字按相机投影画在屏幕空间）
```

关键点：**死亡不是一个 `if hp <= 0 { destroy }` 散落在各处**，而是"属性变了 → 事件 → 一个监听者处理"。
同一个 `onDied` 以后可以接 Boss、门、可破坏地形，`hit()` 一行不改。

## 二、`pkg/prefab`：代码构造器 + JSON 覆盖

```go
base := prefab.New("crate").Num("hp", 2).Tag("sprite", "crate").Build()

reg := prefab.NewRegistry()
reg.Define(base)
reg.Override([]byte(`{"crate":{"numbers":{"hp":4}}}`)) // JSON 只写"覆盖哪几个数"

d, _ := reg.Get("crate")
d.Num("hp")   // 4
d.Tag("sprite") // "crate"
```

三条规则，都是防手误的：

1. **JSON 只能改已经声明的键。** 写了 `{"crate":{"numbers":{"hpp":4}}}` 直接报错，不是静默忽略——
   数值调错最难查，宁可启动就崩。
2. **全量校验后一次性写入。** 三个模板里第二个写错，前一个也不会被改：不会出现半套新数值在跑。
3. `Get` 返回副本。调用方改副本不会污染注册表，热重载才能"在干净的地基上重建"。

热重载语义：`prefabs.json` 变了 → `rebuildPrefabs()` 从代码模板重新构建。**已生成的实体不受影响**，
它们出生时就把数值取走了。这是有意的：不该让运行中的箱子血量跳变。

## 三、`pkg/attr`：属性集 + 变化事件

```go
set := attr.New(map[attr.Name]float64{"hp": 2})
cancel := set.Subscribe(func(ch attr.Change) { /* ch{Name,Old,New} */ })
set.Add("hp", -1) // 触发一次
set.Set("hp", 1)  // 同名同值：不触发
cancel()          // 幂等，可在回调里调用
```

语义细节（都有测试盯着）：

- **缺失属性读 0**，不 panic：`set.Get("mana") == 0`。属性是稀疏的，凭空读不该是错误。
- **同值写入不触发**。否则每帧 `Set("hp", hp)` 会把订阅者刷爆。
- emit 前复制订阅表，所以回调里订阅/取消订阅是安全的，也不会漏掉本轮其它监听者。
- `Names()` 排序返回，`Snapshot()` 给一份 map 副本——测试和存档要确定性。

## 四、`pkg/particles`：确定性粒子池

```go
sys := particles.New(seed)      // 同 seed 同序列，抓帧截图可复现
sys.SetCap(2048)                // 满了丢最旧的，不会因为一场爆炸掉帧
sys.SetWorld(core.R(0,0,900,400)) // 可选的墙：粒子撞边反弹（0.4 衰减）
sys.Burst(particles.Emitter{
	Count: 22, Pos: p,
	Speed: [2]float64{40, 170}, Angle: [2]float64{-math.Pi, math.Pi},
	Life:  [2]float64{0.2, 0.55}, Size: [2]float64{1, 3},
	Colors: []color.RGBA{...},
})
sys.Update(dt)                  // drag 用 Exp(-k*dt)：30fps 和 144fps 轨迹一致
```

`[2]float64` 一律是**闭区间**：`min == max` 就是精确值，写死一个数时不会因为"随机在 a..a"而抖动。
`Particle.Alpha()` 给的是线性淡出，渲染侧直接塞进 `ColorScale` 的 alpha。

## 五、`pkg/feedback`：打击感的三个零件

| 零件 | 做什么 | 示例取值 | 为什么不更长 |
| --- | --- | --- | --- |
| `Hitstop` | 把 `Clock.TimeScale` 压到 0 若干秒 | 命中 0.05s / 击碎 0.09s | 超过 ~0.12s 就像卡顿而不是力量 |
| `Flash` | 受击者叠一层白，1→0 线性 | 0.09s | 像素游戏里闪白比染色更像"打到" |
| `Numbers` | 世界坐标飘字，上浮 + 淡出 | 0.7s 生命 / 26px/s / 上限 24 条 | 连击时上限丢最旧，不让文字糊满屏 |

`Hitstop.Trigger(d)` 取**较长余量**而不是累加：连续命中不会把冻结叠成 0.5 秒。
`Update(realDt)` 返回 0 或 1，示例把它直接写进 `Clock.TimeScale`；下一帧 `Clock.Tick` 才生效，
晚 16ms，没人看得出来，但比在帧中间伸手改时钟简单得多。

## 六、`pkg/audio`：解码、混音、淡变

```go
sys := audio.New(backend)     // backend 可以是 nil = 静音但满功能
sys.LoadWAV("hit", data)      // 只接受 16-bit PCM、1–2 声道、8k–192kHz
sys.SetSfxVolume(0.7); sys.SetMusicVolume(0.45)
sys.Play("hit")               // 一次性音效
sys.PlayMusic("bgm", 2.5)     // 2.5 秒淡入；换曲自动交叉淡变
sys.StopMusic(1.0)
sys.Update(dt)                // 淡变在这里推进
```

- **`nil` backend 合法**：没有声卡、CI、抓帧都能跑，`Play` 返回 `ErrNoBackend`，游戏侧静默。
- **淡变速率按距离算**（`rateFor(from,to,seconds)`）。早期的实现用"每秒固定增量"，结果从 0 淡到
  0.5 会在半个时长里就走完——两个测试当场抓到，这是本期最值得记的一次 bug。
- WAV 解码器容忍 `LIST` 等外来 chunk、奇数长度补齐；截断的半帧直接丢弃；空 `data` 报错。
  ogg/mp3 留到接 `oto` 的解码器再说（示例后端 `examples/topdown/audio_ebiten.go` 用
  `ebiten/v2/audio` + `oto/v3`，**`CGO_ENABLED=0` 可编译**，darwin 上纯 Go 出声）。

## 七、示例怎么接的（`examples/topdown`）

- `game.Init` 里 `setupPrefabs()` → `setupAudio()` → 订阅 `Died`。素材全部走 `pkg/assets`：
  `audio/{shot,hit,break,bgm}.wav` 与 `data/prefabs.json` 都在 `manifest.json` 的 `level` 场景里。
- `updateFeel` 用 **`Clock.RawDeltaTime`**（真实时间）推进粒子、飘字、闪白、音频与顿帧：
  世界被冻住的时候，火花必须还在动，否则顿帧看起来像掉帧。
- 伤害飘字由 HUD 画（HUD 是唯一持有字体的人），坐标先经 `cam.WorldToScreen`，所以飘字跟着镜头、
  也跟着震屏抖。
- `M` 静音，`FOX_NO_AUDIO=1` 静音启动（无后端），`FOX_HUD=0` 关掉 HUD 面板只留飘字——
  抓帧给视觉模型看时，面板正好挡在画面正中。

## 八、验证（可复现）

```bash
make shot-fx        # 抓一帧"正在挨打"：火花 + 飘字 + 顿帧，HUD 面板关掉
make shot           # 常规抓帧（70 帧，HUD 开）
```

`shot-fx` 用的是 `FOX_CAPTURE_ON=impact`：不是"第 118 帧"，而是"**出现顿帧且有火花有飘字的第一帧**"。
理由很实在——抓帧跑在墙钟上，顿帧一触发世界就慢下来，同一台机器上"第 118 帧"都不是同一时刻
（实测同一条命令两次分别命中 66 与 73 帧）。

本期实测数字：

| 事实 | 证据 |
| --- | --- |
| 打中敌人有顿帧 | `scene.json` → `world.hitstopMs` ≈ 33（命中）/ 90（击碎） |
| 有飘字 | `world.numbers` ≥ 2；截图里箱子旁边的 `-1` |
| 血量归零走事件 | 3 次击碎共 13 点伤害、`world.destroyed == 3`，且日志显示 `hp 2.0 → 1.0 → 0.0` 才消失 |
| 受击闪白 | `docs/img/phase5-zoom.png`：被击中的箱子整块变白 |
| BGM 淡入 | `world.audio` 从 `music bgm 18%` 涨到 `45%`，用时 2.5s |
| 热重载 prefab | 运行中把 `crate.hp` 改成 4，日志出现第二次 `prefab: 3 templates from code + prefabs.json` |

## 九、已知限制

- 音频只解 WAV/16-bit；没有音轨分组（只有 sfx / music 两条）、没有 3D 衰减、没有流式长音。
- 粒子上限 2048，超了丢最旧的；不做 GPU 粒子，一颗火花就是一个 1×1 白图缩放。
- 顿帧走"下一帧生效"，且一次只压一个全局时间倍率：子弹时间以后要改成按对象。
- `prefab` 的热重载不影响已生成实体（有意）；"重新生成全场"要靠重开场景。
- `ebitenui` 还没引（P5 按计划不含 UI）；box2d（`oliverbestmann/box2d-go`，已获批）尚未接进
  `pkg/physics`，当前仍是自写实现。
