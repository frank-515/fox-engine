# Fox Engine

A small, modular 2D game engine for Go, built on [Ebitengine](https://ebitengine.org).

> Status: **phase 5 — gameplay & impact** (`v0.7.0-gameplay`): prefabs, attributes,
> particles, hitstop/flash/damage numbers, WAV audio. Before that: render, the
> **MCP bridge** (`v0.3.0` / `v0.4.0`) that lets an AI read the code, build it and
> look at a rendered frame, physics (`v0.5.0`) and the asset pipeline (`v0.6.x`).
> Isometric and free cameras are still ahead. See [PLAN.md](PLAN.md).

![Phase 5 demo: a crate flashing white as a bullet lands, sparks and a damage number](docs/img/phase5-fx.png)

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
make run     # launches examples/topdown
make test    # unit tests + the layering architecture test
make race    # same, with the race detector (needs a working cgo link; see Makefile)
make shot    # renders one frame to dist/capture/ and exits
make atlas   # re-packs examples/topdown/assets/images/actors into one sheet
make pak     # packs the asset directory into dist/game.pak
make shot-pak # renders a frame from the packed build (dist/capture-pak/)
make shot-fx  # renders the first frame with a live hitstop, sparks and a number
make run-prod # runs the demo straight out of dist/game.pak
make mcp     # serves the MCP bridge on stdio, for an AI assistant
make check   # format, vet, test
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
| AI development bridge: MCP server, 19 tools in 8 providers | done, [docs/MCP.md](docs/MCP.md) |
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
| UI: ebitenui wrapper, theme from the game's own font, centred menus with keyboard + mouse | done ([ADR-0006](docs/adr/0006-ecosystem.md)) |
| Tilemaps: Tiled `.tmx` → plain data, culled renderer, flip flags, object layers | done, package + tests (first game use lands with the platformer) |
| Dependency audit with a written ledger of what is in and what is out | done, [docs/DEPENDENCIES.md](docs/DEPENDENCIES.md) |
| box2d physics adapter (`oliverbestmann/box2d-go`, chosen, not wired) | next, own phase |

## Design in one screen

- **ECS** via [donburi](https://github.com/yohamta/donburi), wrapped in `pkg/ecs`
  only as far as deferred destruction and three agreed components — the renderer
  still does not depend on it (ADR-0002, ADR-0003)
- **Physics** is an AABB space with six layers, not a rigid-body engine; box2d
  (`oliverbestmann/box2d-go`, pure Go, chosen) is meant to slot in behind the same
  `Space` methods (ADR-0003)
- **Three-phase loop**: `Update` / `FixedUpdate` (fixed 60 Hz) / `Render` (with alpha interpolation), see [ADR-0001](docs/adr/0001-three-phase-loop.md)
- **Modular**: every subsystem implements `Init` / `Update` / `FixedUpdate` / `Draw` as needed and registers itself
- **Layered dependencies**, enforced twice: `internal/archtest` (`go test`) and `.golangci.yml` (depguard);
  a toolkit is always wrapped, so its types stop at the package boundary (`pkg/ui`, `pkg/tilemap`, `pkg/audio`)
- **Eight direct dependencies**, each written down in [docs/DEPENDENCIES.md](docs/DEPENDENCIES.md) before it was added
- **Camera-level projections**: top-down, side and single-screen share one orthographic
  camera; isometric, free and raycast views are adapters, not core branches

## Documentation

| File | Content |
| --- | --- |
| [docs/STATUS.md](docs/STATUS.md) | Where the engine is now, what is missing, and the four candidate next steps |
| [PLAN.md](PLAN.md) | Roadmap, architecture, milestones, dependency list |
| [docs/DECISIONS.md](docs/DECISIONS.md) | Every locked-in decision and why |
| [docs/adr/](docs/adr/) | Architecture decision records: [three-phase loop](docs/adr/0001-three-phase-loop.md), [draw queue](docs/adr/0002-immediate-mode-draw-queue.md), [ECS and physics](docs/adr/0003-ecs-and-physics.md), [assets](docs/adr/0004-asset-pipeline.md), [gameplay and impact](docs/adr/0005-gameplay-feedback.md), [ecosystem and dependencies](docs/adr/0006-ecosystem.md) |
| [docs/SUBSYSTEMS.md](docs/SUBSYSTEMS.md) | ECS, input and physics: APIs, layers, contact rules, measured numbers |
| [docs/ASSETS.md](docs/ASSETS.md) | Manifest, atlas, `.pak`, loader and hot reload |
| [docs/GAMEPLAY.md](docs/GAMEPLAY.md) | Prefabs, attributes, particles, feedback, audio: APIs and measured numbers |
| [docs/DEPENDENCIES.md](docs/DEPENDENCIES.md) | Every direct dependency, where it is used, and the eight candidates that were rejected |
| [docs/MCP.md](docs/MCP.md) | The MCP bridge: tools, security model, capture contract |

## Requirements

- Go 1.25+ (Ebitengine v2.10.7 requires 1.25.0)
- No CGO

## License

TBD.
