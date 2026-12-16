package demohost

import (
	"encoding/json"
	"image"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// fakeGame is a Game with no widgets: it records what the host asked it to do.
type fakeGame struct {
	name     string
	advanced int
	steps    []float64
	resets   int
}

func (g *fakeGame) Name() string     { return g.name }
func (g *fakeGame) Size() (int, int) { return 480, 270 }
func (g *fakeGame) Advance(dt float64) (int, error) {
	g.advanced++
	g.steps = append(g.steps, dt)
	return 1, nil
}
func (g *fakeGame) Buffer() *ebiten.Image        { return nil }
func (g *fakeGame) Snapshot() (any, error)       { return struct{}{}, nil }
func (g *fakeGame) Sprites() []headless.Sprite   { return nil }
func (g *fakeGame) SetAction(string, bool) error { return nil }
func (g *fakeGame) Actions() []string            { return nil }
func (g *fakeGame) Reset() error                 { g.resets++; return nil }

// fakeUI is the same game with a widget tree and an input sink.
type fakeUI struct {
	fakeGame
	scene   *ui.Scene
	pending ui.Input
	pushed  []ui.Input
}

func newFakeUI() *fakeUI {
	s := ui.NewScene(480, 270, ui.Theme{}, nil, 12)
	s.Add(&ui.Node{Kind: ui.Button, Name: "ok", Rect: image.Rect(10, 10, 60, 26)})
	return &fakeUI{scene: s}
}

func (g *fakeUI) Scene() *ui.Scene    { return g.scene }
func (g *fakeUI) TakeInput() ui.Input { in := g.pending; g.pending = ui.Input{}; return in }
func (g *fakeUI) Push(in ui.Input) *ui.Node {
	g.pushed = append(g.pushed, in)
	return nil
}

// newUIHost is New for the widget case, with the gesture half exposed.
func newUIHost(t *testing.T, g Game) *UIHost {
	t.Helper()
	h, ok := New(g).(*UIHost)
	if !ok {
		t.Fatal("a widget game must get a UIHost")
	}
	return h
}

func TestStepFeedsPendingInputWithPointer(t *testing.T) {
	g := newFakeUI()
	h := newUIHost(t, g)
	if _, err := h.UIClick(20, 18); err != nil {
		t.Fatalf("click: %v", err)
	}
	if _, err := h.Step(0); err != nil {
		t.Fatalf("step: %v", err)
	}
	if g.advanced != 1 {
		t.Fatalf("advance calls = %d, want 1", g.advanced)
	}
	if len(g.pushed) != 2 {
		t.Fatalf("pushes = %d, want the click and then the step", len(g.pushed))
	}
	click := g.pushed[0]
	if click.Mouse != image.Pt(20, 18) || !click.Down || !click.Pressed || !click.Released {
		t.Fatalf("the click frame lost its edges: %+v", click)
	}
	step := g.pushed[1]
	if step.Mouse != image.Pt(20, 18) {
		t.Fatalf("the step frame lost the pointer: %+v", step)
	}
	if step.Down || step.Pressed || step.Released {
		t.Fatalf("the step replayed edges the click already delivered: %+v", step)
	}
}

// TakeInput must clear: a key that stays pending is a key that fires forever.
func TestTakeInputIsConsumedOnce(t *testing.T) {
	g := newFakeUI()
	g.pending.Activate = true
	h := newUIHost(t, g)
	if _, err := h.Step(0); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Step(0); err != nil {
		t.Fatal(err)
	}
	if g.pushed[0].Activate != true {
		t.Fatal("first step lost the edge")
	}
	if g.pushed[1].Activate {
		t.Fatal("second step replayed an edge that was already consumed")
	}
}

// A drag must move the pointer, or pkg/ui sees a teleport and no drag starts.
func TestDragIsAPathNotAJump(t *testing.T) {
	g := newFakeUI()
	h := newUIHost(t, g)
	if _, err := h.UIDrag(0, 0, 40, 40); err != nil {
		t.Fatalf("drag: %v", err)
	}
	if len(g.pushed) != 5 {
		t.Fatalf("pushes = %d, want press + 3 moves + release", len(g.pushed))
	}
	if !g.pushed[0].Pressed || !g.pushed[0].Down {
		t.Fatal("drag did not start with a press")
	}
	if !g.pushed[4].Released {
		t.Fatal("drag did not end with a release")
	}
	seen := map[image.Point]bool{}
	for _, in := range g.pushed {
		seen[in.Mouse] = true
	}
	if !seen[image.Pt(10, 10)] || !seen[image.Pt(20, 20)] || !seen[image.Pt(30, 30)] {
		t.Fatalf("drag skipped its intermediate points: %v", seen)
	}
	if h.pointer != image.Pt(40, 40) {
		t.Fatalf("host pointer = %v, want the release point", h.pointer)
	}
}

// A game without widgets is not interactive at all, so the protocol still
// answers "no UI layer" instead of listing zero widgets as if that were a UI.
func TestWidgetlessHostIsNotInteractive(t *testing.T) {
	h := New(&fakeGame{name: "plain"})
	if _, ok := headless.As[headless.Interactive](h); ok {
		t.Fatal("a sprite-only world must not claim an interactive UI layer")
	}
	if _, ok := h.(*UIHost); ok {
		t.Fatal("a sprite-only world must not be wrapped as a UIHost")
	}

	widgets := New(newFakeUI())
	if _, ok := headless.As[headless.Interactive](widgets); !ok {
		t.Fatal("a widget game must expose the UI layer through its host")
	}
}

// The host forwards optional capabilities it does not itself declare: a demo
// with typing keeps typing through the wrapper.
func TestHostForwardsOptionalCapabilities(t *testing.T) {
	g := newFakeUI()
	h := New(g)
	typer, ok := headless.As[typerProbe](h)
	if ok {
		t.Fatalf("fakeUI has no typing, yet the chain reported %v", typer)
	}

	withType := &typedUI{fakeUI: newFakeUI()}
	if _, ok := headless.As[typerProbe](New(withType)); !ok {
		t.Fatal("typing on the demo must survive the host chain")
	}
}

// typerProbe mirrors headless.Typer without importing the assertion twice.
type typerProbe interface{ UIType(string) error }

type typedUI struct{ *fakeUI }

func (g *typedUI) UIType(string) error { return nil }

func TestResetClearsThePointer(t *testing.T) {
	g := newFakeUI()
	h := newUIHost(t, g)
	if _, err := h.UIClick(30, 20); err != nil {
		t.Fatal(err)
	}
	if err := h.Reset(); err != nil {
		t.Fatal(err)
	}
	// No pointer is (-1,-1) and not the origin: (0,0) is a real corner a menu can
	// put a button in, so "the pointer is at the top left" must not be the same
	// value as "there is no pointer" — a menu would light up a row nobody hovered.
	if h.pointer != image.Pt(-1, -1) {
		t.Fatalf("pointer after reset = %v, want (-1,-1) for no pointer", h.pointer)
	}
	if g.resets != 1 {
		t.Fatalf("demo resets = %d, want 1", g.resets)
	}
}

func TestFrameWithoutABufferIsAnError(t *testing.T) {
	h := New(&fakeGame{name: "plain"})
	if _, err := h.Frame(); err == nil {
		t.Fatal("a nil buffer must be an error, not an empty frame")
	}
}

// Keys is the schema test's other half: it must read the JSON names, not the Go
// field names, because the JSON names are what an agent sees.
func TestKeysReadsJSONNames(t *testing.T) {
	doc := struct {
		A int    `json:"alpha"`
		B string `json:"beta"`
		C struct {
			D float64 `json:"delta"`
		} `json:"gamma"`
	}{}
	got, err := Keys(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"alpha", "beta", "gamma.delta"}) {
		t.Fatalf("keys = %v, want nested paths", got)
	}
}

