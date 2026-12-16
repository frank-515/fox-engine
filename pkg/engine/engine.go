// Package engine is the facade of Fox Engine: it owns the main loop, the
// logical canvas, the clock and the module registry. Everything else is a
// module that plugs into it.
//
//	eng := engine.New(engine.Config{Title: "Fox Shooter", Width: 480, Height: 270})
//	eng.Add(scene.New(), render.New(), input.New())
//	if err := eng.Run(); err != nil { log.Fatal(err) }
package engine

import (
	"fmt"
	"log"
	"sort"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/frank-515/fox-engine/pkg/core"
)

// Engine composes modules and runs the Ebiten loop.
type Engine struct {
	cfg     Config
	clock   *core.Clock
	bus     *core.Bus
	screen  *Screen
	stats   *FrameStats
	ctx     *Ctx
	modules []Module

	inits   []Initializer
	updates []Updater
	fixeds  []FixedUpdater
	draws   []Drawer

	prepared bool
	last     time.Time
}

// New creates an engine with the given configuration. Zero fields fall back to
// defaults (480x270 logical, 3x window, 60 TPS, 1/60 fixed step).
func New(cfg Config) *Engine {
	cfg = cfg.withDefaults()
	clock := core.NewClock(cfg.FixedStep)
	bus := core.NewBus()
	screen := NewScreen(cfg.Width, cfg.Height)
	stats := &FrameStats{}

	e := &Engine{
		cfg:    cfg,
		clock:  clock,
		bus:    bus,
		screen: screen,
		stats:  stats,
	}
	e.ctx = &Ctx{
		Config: cfg,
		Clock:  clock,
		Events: bus,
		Screen: screen,
		Frame:  stats,
	}
	return e
}

// Add registers modules. Order of the arguments does not matter; priority
// decides the order inside each phase.
func (e *Engine) Add(modules ...Module) *Engine {
	e.modules = append(e.modules, modules...)
	if e.prepared {
		// Late additions are sorted and initialised on the next frame.
		e.prepared = false
	}
	return e
}

// Ctx exposes the shared context, mostly for tests and tooling.
func (e *Engine) Ctx() *Ctx { return e.ctx }

// Config exposes the resolved configuration.
func (e *Engine) Config() Config { return e.cfg }

// Run configures the window and blocks until the game exits.
func (e *Engine) Run() error {
	ebiten.SetWindowTitle(e.cfg.Title)
	ebiten.SetWindowSize(e.cfg.Width*e.cfg.WindowScale, e.cfg.Height*e.cfg.WindowScale)
	if !e.cfg.DisableResize {
		ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	}
	ebiten.SetTPS(e.cfg.TPS)
	ebiten.SetVsyncEnabled(!e.cfg.DisableVsync)

	e.last = time.Now()
	return ebiten.RunGame(&gameLoop{engine: e})
}

// phases is the per-phase view of the registered modules.
type phases struct {
	inits   []Initializer
	fixeds  []FixedUpdater
	updates []Updater
	draws   []Drawer
}

// classify sorts modules by priority (ties broken by name) and buckets them by
// the optional interfaces they implement. It is pure so it can be unit tested
// without a graphics context.
func classify(modules []Module) (phases, error) {
	var p phases

	sorted := make([]Module, len(modules))
	copy(sorted, modules)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Priority() == sorted[j].Priority() {
			return sorted[i].Name() < sorted[j].Name()
		}
		return sorted[i].Priority() < sorted[j].Priority()
	})

	seen := make(map[string]bool, len(sorted))
	for _, m := range sorted {
		if seen[m.Name()] {
			return p, fmt.Errorf("engine: duplicate module name %q", m.Name())
		}
		seen[m.Name()] = true

		if v, ok := m.(Initializer); ok {
			p.inits = append(p.inits, v)
		}
		if v, ok := m.(FixedUpdater); ok {
			p.fixeds = append(p.fixeds, v)
		}
		if v, ok := m.(Updater); ok {
			p.updates = append(p.updates, v)
		}
		if v, ok := m.(Drawer); ok {
			p.draws = append(p.draws, v)
		}
	}
	return p, nil
}

