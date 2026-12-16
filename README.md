# Fox Engine

A small, modular 2D game engine for Go, built on [Ebitengine](https://ebitengine.org).

> Status: **planning** (v0.0.0). No code yet — see [PLAN.md](PLAN.md).

## What this is

A reusable engine library, not a game. The engine stays thin; capabilities come
as modules that you opt into.

```go
eng := engine.New(engine.Config{Title: "Fox Shooter", Width: 480, Height: 270})
eng.Add(core.New(), render.New(), input.New(), physics.New(), assets.New())
eng.Run(scene.NewTopDown())
```

## Design in one screen

- **ECS** via [donburi](https://github.com/yohamta/donburi)
- **Three-phase loop**: `Update` / `FixedUpdate` (fixed 60 Hz) / `Render` (with alpha interpolation)
- **Modular**: every subsystem implements `Init` / `Update` / `Draw` and registers itself
- **Layered dependencies**, enforced with `depguard`: `core` never imports upward
- **Camera-level projections**: top-down, side and single-screen share one orthographic
  camera; isometric, free and raycast views are adapters, not core branches

## Docs

| File | Content |
| --- | --- |
| [PLAN.md](PLAN.md) | Roadmap, architecture, milestones, dependency list |
| [docs/DECISIONS.md](docs/DECISIONS.md) | Every locked-in decision and why |

## Requirements

- Go 1.25+ (Ebitengine v2.10.7 requires 1.25.0)

## License

TBD.
