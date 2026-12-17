# Release Candidate v1.0.0-rc1 · Splinter（碎光）

- 日期：2026-12-17 · 分支 `smash` · 标签 `v1.0.0-rc1`（提交 `9f04d1f`：`splinter p4: freeze checks, achievement QA unlock, licence credits, release docs`）
- 对应 `docs/PLAN-STEAM.md` 第 4 期 D 节「发布候选与上架」。本文件记录**本机实际跑过的验收结果**；需要 Steamworks / 真机 / 真人的项在最后两节如实标为待人工。

## 1. 门禁与版本

| 项 | 结果 |
| --- | --- |
| `make check`（fmt-check / vet / arch / test / doccheck / democheck / i18ncheck / stability） | **全绿**；72 包 / 947 测试函数 / 12 基准 / 约 82.0k 行 |
| `dist/splinter -version` | `splinter v1.0.0-rc1 9f04d1f 2026-12-17  go1.25.2 darwin/arm64` |
| 日志 / 崩溃目录 | 构建注入 `-X .../pkg/buildinfo.App=splinter`；`demohost.Run` 已有 `appdir.OpenLog(buildinfo.App, "fox", LogKeep)` 与 `crash.Guard(...)`，日志与崩溃包落在 `splinter` 目录（`FOX_CRASH_DIR` 可覆盖崩溃目录） |
| 功能冻结 | 第 4 期只做 P1 修复（B-401/402/403，见 `docs/BUGS.md`），无新玩法/新内容 |

## 2. 机器人验收（`make splinter-accept`，40 关 × 20 次，2026-12-17）

命令：`SPLINTER_BOT_RATES=1 go test ./examples/smash/game -run BotRates -count=1 -v` → **PASS（89.67 s）**。
验收区间：每关 8–18 / 20（40%–90%），全部 40 关落在区间内，无过难（<8）或过易（>18）关卡。

| 章 | 各关通关（/20） | 章均 | 备注 |
| --- | --- | --- | --- |
| 第 1 章 象牙工坊 | 18, 12, 12, 17, 16, 17, 13, 15 | 15.0 / 20（75%） | 1-2 大理石回音、1-3 竖琴初奏 12/20 为全章最低，仍高于下限 |
| 第 2 章 流金回廊 | 15, 18, 13, 17, 17, 14, 16, 18 | 16.0 / 20（80%） | 无低点 |
| 第 3 章 青苔回廊 | 8, 15, 18, 14, 13, 17, 18, 11 | 14.25 / 20（71%） | **3-1 藤影初生 8/20 = 下限**，是机器人最难过的一关，外测重点观察 |
| 第 4 章 紫晶回廊 | 15, 11, 13, 14, 13, 14, 13, 12 | 13.1 / 20（66%） | 难度最均匀的一章 |
| 第 5 章 熔金回廊 | 17, 15, 12, 15, 12, 15, 16, 18 | 15.0 / 20（75%） | 无低点 |

奖牌分布（机器人）：金多数关 10–18，银集中在 1-1（15）、1-4（7）、1-5（9）、3-3（14）、3-4（7）、3-5（12）、3-6（17）；铜全为 0。金/银阈值对外测人类可能偏松（尤其 1-1 与 3-3），已记入`docs/BACKLOG.md` L-01 外测后决定是否并入 1.0.1，**1.0 封版不改阈值**。

## 3. Soak 与成就

| 项 | 命令 | 结果 |
| --- | --- | --- |
| 快速 soak（进 `make check`） | `go test ./examples/smash/game -run TestSoakSmoke` | 通过：2 局 7,826 帧 = 2.2 游戏分钟，堆 32,923 → 33,129 KB |
| 3 小时模拟 soak | `make splinter-soak`（`SPLINTER_SOAK=1`） | **通过（51.5 s）**：75 局 / 656,369 帧 / **3.0 游戏小时**（campaign 40 关机器人 + endless + daily + zen 混合），GC 后存活堆 32,924 KB → 32,967 KB（平台，无泄漏）；goroutine 数稳定 |
| 初始零成就 | `TestNoAchievementsAtFreshStart` | 新档停在标题 / 逛完选关、设置、名单 / 1-1 不射击 10 秒：0 个成就解锁 |
| 24 成就静态审计 | `TestEveryAchievementHasTriggerSite` | 24 条 API 均有常量且至少 1 处非测试代码引用（触发器存在） |
| 成就全解（正常路径） | `TestDebugUnlockAllAchievements` | 单条 `ACH_FIRST_BREAK` 解锁 1 条；`all` 再解锁 23 条；共 24/24 进 progress + 后端 + 存档文件；二次 `all` 幂等返回 0；未知 API 报错；demo 构建拒绝子集外成就、允许 3 条子集 |
| 成就全解 CLI 冒烟 | `./dist/splinter -nosave -unlock all` | 输出 `splinter: 24 achievement(s) unlocked`，退出码 0 |

