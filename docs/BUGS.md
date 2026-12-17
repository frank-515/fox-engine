# 缺陷清单（Bug List）· Splinter 1.0 封版

- 冻结日期：2026-12-17（`smash` 分支，RC 起点 `v1.0.0-rc1`）
- 规则（对应 `docs/PLAN-STEAM.md` 第 4 期 A 节）：**功能冻结**期间只修 **P0 / P1**；P2 / P3 一律进 `docs/BACKLOG.md`，默认不进 1.0。
- 优先级：**P0** 崩溃 / 丢档 / 启动不了；**P1** 卡关 / 没法继续 / 成就或云存档失效；**P2** 手感 / 明显不爽；**P3** 打磨 / 锦上添花。
- 工单字段（外测与 Playtest 反馈统一用）：`编号 | 来源（机器人/外测/自查/Steam 评测）| 优先级 | 平台 | 复现步骤 | 期望/实际 | 复现率 | 状态 | 修复提交`。

## 1. 本机已修（第 4 期，封版前）

| 编号 | 优先级 | 问题 | 修复 | 落点 |
| --- | --- | --- | --- | --- |
| B-401 | P1 | 打包后的游戏日志与崩溃包落在通用 `Fox` 目录，而不是 `splinter` 目录，玩家发崩溃日志时与引擎示例混淆 | `pkg/buildinfo.App` 由 `const` 改为 `var`（默认仍 `"Fox"`），Splinter 全部构建目标加 `-X .../pkg/buildinfo.App=splinter`；不改变引擎其他示例行为 | `pkg/buildinfo/buildinfo.go`、`Makefile`（`SPLINTER_LDFLAGS`） |
| B-402 | P1 | 游戏内制作名单只写了字体与贴图，缺 Go / Ebiten / 各依赖的许可证署名与隐私 / EULA 摘要（合规缺口） | 10 语言 `credits.body` 追加「开源许可」块（8 行 ASCII 模块许可）+ 本地化的隐私与 EULA 摘要；字体子集重建（4509 字） | `examples/smash/game/lang/*.json`、`assets/fonts/fusion-pixel-12px-sc.ttf`、`examples/smash/assets/CREDITS.md` |
| B-403 | P1 | 24 条成就没有本地逐条触发/校验入口，无法做「全解测试」 | 新增 `World.DebugUnlockAchievements(api)` 走真实 `unlockAch` 路径 + `-unlock <API\|all>` QA 标志；未知 API 报错、demo 只允许 3 个成就子集、重复调用幂等；`p4_test.go` 守护 | `examples/smash/game/achievements.go`、`examples/smash/main.go`、`examples/smash/game/p4_test.go` |

## 2. 未关闭项（全部是外部环境阻塞，不是已知代码缺陷）

| 编号 | 优先级 | 事项 | 现状 | 关闭条件 |
| --- | --- | --- | --- | --- |
| E-01 | P1（发布阻塞） | Steam 客户端内真机验收：成就弹窗、云存档同步、排行榜上传/查看、Overlay、Demo 与正式版存档继承 | 本机无 Steam 客户端 / AppID / SDK 动态库，仅 noop 后端自动化覆盖 | 人工在 Steamworks 建 AppID → `tools/steam/` 模板推 `beta` → Steam 客户端实测并记录 |
| E-02 | P1（发布阻塞） | Windows 10/11、Linux / Steam Deck 真机双击启动、1080p 60 FPS 基准 | 本机为 macOS；Win/Linux 包由 `make splinter-win/linux` 交叉编译产出，未真机启动 | 人工在三平台新机各跑一遍 `docs/RC-v1.0.0-rc1.md` 第 4 节清单 |
| E-03 | P1（发布阻塞） | macOS Developer ID 硬签 + Apple 公证 | `.app` 目前为 ad-hoc 签名（`codesign --verify` 通过） | 人工用 `SIGN="Developer ID Application: …"` + `notarytool` 走 `docs/RELEASING.md` |
| E-04 | P1（发布阻塞） | 30–50 人外测 / Playtest 数据（人类通过率、卡关点、手感反馈）与据此的最后一轮难度调参 | 机器人 40 关 × 20 次验收已跑（见 `docs/RC-v1.0.0-rc1.md`）；人类数据无法本机获得 | 人工按 `docs/STORE/playtest.md` 招募并回收工单；每关人类通过率 ≥60%（第 1 章 ≥85%） |
| E-05 | P1（发布阻塞） | 3 小时**真实渲染 + 音频** soak（本机已完成 3 小时模拟逻辑 soak） | 模拟 soak：75 局 / 656,369 帧 / 3.0 游戏小时，堆平台无泄漏（`TestSoakThreeGameHours`） | 人工在三平台各挂机 3 小时（含音频、窗口、Steam Overlay） |
| E-06 | P2 | 外测反馈的 P2 / P3 手感与打磨项 | 尚无真实外测数据 | 收齐后按优先级入 `docs/BACKLOG.md`，P2 视是否阻塞发售决定进 1.0.1 |

**P0 已知缺陷：0 条。** 若外测或发售后出现 P0，走 `docs/RELEASE-RUNBOOK.md` 的 T+1..T+7 热修流程（24 小时内出 1.0.1）。

## 3. 本机自动化验收状态（2026-12-17）

| 检查 | 命令 | 结果 |
| --- | --- | --- |
| 全量门禁 | `make check` | 绿（fmt-check / vet / arch / test / doccheck / democheck / i18ncheck / stability，见 `docs/STATUS.md`） |
| 机器人 40 关 × 20 次通关率 | `SPLINTER_BOT_RATES=1 go test ./examples/smash/game -run BotRates -v` | 见 `docs/RC-v1.0.0-rc1.md` 第 2 节 |
| 3 小时模拟 soak（campaign/endless/daily/zen 混合） | `SPLINTER_SOAK=1 go test ./examples/smash/game -run SoakThreeGameHours -v` | 通过，75 局 / 656,369 帧 / 3.0 游戏小时，GC 后堆平台稳定 |
| 成就全解（24/24，正常路径） | `go test ./examples/smash/game -run TestDebugUnlockAllAchievements` 与 `./dist/splinter -nosave -unlock all` | 24 条逐个/批量解锁成功，二次调用幂等，demo 拒绝子集外成就 |
| 成就静态审计（每条有触发点、初始无隐藏解锁） | `go test ./examples/smash/game -run 'TestEveryAchievementHasTriggerSite\|TestNoAchievementsAtFreshStart'` | 通过 |
| 制作名单覆盖所有许可 | `go test ./examples/smash/game -run TestCreditsListEveryLicence` | 10 语言通过 |
| 三平台 RC 包 + 校验和 | `make splinter-rc` | `dist/smash-rc/`，哈希见 `docs/RC-v1.0.0-rc1.md` |
| 热修演练（1.0.1 流程） | 见 `docs/RC-v1.0.0-rc1.md` 第 6 节 | 已演练（本地演练，非真实发布） |