// The document is the contract: game, frame, screen, the snapshot's fields flat
// at the top level, and ui only when the game has widgets.
func TestDocumentShape(t *testing.T) {
	snap := struct {
		World struct {
			Level int `json:"level"`
		} `json:"world"`
		// A state field named like the envelope must lose, not overwrite it.
		Frame int `json:"frame"`
	}{}
	snap.World.Level = 3
	snap.Frame = 999
	src := &snapUI{fakeUI: newFakeUI(), snap: snap}

	c := NewCapture(src, t.TempDir(), 10)
	for i := 0; i < 10; i++ {
		c.Update(nil)
	}
	doc, err := c.Document(nil)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := Keys(doc)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"frame", "game", "screen.h", "screen.scale", "screen.w", "ui", "world.level"}
	if !slices.Equal(keys, want) {
		t.Fatalf("document keys = %v, want %v", keys, want)
	}

	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Frame int `json:"frame"`
		World struct {
			Level int `json:"level"`
		} `json:"world"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Frame != 10 {
		t.Fatalf("frame = %d, want the envelope's 10 (state must not forge it)", got.Frame)
	}
	if got.World.Level != 3 {
		t.Fatalf("world.level = %d, want 3: the documented scene.json path", got.World.Level)
	}

	plain := NewCapture(&fakeGame{name: "plain"}, t.TempDir(), 10)
	doc, err = plain.Document(nil)
	if err != nil {
		t.Fatal(err)
	}
	keys, _ = Keys(doc)
	if slices.Contains(keys, "ui") {
		t.Fatalf("a widgetless game must not report ui: %v", keys)
	}
}

// snapUI is fakeUI with a snapshot a document can flatten.
type snapUI struct {
	*fakeUI
	snap any
}

func (g *snapUI) Snapshot() (any, error) { return g.snap, nil }

// freezerGame is a fake that can be frozen; it records the frame it was frozen on.
type freezerGame struct {
	fakeGame
	frozen bool
}

func (g *freezerGame) Freeze() { g.frozen = true }

// TestFreezeWaitsForTheShutter ties the freeze to the moment the picture is
// taken, not to the requested frame. The bug this pins: a shot asking for frame
// 20 with a 0.6s settle froze at 20, which stopped the clock the settle was
// waiting for, so a capture hung forever on a world nobody wanted to see.
func TestFreezeWaitsForTheShutter(t *testing.T) {
	const settle = 0.5
	g := &freezerGame{}
	g.name = "freeze"
	c := NewCapture(g, t.TempDir(), 5, WithSettle(settle))
	clk := core.NewClock(core.DefaultFixedStep)
	ctx := &engine.Ctx{Clock: clk}

	var frozeAt int
	for i := 1; i <= 60; i++ {
		clk.Tick(clk.FixedStep)
		c.Update(ctx)
		if g.frozen && frozeAt == 0 {
			frozeAt = c.frame
		}
	}
	if frozeAt == 0 {
		t.Fatal("never froze: a settled capture must hold its frame")
	}
	if c.frame < 5 {
		t.Fatalf("froze at frame %d, before the requested 5", frozeAt)
	}
	if clk.Elapsed < settle {
		t.Fatalf("froze at %.3fs, before the settle of %.2fs", clk.Elapsed, settle)
	}
	if frozeAt > 40 {
		t.Fatalf("froze at frame %d; the settle is 30 frames, so this waited too long", frozeAt)
	}
}

// TestShutteredCaptureIsNeverFrozen: a hold is a moment in a live world. Freezing
// it would make the moment unreachable and every shutter capture a four-times
// timeout.
func TestShutteredCaptureIsNeverFrozen(t *testing.T) {
	g := &freezerGame{}
	c := NewCapture(g, t.TempDir(), 5, WithShutter(func() bool { return false }))
	clk := core.NewClock(core.DefaultFixedStep)
	ctx := &engine.Ctx{Clock: clk}
	for i := 0; i < 40; i++ {
		clk.Tick(clk.FixedStep)
		c.Update(ctx)
	}
	if g.frozen {
		t.Fatal("a shuttered capture must stay in a live world")
	}
}

// TestFreezeSurvivesAPausedClock is the topdown regression: the game holds its
// clock at zero during a hitstop, and the capture freezes on exactly that frame.
// Before TickFrozen the settle clock never moved again, so the run hung.
func TestFreezeSurvivesAPausedClock(t *testing.T) {
	g := &freezerGame{}
	c := NewCapture(g, t.TempDir(), 5, WithSettle(1.0))
	clk := core.NewClock(core.DefaultFixedStep)
	ctx := &engine.Ctx{Clock: clk}
	for i := 0; i < 5; i++ {
		clk.Tick(clk.FixedStep)
		c.Update(ctx)
	}
	// A hitstop: the game multiplies time by zero and, being frozen, never lifts it.
	clk.Pause()
	for i := 0; i < 60; i++ {
		clk.TickFrozen(clk.FixedStep)
		c.Update(ctx)
	}
	if !g.frozen {
		t.Fatal("a paused clock must not stop the shutter")
	}
}