> 说明：以上 3 小时 soak 是**模拟逻辑 soak**（不渲染、不播音、不连 Steam）；真实渲染 + 音频 + Overlay 的 3 小时挂机需在三平台真机做（`docs/BUGS.md` E-05）。

## 4. 合规

- 依赖许可审计：`docs/COMPLIANCE.md`（`go list -deps ./examples/smash` 核实 12 个链接模块，全部 MIT/BSD/Apache-2.0/Unlicense；无传染性许可）。
- 游戏内制作名单（10 语言 `credits.body`）新增：开源许可块（Go / Ebiten / purego, oto, hideconsole, go-mp3 / go-text/typesetting / oggvorbis / rasterx / x-image, x-sync, x-text / Steamworks SDK）、本地化的隐私摘要（不收集数据、无遥测、无联网）与 EULA 摘要。字体子集重建：4509 字。`TestCreditsListEveryLicence` 覆盖 10 语言、13 个关键词。
- `examples/smash/assets/CREDITS.md` 增加开源许可表，并随三平台包复制（已验证包内存在 `assets/CREDITS.md`）。
- 名称与文案：玩家可见文本与商店文案不含 “Smash Hit”；仅内部代码注释与开发文档提及玩法渊源（详见 `docs/COMPLIANCE.md` 第 3 节）。
- 图片 / 音频来源：全部程序化或 ambientCG CC0，像素风商店素材由 `internal/storeart` 生成（第 3 期）。

## 5. 三平台 RC 包（`make splinter-rc`，`dist/smash-rc/`，均已跑 `make splinter-rc` 生成）

| 文件 | 大小 | SHA-256 | 内容 |
| --- | --- | --- | --- |
| `splinter-win64.zip` | 12,444,249 B | `c20cdbf1d7c2f9f4464f4066fe06337f371856db9eae85c3f7dbc324392f8196` | `splinter-win64/splinter.exe` + `assets/tex/*`(6) + `assets/fonts/fusion-pixel-12px-sc.ttf` + `assets/CREDITS.md` |
| `splinter-linux.tar.gz` | 12,160,534 B | `36920daf248785f8e1d4ccf91d1e5e6749eadb7c76c1a18ec958f5df699ac1f5` | `splinter-linux/splinter` + 同 `assets/` |
| `splinter-mac.tar.gz` | 11,825,962 B | `690cc89b51b441e352181575cac37de02a7b13b33d6396dd174576566b53a716` | `Splinter.app/`（ad-hoc 签名，`codesign --verify` 通过，`CFBundleShortVersionString=v1.0.0-rc1`）+ 同 `assets/` |

- 包内未含 `steam_api64.dll` / `libsteam_api.so`（本机无 SDK；发布时用 `STEAM_WIN_DLL=` / `STEAM_LINUX_SO=` 从 Steamworks SDK 注入，见 `tools/steam/README.md`）。
- 校验和文件：`dist/smash-rc/SHA256SUMS.txt`（`dist/` 已 gitignore，需保留本机或随上传留档）。

## 6. 热修演练（1.0.1 流程，本地演练，非真实发布）

在 `/tmp/fox-hotfix` 独立 clone 上按 `docs/RELEASE-RUNBOOK.md` 第 5 节完整走了一遍：

