package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// closer is a module that records its Init and Close calls into a shared log, so
// ordering claims can be checked instead of assumed.
type closer struct {
	name     string
	priority int
	order    *[]string
	initErr  error
	closeErr error
	inits    int
	closes   int
}

func (c *closer) Name() string  { return c.name }
func (c *closer) Priority() int { return c.priority }

func (c *closer) Init(*Ctx) error {
	c.inits++
	*c.order = append(*c.order, "init:"+c.name)
	return c.initErr
}

func (c *closer) Update(*Ctx) {}

func (c *closer) Close() error {
	c.closes++
	*c.order = append(*c.order, "close:"+c.name)
	return c.closeErr
}

// TestCloseRunsInReverseInitOrder is the contract a module author relies on: a
// module may close a resource another module already stopped depending on.
func TestCloseRunsInReverseInitOrder(t *testing.T) {
	var log []string
	a := &closer{name: "a", priority: 1, order: &log}
	b := &closer{name: "b", priority: 2, order: &log}
	c := &closer{name: "c", priority: 3, order: &log}

	e := New(Config{Deterministic: true})
	e.Add(a, b, c)
	if err := e.Prepare(); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := e.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	got := strings.Join(log, ",")
	want := "init:a,init:b,init:c,close:c,close:b,close:a"
	if got != want {
		t.Fatalf("lifecycle order\n got: %s\nwant: %s", got, want)
	}
}

// TestCloseIsIdempotent keeps a deferred Close and an explicit one from closing
// the same file twice.
func TestCloseIsIdempotent(t *testing.T) {
	var log []string
	m := &closer{name: "m", order: &log}

	e := New(Config{})
	e.Add(m)
	if err := e.Prepare(); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := e.Close(); err != nil {
		t.Fatalf("first close: %v", err)
	}
	if err := e.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
	if m.closes != 1 {
		t.Fatalf("Close must run once, ran %d times", m.closes)
	}
}

// TestStepAfterCloseReportsClosed makes "the host forgot the engine is gone"
// a clear error instead of a nil dereference inside a module.
func TestStepAfterCloseReportsClosed(t *testing.T) {
	var log []string
	e := New(Config{})
	e.Add(&closer{name: "m", order: &log})
	if _, err := e.Step(0); err != nil {
		t.Fatalf("step: %v", err)
	}
	if err := e.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := e.Step(0); !errors.Is(err, errClosed) {
		t.Fatalf("step after close = %v, want errClosed", err)
	}
	if _, err := e.Step(0); !errors.Is(err, errClosed) {
		t.Fatalf("second step after close = %v, want errClosed (sticky)", err)
	}
	if !errors.Is(e.Err(), errClosed) && e.Err() != nil {
		t.Fatalf("Err after close = %v, want nil or errClosed", e.Err())
	}
}

// TestCloseBeforePrepareIsSafe covers the host that builds a world, fails to open
// the window, and shuts down anyway.
func TestCloseBeforePrepareIsSafe(t *testing.T) {
	var log []string
	m := &closer{name: "m", order: &log}
	e := New(Config{})
	e.Add(m)
	if err := e.Close(); err != nil {
		t.Fatalf("close before prepare: %v", err)
	}
	if m.inits != 0 {
		t.Fatalf("a module must not be initialised by Close")
	}
	if err := e.Prepare(); !errors.Is(err, errClosed) {
		t.Fatalf("prepare after close = %v, want errClosed", err)
	}
}

// TestCloseErrorsAreJoinedAndDoNotBlock checks one failing Close still lets the
// others run: a stuck watcher must not keep an audio device open.
func TestCloseErrorsAreJoinedAndDoNotBlock(t *testing.T) {
	var log []string
	bad := &closer{name: "bad", priority: 1, order: &log, closeErr: errors.New("boom")}
	good := &closer{name: "good", priority: 2, order: &log}

	e := New(Config{})
	e.Add(bad, good)
	if err := e.Prepare(); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	err := e.Close()
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("close error = %v, want it to mention boom", err)
	}
	if good.closes != 1 {
		t.Fatalf("a failing module stopped another from closing")
	}
	if !strings.Contains(err.Error(), "close bad") {
		t.Fatalf("close error should name the module: %v", err)
	}
}

