# 素材管线（P4）

一句话：**一份清单说清所有素材，一个容器把它打包，一秒钟内改完就能在主循环里看到。**

```
assets/
├── manifest.json          唯一的清单：有哪些场景、每个场景要哪些文件
├── images/
│   ├── fox.png            单独用的大图（不参与图集）
│   └── actors/            要打成图集的小图（源文件，不进 pak 之外的运行时）
│       ├── crate.png  moss.png  bullet.png
├── atlas/
│   ├── actors.png         atlasgen 生成
│   └── actors.json        atlasgen 生成：帧表
└── fonts/
    └── fusion-pixel-12px-sc.ttf
```

四个工具/入口：

| 做什么 | 命令 |
| --- | --- |
| 打图集 | `make atlas`（`go run ./internal/atlasgen`） |
| 打容器 | `make pak`（`go run ./internal/pakgen`） |
| 跑源码目录（可热重载） | `make run` / `go run ./examples/topdown` |
| 跑打包产物 | `make run-prod` / `go run ./examples/topdown -pak dist/game.pak` |

三个环境变量与同名参数等价，参数优先——因为 MCP 抓帧只能传环境，不能传命令行：

| 变量 | 等价参数 | 作用 |
| --- | --- | --- |
| `FOX_ASSETS` | `-assets` | 素材目录（默认 `examples/topdown/assets`） |
| `FOX_PAK` | `-pak` | 改成读这个 `.pak`；设了它就走打包模式，热重载自动关闭 |
| `FOX_NO_HOT` | `-no-hot` | 关掉热重载（`1/true/yes/on` 都算开） |

---

## 一、清单（`manifest.json`）

```json
{
  "version": 1,
  "scenes": {
    "level": {
      "images":  ["images/fox.png"],
      "atlases": [{ "image": "atlas/actors.png", "data": "atlas/actors.json" }],
      "fonts":   [{ "path": "fonts/fusion-pixel-12px-sc.ttf", "size": 12 }],
      "audio":   ["audio/shot.wav", "audio/hit.wav", "audio/break.wav", "audio/bgm.ogg"],
      "data":    ["prefabs.json"]
    }
  }
}
```

- **只有一层**：没有 glob、没有继承、没有 import。文件里写什么就加载什么，读的人不用推理。
- **场景（scene）是加载单位**。加载一个场景只带来它列出的文件；卸载它，没人再用的文件才真的走。
  这样一个关卡切下一个关卡不会把内存越吃越多。
- **字体大小跟着素材走**：像素字体只有在一个设计尺寸下才锐利，写错就是糊的。
- **五类资源**：`images`（贴图）、`atlases`（图集 + 帧表）、`fonts`（字体 + 尺寸）、
  `audio`（P5 新增，原样交出字节，解码由 `pkg/audio` 负责）、`data`（P5 新增，JSON 之类的数据文件，
  示例用它装 `prefabs.json`）。后两类不做任何解释，`Audio(path)` / `Data(path)` 拿到的是 `[]byte`——
  素材层不该知道 WAV 的头部长什么样（archtest 也不允许它 import `pkg/audio`）。
- 校验很严（`ParseManifest`）：版本号、空场景、空列表、绝对路径、`../`、反斜杠、未知字段、
  字体没写尺寸——全部在加载时报错，而不是等到某一帧该出现的精灵没出现。
- 路径一律正斜杠、相对素材根目录。磁盘源会把根目录过一次 `EvalSymlinks`（macOS 的
  `/var → /private/var` 会让人白白丢掉所有文件）。

## 二、图集（`atlasgen`）

```bash
go run ./internal/atlasgen \
  -src examples/topdown/assets/images/actors \
  -out examples/topdown/assets/atlas/actors.png \
  -json examples/topdown/assets/atlas/actors.json -pad 2
```

- **货架打包（shelf packing）**：按高度从大到小排，往右填，满了换行。不是最优，但**确定性**——
  同样的输入必然产出同样的图，二进制不会每次构建都抖。省下的那点面积不值这个代价。
- 帧之间默认留 2px 内边距，防止缩放或 shader 把邻居的颜色吸到边缘（bleeding）。
- 输出的 JSON 就是 `assets.Atlas` 的结构，加载器直接读：`{image,width,height,frames:{name:{x,y,w,h}}}`。
  手改 JSON 挪一格像素是合法操作，不需要重跑工具。
- 加载器会校验每个帧矩形确实在图集内、宽高为正、至少一帧。

图集只解决"很多小图幸免于绘制调用"这一件事。真的省 draw call 还要同纹理连续绘制，
这条 P2 就交给 Ebiten 自己合批了（ADR-0002）。

## 三、容器（`.pak`）

```bash
go run ./internal/pakgen -src examples/topdown/assets -out dist/game.pak
# pakgen: 9 files, 7.0 MB -> dist/game.pak (1.7 MB, 24% of source)
```

