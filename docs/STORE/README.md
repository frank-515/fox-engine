# 《碎光 Splinter》Steam 商店素材与上架文档（第 3 期）

这个目录是第 3 期「商店与触达」的交付物索引。**能在本机做的都已经做完、可复现**；需要 Steamworks 账号、真机和真人参与的，统一在文末「待人工处理」里列清楚。

## 1. 本机已产出（`dist/smash-p3/`，均已 gitignore，可用命令重建）

### 1.1 实机截图：8 张 1920×1080

来自游戏 480×270 画布 **×4 最近邻放大**（像素风，不做平滑），英文界面，带完整 HUD。

| 文件 | 内容 |
| --- | --- |
| `screens/01-ivory-atelier.png` | 第 1 章 象牙前厅 · 1-2 关卡中段（连击 10 + 护盾） |
| `screens/02-amber-gallery.png` | 第 2 章 金沙长廊 · 2-2 关卡中段 |
| `screens/03-jade-conservatory.png` | 第 3 章 青玉温室 · 3-2 关卡中段（无限球道具触发中） |
| `screens/04-violet-vault.png` | 第 4 章 暮光紫晶 · 4-2 关卡中段 |
| `screens/05-gilded-corridor.png` | 第 5 章 熔金回廊 · 5-2 关卡中段（缓时） |
| `screens/06-shatter.png` | 战斗瞬间：1-3 碎裂 + 缓时 |
| `screens/07-volley.png` | 战斗瞬间：2-4 远景与 HUD |
| `screens/08-cascade.png` | 战斗瞬间：4-3 护盾 + 连击 9 |

### 1.2 胶囊图 / 主视觉 / 背景 / 社区图标：9 张

全部由 `internal/storeart` 用**游戏自己的无 HUD 帧**（`-nohud` 采集）最近邻放大、加深色渐变面板、叠加**同款像素字体**（`assets/fonts/fusion-pixel-12px-sc.ttf`，12px 渲染后阈值化再整数放大）拼成——**纯像素风，没有 AI 生成位图、没有照片素材**。

| 文件 | 规格 | 画面 |
| --- | --- | --- |
| `capsule/main_visual_1232x706.png` | 1232×706 | 第 1 章无 HUD 走廊 ×3 + 左下「碎光 / SPLINTER」字标与标语 |
| `capsule/header_920x430.png` | 920×430 | 同视觉裁切 + 标语「BREAK EVERY PANE IN YOUR WAY」 |
| `capsule/small_462x174.png` | 462×174 | 第 2 章裁切 + 字标 |
| `capsule/vertical_748x896.png` | 748×896 | 字标在上、第 5 章熔金走廊 ×2 居中、底部卖点 |
| `capsule/library_600x900.png` | 600×900 | 字标在上、第 3 章青玉走廊 ×2 居中、底部卖点 |
| `capsule/library_hero_3840x1240.png` | 3840×1240 | 第 1 章 ×8 横幅 + 左侧大幅字标与四行卖点 |
| `capsule/library_logo_1280x720.png` | 1280×720，透明底 PNG | 「碎光」金色 + 「SPLINTER」象牙白，放在库页面任意底色上 |
| `capsule/background_1438x810.png` | 1438×810 | 第 4 章无字走廊（×3 后裁 1px） |
| `capsule/community_184x184.png` | 184×184 | 深蓝底 + 金边 + 像素「碎」字印章 |

### 1.3 成就图标：24 个 × 2 尺寸 = 48 张

`achievements/256/<API>.png` 与 `achievements/64/<API>.png`，文件名就是 `internal/steam/catalog.go` 的 24 个 `API` 名（与 Steamworks 后台必须一字不差）。32×32 逻辑像素网格 ×8（256）或 ×4（64），同一套像素：

- 三档配色：铜（棕橙环+暖底）、银（蓝灰环+冷底）、金（亮金环+深金底）；`ACH_*` 徽章带径向纹理与左上高光；
- 13 种 12×12 像素图案（裂纹玻璃、旗帜、奖章、王冠、闪电、五球扇形、羽、星、盾、无尽之路、太阳、莲花、狐狸面具）对应成就语义。

### 1.4 预告片：2 条，H.264，1920×1080，30 fps

| 文件 | 时长 | 内容 |
| --- | --- | --- |
| `dist/smash-p3/trailer-30s.mp4` | 30 s（900 帧） | Teaser：标题 → 1-3 → 2-3 → 3-3 → 4-3 → 5-3 → 标题 |
| `dist/smash-p3/trailer-60s.mp4` | 60 s（1800 帧） | 玩法版：标题 → 1-2 → 2-3 → 3-3 → 4-3 → 5-4 → 标题，每段约 9–11 秒，英文界面 |

录制方式：`examples/smash -movie <dir> -movie-sec 30|60 -lang en`（导演时间轴在 `examples/smash/game/movie.go`，由固定 60 TPS 更新时钟每 2 次更新同步渲染并写 1 帧 480×270 RGBA，**不依赖窗口 Draw 回调的帧率**，所以不会掉帧或变速），再用 `tools/mktrailer.swift` 最近邻 ×4 放大并用 AVFoundation 编成 H.264（约 12 Mbps，30 fps / 1920×1080）。只含游戏内画面与界面字幕，没有配音与外部音乐，不存在第三方素材授权问题。

### 1.5 Demo / 试玩版

