// Package engine is the facade of Fox Engine: it owns the main loop, the
// logical canvas, the clock and the module registry. Everything else is a
// module that plugs into it.
//
//	eng := engine.New(engine.Config{Title: "Fox Shooter", Width: 480, Height: 270})
//	eng.Add(scene.New(), render.New(), input.New())
//	if err := eng.Run(); err != nil { log.Fatal(err) }
package engine

import (
	"errors"
	"fmt"
	"log"
	"runtime/debug"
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
	draws   []drawOrdered

	prepared bool
	last     time.Time

	// frozen stops the world from advancing while still letting frames be drawn.
	// A capture uses it to pin "frame N" exactly: with vsync off, a loaded machine
	// can run several updates between two draws, so "the first draw at frame >= N"
	// would photograph frame N+2 and a baseline would flap.
	frozen bool
	// quit is set by Quit and honoured at the top of the next frame. A widget's
	// Press callback cannot return ebiten.Termination — it returns nothing — so a
	// pause menu's "exit" row needs a way to say "stop" that the loop can hear.
	quit bool

	// inited is keyed by module name (classify has already proved the names are
	// unique). A module that was initialised is never initialised again, even if
	// another module is added later, and even if its own Init failed.
	inited map[string]bool
	// order is every module Close has to reach, in Init order. It is not
	// e.modules: a module may be registered and never initialised, and then it
	// owns nothing to release.
	order []Module
	// prepErr is sticky: a broken Init is reported once, not retried every frame.
	prepErr error
	// failErr is a sticky failure from a module's Update or Draw, usually a
	// recovered panic. Once it is set the engine stops doing work.
	failErr error
	closed  bool
}

// errClosed is what Step returns after Close.
var errClosed = errors.New("engine: closed")

// New creates an engine with the given configuration. Zero fields fall back to
// defaults (480x270 logical, 3x window, 60 TPS, 1/60 fixed step, StylePixel), so
// an existing program keeps the picture it had; a game that is not pixel art
// sets Style: engine.StyleSmooth.
func New(cfg Config) *Engine {
	cfg = cfg.withDefaults()
	clock := core.NewClock(cfg.FixedStep)
	bus := core.NewBus()
	screen := NewScreen(cfg.Width, cfg.Height)
	screen.Style = cfg.Style
	stats := &FrameStats{}

	e := &Engine{
		cfg:    cfg,
		clock:  clock,
		bus:    bus,
		screen: screen,
		stats:  stats,
		inited: make(map[string]bool),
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
	err := ebiten.RunGame(&gameLoop{engine: e})
	// Esc and the close button are how a player leaves. That is not a failure,
	// and a game that treats it as one exits with status 1 and a log line.
	if errors.Is(err, ebiten.Termination) {
		err = nil
	}
	if cerr := e.Close(); err == nil {
		err = cerr
	}
	return err
}

// Close releases everything the modules hold — file handles, watchers, audio
// voices — in reverse Init order, then empties the event bus. It is safe to call
// more than once, and safe to call on an engine that never ran.
//
// One module's error does not stop the others: every Close runs, and the errors
// come back joined.
func (e *Engine) Close() error {
	if e.closed {
		return nil
	}
	e.closed = true

	var errs []error
	for i := len(e.order) - 1; i >= 0; i-- {
		m := e.order[i]
		c, ok := m.(Closer)
		if !ok {
			continue
		}
		if err := c.Close(); err != nil {
			errs = append(errs, fmt.Errorf("engine: close %s: %w", m.Name(), err))
		}
	}
	e.order = nil
	e.inited = make(map[string]bool)
	e.prepared = false
	e.bus.Reset()
	return errors.Join(errs...)
}

// Err reports the sticky failure that stopped the engine: a failed Init, or a
// panic recovered from Update or Draw. It is nil while the engine is healthy.
func (e *Engine) Err() error {
	if e.failErr != nil {
		return e.failErr
	}
	return e.prepErr
}

// phases is the per-phase view of the registered modules.
type phases struct {
	// mods is every module in priority order, so prepare can walk modules and
	// still see their identity (an Initializer alone has no Name).
	mods    []Module
	inits   []Initializer
	fixeds  []FixedUpdater
	updates []Updater
	draws   []drawOrdered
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

	p.mods = sorted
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
			p.draws = append(p.draws, drawOrdered{v})
		}
	}
	// Draw order is its own sort: see DrawOrder. Stable, by name on ties, for the
	// same reason as above — a baseline may not depend on slice order.
	sort.SliceStable(p.draws, func(i, j int) bool {
		pi, pj := p.draws[i].drawPriority(), p.draws[j].drawPriority()
		if pi == pj {
			return p.draws[i].drawName() < p.draws[j].drawName()
		}
		return pi < pj
	})
	return p, nil
}

