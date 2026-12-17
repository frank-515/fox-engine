# 分支工作流：引擎是模板，游戏是分支

这个仓库只用一个 git 仓库、三种角色的分支：

| 分支 | 角色 | 内容 |
| --- | --- | --- |
| `main` | **引擎 + 模板**（既是可被外部 `go get` 的库，也是开新游戏的模板） | `pkg/`（含 `pkg/demohost`、`pkg/steam`）、`cmd/`、引擎侧 `internal/`、`examples/hello`、引擎文档、`make check` 门禁 |
| `ember` | 游戏分支 | `main` + `examples/ember`（《余烬擂台》Ember Ring）+ 它自己的文档/打包目标/基线 |
| `splinter` | 游戏分支 | `main` + `examples/smash`（《碎光》Splinter）+ `internal/storeart` + 商店文档/发布流/基线 |
| `smash` | 历史存档 | 拆分前「main + Ember + Splinter」的合并分支，`v1.0.0-rc1`/`rc2` 标签指向它，不再开发 |

## 铁律

1. **`main` 上不放任何一款游戏**：没有 `examples/ember`，没有 `examples/smash`，
   没有游戏的商店素材、成就表、打包目标。`main` 上唯一能跑的 demo 是 `examples/hello`。
2. **游戏分支不往 `main` 合并**。游戏分支是单向的：它从 `main` 拿引擎改进，不把游戏代码送回去。
3. **引擎改进先落 `main`**。在游戏分支上写代码时如果发现某个东西"应该引擎来做"
   （比如 `pkg/demohost` 少一个钩子、`pkg/audio` 的增益不对），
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
- 游戏要用的通用能力直接 import `pkg/`：`pkg/demohost`（无头宿主、抓帧、暂停/设置/存档页）和
  `pkg/steam`（Steamworks 薄封装，`-tags steam`）已经在 `main` 上。只有这款游戏自己才用的东西
  （比如《碎光》的 `internal/storeart`）才按 `internal/` 放游戏分支。

## 发版与标签

| 东西 | 打在哪 | 例子 |
| --- | --- | --- |
| 引擎里程碑 | `main` | `engine/v0.21.0`、`v0.1.0-skeleton`、`demos-freeze` |
| 游戏发版 | 游戏分支 | `v1.0.0-rc1`、`v1.0.0-rc2`（在旧的合并历史上）、将来的 `v1.0.0` 在 `splinter` 上 |

`main` 上的 `ci.yml` 在 PR 和 push 到 `main` 时跑 Linux 门禁；
游戏分支自己的 workflow 监听自己的分支名。

## 两种集成方式都通

1. **外部项目 import 引擎**：新游戏是独立 Go module，`go.mod` 里写
   `require github.com/frank-515/fox-engine v0.0.0` + `replace github.com/frank-515/fox-engine => ../fox-engine`
   （本地），然后 `import "github.com/frank-515/fox-engine/pkg/engine"` 等。`pkg/demohost`、`pkg/steam`、
   `pkg/headless` 都在 `pkg/` 下，外部可 import；`internal/` 是仓库自己的工具（门禁、打包、商店素材），
   不承诺给外部用。步骤和最小示例见 `docs/INTEGRATION.md`。
2. **模板仓库起步**：`git switch -c mygame main`（或 fork 后改 remote），
   `go run ./cmd/fox-new -name mygame`，在同一个仓库里开发，`make check` 一条命令跑全部门禁。

### 版本与标签

- 根 module 就是 `github.com/frank-515/fox-engine`，`main` 分支即引擎库。
- 引擎里程碑 tag 打在 `main` 上，用 `v0.x.y`（引擎还在 0.x；`v1.0.0` 留给"API 冻结"那一天）。
- 游戏发版 tag 打在游戏分支上，带名字前缀避免和引擎 tag 抢 `vX.Y.Z`：`splinter/v1.0.0-rc3`、
  `ember/v0.1.0`。旧历史里的 `v1.0.0-rc1`/`rc2`（在 `smash` 分支）保持不动，当历史看。
- 外部项目没打 tag 之前，可以 `go get github.com/frank-515/fox-engine@main` 或某个 commit；
  `replace` 指向本地路径永远可用，不需要推送。

### 什么时候该拆成多仓库

某款游戏要独立发版节奏、或者别人想只用引擎而不想看游戏代码时：`git subtree split` 出游戏分支 →
新仓库 `go.mod` 写 `require github.com/frank-515/fox-engine`。因为 `pkg/demohost`/`pkg/steam` 已经提升，
剩下要搬的只有 `internal/demos` 注册表和 `internal/` 里的门禁工具。在那之前，**一个仓库、模板在 main、
游戏在分支**就是正确形状。
