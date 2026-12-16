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

	"github.com/frank515/fox-engine/pkg/core"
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
		if err := e.prepare(); err != nil {
			return err
		}
		e.last = time.Now()
	}

	now := time.Now()
	raw := now.Sub(e.last).Seconds()
	e.last = now

	if e.cfg.Deterministic {
		// A constant delta: no real-time jitter, so frame N is always the same
		// state. The stats still record the real wall-clock delta.
		e.clock.Tick(e.clock.FixedStep)
	} else {
		e.clock.Tick(raw)
	}

	start := time.Now()
	for e.clock.NextStep() {
		for _, m := range e.fixeds {
			m.FixedUpdate(e.ctx, e.clock.FixedStep)
		}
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
	e.stats.Record(raw)

	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}
	return nil
}

func (l *gameLoop) Draw(screen *ebiten.Image) {
	e := l.engine

	e.screen.Clear()

	start := time.Now()
	for _, m := range e.draws {
		m.Draw(e.ctx, e.screen.Buf)
	}
	e.stats.DrawMS = millis(time.Since(start))

	start = time.Now()
	e.screen.Present(screen)
	e.stats.PresentMS = millis(time.Since(start))
}

// Layout reports the real window size, because the engine does its own integer
// scaling in Screen.Present.
func (l *gameLoop) Layout(outsideWidth, outsideHeight int) (int, int) {
	return outsideWidth, outsideHeight
}

func millis(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}
