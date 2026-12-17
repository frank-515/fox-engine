# 发售运行手册（Release Runbook）· Splinter 1.0

对应 `docs/PLAN-STEAM.md` 第 4 期 D / E 节。本手册是**可执行的清单**：本机能自动化的已写成命令或测试（`make splinter-accept` / `splinter-soak` / `splinter-rc`），
需要 Steamworks 后台、真机或真人的步骤标 **🙋 人工**（本机无法代办，不要在验收里打勾冒充完成）。

## 1. 版本与标签约定

- 正式版标签：`v1.0.0`（RC 用 `v1.0.0-rc1`、`v1.0.0-rc2`；热修 `v1.0.1`、`v1.0.2`）。标签打在 `smash` 分支的封版提交上。
- `make splinter-*` 的 `VERSION` 来自 `git describe --tags --always --dirty`，所以**先打标签再构建**，版本号才会写进 `buildinfo.Version` 与 macOS `.app` 的 `CFBundleShortVersionString`。
- 构建带 `-X .../pkg/buildinfo.App=splinter`：日志和崩溃包落在 `appdir` 的 `splinter` 目录下（`FOX_CRASH_DIR` 可覆盖崩溃目录）。

## 2. T-7：发售前终检（全部打勾才进 T-0）

自动化（本机可跑）：

- [ ] `make check` 全绿（含 `TestNoAchievementsAtFreshStart`、`TestEveryAchievementHasTriggerSite`、`TestDebugUnlockAllAchievements`、`TestCreditsListEveryLicence`、`TestSoakSmoke`）。
- [ ] `make splinter-accept`：机器人 40 关 × 20 次通关率落在验收区间（8..18 / 20 即 40%–90%），结果贴进 `docs/RC-v1.0.0-rc1.md`。
- [ ] `make splinter-soak`：3 小时模拟 soak 通过，堆平台无泄漏。
- [ ] `make splinter-rc`：三平台正式包 + `dist/smash-rc/SHA256SUMS.txt` 产出，哈希写入 RC 文档。
- [ ] `./dist/splinter -nosave -unlock all` 输出 `24 achievement(s) unlocked`，不崩溃（成就全解冒烟）。
- [ ] `docs/STATUS.md` 数字与代码一致（`go run ./internal/doccheck`）。

🙋 人工：

- [ ] 三平台新机/虚拟机解压 `dist/smash-rc/` 下三个包，双击启动、进一关、存档、退出重进（存档在、设置存住）。
- [ ] Steam 客户端（`beta` 分支）实测：成就弹窗、云存档同步（换机、离线后重连）、排行榜上传与查看、Overlay、手柄全程通一关、1080p 全屏与 1280×800 不拉伸、10 语言标题页不缺字。
- [ ] IARC 问卷提交并拿到分级；隐私政策 URL 与 EULA 填进 Steamworks；商店页中英文逐字校对（截图与实机一致、系统需求与最低配置一致）。
- [ ] 媒体/主播 key 已发；发布定档公告已发；发售时间排到具体小时：建议 **10:00 PT（北京时间次日 01:00）** 或 **北京时间 20:00–22:00**，以后台 Steam 发售排期为准。

## 3. T-0：发布日

- [ ] 点发布（**🙋 人工**，Steamworks 后台）。
- [ ] 发售后 30 分钟内：本机 `./dist/splinter -version` 与商店页版本一致；Steam 库能装能启动（🙋 人工）。
- [ ] 社区首帖（中英双语：感谢、已知问题、反馈渠道、崩溃日志路径）。
- [ ] 监控后台（🙋 人工）：崩溃率、退款、评测、同时在线；每 2 小时记一次到 `docs/RC-v1.0.0-rc1.md` 的发布记录表。

## 4. T+1..T+7：首周

- 每天收 bug（Steam 讨论区 / 评测 / 私信），逐条进 `docs/BUGS.md` 工单；差评进 `docs/BACKLOG.md` 第 4 节。
- **P0 触发条件**：启动不了、必现崩溃、存档损坏。→ 24 小时内按第 5 节流程出 `1.0.1`。
- 无 P0 也至少演练一次流程（见 `docs/RC-v1.0.0-rc1.md` 第 6 节，已完成本地演练）。

