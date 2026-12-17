# Splinter · 碎光

一条玻璃长廊，一颗钢球，别停下。 第一人称自动前进，鼠标/方向键瞄准，左键/空格
发射钢球，打碎挡路的玻璃和水晶，一路飞向关卡尽头。

玩法和 Mediocre 的 Smash Hit（《粉碎撞击》）对齐（自动前进、一发一颗钢球、抛物线重力、墙面反弹、
钢球穿过碎掉的玻璃继续飞、撞上没打碎的玻璃扣 10 颗、水晶连击变多球、缓时/无限球/爆裂/护盾
四种道具）；美术全部是新的五章大理石主题（公开 CC0 大理石贴图 + 程序化绘制），
不包含任何原作的素材。

当前是 Steam 四期计划的**第 2 期「产品化」**：在第 1 期（四十关战役、三种额外模式、每章一个招牌机关、
教学、奖牌与解锁、每章一首循环曲）之上，补齐了完整的界面流（标题/选关/暂停/设置/制作名单/结算/失败）、
10 种语言本地化、键鼠与手柄导航及全键位重绑、`settings.json` 持久化设置、三文件版本化存档与 `.bak` 恢复、
成就 / 统计 / 离线排行榜队列、Steamworks 薄封装（`-tags steam`，没有库时自动降级），以及三平台打包脚本与 SteamPipe 模板。

## 运行

在仓库根目录：

    go run ./examples/smash                                  # 标题页 → 选模式
    go run ./examples/smash -mode campaign -level 12         # 直接进第 12 关（1..40）
    go run ./examples/smash -mode endless                    # 无尽模式
    go run ./examples/smash -mode daily                      # 今天的每日挑战
    go run ./examples/smash -mode zen                        # 禅模式（不会失败）
    go run ./examples/smash -mode select                     # 直接看选关页
    go run ./examples/smash -mode settings                   # 直接看设置页（-tab 0..5 指定分页）
    go run ./examples/smash -mode credits                    # 直接看制作名单页
    go run ./examples/smash -mode campaign -level 1 -pause   # 开局直接打开暂停菜单
    go run ./examples/smash -lang ja                         # 临时切换界面语言（截图 / QA 用）
    go run ./examples/smash -auto                            # 看机器人打
    go run ./examples/smash -seed 7                          # 同一个种子 = 同一条长廊
    go run ./examples/smash -noaudio                         # 静音
    go run ./examples/smash -notutorial                      # 跳过 1-1 的教学提示
    FOX_NO_AUDIO=1 go run ./examples/smash -auto -mode campaign -level 1 \
        -capture dist/smash -capture-frame 600               # 无头截图到 dist/smash/
    FOX_NO_AUDIO=1 go run ./examples/smash -nosave -lang zh \
        -capture dist/smash/title -capture-frame 70 -capture-scale 4   # 1920×1080 商店截图
    make splinter-screens                                   # 一次刷新所有菜单页 + 10 语言标题截图
    go run ./examples/smash -demo                            # Demo 裁剪：第 1 章 8 关 + 无尽 2 区 + 每日 + 3 成就
    FOX_HIDDEN=1 FOX_NO_AUDIO=1 go run ./examples/smash -lang en -movie /tmp/t 30   # 录 30 秒预告片原始帧（-movie / -movie-sec 30|60）
    go run ./examples/smash -nohud -auto -mode campaign -level 2 -capture /tmp/art -capture-frame 1050  # 无 HUD 干净帧（商店主视觉用）

## 操作

| 场景 | 键鼠 | 手柄 |
| --- | --- | --- |
| 瞄准 | 鼠标移动 / WASD / 方向键 | 左摇杆瞄准 + 右摇杆微调 |
| 发射 | 鼠标左键 / 空格 | A / RT |
| 暂停 | Esc / P | Start |
| 菜单导航 | ↑↓←→ / Tab 列切换（标题两列）/ Enter 确认 / 鼠标悬停+点击 | 十字键或左摇杆 · A 确认 · B 返回 |
| 设置页 | Q/E 切分页 · ↑↓ 选行 · ←→ 调值 · Enter 开关或开始重绑 · Esc 返回 | LB/RB 切分页 · A 调值/重绑 · B 返回 |
| 选关页 | 方向键移动 · Enter / 点击开始 · Esc 返回标题 | A 开始 · B 返回 |
| 结算页 | Enter 下一关 · R 重玩 · Esc 返回选关 | A 下一关 · X 重玩 · B 返回 |
| 失败页 | Enter 重试（无尽为检查点）· R 从头 · Esc 返回 | A 重试 · X 从头 · B 返回 |
| 暂停菜单 | 继续 / 重开本关（开放模式从头上路）/ 设置 / 退出关卡 | 同左，A 确认、B 继续 |
| 制作名单 | ↑↓ 滚动 · Esc/Enter 返回 | 上下滚动 · B 返回 |