格式刻意朴素——**就是一个 zip**，里面多两个文件：

```
manifest.json      从素材目录原样复制
checksums.json     {"version":1,"files":{"images/fox.png":"<sha256>", ...}}
images/fox.png ... 素材保持原路径
```

- **为什么是 zip**：任何系统都能用系统自带工具打开。一个构建出问题时，不该还需要引擎才能看里面。
- **为什么要校验和**：pak 是要发出去的东西，下载截断和"少一张图"在运行时看起来一样。
  读取时**全量校验**（素材很小），启动就失败好过第三关才失败。
- **压缩策略**：png/jpg/ogg/mp3 这类已经压过的用 store，其它用 deflate。7MB 字体压到 1.7MB 的整体大小。
- **多出来的文件也要报错**：清单说没有的文件出现在包里 = 内容不可信。

## 四、加载器（`pkg/assets`）

```go
src, _ := assets.NewDirSource("examples/topdown/assets")  // 或者 pak.Open("dist/game.pak")
loader, _ := assets.New(src, myBackend)                  // Backend 由游戏实现
loader.LoadScene("level")

tex, _ := loader.Image("images/fox.png")
atlas, _ := loader.Atlas("atlas/actors.json")
data, size, _ := loader.FontData("fonts/fusion-pixel-12px-sc.ttf")
```

三个设计点：

1. **`Source` 抹掉目录与 pak 的区别**。`ReadFile` / `Stat` / `List`，仅此而已。所以
   "同一份代码能跑打包产物"是结构保证，不是口号。
2. **`Backend` 把 GPU 挡在外面**。`pkg/assets` 只产出 `image.Image`，由游戏实现
   `Backend.NewTexture`。因此这一包的全部规则（清单校验、引用计数、变更检测）都有**不需要开窗**
   的单测；反过来，`pkg/assets` 也因此不能 import `pkg/text`（兄弟子系统不许互引，archtest 会抓）。
3. **引用计数按场景**。`LoadScene` 同一个场景第二次是空操作；`ReleaseScene` 把该场景的每个
   资产减一，减到 0 才真正从缓存里删。

## 五、热重载

| 事实 | 做法 |
| --- | --- |
| 怎么发现改动（默认） | `fsnotify` 监听目录：`(*Loader).Watch()` 递归注册，60ms 去抖，只重载已加载项。实测写入→重载 **61ms** |
| 怎么发现改动（退路） | `Poll()`：每 0.25s `Stat` 一遍已加载的文件，mtime 或大小变了就重载。`FOX_HOT=poll` / `-hot poll` 强制走这条 |
| 为什么还留轮询 | `.pak` 不可监听（`Watch()` 返回 `ErrNoWatch`），网络盘的事件也不可靠；HUD 资源行会写明当前是 `watch` 还是 `poll` |
| 监听器会重载什么 | 只重载 manifest 里**已加载**的文件；`.DS_Store`、编辑器临时文件一律忽略；`manifest.json` 变了就全量重扫 |
| 怎么换像素 | `Texture.SetPixels` → Ebiten `WritePixels`，**同一个 `*ebiten.Image`**，所以场上几百个精灵的指针全都还有效，不用重建任何实体 |
| 尺寸变了怎么办 | 拒绝并报错（`size changed ... resize needs a restart`）。改尺寸会同时废掉轴心、碰撞盒和排序线，偷偷裁切只会更难查 |
| 图集 JSON 变了 | 重载后游戏重新读帧表（`refreshFrames`），精灵的 `Src` 矩形跟着换 |
| 字体变了 | 字体没法原地换像素，所以由拥有者重建：HUD 每次绘制比对 `loader.Version(path)`，变了就重新 `text.LoadBytes` |
| 强制全量 | `F5` → `ReloadAll()`：重读清单 + 重载所有已加载资产。git checkout 之后 mtime 可能看起来没变，只有强制重载能信 |
| pak 模式 | 不重载，而且**根本不监听也不轮询**：容器不可变。启动日志会写明 `hot reload off (packed build)` |
| 音频变了 | 重载后按内容重新嗅探格式再解码（`pkg/audio` 的 `LoadClip`），所以把 `bgm.wav` 换成 `bgm.ogg` 也能直接生效 |

## 六、验收（本期实测）

| 验收项 | 结果 |
| --- | --- |
| 改一张 png 不重启就变 | 运行中把狐狸的橙色换成蓝色，日志 `assets: reloaded images/fox.png`；抓帧像素统计：蓝 113、橙 0 |
| 打包后能跑 | `dist/game.pak`（1.7MB，源 7.0MB）；`FOX_PAK` 抓帧成功，world 段与目录模式逐字段相同 |
| 打包不改变素材 | `internal/pakgen` 的 `TestPackedAssetsMatchTheSource`：清单里每个文件，pak 字节 == 磁盘字节，PNG 再比解码后的像素缓冲区 |
| 关掉热重载就真的不重载 | `FOX_NO_HOT=1` 跑一遍、中途照样覆盖 png：`reloaded` 日志 0 条，抓帧蓝 0 / 橙 113 |
| 图集数据也能热重载 | 运行中把 `actors.json` 里 crate 帧宽改成 6：日志 `assets: reloaded atlas/actors.json`，HUD 重载 1，画面里箱子变窄 |
| 图集可用 | 3 帧打进 36×12，帧不重叠、都在图内、可重复构建（测试钉住） |
| 清单错误早发现 | 12 种坏清单、5 种坏图集、越界路径、校验和不符、缺 checksums.json —— 全部在加载时报错 |