## 5. 热修流程（Hotfix，1.0.1 / 1.0.2 共用）

1. 从最新正式标签切分支：`git switch -c hotfix/1.0.1 v1.0.0`.
2. 只含修复：改代码 + 加回归测试（`go test ./examples/smash/game` 必须新增一条能复现该 bug 的测试）。
3. 更新 `docs/BUGS.md` 对应工单状态，`docs/STATUS.md` 数字（如测试数变）用 `go run ./internal/doccheck` 核对。
4. `make check` 全绿 → 提交 → `git tag -a v1.0.1 -m "Splinter 1.0.1"` → `git push origin smash v1.0.1`。
5. `make splinter-rc` 重新产出三平台包与 `SHA256SUMS.txt`，写入 `docs/RC-v1.0.1.md`（复制 RC 文档模板改）。
6. 🙋 人工：`steamcmd +login <builder> +run_app_build tools/steam/app_build_<platform>.vdf`（先推 `beta`，Steam 客户端验收后再 `default`）。
7. 发布后：社区帖更新「1.0.1 更新内容」，`docs/BUGS.md` 工单标 `已修复(提交哈希)`。

## 6. T+14：1.0.2 合并包

- 合并首周 P1/P2 可行动反馈（平衡微调 + 小体验），走第 5 节同一流程，标签 `v1.0.2`。
- 不做新功能；新功能留给 1.1（见 `docs/BACKLOG.md` 第 1 节）。

## 7. T+30：复盘与 1.1 路线图

### 复盘表（T+30 当天填完，🙋 人工数据 + 本机文档）

| 问题 | 记录 |
| --- | --- |
| 销量 / 退款率 / 评测推荐率（目标 ≥70%） | |
| 到底是多少人买 / 多少人打通第 1 章（成就 `ACH_CH1_CLEAR` 解锁率） | |
| 哪条预测错了？（愿望单门槛、价格 ¥22、通关时长、难度） | |
| 总工时（计划 18–22 周全时 / 8–10 个月业余 vs 实际） | |
| 钱花了多少（Steam Direct $100、素材 0 元、外包/工具） | |
| 崩溃 Top 3 与修复耗时 | |
| 差评 Top 3 与是否可行动 | |
| 如果重来一次，最先改的一件事 | |
| 下一款怎么做（继续 Splinter 1.1 / 新项目） | |

### 1.1 路线图（对外公告基线）

- 每周挑战（Weekly Challenge）+ 新外观 2 件，免费更新；不承诺付费 DLC（详见 `docs/BACKLOG.md` 第 1 节）。
- 公告同时写明「已处理的差评 Top 3」与「不做的事」，管理预期。

## 8. 发售后 DoD 追踪（对应 `docs/PLAN-STEAM.md` 第 4 期出口）

| 项 | 本机可验部分 | 真实验收（🙋 人工） | 状态 |
| --- | --- | --- | --- |
| 上线 72h 无 P0 崩溃 | 本机 soak / 成就 / 机器人全绿 | 后台崩溃率 | 待上线 |
| Steam 评测 ≥70% 推荐 | — | 发售 30 天后看了算 | 待上线 |
| 三平台商店包可下载安装启动、云存档同步 | RC 包 + SHA256 已产出 | Steam 客户端实测 | 待上线 |
| 24 成就全解、排行榜可上传查看 | `-unlock all` + 测试 + AST 审计已过 | Steam 客户端实测 | 待上线 |
| 许可证 / 隐私 / EULA / 评级齐全 | `docs/COMPLIANCE.md` + 游戏内制作名单已补齐 | IARC 与后台填写 | 待人工 |
| 1.0.1 / 1.0.2 补丁流程走过一次 | 1.0.1 本地热修演练已完成（见 RC 文档） | 真实 SteamPipe 推一次 | 演练完成，真实发布待人工 |