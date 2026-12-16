package engine

import (
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
)

// probe is a configurable test module.
type probe struct {
	name     string
	priority int
	init     bool
	fixed    bool
	update   bool
	draw     bool
}

func (p *probe) Name() string  { return p.name }
func (p *probe) Priority() int { return p.priority }
func (p *probe) Init(*Ctx) error {
	p.init = true
	return nil
}
func (p *probe) FixedUpdate(*Ctx, float64) { p.fixed = true }
func (p *probe) Update(*Ctx)               { p.update = true }
func (p *probe) Draw(*Ctx, *ebiten.Image)  { p.draw = true }

// readOnly implements only Module, no phases.
type readOnly struct{ name string }

func (r *readOnly) Name() string  { return r.name }
func (r *readOnly) Priority() int { return 0 }

func TestClassifySortsByPriorityThenName(t *testing.T) {
	late := &probe{name: "z-late", priority: 100}
	early := &probe{name: "a-early", priority: 1}
	tieA := &probe{name: "aaa", priority: 50}
	tieB := &probe{name: "bbb", priority: 50}

	p, err := classify([]Module{late, tieB, early, tieA})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(p.inits) != 4 || len(p.fixeds) != 4 || len(p.updates) != 4 || len(p.draws) != 4 {
		t.Fatalf("every probe implements all phases, got %d/%d/%d/%d",
			len(p.inits), len(p.fixeds), len(p.updates), len(p.draws))
	}

	want := []string{"a-early", "aaa", "bbb", "z-late"}
	for i, w := range want {
		if got := p.inits[i].(Module).Name(); got != w {
			t.Fatalf("position %d: got %q, want %q", i, got, w)
		}
	}
}

func TestClassifyBucketsOptionalPhases(t *testing.T) {
	full := &probe{name: "full", priority: 1}
	idle := &readOnly{name: "idle"}

	p, err := classify([]Module{full, idle})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(p.inits) != 1 || len(p.fixeds) != 1 || len(p.updates) != 1 || len(p.draws) != 1 {
		t.Fatalf("module without optional interfaces must be skipped, got %d/%d/%d/%d",
			len(p.inits), len(p.fixeds), len(p.updates), len(p.draws))
	}
}

func TestClassifyRejectsDuplicateNames(t *testing.T) {
	_, err := classify([]Module{
		&probe{name: "same", priority: 1},
		&probe{name: "same", priority: 2},
	})
	if err == nil {
		t.Fatal("expected duplicate name error")
	}
	if !strings.Contains(err.Error(), "duplicate module name") {
		t.Fatalf("unexpected error text: %v", err)
	}
}

func TestNewResolvesConfigDefaults(t *testing.T) {
	e := New(Config{})
	cfg := e.Config()

	if cfg.Width != 480 || cfg.Height != 270 {
		t.Fatalf("expected 480x270 logical resolution, got %dx%d", cfg.Width, cfg.Height)
	}
	if cfg.WindowScale != 3 {
		t.Fatalf("expected window scale 3, got %d", cfg.WindowScale)
	}
	if cfg.FixedStep != core.DefaultFixedStep {
		t.Fatalf("expected default fixed step, got %v", cfg.FixedStep)
	}
}

func TestNewWiresContext(t *testing.T) {
	e := New(Config{Title: "t", Width: 320, Height: 180})
	c := e.Ctx()

	if c.Clock == nil || c.Events == nil || c.Screen == nil || c.Frame == nil {
		t.Fatal("context must expose clock, events, screen and stats")
	}
	if c.Screen.W != 320 || c.Screen.H != 180 {
		t.Fatalf("screen must match config, got %dx%d", c.Screen.W, c.Screen.H)
	}
	if c.Clock != e.clock || c.Events != e.bus {
		t.Fatal("context must share the engine clock and bus")
	}
}
