# ADR-0003 — ECS 用 donburi，物理先自写 Space，box2d 挂在同一个接口之后

- 日期：2026-12-16
- 状态：已采纳（P3）

## 背景

P3 要交付「动作映射 + 输入方案自动切换、`physics.World` 接口 + box2d 实现 + 轻量 AABB、
六层 + Sensor、Enter/Stay/Exit 事件、固定步 + 插值」。三件事同时压进来，而且互相牵连：

1. ECS 用 donburi 是问卷里定下的（D-09，理由：写法接近 Unity）。
2. box2d 需要开 CGO，用户接受了代价（D-16）。但本机的 Command Line Tools 链接器和
   macOS SDK 不匹配，任何 cgo 链接都会 `tapi error: malformed file`——Ebiten 不需要
   cgo 所以引擎本身能跑，box2d 一进来就会先把构建打断。
3. 用户另一条硬约束是「依赖的引入必须先让用户决定」。box2d 具体用哪个库
   （`oliverbestmann/box2d-go` 纯 Go，还是已停更的 `ByteArena/box2d`）还没拍板。

## 决策

- **ECS**：`pkg/ecs` 是 donburi 的薄包装，只管三件 donburi 本身不提供的事：延迟销毁
  （`Destroy` 记账，`Flush` 在帧末真正移除）、`Position`/`Velocity`/`Name` 三个约定组件、
  以及 `Pos/SetPos/NameOf` 这类消除样板代码的助手。组件身份用包级变量（`CTPosition`），
  避免同一个类型被注册两次。
- **物理**：先自写 `pkg/physics`，纯 Go、零依赖、可测。它**不是**刚体模拟器：没有旋转、
  没有堆叠求解、没有关节。它有六层 + 独立 Sensor 通道、轴分离的 AABB 滑动、均匀网格宽筛、
  Enter/Stay/Exit 事件队列。API 按「以后能被 box2d 实现替换」的形状设计：`Space` 只管
  `Add/Remove/Body/Move/Step/Overlap/Each`，接触是 `Contact{Kind, A, B}`。
- **box2d**：等用户选型后再加一个**适配器**（同一套方法签名，内部转发给 box2d），游戏代码
  不需要改。P3 的验收「角色撞墙不穿模、子弹打中敌人收到事件」由自写实现满足。

## 为什么不是「先做接口，再写两个实现」

用户明确说过「不要开发太多」。P3 写一份能跑的实现 + 一份测试，比写一个抽象接口加一个空
壳实现更省，也更早暴露真实问题（下面这两条就是自写实现逼出来的）：

- **接触需要 epsilon**。滑动解算把身体停在「刚好贴着」墙的位置，严格的重叠判定永远看不到
  这堵墙，`Enter` 一次都不会来。加 `contactEpsilon = 0.05px` 的接触余量后，贴着墙是 `Stay`，
  第一次贴上才是 `Enter`。
- **性能是网格问题，不是数学问题**。第一版 `resolveAxis` 对全场 `order` 全扫描，
  1300 体 + 1000 子弹一步 23.4ms；改成「按位移扩张后的矩形去网格取邻居」后 5.1ms；
  再把接触收集的双 map 改成交换复用、候选缓冲复用，降到 1.16ms/step（预算 4ms）。

## 后果

- 好：P3 的全部验收项现在就能验，且不依赖 cgo；`pkg/physics` 有完整单测（含 1300 体性能
  用例），box2d 接进来时这些测试可以直接当契约测试。
- 代价：六层 + Sensor 的语义由我们自己定义（见 `docs/SUBSYSTEMS.md`），切到 box2d 时需要写一层
  层/遮罩映射，而不是直接用 box2d 的 category/maskGroup。
- 代价：`Space` 没有旋转体。等距视图（P7）如果需要斜置碰撞盒，要么用轴对齐近似，要么由
  box2d 适配器补上。
