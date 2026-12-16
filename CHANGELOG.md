# Changelog

All notable changes to Fox Engine. Phases follow `PLAN.md`.

## [Unreleased]

## [v0.1.0-skeleton] - 2026-12-16

First runnable skeleton. The point of this phase is to prove the loop and the
module contract, not to draw a game.

### Added
- `pkg/engine`: facade, module registry with per-phase priorities, three-phase
  main loop (`Update` / `FixedUpdate` / `Render`), lazy initialisation.
- `pkg/engine`: fixed-size logical canvas with integer scaling, centring and
  letterboxing (`FitCanvas`), plus `ToLogical` for future mouse picking.
- `pkg/engine`: per-frame statistics (FPS, phase timings, fixed-step count,
  120-frame FPS history).
- `pkg/core`: `Clock` with fixed step accumulator, time scale (pause, hitstop,
  slow motion), clamped frame delta and a step-count ceiling.
- `pkg/core`: typed publish/subscribe event bus, delivering once per frame after
  all updates, with cascades deferred to the next frame.
- `pkg/debug`: overlay with frame timings, alpha, scale; toggle with `F1`.
- `examples/topdown`: drive a square with WASD/arrows on the fixed clock, drawn
  with alpha interpolation; publishes an event on canvas edges to exercise the bus.
- `internal/archtest`: import-graph tests enforcing the layering rules.
- `.golangci.yml` (depguard mirror of the arch tests), `Makefile`, `.gitignore`.
- `docs/adr/0001-three-phase-loop.md`.

### Notes
- No CGO: Ebitengine v2.10.7 builds a plain binary on macOS arm64.
- Chinese text rendering is not wired yet; the overlay uses Ebiten's built-in
  ASCII bitmap font on purpose so phase 1 needs zero external assets.
