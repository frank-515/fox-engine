# 定价、Go/No-Go 与上架前检查清单

> 口径沿用 `docs/PLAN-STEAM.md` 第 3 期 E 节与 Go/No-Go 门槛。**本机只能把表与起始价写好；真实数字与 Steamworks 后台设置需人工填写。**

## 1. 定价（起始建议，以 Steamworks 定价工具为准）

| 币种 / 区域 | 建议价 | 说明 |
| --- | --- | --- |
| 国区 CNY | **¥22**（首发 85 折 ≈ ¥18.7） | 计划基线价 |
| 美国 USD | **$2.99**（首发 $2.54） | 十美元档以下，和同类街机小游戏一档 |
| 欧元区 EUR | **€2.99** | 用 Steam 自动建议 |
| 英国 GBP | **£2.49** | 自动建议 |
| 日本 JPY | **¥400** | 自动建议 |
| 韩国 KRW | **₩3,500** | 自动建议 |
| 俄罗斯 RUB / 巴西 BRL / 土耳其 TRY | Steam 自动建议价 **再下调两档** | 按要求对低价区让利 |
| 其它币种 | Steam 自动建议 | 上架前在定价工具里逐个确认 |

- **首发折扣**：-15%（85 折），**7 天**，之后恢复原价；不要叠加其它折扣。
- **折扣档期**：发售日避开 Steam 大促周与同类型大作发售周（提交前查 Steam 日历与当季发售表）。
- **无内购、无 DLC、无开箱、无付费外观**：商店页不要出现任何「内购」字样。
- **Demo**：免费，独立 Demo AppID，不收费；Demo 内不提供购买入口以外的外链。

## 2. Go / No-Go 门槛追踪（发售日只在这些满足后才公布）

| 门槛 | 目标 | 当前（人工填） | 达标日期 | 负责人 |
| --- | --- | --- | --- | --- |
| 愿望单数 | **≥ 2,000**（理想 5,000+）；<1,000 不发售日，回炉再攒 4–6 周 | | | |
| Demo 玩过人数 | **≥ 500** | | | |
| 「愿意付 ¥22」占比 | **≥ 40%**（来自 `playtest.md` 第 8 题汇总） | | | |
| Playtest 负面 Top 3 | 已处理或有明确答复 | | | |
| 商店页 Coming Soon 时长 | **≥ 8 周** | | | |
| Next Fest 已参加 | 至少 1 次 | | | |

## 3. 上架前检查清单（Steamworks 后台）

### 3.1 商店页
- [ ] 10 种语言的标题、简短描述、长描述已粘贴（`store-page.md`）
- [ ] 页面主视觉 1232×706（`capsule/main_visual_1232x706.png`）
- [ ] 头部胶囊 920×430（`capsule/header_920x430.png`）
- [ ] 小胶囊 462×174（`capsule/small_462x174.png`）
- [ ] 竖版胶囊 748×896（`capsule/vertical_748x896.png`）
- [ ] 库胶囊 600×900、库主图 3840×1240、库标志 1280×720（`capsule/library_*.png`，标志是透明底 PNG）
- [ ] 页面背景 1438×810（`capsule/background_1438x810.png`）
- [ ] 社区图标 184×184（`capsule/community_184x184.png`）
- [ ] 实机截图 ≥5 张（已备 8 张 1920×1080，`screens/01..08`）
- [ ] 预告片两条（`trailer-30s.mp4`、`trailer-60s.mp4`，H.264 1920×1080，选一帧作封面）
- [ ] 标签、语言表（10 种界面）、完整手柄支持声明、系统需求已填（`store-page.md` 末尾草案）
- [ ] 名称「Splinter / 碎光」在 Steam 无重名冲突；页面**不含 "Smash Hit" 字样**
- [ ] 隐私政策 URL（`privacy.md`）、EULA（`eula.md` 或 Valve 默认）、IARC 问卷完成（`rating.md`）
- [ ] 商店页截图里没有未完成功能 / 没有第三方素材

### 3.2 后台与包
- [ ] 主 App 审核通过；Demo AppID 审核通过
- [ ] `tools/steam/*.vdf` 中所有占位符替换为真实 ID：`APPID`、`DEPOTID_*`、`DEMO_APPID`、`DEMO_DEPOTID_*`
- [ ] 三平台正式包：`make splinter-win / splinter-linux / splinter-mac`；三平台 Demo 包：`make splinter-demo-all`
- [ ] Steam 动态库随包：Windows `steam_api64.dll`（`STEAM_WIN_DLL=`）、Linux `libsteam_api.so`（`STEAM_LINUX_SO=`）、macOS `libsteam_api.dylib`
- [ ] Auto-Cloud 路径：`progress.json`、`record.json`、`settings.json`
- [ ] 成就 24 条（`internal/steam/catalog.go` 的 API 名一字不差）+ 图标（`achievements/256|64/<API>.png`）
- [ ] 排行榜：`STAT_BEST_ENDLESS` 与每日 `daily_YYYYMMDD`
- [ ] 先传 `beta` 分支，在干净机器（Windows 新机、Mac 新机、Steam Deck）验证后推 `default`
- [ ] Apple 公证：`SIGN="Developer ID Application: …"` 构建后 `xcrun notarytool submit` + `stapler`

### 3.3 真机验收（本机未测，不冒充）
- [ ] Windows 11 新机双击运行、1080p 全屏 60 FPS
- [ ] Steam Deck 掌机模式 1280×800 不拉伸、手柄可全流程游玩
- [ ] macOS（Apple 芯片）双签名 / 公证后双击可开
- [ ] Steam 客户端内：成就弹窗、云存档同步、排行榜上传、Overlay（Shift+Tab）各验证一次
- [ ] 离线启动可玩，联网后补传排行榜与成就
- [ ] 三平台各跑一次 3 小时 soak 与 `-auto` 40 关

## 4. 当前状态（2026-12-17，第 3 期收尾时）

| 项 | 状态 |
| --- | --- |
| 商店素材（截图 / 胶囊 / 成就图标） | 本机已产出，见 `docs/STORE/README.md` |
| 预告片 30 s + 60 s | 本机已产出（H.264 1920×1080，30 fps） |
| Demo 三平台包 | 本机已产出（macOS 应用已验证签名，win/linux 包待真机） |
| 商店文案 10 语言 / 隐私 / EULA / 评级 / 宣发 / pitch / Playtest / 定价表 | 已写，见同目录 |
| Steamworks 后台注册、商店页上线、Demo 上传、Next Fest 报名、Playtest 招募、真实宣发、真机验收 | **待人工处理**（见 `docs/STORE/README.md` 第 5 节） |