// TestLateModuleInitsOnlyItself is the bug behind "the audio device opened
// twice": adding a module after the first frame re-ran every Init.
func TestLateModuleInitsOnlyItself(t *testing.T) {
	var log []string
	a := &closer{name: "a", priority: 1, order: &log}
	b := &closer{name: "b", priority: 2, order: &log}

	e := New(Config{})
	e.Add(a)
	if _, err := e.Step(0); err != nil {
		t.Fatalf("step: %v", err)
	}
	e.Add(b)
	if _, err := e.Step(0); err != nil {
		t.Fatalf("step after add: %v", err)
	}
	if a.inits != 1 {
		t.Fatalf("module a initialised %d times, want 1", a.inits)
	}
	if b.inits != 1 {
		t.Fatalf("module b initialised %d times, want 1", b.inits)
	}
	// Priority still decides the phase order after a late add.
	if len(e.updates) != 2 {
		t.Fatalf("expected 2 updaters, got %d", len(e.updates))
	}
	if err := e.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if a.closes != 1 || b.closes != 1 {
		t.Fatalf("close counts a=%d b=%d, want 1 each", a.closes, b.closes)
	}
}

// panicker fails the frame it is told to.
type panicker struct {
	name  string
	frame int
	ticks int
}

func (p *panicker) Name() string  { return p.name }
func (p *panicker) Priority() int { return 0 }
func (p *panicker) Update(*Ctx) {
	p.ticks++
	if p.ticks == p.frame {
		panic("kaboom")
	}
}

// TestPanicBecomesStickyErrorAndStillCloses: a bug in game code should stop the
// engine with an error the host can report, not take the process down mid-save.
func TestPanicBecomesStickyErrorAndStillCloses(t *testing.T) {
	var log []string
	m := &closer{name: "m", order: &log}
	p := &panicker{name: "boom", frame: 2}

	e := New(Config{})
	e.Add(m, p)
	if _, err := e.Step(0); err != nil {
		t.Fatalf("first step: %v", err)
	}
	if _, err := e.Step(0); err == nil {
		t.Fatal("the panicking frame must return an error")
	} else if !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("error should carry the panic value: %v", err)
	}
	if e.Err() == nil {
		t.Fatal("Err must remember the failure")
	}
	if _, err := e.Step(0); err == nil {
		t.Fatal("the failure must be sticky: no further work after a panic")
	}
	if err := e.Close(); err != nil {
		t.Fatalf("close after panic: %v", err)
	}
	if m.closes != 1 {
		t.Fatalf("Close must still reach modules after a panic")
	}
}

// TestCrashOnPanicEscapes is the other half of the switch: a fuzzer wants the
// real panic, with its stack, not a tidy error.
func TestCrashOnPanicEscapes(t *testing.T) {
	e := New(Config{CrashOnPanic: true})
	e.Add(&panicker{name: "boom", frame: 1})
	defer func() {
		if recover() == nil {
			t.Fatal("CrashOnPanic should let the panic through")
		}
	}()
	_, _ = e.Step(0)
}

// TestInitErrorIsStickyAndClosesTheBrokenModule: a module that fails halfway
// still holds what it opened, and must not be retried every frame.
func TestInitErrorIsStickyAndClosesTheBrokenModule(t *testing.T) {
	var log []string
	broken := &closer{name: "broken", priority: 1, order: &log, initErr: errors.New("no device")}
	rest := &closer{name: "rest", priority: 2, order: &log}

	e := New(Config{})
	e.Add(broken, rest)
	if _, err := e.Step(0); err == nil {
		t.Fatal("a failed Init must fail the frame")
	}
	if _, err := e.Step(0); err == nil {
		t.Fatal("the Init error must be sticky")
	}
	if broken.inits != 1 {
		t.Fatalf("broken module initialised %d times, want 1", broken.inits)
	}
	if rest.inits != 0 {
		t.Fatalf("modules after the failure must not be initialised")
	}
	if err := e.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if broken.closes != 1 {
		t.Fatalf("the failed module must still be closed, closes=%d", broken.closes)
	}
	if rest.closes != 0 {
		t.Fatalf("a module that never initialised must not be closed")
	}
}

// drawPanicker panics while drawing, which is a different call path from Update.
type drawPanicker struct{ name string }

func (d *drawPanicker) Name() string             { return d.name }
func (d *drawPanicker) Priority() int            { return 0 }
func (d *drawPanicker) Init(*Ctx) error          { return nil }
func (d *drawPanicker) Draw(*Ctx, *ebiten.Image) { panic("bad draw") }
func (d *drawPanicker) Update(*Ctx)              {}

// TestDrawPanicIsRecoveredToo: the draw phase needs the same net as the step.
func TestDrawPanicIsRecoveredToo(t *testing.T) {
	e := New(Config{})
	e.Add(&drawPanicker{name: "dw"})
	if img := e.Render(); img != nil {
		t.Fatal("a panicking draw must return a nil frame, not a half-drawn one")
	}
	if e.Err() == nil || !strings.Contains(e.Err().Error(), "bad draw") {
		t.Fatalf("Err = %v, want the draw panic", e.Err())
	}
}
