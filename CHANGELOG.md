# Changelog

All notable changes to Fox Engine. Phases follow `PLAN.md`.

## [Unreleased]

## [v0.3.0-mcp] - 2026-12-16

Phase 2.5 — the AI bridge. No engine feature is added here; instead the engine
becomes something an AI assistant can develop against: read, edit, build, test,
inspect git, and look at a real rendered frame.

### Added
- `cmd/fox-mcp` + `internal/mcpserver`: a hand-written Model Context Protocol
  server (JSON-RPC 2.0 over newline-delimited stdio) with ten tools —
  `fox_status`, `fox_tree`, `fox_read`, `fox_write`, `fox_grep`, `fox_go`,
  `fox_git`, `fox_frame`, `fox_scene`, `fox_docs`. See `docs/MCP.md`.
- `fox_frame` returns the framebuffer as an `image/png` content block, so a model
  can see the game instead of guessing. `fox_scene` returns the same frame as
  text: camera, renderer counters, timings and the resolved draw order.
- `pkg/render`: `Sprite.Name` (debug label), `Renderer.TrackLastFrame` and
  `Renderer.Snapshot()` returning `[]SpriteInfo` — plain data, JSON-serialisable,
  off by default so a normal run allocates nothing extra.
- `examples/topdown/capture.go` (`dev.capture`, priority 1200): `FOX_CAPTURE=<dir>`
  plus `FOX_CAPTURE_FRAME=<n>` writes `frame.png` and `scene.json`, then exits.
  Waits for one second of game clock before writing so the FPS figure is real.
- `Makefile`: `mcp`, `shot`, `race` targets; `export CGO_ENABLED ?= 0`.
- `docs/MCP.md`, `.mcp.json` project config, and tests for the protocol layer,
  path confinement, every read-only tool and the capture summary.

### Changed
- `engine.Config`: `Resizable` / `Vsync` became `DisableResize` / `DisableVsync`,
  so the zero value means "on". The old pair defaulted to off while the comments
  claimed on, which left vsync disabled and spun the loop at six figures of FPS.
- `FrameStats.Record` ignores deltas below 1 ms: Ebiten calls `Update` several
  times within microseconds at startup, and folding those in poisoned the
  smoothed estimate for hundreds of frames.
- `examples/topdown/game.go` names its sprites (`fox`, `crate`, `moss`) so scene
  dumps are readable.
- `examples/topdown/shot.go` replaced by `capture.go`: one code path, two
  artefacts, and a JSON contract instead of a bare PNG.

### Notes
- No new dependencies. The MCP protocol was written by hand rather than pulling
  an SDK; the reasoning is in `docs/MCP.md`.
- On this machine `CGO_ENABLED=0` is required: the Command Line Tools linker
  rejects the macOS 27.2 SDK's `libresolv.tbd` (`tapi error: malformed file`).
  Ebiten does not need cgo on macOS, so the Makefile exports it.
- `internal/mcpserver` duplicates `sceneDump` as `sceneFile` on purpose: the
  layering test forbids importing `examples/`. The JSON keys are the contract.

## [v0.2.0-render] - 2026-12-16

Phase 2 — drawing correctly. 200+ sprites with per-frame depth sorting, a camera
that follows and shakes, Chinese text, and a wireframe debug layer.

### Added
- `pkg/core`: `Vec2` and `Rect` as the single vocabulary for world geometry, plus
  the `Transform` interface (world→canvas matrix + visible rect) so renderers can
  consume a camera without importing `pkg/camera`.
- `pkg/render`: immediate-mode sprite queue sorted by `(Layer, SortY, push
  order)`, stable so equal keys never flicker; view-rectangle culling with 4px
  padding; per-frame `Queued` / `Drawn` / `Culled` counters. See ADR-0002.
- `pkg/render`: `Sprite` with sub-rectangle source, pivot (`Origin`), non-uniform
  scale, rotation around the pivot, flipping, tint, layer and depth key; exact
  world AABB for culling and wireframes (rotation-aware).
- `pkg/camera`: orthographic camera with zoom, level-bounds clamping that centres
  instead of fighting when the view is larger than the level, half-life smooth
  follow (frame-rate independent), decaying sinusoidal shake, `ScreenToWorld` /
  `WorldToScreen`.
- `pkg/text`: TrueType/OpenType loading (file, `fs.FS`, reader, bytes) on top of
  Ebiten's `text/v2` shaper, so glyphs are rasterised and cached by the engine —
  Chinese, Japanese and Korean work as soon as the font covers them. Measure,
  aligned draw, per-line spacing.
- `pkg/debugdraw`: world-space wireframe layer (rect, line, cross) stroked after
  sprites, toggle with `F2`.
- `examples/topdown`: 900×400 level, 200 crates plus ground decals on layer -1,
  a procedurally drawn fox, camera follow + bounds + shake on wall hits, Chinese
  HUD sized to its text, `F1` overlay, `F2` wireframes.
- `examples/topdown/shot.go`: `FOX_SHOT=out.png` renders one finished frame to a
  PNG and exits, so the visual acceptance criteria can be checked without a human.
- Bundled Fusion Pixel 12px proportional (zh_hans) with its OFL licence in
  `examples/topdown/assets/fonts/`; embedded into the demo binary via `go:embed`.
- Tests: camera geometry/bounds/smoothing/shake, sprite bounds (origin, scale,
  flip, rotation), queue ordering and stability, scene-level depth ordering, font
  loading and cmap coverage of the Chinese glyphs the demo uses.

### Changed
- The ECS (donburi) moved from phase 2 to phase 3: the renderer needed a draw
  queue, not an entity store, and physics is where entities first earn their
  keep. ADR-0002 records the reasoning.
- Batching is delegated to Ebiten: sprites sorted by layer and depth still share
  a texture, so consecutive draws merge. Hand-written batching belongs with the
  atlas tool in phase 4.

### Notes
- `golang.org/x/image` became a direct dependency, used only by the font coverage
  test (Ebitengine already required it transitively).
- The demo binary grows to ~21 MB because the 7 MB font is embedded; phase 4
  moves it into the packed asset pipeline.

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
