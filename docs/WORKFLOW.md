# 分支工作流：引擎是模板，游戏是分支

这个仓库只用一个 git 仓库、三种角色的分支：

| 分支 | 角色 | 内容 |
| --- | --- | --- |
| `main` | **引擎模板** | `pkg/`、`cmd/`、引擎侧 `internal/`、`examples/hello`、引擎文档、`make check` 门禁 |
| `ember` | 游戏分支 | `main` + `examples/ember`（《余烬擂台》Ember Ring）+ 它自己的文档/打包目标/基线 |
| `splinter` | 游戏分支 | `main` + `examples/smash`（《碎光》Splinter）+ `internal/steam`、`internal/storeart` + 商店文档/发布流/基线 |
| `smash` | 历史存档 | 拆分前「main + Ember + Splinter」的合并分支，`v1.0.0-rc1`/`rc2` 标签指向它，不再开发 |

## 铁律

1. **`main` 上不放任何一款游戏**：没有 `examples/ember`，没有 `examples/smash`，
   没有游戏的商店素材、成就表、打包目标。`main` 上唯一能跑的 demo 是 `examples/hello`。
2. **游戏分支不往 `main` 合并**。游戏分支是单向的：它从 `main` 拿引擎改进，不把游戏代码送回去。
3. **引擎改进先落 `main`**。在游戏分支上写代码时如果发现某个东西"应该引擎来做"
   （比如 `internal/demohost` 少一个钩子、`pkg/audio` 的增益不对），
   把那份改动抽出来提交到 `main`（单独一个 commit，只碰引擎文件 + 必要时 `examples/hello`），
   再在游戏分支上 `git merge main` 或 `git cherry-pick <sha>`。
4. **门禁跟着模板走**：`make check`（fmt / vet / arch / test / doccheck / democheck / i18ncheck / stability）
   在三个分支上都必须绿。`doccheck` 会核对 `docs/STATUS.md` 里的包数/测试数/行数/基线数/MCP 工具数，
   数字不对它会**点名到行**，照着改就行。

## 日常：引擎改了，游戏分支怎么同步

```bash
git switch main
# 改引擎，make check 绿了以后
git commit -am "engine: ..."

git switch splinter
git merge main            # 多数时候自动合完；冲突几乎只会出现在
                          # internal/demos/demos.go、Makefile、docs/STATUS.md
make check                # 合完再跑一遍门禁
```

三处常冲突的文件，约定好各自的"领地"，冲突就好解：

| 文件 | 模板（main）的版本 | 游戏分支的版本 = 模板 + |
| --- | --- | --- |
| `internal/demos/demos.go` | `hello` 一行 + `hello` 一条基线 | 游戏自己的一行注册 + 自己的基线行 |
| `Makefile` | 引擎目标，`EXAMPLE ?= ./examples/hello` | 游戏目标段（`splinter-*` / Ember 的 `app`/`dmg`/...），`EXAMPLE` 指向游戏 |
| `docs/STATUS.md` | 模板数字 | 游戏分支自己的数字（跑 `make doccheck` 按提示改） |
| `README.md` | 模板首页 | 游戏分支首页（介绍这款游戏） |

## 开一个新游戏

```bash
git switch -c mygame main
go run ./cmd/fox-new -name mygame            # examples/mygame/{main.go,game/game.go} + 注册表一行
# ……写游戏……
# internal/demos/demos.go 的 shots 表加一行，make baseline 收下第一张基线
make check                                   # 按 doccheck 提示把 STATUS.md 的数字改对
git push -u origin mygame
```

游戏分支上要加的东西：

- `examples/<name>/`（代码、素材、它的 `README.md`）
- `internal/demos/demos.go`：注册行 + 基线行（`shots`）
- `docs/img/baselines/<name>*.png`：基线图（`make baseline` 生成）
- `Makefile`：这个游戏自己的打包/截图/验收目标（模板目标不要改坏）
- `docs/`：这款游戏的商店、发布、合规文档放在这里；`docs/STATUS.md`/`README.md` 换成这款游戏的版本
- `.github/workflows/<name>.yml`（可选）：游戏分支专属的发布流（参考 `splinter` 分支的 `splinter.yml`）
- 若游戏需要引擎 `internal/` 里的东西（比如 Steam 桥），**要么**在游戏分支上按 `internal/` 放
  （同模块内 `internal/` 可被 `examples/...` 直接 import，现在的 `splinter` 就是这样），
  **要么**先把它提升成 `pkg/` 落 `main` 再合进来。两种都行，别悄悄改 `main` 上别人的文件。

## 发版与标签

| 东西 | 打在哪 | 例子 |
| --- | --- | --- |
| 引擎里程碑 | `main` | `engine/v0.21.0`、`v0.1.0-skeleton`、`demos-freeze` |
| 游戏发版 | 游戏分支 | `v1.0.0-rc1`、`v1.0.0-rc2`（在旧的合并历史上）、将来的 `v1.0.0` 在 `splinter` 上 |

`main` 上的 `ci.yml` 在 PR 和 push 到 `main` 时跑 Linux 门禁；
游戏分支自己的 workflow 监听自己的分支名。

## 为什么不是一个游戏一个仓库（独立 Go module）？

现在不拆多仓库，是因为拆了要先还三笔债，而这三笔债对单个仓库的分支模型毫无必要：

1. `internal/demohost`（`Host`/`UIHost`、抓帧、暂停/设置页）和 `internal/steam`（Steam 桥）
   是 `internal/`，Go 规定别的 module 不能 import。先得把它们挪成 `pkg/demohost`、`pkg/steam`。
2. `internal/demos` 注册表和 `internal/captureall`/`headlesscheck`/`doccheck` 都假设
   "引擎和游戏同一个 module、一次 `make check` 全过"；拆开后每个游戏要自带一套门禁。
3. 引擎还在高频迭代（一个 `pkg/` 的签名说改就改），同仓库里合并 `main` 是一条命令；
   跨仓库要 `go.work`/`replace` 版本对表，对现在只有两个游戏的情况是纯负担。

什么时候该拆：某一款游戏要独立发版节奏、要给别人用而对方不想拿整个引擎仓库、或者第三个游戏出现时。
那时候的顺序是：把 `internal/demohost`/`internal/steam` 提升为 `pkg/`（落 `main` 并标 STABILITY 级别）→
新建独立仓库 `git subtree split` 出游戏分支 → 游戏仓库 `go.mod` 写 `require github.com/frank-515/fox-engine`
+ `replace ../fox-engine`（本地）或版本号（CI）。在那之前，**一个仓库、模板在 main、游戏在分支**就是正确形状。