// prepare sorts modules into phases and runs their Init once. It happens on the
// first frame rather than in Run, because allocating Ebiten images before the
// game loop starts is not allowed.
func (e *Engine) prepare() error {
	p, err := classify(e.modules)
	if err != nil {
		return err
	}
	e.inits, e.fixeds, e.updates, e.draws = p.inits, p.fixeds, p.updates, p.draws

	e.screen.ensure()
	for _, m := range e.inits {
		if err := m.Init(e.ctx); err != nil {
			return fmt.Errorf("engine: init %T: %w", m, err)
		}
	}
	log.Printf("engine: %d modules ready | logical %dx%d | %d TPS | fixed step %.4fs",
		len(e.modules), e.cfg.Width, e.cfg.Height, e.cfg.TPS, e.cfg.FixedStep)
	e.prepared = true
	return nil
}

// gameLoop is the adapter between Ebiten's two callbacks and the engine's
// three phases.
type gameLoop struct {
	engine *Engine
}

func (l *gameLoop) Update() error {
	e := l.engine
	if !e.prepared {
		if err := e.Prepare(); err != nil {
			return err
		}
		e.last = time.Now()
	}

	now := time.Now()
	raw := now.Sub(e.last).Seconds()
	e.last = now

	if _, err := e.Step(raw); err != nil {
		return err
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}
	return nil
}

func (l *gameLoop) Draw(screen *ebiten.Image) {
	e := l.engine

	e.Render()

	start := time.Now()
	e.screen.Present(screen)
	e.stats.PresentMS = millis(time.Since(start))
}

// Prepare sorts the modules into phases and runs their Init once. It is
// idempotent, and it happens on the first frame rather than in Run because
// allocating Ebiten images before the game loop starts is not allowed.
//
// Run calls it for you. It is public so a harness that drives the engine by hand
// — a headless test host, a replay, a benchmark — can say "set the world up now"
// instead of "call Step and hope".
func (e *Engine) Prepare() error {
	if e.prepared {
		return nil
	}
	return e.prepare()
}

// Step advances the world by one frame: tick the clock, run every fixed update
// the tick asks for, run every update, close the frame and publish the events
// gathered during it. It returns how many fixed steps ran.
//
// dt is the wall-clock delta of this frame. Zero or negative means "one fixed
// step", which is what a harness wants: with Config.Deterministic the delta is
// always the fixed step anyway, so frame N is reproducible.
//
// Step does not draw and does not present. Call Render for the logical frame,
// and Present through the Screen if there is a window.
func (e *Engine) Step(dt float64) (int, error) {
	if err := e.Prepare(); err != nil {
		return 0, err
	}
	if dt <= 0 {
		dt = e.clock.FixedStep
	}
	if e.cfg.Deterministic {
		// A constant delta: no real-time jitter, so frame N is always the same
		// state. The stats still record the real wall-clock delta.
		e.clock.Tick(e.clock.FixedStep)
	} else {
		e.clock.Tick(dt)
	}

	start := time.Now()
	steps := 0
	for e.clock.NextStep() {
		for _, m := range e.fixeds {
			m.FixedUpdate(e.ctx, e.clock.FixedStep)
		}
		steps++
	}
	e.stats.FixedMS = millis(time.Since(start))

	start = time.Now()
	for _, m := range e.updates {
		m.Update(e.ctx)
	}
	e.stats.UpdateMS = millis(time.Since(start))

	e.clock.EndFrame()

	// Events published during this frame become visible only after every
	// update ran, so handlers never observe a half-updated world.
	core.Flush(e.bus)

	e.stats.Steps = e.clock.Steps
	e.stats.TotalSteps = e.clock.TotalSteps
	e.stats.Record(dt)
	return steps, nil
}

// Render clears the logical canvas, lets every drawing module push into it and
// returns it. The buffer belongs to the engine: copy it (or encode it) before
// the next Render.
func (e *Engine) Render() *ebiten.Image {
	if err := e.Prepare(); err != nil {
		return nil
	}
	e.screen.Clear()

	start := time.Now()
	for _, m := range e.draws {
		m.Draw(e.ctx, e.screen.Buf)
	}
	e.stats.DrawMS = millis(time.Since(start))

	return e.screen.Buf
}

// Buffer returns the logical canvas without drawing anything into it.
func (e *Engine) Buffer() *ebiten.Image { return e.screen.Buf }

// Layout reports the real window size, because the engine does its own integer
// scaling in Screen.Present.
func (l *gameLoop) Layout(outsideWidth, outsideHeight int) (int, int) {
	return outsideWidth, outsideHeight
}

func millis(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}
