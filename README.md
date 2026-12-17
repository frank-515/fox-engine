# Fox Engine

A small, modular 2D/3D game engine for Go, built on [Ebitengine](https://ebitengine.org).

> Status: **one game, not seven demos**. Everything in this repository now exists
> to ship one thing — **《余烬擂台》Ember Ring**, a top-down arena fighter in a lit
> stone hall — and the other six capability demos (top-down shooter, platformer,
> settings lab, enchantment table, crate playground, 3D showcase) are gone: tag
> `demos-freeze` still has them. What that buy-in produced: a **two-layer
> presenter** (the world slides by a sub-pixel remainder, the interface never
> does — that is the difference between a gliding camera and a shivering HUD),
> **solids with one anchor** (`Box` and `Taper` are both centred, so "stand it on
> the floor" is `y = -h/2` everywhere and nowhere is a `Scale(1,-1,1)`), and a
> headless acceptance suite that drives the actual game instead of a sampler of
> demos. Per-item evidence: [docs/ACCEPTANCE.md](docs/ACCEPTANCE.md).

![Ember Ring: the fox in a lit stone hall, braziers throwing pools of light, hounds closing in](docs/img/baselines/ember.png)

![The same engine on the third map: the tomb, three hounds, a fire wall](docs/img/baselines/ember-tomb.png)

## What this is

An engine library plus the one game that keeps it honest. The engine stays thin;
capabilities come as modules you opt into.

```go
cam := camera.New(480, 270)
rd := render.New(cam)      // sprites pushed during Draw, sorted and blitted

eng := engine.New(engine.Config{Title: "Fox Shooter", Width: 480, Height: 270})
eng.Add(newWorld(cam, rd), rd, debug.New())
if err := eng.Run(); err != nil {
    log.Fatal(err)
}
```

Dependencies are wired by hand and passed as constructor arguments; the engine
registers modules, it does not own them.

## Quick start

```bash
make run      # the game: Ember Ring, a real window, arrow keys and space
make build    # the one binary this repository ships: dist/ember
make app dmg  # dist/Ember Ring.app and dist/Ember Ring.dmg, ad-hoc signed
```

`WASD` / arrows move, `J` attacks, `K` dashes, `L` throws fire, `I` swaps form,
`Enter` starts, `Esc` pauses (the pause screen lives on the interface layer, like
every other piece of text), `F10` settings, `F11` fullscreen, `F1` frame panel,
`F2` wireframe, `F3` state sections.

The Makefile is the same thing one target at a time:

```bash
make test      # the unit tests
make arch      # the layering check, uncached (it shells out to `go list`)
make race      # same tests under the race detector (needs Xcode's linker)
make check     # fmt-check + vet + arch + test + doccheck + democheck + i18ncheck + stability
make visreg    # compare fresh captures against the three committed baselines
make baseline  # refresh those baselines
make shot      # renders one frame to dist/capture/ and exits
make headless  # drives the game with no window: JSON commands on stdin
make headless-check # the acceptance checks: determinism, input, frames, window parity
make soak      # 3000 frames, fails if memory climbs
make mcp       # serves the MCP bridge on stdio, for an AI assistant
make trailer   # records the 30-second promo (needs swift; ~5 minutes)
make bench     # rigid body benchmarks at the engine's performance target
make lint      # needs golangci-lint installed
```

## What works today

| Area | State |
| --- | --- |
| Three-phase loop (Update / FixedUpdate / Render) | done, with alpha interpolation |
| Fixed 60Hz accumulator + time scale (pause, hitstop, slow motion) | done |
| Module registry with per-phase priorities | done |
| 480x270 logical canvas, integer scaling, letterboxing | done |
| Typed event bus, delivered once per frame | done |
| Per-frame timing stats + debug overlay | done |
| Sprite renderer: layer + depth (`y`) sorting, culling, pivots, rotation, tint | done ([ADR-0002](docs/adr/0002-immediate-mode-draw-queue.md)) |
| Camera: zoom, level bounds, smooth follow, screen shake, pick/unproject | done |
| Chinese/Japanese/Korean text with cached glyphs (Fusion Pixel 12px) | done |
| Debug wireframe layer (boxes, lines, crosses) | done, `F2` |
| AI development bridge: MCP server, 50 tools in 11 providers | done, [docs/MCP.md](docs/MCP.md) |
| Headless mode: invisible window, JSON commands, frames byte-identical to the window | done, [docs/HEADLESS.md](docs/HEADLESS.md) |
| Frame capture and inspection: PNG, zoom, colour sampling, scene dump | done, `fox_frame` / `fox_zoom` / `fox_pixels` / `fox_scene` |
| Extending the bridge: `Provider` in Go, `mcp/tasks.json` for commands | done |
| ECS over donburi: deferred destroy, `Position`/`Velocity`/`Name`, `Flush` at frame end | done, [docs/SUBSYSTEMS.md](docs/SUBSYSTEMS.md) |
| Input: actions mapped to keys **and** pad buttons, injectable source, device auto-switch | done |
| Physics: six layers + Sensor channel, axis-separated sliding, `Enter/Stay/Exit` contacts, 1.16 ms/step at 1300 bodies | done ([ADR-0003](docs/adr/0003-ecs-and-physics.md)) |
| Assets: `manifest.json`, scene load/unload with refcounts, hot reload by fsnotify (61 ms) with mtime polling as fallback | done, [docs/ASSETS.md](docs/ASSETS.md) |
| Atlas packer (`internal/atlasgen`) and `.pak` container with SHA-256 checksums (`pkg/pak`) | done |
| Prefabs: code builder + JSON number overrides, reloadable at runtime | done, [docs/GAMEPLAY.md](docs/GAMEPLAY.md) |
| Attributes: named numbers with change subscriptions (death is an event, not an `if`) | done |
| Particles: deterministic pool, framerate-independent drag, drops oldest when full | done |
| Impact: hitstop, white flash, camera shake, floating damage numbers | done ([ADR-0005](docs/adr/0005-gameplay-feedback.md)) |
| Audio: WAV/OGG/MP3 decoded by content sniffing, named clips, BGM cross-fade, mute, `nil` backend for headless runs | done |
| UI: one API — `ui.Scene` holds a tree of `ui.Node`, children carry parent-relative rects, layout runs per frame | done, `pkg/ui` (D-192) |
| UI controls: panel, label, button, toggle, slider, option row, list, slot, progress bar, separator, sprite — plus modal subtrees, drag-and-drop, inertia scrolling, tooltips, toasts, keyboard navigation | done |
| UI chrome kept apart from controls: window bars, close boxes, scrim, tooltip and drag ghost live behind one `Chrome` interface a game can replace | done, `pkg/ui/chrome.go` |
| UI skins as tokens: one `Theme` struct (16 colours + 6 metrics), three presets (dark, light, ember), swap at runtime | done, `ui.Themes()` |
| Floating windows: draggable by the title bar, raised on press, clipped bodies, close boxes, children follow | done |
| Item slots: hover, click, drag out, drop in, exchanged on drop — the Minecraft shape | done |
| Widgets over the protocol: `ui` / `click` / `hover` / `drag` / `scroll` / `type`, listed by name and tree depth, hit by coordinate | done, `fox_headless_ui` / `_click` / `_hover` / `_drag` / `_scroll` / `_type` |
| Tilemaps: Tiled `.tmx` → plain data, culled renderer, flip flags, object layers | done, package + tests (first game use lands with the platformer) |
| Dependency audit with a written ledger of what is in and what is out | done, [docs/DEPENDENCIES.md](docs/DEPENDENCIES.md) |
| Sprite animation: clip table + player (idempotent `Play`, speed, non-looping end) | done, `pkg/anim` |
| One-way platforms, slopes and step assist; sub-stepped movement that cannot tunnel | done, `pkg/physics` |
| Level transitions: fade out → release → load → fade in | done, `pkg/scene` |
| Save files: atomic write, "missing" and "corrupt" told apart | done, `pkg/save` |
| Parallax backgrounds: multi-layer, tileable, pixel-aligned | done, `pkg/parallax` |
| Box2D rigid bodies: stacks, ramps, joints, hit events, solver wireframe | done, `pkg/physics/box2d` (pure Go, no cgo) |
| Cameras: orthographic **and** isometric (2:1) with free rotation and zoom | done, `pkg/camera` |
| Pixel snapping so a smoothly following camera cannot make the art shimmer | done, `render.Snap` |
| Simple 3D: `Box`/`Plane`/`Taper`/OBJ meshes, perspective + orbit camera, directional light, backface cull, near clip, adaptive subdivision, painter sort, texture batching, billboards | done, `pkg/gfx3d` (27 tests) |
| 3D anywhere a rectangle is: the same `World.Draw(dst, rect, cam)` fills the screen or an 110×94 UI turntable (`ui.Custom` + `OnDraw`) | done |
| Text that wraps: UAX #14 breaks from go-text, Chinese kinsoku (`。` never opens a line, `（` never closes one), a face chain for fallback, and `Has`/`Missing` so a missing glyph is reported rather than hidden | done, `pkg/text` (`Wrap`, `DrawSpans`, `WithFallback`) |
| Virtualised data: variable-height `Rows` (prefix sums, binary-search hit test, pixel scrolling) and `Grid` (cells are arithmetic, not nodes) — 1000 rows touch at most a dozen | done, `pkg/ui` (`Rows`, `Grid`, `Field`) |
| Layout helpers instead of hand-written rects: nine anchors + `Place`, `VBox`/`HBox` flows, `Theme.Inset` | done, `pkg/ui/layout.go` |
| Visual regression: three baselines compared pixel by pixel, all three the game | done, `make visreg` |
| The game plays itself headlessly and the report is judged: waves, kills, damage taken, boss phases | done, `make headless-check`, `-duel` |
| `-race` on the whole tree (Xcode SDK + a checkptr exception for the Box2D port) | done, `make race` |
| Font subsetting: 7.3 MB → 741 KB, `game.pak` 324 KB | done, `make font` |

## Design in one screen

- **ECS** via [donburi](https://github.com/yohamta/donburi), wrapped in `pkg/ecs`
  only as far as deferred destruction and three agreed components — the renderer
  still does not depend on it (ADR-0002, ADR-0003)
- **Physics** has two backends behind separate doorways: `pkg/physics.Space` is an
  AABB space with six layers (platformer feel), `pkg/physics/box2d` is Box2D v3
  through the `RigidWorld` interface (stacks, joints). A game picks one; neither
  knows about the other (ADR-0003, D-146)
- **Three-phase loop**: `Update` / `FixedUpdate` (fixed 60 Hz) / `Render` (with alpha interpolation), see [ADR-0001](docs/adr/0001-three-phase-loop.md)
- **One loop, two entrances**: Ebiten's tick, or `engine.Step` called by a script; the headless host is the
  second entrance, not a second renderer (D-152, D-157)
- **Modular**: every subsystem implements `Init` / `Update` / `FixedUpdate` / `Draw` as needed and registers itself
- **Layered dependencies**, enforced twice: `internal/archtest` (`go test`) and `.golangci.yml` (depguard);
  a toolkit is always wrapped, so its types stop at the package boundary (`pkg/ui`, `pkg/tilemap`, `pkg/audio`)
- **Nine direct dependencies**, each written down in [docs/DEPENDENCIES.md](docs/DEPENDENCIES.md) before it was added
- **Camera-level projections**: top-down, side and single-screen share one orthographic
  camera, and isometric is that same camera with `Projection = Iso` — one `matrix()`,
  so drawing and picking cannot disagree

## Documentation

| File | Content |
| --- | --- |
| [docs/STATUS.md](docs/STATUS.md) | Where the engine is now, what is missing, and the four candidate next steps |
| [docs/ACCEPTANCE.md](docs/ACCEPTANCE.md) | Every round, what was done, the evidence, the command to re-run |
| [PLAN.md](PLAN.md) | Roadmap, architecture, milestones, dependency list |
| [docs/DECISIONS.md](docs/DECISIONS.md) | Every locked-in decision and why |
| [docs/adr/](docs/adr/) | Architecture decision records: [three-phase loop](docs/adr/0001-three-phase-loop.md), [draw queue](docs/adr/0002-immediate-mode-draw-queue.md), [ECS and physics](docs/adr/0003-ecs-and-physics.md), [assets](docs/adr/0004-asset-pipeline.md), [gameplay and impact](docs/adr/0005-gameplay-feedback.md), [ecosystem and dependencies](docs/adr/0006-ecosystem.md) |
| [docs/SUBSYSTEMS.md](docs/SUBSYSTEMS.md) | ECS, input and physics: APIs, layers, contact rules, measured numbers |
| [docs/ASSETS.md](docs/ASSETS.md) | Manifest, atlas, `.pak`, loader and hot reload |
| [docs/OPERATOR.md](docs/OPERATOR.md) | The AI operator instead of a visual editor: F3 as text, live state, content documents by path, crash bundles |
| [docs/STORY.md](docs/STORY.md) | Animation events and blending, zones, the action language, dialogue: how to write content, and the eight traps that cost real time |
| [docs/GAMEPLAY.md](docs/GAMEPLAY.md) | Prefabs, attributes, particles, feedback, audio: APIs and measured numbers |
| [docs/DEPENDENCIES.md](docs/DEPENDENCIES.md) | Every direct dependency, where it is used, and the eight candidates that were rejected |
| [docs/MCP.md](docs/MCP.md) | The MCP bridge: tools, security model, capture contract |
| [docs/HEADLESS.md](docs/HEADLESS.md) | The headless mode: why an invisible window, the commands, the checks, the traps |

## Requirements

- Go 1.25+ (Ebitengine v2.10.7 requires 1.25.0)
- No CGO

## License

MIT.