两张反向证据的抓帧：

`FOX_NO_HOT=1`，中途照样把狐狸换成蓝色——狐狸还是橙的，HUD 停在「重载 0」：

![关掉热重载后改图无效](img/phase4-nohot.png)

运行中把 `actors.json` 里 crate 帧宽从 12 改成 6——箱子只剩左半边，HUD 显示「重载 1 actors.json」：

![图集数据热重载](img/phase4-atlas-reload.png)

## 七、为什么不能靠"两张截图相同"来证明打包无损

一开始的验证是"目录模式抓一张、pak 模式抓一张，比像素"。这次重跑推翻了它：两次独立运行
分别在 1.2011s 和 1.1953s 完成第 70 帧，相机平滑用的是真实时间，差 6 毫秒就让整屏错开
0.13 像素——**12394 个像素不同，但素材一个字节都没变**。

所以证据分三层，各证各的事：

1. **世界状态**（`scene.json` 的 world）——两次运行逐字段相同，证明物理是确定性的固定步长。
2. **素材字节**——pak 的 SHA-256 列表，加上 `TestPackedAssetsMatchTheSource` 的逐文件比对。
3. **素材像素**——同一个测试把两边 PNG 解码后比 RGBA 缓冲区，这才是渲染器真正消费的东西。

想让两张整帧截图逐像素相同，得先把相机的时间源钉死（固定 `dt` 而不是墙钟）——那是测试
基础设施，不是素材管线的事，本期不做。

## 八、本期没做的事（有意的）

- **没有依赖图 / 没有异步加载**。素材是几 MB 的像素图，同步读 + 转一圈就够；等真出现
  几百 MB 的场景再谈后台加载。
- **没有压缩纹理、没有纹理数组**。Ebiten 的合批已经按同纹理处理，包一层只会增加一层 bug。
- **pak 不做增量、不做签名**。校验和防的是损坏，不是恶意；真要防篡改得签名，那时再说。
- **图集不裁剪透明边**。裁剪能省面积，但会让帧矩形与美术画布脱钩，改画时位置全变。

## 九、外部素材（CC0）与回退

《余烬擂台》的角色不是画出来的，是**下载的**：OpenGameArt 上的
[Dungeon Crawl Stone Soup 32×32 tiles](https://opengameart.org/content/dungeon-crawl-32x32-tiles)，
2.7 MB、3154 个文件，包里 `LICENSE.txt` 写的是 CC0（No Copyright）——可以商用、可以改、
不必署名，但署名是好习惯，`examples/ember/assets/dcss/LICENSE-CC0.txt` 保留了来源。

```
examples/ember/assets/dcss/
├── fox.png      jackal       玩家（狐狸）
├── bug.png      giant_firefly 萤虫
├── hound.png    hound        灰烬犬
├── guard.png    orc_knight   守卫
├── boss.png     necromancer  骨灯（Boss）
└── LICENSE-CC0.txt
```

**为什么不是"直接换贴图"，而是"下载 + 调色"**：DCSS 的 `jackal` 是土黄狗，直接用会把
"狐狸"演成"狗"。`assets.go` 里 `loadTinted` 做 HSL 改写：暗部和描边不动（否则轮廓会糊），
`l>0.60 && s<0.50` 的高光拉向奶油白，暖色系 hue 拉到 22°、饱和度 ×2.05+0.16、亮度 ×1.10
——一键"橙化"成狐狸。Boss 反向：hue 压到 272°、s≤0.55、l×0.92，紫化枯骨。

**回退是硬要求**：`loadPack()` 用 `sync.Once`，按 `examples/ember/assets/dcss` →
`assets/dcss` 两个根找文件，**五张全成功才采用**，任何一张缺失就整包回退到 `art.go` 的
程序化贴图。理由有三条，每条都真的会咬人：`go run ./examples/ember` 的 CWD 是仓库根、
装好的二进制 CWD 是 `dist/`；CI 里可能有人只 checkout 了子集；无头抓帧的基线不该因为
"这台机器没下素材"而全红。

素材进仓库的口径：32×32 的原图直接放（不放大），放大交给渲染时的 `Scale`；不参与图集
打包（`atlasgen` 只吃 `assets/actors/`），因为它们是各自不同的单帧角色，合图集只多一层
坐标换算。