1. `git checkout v1.0.0-rc1 && git switch -c hotfix/1.0.1`
2. 做一处文档级提交（`c3df3cc splinter 1.0.1 (drill): documentation-only hotfix`，避免伪造代码 bug），打标签 `v1.0.1`
3. `git describe --tags` → `v1.0.1`；用 `-X buildinfo.Version=v1.0.1 -X buildinfo.App=splinter` 构建 → `splinter v1.0.1  go1.25.2 darwin/arm64`
4. 回归测试 `TestDebugUnlockAllAchievements` / `TestEveryAchievementHasTriggerSite` 通过
5. 演练结论：标签 → 构建 → 版本号 → 测试链路可用；**真实 1.0.1（含 SteamPipe 上传与 Steam 客户端验证）待上线后按同一流程人工执行**。主仓库未创建 `v1.0.1` 标签。

## 7. 待人工处理（本机无法完成，不得视为已验收）

- **Steamworks 后台**：注册 AppID（正式版 + Demo）、上传 RC 包到 `beta` 分支、Steam 客户端下载实测（成就弹窗 / 云存档同步 / 排行榜上传查看 / Overlay / 手柄 / 分辨率 / 10 语言）。
- **真机**：Windows 10/11（≥3 台）、macOS（≥2 台，含 Intel 若覆盖）、Steam Deck / Linux（≥1 台）解压启动、1080p 60 FPS 基准、1280×800 不拉伸；macOS Developer ID 硬签 + Apple 公证（`SIGN=... make splinter-mac` + `xcrun notarytool`）。
- **外测 / Playtest**：30–50 人 10 天，收集崩溃/卡关/看不懂/手感/帧率/存档异常；据人类通过率做最后一轮调参（3-1 藤影初生机器人 8/20 下限、1-1 与 3-3 奖牌阈值偏松是重点）；每关人类通过率 ≥60%（第 1 章 ≥85%）。
- **真实 3 小时渲染 soak**（三平台挂机，含音频与 Overlay）。
- **商店页终审**：10 语言逐字校对、截图与实机一致、系统需求与最低配置一致、IARC 问卷提交、隐私政策与 EULA 填入后台；发售时间排到具体小时（建议 10:00 PT / 北京 20:00–22:00，以后台为准）。
- **媒体 key、定档公告、T-0 发布、T+1..T+30 监控与热修真实发布、T+30 复盘**（用 `docs/RELEASE-RUNBOOK.md` 第 7 节复盘表）。

## 8. 出口 DoD 状态（对应 `docs/PLAN-STEAM.md` 第 4 期）

| DoD 项 | 本机证据 | 状态 |
| --- | --- | --- |
| 上线 72h 无 P0 崩溃、评测 ≥70% | soak / 机器人 / 成就全绿 | **待上线后人工观测** |
| 三平台商店包可下载安装启动、云存档同步 | RC 三包 + SHA256 + 本机 mac 包 `-version` / `-unlock` 冒烟通过 | 包已备，**Steam 客户端实测待人工** |
| 24 成就全解锁、排行榜可上传查看 | `TestDebugUnlockAllAchievements` + `-unlock all` + 静态审计通过 | 本机部分完成，**Steam 客户端实测待人工** |
| 许可证 / 隐私 / EULA / 评级齐全 | `docs/COMPLIANCE.md`、游戏内制作名单 10 语言、`CREDITS.md` | 本机部分完成，**IARC 提交与后台填写待人工** |
| 1.0.1 / 1.0.2 补丁流程走过一次 | 第 6 节 1.0.1 本地演练完成 | 演练完成，**真实发布待人工** |
---

## 附：打磨后重打 `v1.0.0-rc2`（2026-12-17）

发售后手感/画面打磨提交 `b14ed5b` 之后重打三包（`make splinter-rc`，版本 `v1.0.0-rc2`）：

- `splinter-win64.zip` `9aab048b6c9fe2b1139e82c0f1142eea19432e84829fe32a9fe5f2279cf0d580`
- `splinter-linux.tar.gz` `969abca465695eb4b8011ff5cf58140f9bd2b818695009443de5f2a7b1d1d780`
- `splinter-mac.tar.gz` `83ce8b49053bb26eddfa181e94dd4375a2b4b09dd2b8604350ca6aa9511aa50a`

`make check` 全绿（72 包 / 952 测试）、机器人 40 关 × 20 次 PASS、商店截图/胶囊图/成就图与 30s/60s 预告片已按新画面重采（`dist/smash-p3/`）。上面第 1–8 节记录的 `v1.0.0-rc1`（`9f04d1f`）哈希作为封版基线保留。
