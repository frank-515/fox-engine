# Fox Engine

A small, modular 2D game engine for Go, built on [Ebitengine](https://ebitengine.org).

> Status: **phase 19 — portable** (`v0.19.0-portable`). The engine now ships the
> things that make it someone else's problem to use: **MIT licence**, **CI that
> gates a pull request** (format, vet, tests, doc numbers, demo registry, build,
> plus a scaffold round trip) with the GPU jobs on a macOS nightly, and one
> command — `go run ./cmd/fox-new -name hello` — that writes **two files** and
> registers a playable demo. Internally, the UI layer's six per-kind switches
> collapsed into one **behaviour table** (`pkg/ui/kind.go`), and the architecture
> test's two long-standing blind spots are now explicit, reasoned allow-edges.
> Five demos prove "general": a top-down shooter, a side-view platformer, a
> settings/chat lab, an enchantment table and a 3D fox showcase, built on the same
> packages with no shared gameplay code. Every one of them is also drivable
> headlessly, by name and by coordinate. Per-item evidence:
> [docs/ACCEPTANCE.md](docs/ACCEPTANCE.md).

![The platformer demo: a fox on a sloped ramp with grass caps, parallax hills behind](docs/img/baselines/platformer.png)

![The 3D showcase: a fox statue on a lit plinth in a hall, with a light panel, an exhibit list and a turntable preview](docs/img/baselines/diorama.png)

![The chat page: a log whose messages wrap and clip, an input row with a send button, a 200-row contact list and a 216-cell bag grid](docs/img/baselines/uilab-chat.png)

## What this is

A reusable engine library, not a game. The engine stays thin; capabilities come
as modules that you opt into.

```go
cam := camera.New(480, 270)
rd := render.New(cam)      // sprites pushed during Draw, sorted and blitted at 500
cam.Bounds = core.R(0, 0, 900, 400)
cam.Follow = true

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
go run ./cmd/fox                       # the picker: one window, every demo, Enter to play
go run ./cmd/fox list                  # every demo, its directory, what it is
go run ./cmd/fox run diorama -menu     # start one, flags passed through
go run ./cmd/fox launcher              # ~/Desktop/fox-launcher: double-clickable .command files + index.html
```

Every one of those opens a real window. A hidden window is opt-in only
(`FOX_HIDDEN=1`, or a capture via `FOX_CAPTURE`) and the run says so on stderr
when it happens — "no window appeared" and "there is no window" must not look
the same from the outside.

`fox launcher` is the "one entry point" answer for a person at this machine: a
browser cannot start a process, so each card in the generated `index.html`
corresponds to a `.command` file that Finder opens on double-click — including
`fox-menu.command`, the picker, which is the one to double-click first. Regenerate
anything time the demo table changes; the files carry the absolute repository
path and fail loudly if the repository moved.

The Makefile is the same thing one flag at a time:

```bash
make run     # launches examples/topdown
make run-platformer # launches examples/platformer (the side-view demo)
make run-crates     # launches the Box2D sandbox (solver wireframe on F2)
make run-uilab      # launches the UI demo (tabs, sliders, toggles, dialog)
make shot-ui        # renders the UI demo's three pages and its dialog
make run-enchant    # launches the enchantment-table demo (floating windows, slots, drag)
make shot-enchant   # renders it four ways: table, bag, settings, light skin
make run-diorama    # launches the 3D showcase: orbit camera, lit statue, OBJ crate, turntable UI
make shot-diorama   # renders it three ways: hall, title, crate exhibit
make arch    # the layering check, uncached (it shells out to `go list`)
make test    # the unit tests
make race    # same, with the race detector (needs a working cgo link; see Makefile)
make shot    # renders one frame to dist/capture/ and exits
make atlas   # re-packs examples/topdown/assets/images/actors into one sheet
make pak     # packs the asset directory into dist/game.pak
make shot-pak # renders a frame from the packed build (dist/capture-pak/)
make shot-fx  # renders the first frame with a live hitstop, sparks and a number
make run-prod # runs the demo straight out of dist/game.pak
make mcp     # serves the MCP bridge on stdio, for an AI assistant
make headless      # drives the demos with no window: JSON commands on stdin
make headless-check # 155 acceptance checks: determinism, input, widgets, byte-identical frames
make check   # format, vet, layering, test, doc numbers, demo registry
make visreg  # compare fresh captures against the fourteen committed baselines
make baseline # refresh those baselines
make playtest # let the demo play itself, then judge the report
make bench   # rigid body benchmarks at the engine's performance target
make font    # re-cut the CJK font (needs fonttools; see docs/ACCEPTANCE.md)
make lint    # needs golangci-lint installed
```

`WASD` / arrows move the fox, `Space` fires, `M` mutes, `F5` force-reloads every
asset, `F1` toggles the frame panel, `F2` toggles the wireframe layer, `Esc` quits.
Walk into a wall to feel the shake. Edit any png under
`examples/topdown/assets/` while it runs and the sprite changes within a quarter
second — that is [docs/ASSETS.md](docs/ASSETS.md).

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
| AI development bridge: MCP server, 48 tools in 10 providers | done, [docs/MCP.md](docs/MCP.md) |
| Headless mode: invisible window, 27 commands, 28 MCP tools, frames byte-identical to the window | done, [docs/HEADLESS.md](docs/HEADLESS.md) |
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
| Welcome demo (`examples/uilab`): a settings screen with four pages (audio, image, keys, chat), a confirmation dialog and live readouts | done, `make run-uilab` |
| Fourth demo (`examples/enchant`): an enchantment table — two slots, three priced options, a scrolled bag, a settings window with live skin swap | done, `make run-enchant` |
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
| Fifth demo (`examples/diorama`): a fox showcase — hall, lit statue, OBJ crate, ember billboards, light panel, exhibit list with live preview | done, `make run-diorama` |
| Text that wraps: UAX #14 breaks from go-text, Chinese kinsoku (`。` never opens a line, `（` never closes one), a face chain for fallback, and `Has`/`Missing` so a missing glyph is reported rather than hidden | done, `pkg/text` (`Wrap`, `DrawSpans`, `WithFallback`) |
| Virtualised data: variable-height `Rows` (prefix sums, binary-search hit test, pixel scrolling) and `Grid` (cells are arithmetic, not nodes) — 1000 rows touch at most a dozen | done, `pkg/ui` (`Rows`, `Grid`, `Field`) |
| Layout helpers instead of hand-written rects: nine anchors + `Place`, `VBox`/`HBox` flows, `Theme.Inset` | done, `pkg/ui/layout.go` |
| Visual regression: nine baselines compared pixel by pixel, three of them the enchant demo in two skins | done, `make visreg` |
| Automated playtest: a bot plays 300 frames, thresholds judge the report | done, `make playtest` |
| `-race` on the whole tree (Xcode SDK + a checkptr exception for the Box2D port) | done, `make race` |
| Font subsetting: 7.3 MB → 741 KB, `game.pak` 324 KB | done, `make font` |
| Second demo (`examples/platformer`), zero asset files, same engine packages | done |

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
| [docs/ACCEPTANCE.md](docs/ACCEPTANCE.md) | The twelve gaps and the shimmer/clipping fixes: what was done, the evidence, the command to re-run |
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
| [docs/HEADLESS.md](docs/HEADLESS.md) | The headless mode: why an invisible window, the 21 commands, the 75 checks, the traps |

## Requirements

- Go 1.25+ (Ebitengine v2.10.7 requires 1.25.0)
- No CGO

## License

TBD.
