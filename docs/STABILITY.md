# 包的稳定级别（Stability）

一个问题：**我现在敢不敢把这段代码当成不许改的契约？**

引擎有 43 个 `pkg`，它们不是一个整体。`pkg/core` 的 `Vec2` 改了会让 30 个包重编译，
而 `pkg/gfx3d` 明天可能整个重写。把两者写在同一份"API 文档"里，等于对使用者撒谎。
所以每个包必须有一个级别，`internal/stabilitycheck` 在 `make check` 里保证
**没有包是未分类的**（新增一个包而不写级别，构建就红）。

| 级别 | 意思 | 改它的代价 |
| --- | --- | --- |
| **Stable** | 契约。函数名、语义、序列化格式都不许破坏性修改；真要改，`CHANGELOG` 的 `Breaking` 段点名 | 使用者的代码会红，所以要先deprecate一个版本 |
| **Beta** | 能用、有验收、有 demo 在用；但 API 可能改名、参数可能调整 | 使用者的代码可能要跟一次改动，改动记在 `CHANGELOG` 的 `Changed` |
| **Experimental** | 能跑，但不是任何人的依赖；随时可能删掉或重写 | 没有承诺，不看 `CHANGELOG` 也不会被通知 |

## 包清单

| 包 | 级别 | 它是什么 | 什么时候会改 |
| --- | --- | --- | --- |
| `pkg/core` | Stable | 数学（`Vec2`/`Rect`）、事件总线、时钟 | 只加不改；`Vec2` 的字段名是契约 |
| `pkg/engine` | Stable | 三阶段循环（Update/FixedUpdate/Render）、模块接口、`Ctx` | `Module` 接口只能加方法，不能改签名 |
| `pkg/render` | Stable | 绘制队列、正交相机、排序、裁剪、`SpriteInfo` | 快照字段被 MCP 读，改名即破坏 |
| `pkg/ui` | Stable | Scene/Node 树、11 种控件、主题 token、焦点与输入 | 控件名（`dlg.*` 等）被 headless 与工具读 |
| `pkg/input` | Stable | 动作映射、键盘/手柄、`DeadZone`、重映射 | `Action` 名进存档与协议 |
| `pkg/audio` | Stable | 六条总线、优先级与 voice 上限、ducking、流式音乐、电平表 | 总线名是配置键 |
| `pkg/assets` | Stable | 目录/`.pak` 两种源、热重载、`manifest.json` | manifest 的键是内容契约 |
| `pkg/pak` | Stable | 容器格式与校验和 | 格式变了就读不了旧包 |
| `pkg/save` | Stable | 存档槽、原子写、版本迁移 | 旧存档要能开 |
| `pkg/settings` | Stable | 设置模型与持久化 | 键名是用户的文件 |
| `pkg/i18n` | Stable | 语言表、缺键即构建失败 | 键名进代码与基线 |
| `pkg/text` | Stable | 换行、富文本 span、缺字回退、字体子集 | 影响的画面在基线上 |
| `pkg/ecs` | Stable | 实体/组件/系统 | 组件名被 inspect 读 |
| `pkg/scene` | Beta | 场景文档的读写与激活 | 文档结构还会随需求长 |
| `pkg/physics` | Stable | 空间划分、接触事件 | 事件名被玩法读 |
| `pkg/physics/box2d` | Beta | `box2d` 刚体适配层 | 第三方库版本决定细节 |
| `pkg/camera` | Stable | 跟随、边界、震动 | 参数语义已定 |
| `pkg/attr` | Stable | 属性/修正值（伤害计算的家） | 公式语义是玩法契约 |
| `pkg/particles` | Stable | 粒子发射与模拟 | 序列化格式已定 |
| `pkg/feedback` | Stable | 打击感（顿帧、闪白、震屏） | 同上 |
| `pkg/prefab` | Beta | 代码模板 + JSON 覆盖 | 覆盖语法可能变 |
| `pkg/tilemap` | Beta | Tiled `.tmx` 读取（正交，无等距） | 等距要重写 |
| `pkg/debug` | Beta | F3 面板：计时、`[mem]`、注册的段 | 段标题是给人看的，可改 |
| `pkg/debugdraw` | Beta | 调试线框/文字 | 只给开发者 |
| `pkg/crash` | Stable | 崩溃包（report/stack/scene/frame） | 包结构被 `fox_crash` 读 |
| `pkg/inspect` | Beta | 活对象 `get/set/call/undo` | 路径语法可能变 |
| `pkg/headless` | Stable | 行协议、`Reply`、客户端 | 工具都靠它 |
| `pkg/playtest` | Beta | 自动试玩与报告 | 报告字段可能加 |
| `pkg/demohost` | Beta | 游戏宿主胶水：`Host`/`UIHost`（实现 `headless.World`）、抓帧、暂停/设置/存档页 | 钩子会随新游戏需要加；已实现的方法签名不动 |
| `pkg/demohost/schematest` | Beta | 场景快照 schema 的共用断言 | 跟着 schema 形状走 |
| `pkg/steam` | Beta | Steamworks 薄封装：成就目录、`-tags steam` 的 purego 动态加载、noop 离线后端 | 新的 Steam 回调按需加；没加载库时永远走 noop |
| `pkg/edit` | Beta | 内容文档的按路径编辑（8 个动词） | 动词集可能加 |
| `pkg/script` | Stable | 关卡脚本（条件 + 动作） | 动作名进内容 |
| `pkg/trigger` | Stable | 矩形触发区 | 语义简单且已定 |
| `pkg/dialogue` | Stable | 对话图、条件选项、看过标记 | 存档里存了它 |
| `pkg/parallax` | Stable | 视差层 | 参数语义已定 |
| `pkg/anim` | Beta | 动画状态机、2D 混合树、FSM 热重载 | 有嵌套子状态机需求时会扩 |
| `pkg/shader` | Beta | Kage 着色器封装、离屏目标、多 pass 链 | 依赖 Ebiten 的 Kage 语法 |
| `pkg/light` | Beta | 2D 光照：光源、半分辨率光图、合成 | 阴影投射未做，做时会改 API |
| `pkg/lua` | Beta | Lua 模块：环境隔离、白名单、指令预算 | 加宿主能力要改 `api.go` |
| `pkg/gfx3d` | Beta | CPU 光栅 + z-buffer、glTF/OBJ、法线、阴影、后处理 | 1080p 要换 GPU 路线就会重写 |
| `pkg/lockstep` | Beta | 命令型 lockstep、预测、回滚、校验和 | 传输层与命令格式已定，重连会扩 |
| `pkg/netgame` | Experimental | 60 Hz 逻辑时钟、参考世界、房间码、星形中继 | **没有** NAT 穿透、匹配、加密；只 `cmd/fox-arena` 在用 |
| `pkg/buildinfo` | Stable | 版本/提交/日期（ldflags 注入） | 三个变量名被 Makefile 引用 |
| `pkg/appdir` | Stable | `~/Library` 落点、`Resources()`、日志轮转 | 路径是用户的机器 |
| `pkg/meminfo` | Stable | 内存读数与增长斜率 | F3 与 `make soak` 都读它 |
| `pkg/replay` | Beta | 种子 + 每帧按键掩码 + 定期校验和的回放文件（`FOXREP1`，zlib+RLE） | 格式一写进磁盘就不能改（命令位顺序 = 文件格式）；"什么算状态"由游戏自己的 `Checksum()` 决定，包不管 |

## 怎么维持这张表

```bash
export CGO_ENABLED=0
go run ./internal/stabilitycheck     # 每个 pkg/* 都在表里，且表里没有不存在的包
```

它检查的是**完整性**，不是判断力：一个包该是 Beta 还是 Stable 只有写代码的人知道。
它拦住的是那种更常见的错——加了一个包，谁都没想起来给它定级别，于是半年后
有人在生产里依赖一个"本来只是试试"的东西。

## 这张表不说什么

- **不说"Stable 就是好用"**：`pkg/tilemap` 是 Beta 不是因为差，而是因为没有等距；
  `pkg/netgame` 是 Experimental 不是因为它不工作（它有验收、能对打），而是因为它的边界
  （NAT、匹配、加密）还没人来碰，任何一次扩展都会改 API。
- **不说"Experimental 会被删"**：它只是没有承诺。`pkg/netgame` 现在完整可用。
- **不包括 `internal/`**：那些是工具（`appbundle`、`soak`、`doccheck`…），
  没有外部使用者，改了没人会红。它们的契约是 Makefile 与 CI。
- **不包括 `examples/`**：示例是验收手段，随验收变。
