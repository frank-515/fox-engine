# Fox Engine

A small, modular 2D game engine for Go, built on [Ebitengine](https://ebitengine.org).

> Status: **phase 1 — skeleton** (`v0.1.0-skeleton`). The engine runs, draws and
> interpolates; most subsystems are still ahead. See [PLAN.md](PLAN.md).

## What this is

A reusable engine library, not a game. The engine stays thin; capabilities come
as modules that you opt into.

```go
eng := engine.New(engine.Config{Title: "Fox Shooter", Width: 480, Height: 270})
eng.Add(newPlayer(), debug.New())
if err := eng.Run(); err != nil {
	log.Fatal(err)
}
```

## Quick start

```bash
make run     # launches examples/topdown
make test    # unit tests + the layering architecture test
make check   # format, vet, test
make lint    # needs golangci-lint installed
```

`WASD` / arrows move the square, `F1` toggles the debug panel, `Esc` quits.

## What works today

| Area | State |
| --- | --- |
| Three-phase loop (Update / FixedUpdate / Render) | done, with alpha interpolation |
| Fixed 60Hz accumulator + time scale (pause, hitstop, slow motion) | done |
| Module registry with per-phase priorities | done |
| 480x270 logical canvas, integer scaling, letterboxing | done |
| Typed event bus, delivered once per frame | done |
| Per-frame timing stats + debug overlay | done |
| Layering rules (core is a leaf, subsystems independent) | enforced by `go test` and depguard |
| ECS, rendering, physics, assets, UI, audio | phase 2 onward |

## Design in one screen

- **ECS** via [donburi](https://github.com/yohamta/donburi) — arrives in phase 2
- **Three-phase loop**: `Update` / `FixedUpdate` (fixed 60 Hz) / `Render` (with alpha interpolation), see [ADR-0001](docs/adr/0001-three-phase-loop.md)
- **Modular**: every subsystem implements `Init` / `Update` / `FixedUpdate` / `Draw` as needed and registers itself
- **Layered dependencies**, enforced twice: `internal/archtest` (`go test`) and `.golangci.yml` (depguard)
- **Camera-level projections**: top-down, side and single-screen share one orthographic
  camera; isometric, free and raycast views are adapters, not core branches

## Documentation

| File | Content |
| --- | --- |
| [PLAN.md](PLAN.md) | Roadmap, architecture, milestones, dependency list |
| [docs/DECISIONS.md](docs/DECISIONS.md) | Every locked-in decision and why |
| [docs/adr/](docs/adr/) | Architecture decision records |

## Requirements

- Go 1.25+ (Ebitengine v2.10.7 requires 1.25.0)
- No CGO

## License

TBD.