| 产物 | 位置 |
| --- | --- |
| Demo 二进制（本机） | `make splinter-demo` → `dist/splinter-demo` |
| Windows 64-bit | `make splinter-demo-win` → `dist/splinter-demo-win64.zip` |
| Linux / Steam Deck | `make splinter-demo-linux` → `dist/splinter-demo-linux.tar.gz` |
| macOS `.app` | `make splinter-demo-mac` → `dist/splinter-demo-mac/Splinter Demo.app` + `dist/splinter-demo-mac.tar.gz` |
| 三平台一起 | `make splinter-demo-all` |
| SteamPipe 模板 | `tools/steam/app_build_demo_{win64,linux,mac}.vdf` + `depot_build_demo_*.vdf`（占位符 `DEMO_APPID` / `DEMO_DEPOTID_*`） |

Demo 内容裁剪（`examples/smash/game/demo.go`）：第 1 章 8 关、无尽模式前 2 个区域、每日挑战开放、禅模式锁定并提示、3 个成就（`ACH_FIRST_BREAK` / `ACH_FIRST_CLEAR` / `ACH_CH1_CLEAR`）；存档文件与正式版同路径同格式（Demo 解锁的进度正式版直接继承）。`-demo` 标志或 `-ldflags "-X main.demoBuild=true"` 均可开启。

## 2. 重建命令

```bash
make splinter-storeart-raw   # 采集 8 帧带 HUD + 5 帧无 HUD，写 /tmp/smash-raw 与 /tmp/smash-art（约 3 分钟）
make splinter-storeart       # 生成 dist/smash-p3/{screens,capsule,achievements}
make splinter-trailer        # 录 30 s + 60 s 帧并编码两条 mp4（约 8–10 分钟，需要 Xcode 命令行工具里的 swift）
make splinter-demo-all       # 三平台试玩版包
```

`internal/storeart` 是纯 Go、离线的确定性生成器（`go run ./internal/storeart -raw … -art … -out … -font …`），新包已计入 `docs/STATUS.md`。

## 3. 文档

| 文档 | 内容 |
| --- | --- |
| [`store-page.md`](store-page.md) | 商店页文案：10 种语言各一份（标题、简短描述、长描述、卖点、标签） |
| [`privacy.md`](privacy.md) | 隐私政策（中文 + 英文）：本游戏不收集任何数据 |
| [`eula.md`](eula.md) | 最终用户许可协议模板（中英对照） |
| [`rating.md`](rating.md) | IARC 年龄评级问卷建议答案与内容描述（建议 Everyone / 全年龄） |
| [`launch-8weeks.md`](launch-8weeks.md) | 8 周宣发节拍表（T-12 → T-0，逐周动作、渠道、负责人、产出物） |
| [`media-pitch.md`](media-pitch.md) | 媒体/主播一页纸资料 + 邮件 pitch 模板 + 50 家名单分类与获取方式 |
| [`playtest.md`](playtest.md) | Steam Playtest 100–300 人招募计划 + 8 问反馈表 + 统计口径 |
| [`pricing-checklist.md`](pricing-checklist.md) | 定价与区域建议、首发折扣、Go/No-Go 门槛追踪表、上架前检查清单 |

## 4. 商店页硬约束（每一条都核对过）

- 商店页、素材、文案**不出现 "Smash Hit" 字样**，也不使用其美术、音频、名称；类型描述只写「第一人称轨道射击 / 玻璃破坏街机」。
- 文案不承诺未完成功能；成就、云存档、排行榜、Overlay 写成「Steam 成就 / 云存档 / 排行榜」但在真机验收前不在商店页写「已测试」。
- 所有素材来自本仓库：游戏画面、程序化贴图、CC0 大理石（见 `assets/CREDITS.md`）、OFL 像素字体、程序化合成音频。
- 语言表与游戏一致：简体中文、繁體中文、English、日本語、한국어、Français、Deutsch、Español、Português (Brasil)、Русский。界面全量本地化；音频无配音。

## 5. 待人工处理（本机做不了，必须由人操作）

1. **Steamworks 账号与注册**：Steam Direct（$100/AppID，满 $1,000 返还）；主 App 提交审核；**另建 Demo AppID** 并把 `tools/steam/*demo*.vdf` 的 `DEMO_APPID` / `DEMO_DEPOTID_*` 换成真实编号；把 `steam_api64.dll` / `libsteam_api.so` / `libsteam_api.dylib` 放进对应包（Makefile 的 `STEAM_WIN_DLL=` 等参数）。
2. **商店页上线**：在 Steamworks 后台粘贴 `store-page.md` 10 语言文案、上传 `dist/smash-p3/capsule/` 9 张与 `screens/` 8 张、上传两条 mp4 并选一帧作封面、填标签/隐私政策/EULA/IARC 问卷/系统需求/语言表/完整手柄支持声明；确认名称「Splinter / 碎光」无冲突后发布 Coming Soon。
3. **Demo 上线与 Next Fest 报名**：用 Steam Demo AppID 传三平台 Demo 包（先 beta 后默认），报名下一届 Steam 新品节（按官方截止日期，通常早于活动 6–8 周）。
4. **Playtest 招募与收集**：按 `playtest.md` 招募 100–300 人；真实反馈数据只有人能收，Go/No-Go 表填真实数字。
5. **真实宣发**：按 `launch-8weeks.md` 发短视频、开发日志、联系主播/媒体（`media-pitch.md` 的 50 家名单需要人工补齐联系人并发送），运营社群。
6. **真机验收**：Windows / Steam Deck / macOS 新机双击、Apple 公证、1080p 60 FPS 基准、Steam 客户端内成就弹窗/云存档/排行榜/Overlay——本机没有 Steam 客户端、SDK 动态库与 Win/Linux 真机，**一律未实测，不冒充已验收**。
7. **定价定稿**：在 Steamworks 定价工具里核对 10 个币种的自动建议价（`pricing-checklist.md` 给了起始价），首发 -15% 7 天的折扣需要在后台设置。