- 默认绑定（可在 设置 → 操作 里重绑，一个动作一个键位 + 最多两个手柄键）：左/右/上/下 = A/D/方向键↔、
  W/S/方向键↕，发射 = Space，确认 = Enter，返回/暂停 = Esc，重玩 = R，继续 = C，暂停 = P；
  手柄 = 十字键、A+RT 发射、A 确认、B 返回、X 重玩、Y 继续、Start 暂停。
- 窗口失去焦点会自动暂停（只在真实窗口模式生效，截图/无头模式除外）。
- 手柄支持热插拔：每帧枚举已连接手柄，死区可调（5–50%）。

## 规则

- **钢球**：战役与每日起手 25 颗，上限 99 颗。每发耗 1 颗（不管这一发散射出几颗）。
- **重力**：钢球沿准星射线出膛（36 m/s），一路下坠；打到墙面、地面、天花板会反弹并掉速。
- **玻璃**：钢球穿过玻璃继续飞，打碎一块算一块；**撞上没打碎的玻璃扣 10 颗**并打断连击。
- **水晶**：小水晶 +1 颗、大水晶 +3 颗。每 10 连击让下一发的钢球数 +1（最多 5 颗扇形），
  漏掉一颗水晶或被玻璃撞到，连击清零。
- **道具**（默认每 8 行一个，各关可调）：
  - **缓时**：整个走廊和钢球一起变慢（6 秒）。
  - **无限球**：持续期间不耗球（6 秒）。
  - **爆裂**：碎一块波及 2.3 m 内其它玻璃（6 秒）。
  - **护盾**：挡下一次撞玻璃（不扣球、不断连击），8 秒内有效。
- **结束**：球数归零（打光最后一颗或扣到 0）就结束。分数 = 飞过的米数。

## 战役：五章 × 八关

| 章节 | 名称 | 主打机关 | 氛围 |
| --- | --- | --- | --- |
| 第 1 章 | 象牙前厅 | 立柱阵（pillar） | 白色大理石、暖金灯带，竖向光柱 |
| 第 2 章 | 金沙长廊 | 摆锤（pendulum）+ 滑移玻璃（mover） | 橙金地面、来回横扫的玻璃 |
| 第 3 章 | 青玉温室 | 旋转十字（cross）+ 百叶栅（lattice） | 翠绿灯带、十字旋转切割通道 |
| 第 4 章 | 暮光紫晶 | 晶核塔（core） | 深色大理石、三击晶核 + 碎核震裂周边晶块 |
| 第 5 章 | 熔金回廊 | 节律门（gate） | 鎏金墙面、按固定时钟开合的大门，全机关混合 |

- 每章 8 关，第 4/8 关有收尾布景（setpiece），第 8 关是章节终章。
- 每关三档奖牌按「击碎玻璃占本关总数的比例」结算：铜 / 银 / 金（阈值写在各关 JSON 里）。
- 奖牌给奖牌积分，按积分顺序解锁 10 件外观（球体、准星、拖尾、光晕四类皮肤）。
- 第 1 关第一次进入时会显示教学提示条（三条）；之后不再出现，`-notutorial` 可跳过。
- 通关当前关自动解锁下一关；选关页可回看 40 关的奖牌与最佳距离。

## 三种额外模式

- **无尽模式（endless）**：无限长廊，每 280 m 换一个区域，记录最佳距离与检查点；失败后可从检查点继续。
- **每日挑战（daily）**：按日期键（YYYYMMDD）确定种子、章节主题和一条规则变体（4 种：紧手 15 球、
  疾行 ×1.15、无缓时、贫球 12 球），当天所有人的长廊一样；记录当日最佳距离。
- **禅模式（zen）**：不会失败，球数无限、撞玻璃不扣球、连击不会断；长廊按区轮换五章主题，机关照常出现，适合放松。

