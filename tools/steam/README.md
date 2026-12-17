# SteamPipe 上传说明（Splinter · 碎光）

VDF 模板在 `tools/steam/`，都是**占位符**：把 `APPID`、`DEPOTID_*` 替换成 Steamworks 后台里的真实编号。

| 平台 | 模板 | 产物目录（先跑对应 make） |
| --- | --- | --- |
| Windows 64-bit | `app_build_win64.vdf` + `depot_build_win64.vdf` | `dist/splinter-win64/`（`make splinter-win`） |
| Linux 64-bit / Steam Deck | `app_build_linux.vdf` + `depot_build_linux.vdf` | `dist/splinter-linux/`（`make splinter-linux`） |
| macOS | `app_build_mac.vdf` + `depot_build_mac.vdf` | `dist/splinter-mac/`（`make splinter-mac` 后把 `Splinter.app` 拷进去） |

### 试玩版（Demo，独立 AppID）

| 平台 | 模板 | 产物目录（先跑对应 make） |
| --- | --- | --- |
| Windows 64-bit | `app_build_demo_win64.vdf` + `depot_build_demo_win64.vdf` | `dist/splinter-demo-win64/`（`make splinter-demo-win`） |
| Linux 64-bit | `app_build_demo_linux.vdf` + `depot_build_demo_linux.vdf` | `dist/splinter-demo-linux/`（`make splinter-demo-linux`） |
| macOS | `app_build_demo_mac.vdf` + `depot_build_demo_mac.vdf` | `dist/splinter-demo-mac/`（`make splinter-demo-mac`，含 `Splinter Demo.app`） |

Demo 的占位符是 `DEMO_APPID` 与 `DEMO_DEPOTID_{WIN64,LINUX,MAC}`（不要和正式版 AppID/DepotID 混用）；
Demo AppID 在 Steamworks 后台单独申请，商店页通过审核后才能上传。

## 步骤

1. **构建带 Steam 的二进制**：`make splinter-win` / `splinter-linux` / `splinter-mac` 默认都带 `-tags steam`。
   `internal/steam` 用 purego 动态加载 `steam_api64.dll` / `libsteam_api.so` / `libsteam_api.dylib`；
   找不到库或 Steam 客户端没开时会自动退化成 noop，单机照常能玩。
   Windows 包请从 Steamworks SDK 的 `redistributable_bin/win64/steam_api64.dll` 拷进
   `dist/splinter-win64/`（不要提交到 git）。Linux 放 `libsteam_api.so`；macOS 放
   `Splinter.app/Contents/MacOS/libsteam_api.dylib`（并在 Steamworks 上传设置里把 dylib 设为可执行）。
2. **先传 beta 分支**：`app_build_*.vdf` 里 `"setlive" "beta"` 已经写好。
   `steamcmd +login <account> +run_app_build $(pwd)/tools/steam/app_build_win64.vdf +quit`
   到 Steam 客户端 → 属性 → 测试版 → 选 `beta`，从一台**没装过开发环境**的机器干净下载安装。
3. **通过后再推默认分支**：Steamworks 后台 → SteamPipe → 构建 → 把该构建设为默认（或把 `setlive` 改空/`default` 重新上传）。
4. **云存档**：Steamworks 后台为 `Splinter` 开启 Auto-Cloud（或 Steam Cloud），
   路径填 `progress.json`、`record.json`、`settings.json`（Windows 是 `%APPDATA%\splinter\`，
   macOS 是 `~/Library/Application Support/splinter/`，Linux 是 `~/.config/splinter/`）。
   游戏自身在每次写入前留 `.bak`，云冲突时以 Steam 下载到的文件为准，坏文件自动回退 `.bak`。
5. **排行榜**：后台按 `internal/steam/catalog.go` 的说明建两个排行榜板
   `STAT_BEST_ENDLESS`（整数成绩，保留最大值）与每日 `daily_YYYYMMDD`（运行时 `FindLeaderboard` 找不到时跳过，
   离线成绩留在 `progress.json` 的 `pending_scores` 队列里，最多 24 条）。
6. **成就**：把 `internal/steam/catalog.go` 里 24 条 `API` / `Title` / `Desc` 填进 Steamworks 成就表，
   API 名必须一字不差。
7. **Overlay**：Steam 初始化成功后会自动挂 Overlay；在 Win / Deck / Mac 上各试一次 Shift+Tab，
   如果某平台不生效，记录到 `docs/BUGS.md` 并在商店页不承诺。
