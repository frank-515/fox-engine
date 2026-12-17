# 8 周宣发节拍表（以发售日 T-0 倒推）

> 口径沿用 `docs/PLAN-STEAM.md` 第 3 期 D 节：T-12 起算，每两周一个节拍。表中「产出物」列是**本轮已经准备好在 `dist/smash-p3/` 或 `docs/STORE/` 里可以直接用的东西**；「负责人」默认是开发者本人，需要外部动作的标了人工。
> 前提：商店页 Coming Soon 需先于表格至少 8 周上线（Go/No-Go 门槛之一）。

| 时点 | 动作 | 产出物 / 渠道 | 完成标准（打勾用） | 谁做 |
| --- | --- | --- | --- | --- |
| **T-12 周** | 商店页上线 Coming Soon；发第一条 15 秒短视频（五区转场） | 文案：`store-page.md` 10 语言；胶囊/主视觉：`dist/smash-p3/capsule/`；短视频：从 `trailer-30s.mp4` 剪 0–15 s 或录五章转场 | 页面 10 语言齐全、9 张胶囊 + 8 张截图 + 2 条视频上传完；视频发 B 站 / 小红书 / X / Reddit 各 1 条 | 人工（后台 + 发布） |
| **T-10 周** | Demo 上线；开发日志 #1《怎么用大理石和程序化贴图做走廊》 | Demo 包：`make splinter-demo-all`；SteamPipe：`tools/steam/*demo*.vdf`；日志可引用 `assets/CREDITS.md` 与 `examples/smash/game/art.go`、`corridor.go` | Demo AppID 通过审核，三平台可下载；日志发 Steam 新闻 + B 站专栏；收集首批 Playtest 反馈 | 人工（上传 + 发帖） |
| **T-8 周** | 报名下一届 Steam 新品节（Next Fest）；向 50 个中小主播/媒体发一页纸资料 | `docs/STORE/media-pitch.md`（含一页纸与两封邮件模板） | 后台报名成功截图存档；50 封 pitch 发出并记录回复（表格见 `media-pitch.md` 末尾） | 人工（发送 + 跟进） |
| **T-6 周** | Next Fest 直播（开发者边打边讲）；Day 1–3 专场；开 Discord / QQ 群 | 直播用 60 秒预告片开场（`trailer-60s.mp4`）；Demo 现场下载 | 3 天各 1 场直播；群建立并入商店页链接；记录每场人数与新增愿望单 | 人工 |
| **T-4 周** | 预告片公开发布；开发日志 #2《五章机关》 | `dist/smash-p3/trailer-30s.mp4` + `trailer-60s.mp4`（H.264 1920×1080）；日志配图可直接用 `screens/01..05` | 预告片发 Steam 新闻 + B 站 + X；日志发布 | 人工（发布） |
| **T-2 周** | 公布发售日；Demo 更新最后一版；准备媒体 key | 用 `make splinter-demo-all` 重出包并上传；key 在 Steamworks 后台生成 | 发售日写进商店页；Demo 构建号与正式版同源；key 列表备好 | 人工 |
| **T-0** | 发售 + 首发 85 折（-15%）7 天；首日贴与直播 | 商店页折扣设置（见 `pricing-checklist.md`）；正式版三平台包 `make splinter-win / splinter-linux / splinter-mac` | 发售 24h 内：首日贴发出、直播 1 场、监控评价与崩溃反馈；7 天后准时恢复原价 | 人工 |

## 每周固定动作（贯穿 12 周）

- 每周至少 1 条 15–30 秒实机短视频（素材从 `-movie` 或 `-capture` 现场录，不要用未授权素材）。
- 每周看一次后台数据：愿望单增量、Demo 试玩人数、Playtest 反馈表新增行数——填进 `pricing-checklist.md` 的 Go/No-Go 表。
- 回复每一条 Steam 社区讨论 / B 站评论（前 8 周开发者亲自回）。

## 里程碑核对

- [ ] T-12：商店页 Coming Soon 上线，愿望单开始累积
- [ ] T-10：Demo 上线 + 开发日志 #1
- [ ] T-8：Next Fest 已报名，50 封 pitch 已发
- [ ] T-6：Next Fest 直播完成
- [ ] T-4：两条预告片公开发布 + 开发日志 #2
- [ ] T-2：发售日公布
- [ ] T-0：发售 + 首发折扣 7 天

> 以上 7 项都涉及 Steamworks 后台、外部发布或真人参与，**全部需要人工完成**；本机只负责把要用的素材和文本准备到可以直接上传的状态。