## 存档

三个文件都在用户配置目录的 `splinter/` 下（macOS `~/Library/Application Support/splinter/`、
Windows `%APPDATA%\splinter\`、Linux `~/.config/splinter/`），全部走 `pkg/save.Codec`
（版本号 + 迁移链 + 原子写）并额外加一层 **`.bak` 备份**：每次写入前把上一个完好的主文件拷成 `.bak`，
读取失败（写一半断电、手改坏 JSON）自动回退 `.bak` 并修好主文件；遇到更新版本写的文件（`ErrNewer`）拒绝覆盖。

| 文件 | 内容 | 版本 |
| --- | --- | --- |
| `progress.json` | 解锁关卡、40 关奖牌与最佳距离、无尽/每日最佳、累计统计、24 个成就（`Achievements`）、离线排行榜队列（`PendingScores`，最多 24 条）；旧版的 `music_vol/sfx_vol/shake_off` 字段保留作迁移源 | v1（无版本号的旧文件按 v0 自动迁移） |
| `record.json` | 无尽最高距离与检查点、游玩统计 | v2 |
| `settings.json` | 全部游戏设置：显示模式/分辨率/渲染缩放/垂直同步/帧率上限/主音量/音乐/音效/静音/灵敏度/Y 轴反转/手柄死区/键鼠与手柄绑定/震屏/闪光/辅助瞄准/自动连发/慢速/语言/单位 | v1 |

- 首次运行没有 `settings.json` 时会从旧 `progress.json` 里的音乐/音效/震动三项导入一次。
- **重置进度**在 设置 → 其他 里（需要按两次确认：第一次亮起提示，第二次才真的清空）。

## 第 2 期：产品化

### 界面流

- **标题页**：两列 7 项——左列「战役 / 无尽模式 / 每日挑战 / 禅模式」，右列「设置 / 制作名单 / 退出」；
  下方一行显示当前选中项的说明（进度、每日规则、音量摘要等），鼠标悬停高亮、点击直接进入。
- **选关页**：5 章 × 8 格网格，显示奖牌点、锁定态与最佳距离；底部卡片显示选中关的拉丁名、长度与铜/银/金阈值。
- **暂停菜单**：继续 / 重开本关（开放模式为重新上路）/ 设置（返回后回到暂停菜单）/ 退出关卡。
- **结算页**：奖牌圆章、击碎比例与奖牌条、水晶/连击/剩余球/最佳距离、新解锁外观提示、下一关入口。
- **失败页**：战役（重玩/返回选关 + 提示）、无尽（检查点继续消耗水晶）、每日（重试/回标题）三种版式。
- **设置页**：6 个分页——画面 / 声音 / 操作 / 辅助 / 语言 / 其他；7 行滚动窗口，滑杆实时生效并立即写盘。
- **制作名单页**：列出引擎、字体（Fusion Pixel，SIL OFL 1.1）、大理石贴图（ambientCG，CC0）等许可与致谢，可滚动。

### 设置（`settings.json`）

| 分组 | 选项 |
| --- | --- |
| 画面 | 显示模式（窗口 / 无边框全屏 / 全屏）、窗口尺寸（960×540 … 2560×1440，5 档）、渲染缩放（50/75/100%）、垂直同步、帧率上限（60 / 120 / 无限制） |
| 声音 | 主音量 / 音乐 / 音效（0–100，步进 5）、静音（在主音量行按确认） |
| 操作 | 瞄准灵敏度（10–100）、Y 轴反转、手柄死区（5–50%）、10 个动作的键盘与手柄绑定（选中按 Enter 后按新键，Esc 取消） |
| 辅助 | 镜头晃动 0–100%、闪光强度 0–100%（防光敏，同时作用于受击红闪与速度线）、辅助瞄准（关 / 18px / 38px）、自动连发、慢速模式（0.8×） |
| 语言 | 10 种语言即时切换：简体中文、繁體中文、English、日本語、한국어、Français、Deutsch、Español、Português (Brasil)、Русский |
| 其他 | 距离单位（米 / 英尺）、重置进度（两次确认） |

### 分辨率与 1080p 截图

- 逻辑画布固定 480×270（16:9），引擎以 letterbox 方式缩放到任意窗口尺寸（含 1280×800 Steam Deck 与 2560×1080 超宽）。
- 渲染缩放 50/75% 时 3D 场景降采样（`gfx3d.World.Sample = 1` 而非 2），UI 文字始终按窗口原生分辨率绘制。
- `-capture-scale N` 把 `Buffer()` 的输出用线性过滤放大 N 倍：`-capture-scale 4` 得到 **1920×1080** 的商店截图（见 `make splinter-screens`）。

### 本地化

- 文案在 `game/lang/*.json`（`go:embed` 进二进制）：10 语言 × 181 key 完全对齐（`TestLangTablesCompleteAndParity` 检查 key 数量、空值、占位符个数一致）。
- 缺 key 时回退 en → zh → key 本身，不会崩。
- 字体 `assets/fonts/fusion-pixel-12px-sc.ttf` 是 Fusion Pixel 子集，扫描 `examples/smash` 与 `internal/steam` 后重新生成（4,474 字），覆盖简繁日韩西里尔拉丁变音；
  `TestFontCoversInterfaceText` 现在对 10 种语言逐 key 调 `font.Missing`，确认无缺字。

### 输入与手柄

- 绑定表（`pkg/input` 的名字格式：`A`、`Space`、`ArrowLeft`、`Left`、`RightTrigger`…）存在 `settings.json`，`readInput` 每帧按绑定表填充动作状态；
  菜单同时支持十字键/摇杆、鼠标悬停与点击。
- 设置里改绑定会立即校验与保存，同一动作的重复键自动去重，非法键名回退默认值。

### 成就与 Steamworks（`internal/steam`）

- 24 个成就（首碎、首通、五章通关、战役全通、全金、10/25/50 连击、5 球齐射、累计碎玻璃 1000/5000、无伤通关、全清、护盾挡灾、无尽 500/1500 m、每日完成、禅模式 300 碎、解锁 5/10 件外观），
  失败原因（撞玻璃）计入 `runHits`，达成时写入 `progress.json`、弹出 toast 并同步到 Steam。
- `internal/steam` 是薄封装：默认编译为 noop 后端（24 条目录 + 本地状态，离线不报错）；`-tags steam` 时用 purego 动态加载
  `steam_api64.dll` / `libsteam_api.so` / `libsteam_api.dylib`，绑定 `SteamAPI_Init/Shutdown/RunCallbacks`、成就与整数统计、`StoreStats`；
  找不到库或 Steam 未启动时自动回退 noop。
- 排行榜上传为异步接口，当前 live 后端的 `UploadScore` 恒返回 false：成绩先在本地 `PendingScores` 队列里排队（最多 24 条），
  等排行榜桥接补齐后再补传。
- **未在真实 Steam 环境实测**：本机没有 Steam 客户端与 SDK 动态库，成就弹窗、云存档、排行榜与 Overlay 需要按 `tools/steam/README.md` 在 Steamworks 后台配置后实机验收；
  云存档建议直接用 Steamworks Auto-Cloud 托管三个 JSON（路径见上）。

### 打包与发布

    make splinter           # 本机二进制 dist/splinter（-tags steam）
    make splinter-win       # dist/splinter-win64.zip（Windows amd64，含 assets/）
    make splinter-linux     # dist/splinter-linux.tar.gz（Linux amd64 / Steam Deck）
    make splinter-mac       # dist/splinter-mac/Splinter.app（ad-hoc 签名；SIGN=… 可换 Developer ID）
    make splinter-screens   # dist/smash-p2/screens/ 全部界面 + 10 语言标题截图
    make check              # 全量门禁

- 包内布局 `<name>/{splinter[.exe], assets/tex/*, assets/fonts/fusion-pixel-12px-sc.ttf}`：程序从可执行文件旁边找资源，不依赖工作目录。
- `.github/workflows/splinter.yml`：Linux 跑 `make check`，三平台各自产出 artifact（Windows zip / Linux tar.gz / macOS Splinter.app tar.gz）。
- SteamPipe 模板与上传步骤（先 `beta` 再 `default`、成就表、Auto-Cloud、排行榜）在 `tools/steam/README.md`。
- 需要从 Steamworks SDK 拷贝的分发库（`steam_api64.dll` / `libsteam_api.so` / `libsteam_api.dylib`）不进 git，
  本地打包时分别用 `STEAM_WIN_DLL=…`、`STEAM_LINUX_SO=…` 传入。

## 开发

### 第 1 轮打磨（手感 / 画面 / 完整度）

- **手感**：击碎玻璃、命中晶核、道具触发、连击升级都有 20–70 ms 的顿帧（hitstop，世界慢放到 10% 再回弹）；
  开火、连击升级、吃道具会推一下视野（FOV kick）；走廊转弯时镜头轻微侧倾；命中反馈
  （受击闪红、速度线、震屏）都受「屏幕震动」开关控制。
- **钢球**：球体加大到 0.31 m，拖尾加长加粗，看起来更有分量。
- **画面**：玻璃换成更清晰的双层高光纹理（硬边、内倒角、斜向反光、角点闪光）；铜框改受光大理石；
  走廊每段新增地面灯带、立柱壁灯和吊灯；镜头前有 44 颗缓慢飘动的尘埃粒子；远端加一道光门；
  三盏动态灯随走廊推进会扫亮前方；后期加暗角、泛光、对比度、饱和度和抖动。
- **关卡密度**：全 40 关行距收紧到约 5.6–6.9 m，每行至少 2 道会挡路的玻璃；调参器按机器人 20 次通关率
  在 8–18/20 带内重调了全部关卡。
- **设置页**：标题页新增「设置」，可调音乐音量、音效音量与屏幕震动开关，改动即时生效并写入存档。
- **引擎改动**：见下方「顺手对引擎做的改动」。

- 代码在 `game/`：
  - `levels.go` / `levels/ch1..ch5.json`：40 关数据（内嵌进二进制，JSON 是唯一事实来源；含
    `crystal_chance / big_chance / power_rows / blocked / special_chance / spacing` 等平衡旋钮）。
  - `level.go`：确定性关卡生成（战役整关一次摆完、无尽按区流式生成）、机关构造。
  - `physics.go`：钢球、玻璃、水晶、道具、护盾、机关运动规则。
  - `world.go`：状态机（标题 / 选关 / 关卡中 / 结算 / 失败 / 设置 / 制作名单 / 暂停）、相机、场景装配、模式切换、存档与 Steam 钩子、1080p 放大输出。
  - `modes.go` / `progress.go` / `cosmetic.go` / `tutorial.go`：每日挑战、进度、外观、教学。
  - `hud.go`：八种界面（标题、选关、关卡、结算、失败、暂停、设置、制作名单）、四种准星皮肤、教学条、连击条、速度线、模式 HUD（全部走本地化）。
  - `menu.go` / `input.go` / `i18n.go` / `settings.go` / `savefiles.go` / `achievements.go`（第 2 期新增）：界面状态机与鼠标命中、输入与重绑、本地化、设置模型、备份存档、成就与离线队列。
  - `lang/*.json`：10 语言文案表（181 key）。
  - `audio.go`：程序化音效与五章各一首 16 秒循环曲 + 标题曲（全部启动时合成，不落地音频文件）。
  - `bot.go`：`-auto` 自动玩家（会提前量瞄准、预测滑动/摆锤/门、优先处理威胁）。
  - `art.go`、`corridor.go`、`fx.go`：五章配色、程序化材质、走廊网格、碎片与飘字。
  - `records.go` / `progress.go`：距离记录与进度（版本迁移 + `.bak` 恢复）。
  - `introspect.go`：headless 快照（状态、模式、解锁、奖牌、教学步骤等）。
- 贴图来源与授权见 `assets/CREDITS.md`。
- 规则与平衡测试：

      go test ./examples/smash/game                                        # 全部规则测试（<1 秒）
      SPLINTER_BOT_RATES=1 go test ./examples/smash/game -run BotRates -v  # 40 关 × 20 次机器人通关率验收（约 90 秒）
      SPLINTER_BOT_RATES=1 SPLINTER_BOT_LEVELS=1,12,40 go test ./examples/smash/game -run BotRates -v   # 只验某几关
      SPLINTER_TUNE=1 go test ./examples/smash/game -run TuneCampaign -v  # 自动调参并写回 levels/ch*.json（开发工具）
      SPLINTER_TUNE=1 SPLINTER_TUNE_ONLY=7,39 go test ./examples/smash/game -run TuneCampaign -v         # 只调某几关

- 已注册到 `internal/demos`（名字 `splinter`），`cmd/fox-headless` 等宿主可以直接构建。
- 完整四期 Steam 计划见仓库根 `docs/PLAN-STEAM.md`。

### 顺手对引擎做的改动

- `pkg/audio`：新增逐次播放音量 `System.PlayGain(name, gain)` / `PlayOnWithGain(...)`
  （`sfxSlot` 带 `gain`，活着的声音每次 `Update` 重新算音量时会乘上它）。游戏里的
  `audioPlay(name, vol)` 现在真的按轻重播：碎裂 0.8、弹出钢球 0.55、墙面轻碰 0.22。
  测试见 `pkg/audio/gain_test.go`。

### 用到的引擎既有能力

- 3D 渲染全部走 `pkg/gfx3d`；它清屏为透明黑，所以每帧先 `dst.Fill(sky)` 再 `hall.Draw`。
- 后期（暗角/泛光/阈值/对比度/饱和度/抖动）用 `gfx3d.Post`，没有再叠 `pkg/render` 的着色链。
- 音频用 `pkg/audio` 的 `System` + 一个 ebiten `audio.Voice` 后端。
- 字体用仓库级 `assets/fonts/fusion-pixel-12px-sc.ttf`（子集字体，测试会扫描全部游戏文案确认没有缺字）。
---

## 第 3 期「商店与触达」（Demo、素材、预告片、文档）

**Demo 模式**：`-demo` 或构建时 `-ldflags "-X main.demoBuild=true"`（`make splinter-demo*` 已带）开启，逻辑在 `game/demo.go`：
第 1 章 8 关（选关只开 1-1..1-8，其余章节锁定）、无尽模式只开放前 2 个区域（跨入第 2 区即结算，不写检查点）、
每日挑战开放、禅模式锁定并弹出提示、只解锁 3 个成就（`ACH_FIRST_BREAK` / `ACH_FIRST_CLEAR` / `ACH_CH1_CLEAR`，其余静默忽略）、
存档与正式版同路径共享。测试见 `game/p3_test.go`（6 条）。

| 命令 | 产物 | 说明 |
| --- | --- | --- |
| `make splinter-demo` | `dist/splinter-demo` | 本机 Demo 二进制 |
| `make splinter-demo-win` / `-linux` / `-mac` / `-all` | `dist/splinter-demo-{win64.zip,linux.tar.gz,mac/}` | 三平台试玩版包（macOS `.app` 已 ad-hoc 签名） |
| `make splinter-storeart-raw` | `/tmp/smash-raw`、`/tmp/smash-art` | 采集 8 帧带 HUD 实机帧 + 5 帧无 HUD 主视觉底图 |
| `make splinter-storeart` | `dist/smash-p3/{screens,capsule,achievements}` | 8 张 1080p 截图、9 张胶囊/主视觉/库素材/背景/社区图标、24×2 张成就图标（`internal/storeart`，最近邻像素风） |
| `make splinter-trailer` | `dist/smash-p3/trailer-{30s,60s}.mp4` | 30 秒 Teaser + 60 秒玩法版（H.264 1920×1080 / 30 fps，`-movie` + `tools/mktrailer.swift`） |

**预告片/截图辅助**：`-movie <dir> -movie-sec 30|60` 会强制确定性+静音+不存档，时间轴在 `game/movie.go`（30 秒：标题→1-3→2-3→3-3→4-3→5-3→标题；60 秒：标题→1-2→2-3→3-3→4-3→5-4→标题），
帧由固定 60 TPS 更新时钟每 2 次更新同步渲染写入 480×270 RGBA（不依赖窗口 Draw 帧率，不掉帧不变速）；`-nohud` 关掉 HUD 层（仅用于主视觉底图，正常游玩不要用）；`-capture-scale 4` 已改为最近邻放大（像素风 1080p）。

**文档入口**：`docs/STORE/README.md`（素材清单 + 待人工项）、`store-page.md`（10 语言商店文案）、`privacy.md`、`eula.md`、`rating.md`、`launch-8weeks.md`、`media-pitch.md`、`playtest.md`、`pricing-checklist.md`；SteamPipe Demo 模板在 `tools/steam/app_build_demo_*.vdf` 与 `depot_build_demo_*.vdf`。
**仍未在真机验收**：Steamworks 后台注册与商店页上线、Demo 上传与 Next Fest 报名、Playtest 真人反馈、真实宣发、Win/Deck/macOS 新机双击、Apple 公证、1080p 60 FPS 基准、Steam 客户端内成就/云存档/排行榜/Overlay。

---

## 第 4 期「封版、测试与发售」（RC、合规、热修演练）

第 4 期不加新功能，只做封版与可验证的发布准备。封版提交标签 `v1.0.0-rc1`，验收数据、RC 包哈希与待人工项都在 `docs/RC-v1.0.0-rc1.md`。

- **日志/崩溃目录**：`pkg/buildinfo.App` 改为 `var`（默认仍 `"Fox"`），Splinter 全部 `make splinter*` 目标注入 `-X .../pkg/buildinfo.App=splinter`；`demohost.Run` 的 `crash.Guard` 与 `appdir.OpenLog` 因此写到 `splinter` 目录（`FOX_CRASH_DIR` 可覆盖）。
- **成就 QA**：`World.DebugUnlockAchievements(api)` + `-unlock <API|all>`（走真实 `unlockAch` 路径，幂等，未知 API 报错，demo 只允许 3 条子集）；`-version` 打印构建版本。
- **制作名单许可**：10 语言 `credits.body` 追加开源许可块（Go / Ebiten / purego·oto·hideconsole·go-mp3 / go-text/typesetting / oggvorbis / rasterx / x-image·x-sync·x-text / Steamworks SDK）+ 本地化隐私与 EULA 摘要；字体子集重建 4509 字；`assets/CREDITS.md` 同步。
- **封版测试**（`game/p4_test.go`，6 条）：初始零成就、24 成就静态触发点审计、`-unlock` 全解/幂等/持久化/demo 子集、10 语言制作名单许可覆盖、2 分钟快速 soak（进 `make check`）、3 小时模拟 soak（`SPLINTER_SOAK=1` / `make splinter-soak`）。
- **命令**：`make splinter-accept`（机器人 40×20 验收）、`make splinter-soak`（3 小时模拟 soak）、`make splinter-rc`（三平台包 + `dist/smash-rc/SHA256SUMS.txt`）。
- **文档**：`docs/BUGS.md`、`docs/BACKLOG.md`（含 1.1 路线：每周挑战 + 新外观 2 件）、`docs/COMPLIANCE.md`、`docs/RELEASE-RUNBOOK.md`（T-7→T+30 + 热修流程 + 复盘表）、`docs/RC-v1.0.0-rc1.md`（含 1.0.1 热修本地演练记录）。
- **仍未在真机验收**：Steamworks 后台与 Steam 客户端（成就弹窗/云存档/排行榜/Overlay）、Win/Deck/mac 新机双击与 1080p 60 FPS、Apple 公证、30–50 人外测与真实 3 小时渲染 soak、T-0 发布与真实 1.0.1/1.0.2 发布。

---

## 发售后打磨：手感与画面（2026-12-17）

不改变任何玩法规则和数值，只加反馈与氛围；`polish_test.go` 5 条测试守护。

- **手感**：准星命中标记（破玻璃时四道斜线外弹，连发越宽越亮，约 0.13 s 消失）；空手干拉（没球时按射击：准星红圈 + 轻响 + 准星后坐，不扣球不进冷却）；枪口闪光（每发在镜头前一个短促 burst）；每块碎玻璃多 3 片朝镜头飞回的条纹碎片；连发档位（×2..×5）按 `1 + 0.12×档位` 放大顿帧和镜头震动；接水晶时球数图标金色脉冲；道具倒计时 <1.2 s 标签和进度条闪烁提醒。
- **画面**：走廊加天花板横梁（每 6 m 与壁柱对齐）、墙面腰线（画面九分之一高度）、地面发光镶边（沿走廊曲线的黄铜光线，汇入消失点）、壁灯外圈柔光（`m.portal` 叠加）；地板中央光晕略降亮度让大理石纹理更清楚；随速度变化的后期（vignette 0.46→0.56、bloom 0.50→0.64、contrast 1.10→1.13、saturation 1.16→1.21），越到关卡后段越“冲”。
- **不变**：480×270 逻辑像素 + 最近邻放大，五区配色、程序化美术与像素风商店素材生成器均未改。商店素材/预告片需与实机一致时重跑 `make splinter-storeart-raw splinter-storeart splinter-trailer`。