// drawOrdered is a Drawer plus the order it draws in, so one sort can serve both
// modules that override the order and modules that do not.
type drawOrdered struct{ Drawer }

func (d drawOrdered) drawPriority() int {
	if o, ok := d.Drawer.(DrawOrder); ok {
		return o.DrawPriority()
	}
	return d.Drawer.(Module).Priority()
}

func (d drawOrdered) drawName() string { return d.Drawer.(Module).Name() }

// prepare sorts modules into phases and runs their Init once. It happens on the
// first frame rather than in Run, because allocating Ebiten images before the
// game loop starts is not allowed.
func (e *Engine) prepare() error {
	if e.closed {
		return errClosed
	}
	if e.prepErr != nil {
		return e.prepErr
	}
	p, err := classify(e.modules)
	if err != nil {
		e.prepErr = err
		return err
	}
	e.inits, e.fixeds, e.updates, e.draws = p.inits, p.fixeds, p.updates, p.draws

	e.screen.ensure()
	for _, m := range p.mods {
		if _, ok := m.(Initializer); !ok {
			continue
		}
		if e.inited[m.Name()] {
			continue
		}
		// Recorded before Init runs. A module that fails halfway still holds
		// whatever it opened, so Close has to reach it.
		e.inited[m.Name()] = true
		e.order = append(e.order, m)
		if err := m.(Initializer).Init(e.ctx); err != nil {
			e.prepErr = fmt.Errorf("engine: init %T: %w", m, err)
			return e.prepErr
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

	// A menu that asked to quit is honoured before the frame does any work: half a
	// frame of movement after "exit" was pressed is the kind of detail a player
	// reads as the game fighting them.
	if e.quit {
		return ebiten.Termination
	}

	if _, err := e.Step(raw); err != nil {
		return err
	}
	// F11 is the one key every desktop player presses without being told: it is in
	// every game, it means "fullscreen", and a windowed first run that ignores it
	// reads as broken. It is checked before the quit key so a player hammering
	// keys does not close the game while trying to fill the screen.
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		if FullscreenToggle != nil {
			FullscreenToggle()
		} else {
			ebiten.SetFullscreen(!ebiten.IsFullscreen())
		}
	}
	if !e.cfg.NoQuitKey && inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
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

// Freeze stops the world where it is. Step becomes a no-op that keeps drawing
// the same state, so a screenshot taken later is still a screenshot of this
// frame. There is no Thaw: a frozen engine is a photograph, and a game that
// wants to pause keeps stepping with a zero time scale instead.
func (e *Engine) Freeze() { e.frozen = true }

// Quit asks the loop to end on the next frame. It is the hook a pause menu needs:
// a widget's Press callback returns nothing, and os.Exit from a UI callback skips
// every Close, so a menu that exits that way leaks the audio device and drops the
// save it just wrote.
//
// Outside Run the flag is readable through Quitting, which is how a headless test
// asserts "the exit row works" without exiting anything.
func (e *Engine) Quit() { e.quit = true }

// Quitting reports whether Quit was called.
func (e *Engine) Quitting() bool { return e.quit }

// Frozen reports whether the world has been frozen.
func (e *Engine) Frozen() bool { return e.frozen }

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
func (e *Engine) Step(dt float64) (steps int, err error) {
	if e.closed {
		return 0, errClosed
	}
	if e.failErr != nil {
		return 0, e.failErr
	}
	if e.frozen {
		// Frozen means "the world stops, the clock keeps running": no fixed update,
		// no update, but time still passes so a capture that waits for a settled
		// clock (FPS is meaningless in the first frames) can actually get there.
		// Drawing is unaffected, so a screenshot of frame N can be taken as many
		// frames later as the window system likes and still be frame N.
		if dt <= 0 {
			dt = e.clock.FixedStep
		}
		if e.cfg.Deterministic {
			dt = e.clock.FixedStep
		}
		e.clock.TickFrozen(dt)
		e.clock.EndFrame()
		return 0, nil
	}
	if err := e.Prepare(); err != nil {
		return 0, err
	}
	// A panic in game logic is a bug, but taking the process down with a stack
	// dump — mid-save, mid-frame — makes it worse. Unless the game asks for the
	// crash, it becomes a sticky error that the host can report and shut down
	// cleanly.
	if !e.cfg.CrashOnPanic {
		defer func() {
			if r := recover(); r != nil {
				e.failErr = &PanicError{Phase: "step", Frame: int(e.clock.TotalSteps), Value: r, Stack: debug.Stack()}
				steps, err = 0, e.failErr
			}
		}()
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
	if e.closed {
		return nil
	}
	if err := e.Prepare(); err != nil {
		return nil
	}
	if !e.cfg.CrashOnPanic {
		defer func() {
			if r := recover(); r != nil {
				e.failErr = &PanicError{Phase: "draw", Frame: int(e.clock.TotalSteps), Value: r, Stack: debug.Stack()}
			}
		}()
	}
	e.screen.Clear()

	start := time.Now()
	for _, m := range e.draws {
		dst := e.screen.Buf
		// A drawer that says it is interface draws onto the layer that never
		// slides. Text is the reason the layer exists: a menu caught in the
		// camera's sub-pixel motion shivers, and no font fixes that.
		if l, ok := m.Drawer.(InterfaceLayer); ok && l.OnInterface() {
			dst = e.screen.UI
		}
		m.Draw(e.ctx, dst)
	}
	e.stats.DrawMS = millis(time.Since(start))

	// The frame a photograph contains is both layers flattened. Modules drew
	// into the world layer; whatever they put on the interface layer has to be
	// in the picture too, or a baseline would silently lose the HUD.
	return e.screen.Compose()
}

// InterfaceLayer is the optional interface a Drawer implements to be handed the
// interface canvas instead of the world canvas.
//
// It exists because "draw over the game" and "draw on the game" are different
// requests. A HUD, a menu, a counter are read, so they must land on whole
// pixels; a spark, a shadow, a projected arc are part of the picture, so they
// move with it. The engine cannot guess which one a Drawer is, so the Drawer
// says so — one method, no changes to Draw's signature, and a module that does
// not implement it keeps drawing exactly where it always did.
type InterfaceLayer interface {
	OnInterface() bool
}

// Buffer returns the logical canvas without drawing anything into it: both
// layers, composited. It is the frame a capture or a movie frame wants, not the
// pair the presenter keeps apart.
func (e *Engine) Buffer() *ebiten.Image { return e.screen.Compose() }

// Screen is the logical canvas and its presenter. A world with a camera that
// moves continuously writes Screen().OffX/OffY from a gfx3d.SubPixel, which is
// how a 480x270 picture stops moving in 480x270 steps.
func (e *Engine) Screen() *Screen { return e.screen }

// Layout reports the real window size, because the engine does its own integer
// scaling in Screen.Present.
func (l *gameLoop) Layout(outsideWidth, outsideHeight int) (int, int) {
	return outsideWidth, outsideHeight
}

func millis(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}
