package engine

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
)

// counter is a module that counts calls, so Step can be checked without a window.
type counter struct {
	init, fixed, update, draw int
	lastFixedDt               float64
	onUpdate                  func(*Ctx)
}

func (c *counter) Name() string                   { return "counter" }
func (c *counter) Priority() int                  { return 10 }
func (c *counter) Init(*Ctx) error                { c.init++; return nil }
func (c *counter) FixedUpdate(_ *Ctx, dt float64) { c.fixed++; c.lastFixedDt = dt }
func (c *counter) Update(ctx *Ctx) {
	c.update++
	if c.onUpdate != nil {
		c.onUpdate(ctx)
	}
}
func (c *counter) Draw(*Ctx, *ebiten.Image) { c.draw++ }

// A harness must be able to advance the engine one frame at a time. Deterministic
// mode makes that frame-count-exact: N steps means N fixed steps, no matter how
// fast the machine is.
func TestStepRunsEveryPhase(t *testing.T) {
	c := &counter{}
	e := New(Config{Width: 64, Height: 32, Deterministic: true})
	e.Add(c)

	steps, err := e.Step(0)
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if steps != 1 {
		t.Fatalf("one Step in deterministic mode must run one fixed step, got %d", steps)
	}
	if c.init != 1 || c.fixed != 1 || c.update != 1 {
		t.Fatalf("expected init/fixed/update to run once, got %d/%d/%d", c.init, c.fixed, c.update)
	}
	if c.lastFixedDt != core.DefaultFixedStep {
		t.Fatalf("fixed update must get the fixed step, got %v", c.lastFixedDt)
	}

	for i := 0; i < 9; i++ {
		if _, err := e.Step(0); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if c.fixed != 10 || c.update != 10 {
		t.Fatalf("ten steps must run ten fixed and ten updates, got %d/%d", c.fixed, c.update)
	}
	if c.init != 1 {
		t.Fatalf("Init must run once, got %d", c.init)
	}
	if got := e.Ctx().Frame.TotalSteps; got != 10 {
		t.Fatalf("stats must count fixed steps, got %d", got)
	}
}

// Step must also honour a real delta: 0.1s at 60Hz is six fixed steps.
func TestStepAccumulatesRealDelta(t *testing.T) {
	c := &counter{}
	e := New(Config{Width: 64, Height: 32})
	e.Add(c)

	steps, err := e.Step(0.1)
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if steps != 6 {
		t.Fatalf("0.1s must yield 6 fixed steps at 60Hz, got %d", steps)
	}
	if c.fixed != 6 || c.update != 1 {
		t.Fatalf("fixed runs per step, update once per frame: got %d/%d", c.fixed, c.update)
	}
}

// Render draws into the logical canvas without presenting it. No game loop is
// running here, which is exactly the headless case.
func TestRenderDrawsIntoLogicalBuffer(t *testing.T) {
	c := &counter{}
	e := New(Config{Width: 64, Height: 32, Deterministic: true})
	e.Add(c)

	buf := e.Render()
	if buf == nil {
		t.Fatal("Render must return the logical buffer")
	}
	if got := buf.Bounds().Dx(); got != 64 {
		t.Fatalf("buffer must be the logical width, got %d", got)
	}
	if c.draw != 1 {
		t.Fatalf("Render must run every Drawer once, got %d", c.draw)
	}
	if e.Buffer() != buf {
		t.Fatal("Buffer must expose the same image Render draws into")
	}
}

// Prepare is idempotent and public: a harness calls it to surface setup errors
// before the first Step instead of getting them from Step.
func TestPrepareIsIdempotent(t *testing.T) {
	c := &counter{}
	e := New(Config{Deterministic: true})
	e.Add(c)

	if err := e.Prepare(); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := e.Prepare(); err != nil {
		t.Fatalf("second prepare: %v", err)
	}
	if c.init != 1 {
		t.Fatalf("Init must run exactly once, got %d", c.init)
	}
}

// A failing Init must come back from Prepare instead of being swallowed.
func TestPrepareReportsInitError(t *testing.T) {
	e := New(Config{})
	e.Add(&badInit{})

	if err := e.Prepare(); err == nil {
		t.Fatal("expected the init error")
	}
	if _, err := e.Step(0); err == nil {
		t.Fatal("Step must report the same error instead of running a broken engine")
	}
}

type badInit struct{}

func (b *badInit) Name() string    { return "bad" }
func (b *badInit) Priority() int   { return 1 }
func (b *badInit) Init(*Ctx) error { return errBadInit }

var errBadInit = &initError{}

type initError struct{}

func (e *initError) Error() string { return "init exploded" }
