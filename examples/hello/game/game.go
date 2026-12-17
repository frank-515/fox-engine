// Package game is the hello demo's world: the part a window and a headless
// host both run.
//
// The shape is deliberate and worth keeping in a scaffold: the world owns its
// engine, exposes the eight methods demohost.Game asks for, and draws every step.
// Anything a demo needs beyond that (art, physics, UI) is added inside, not around
// this file.
package game

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/headless"
)

const (
	viewW, viewH = 480, 270

	prioWorld  = 10
	prioRender = 500
)

// Options is what a host may ask of this demo before it is built.
type Options struct {
	// Auto lets the demo play itself, so a capture does not depend on input.
	Auto bool
	// Deterministic feeds the engine a constant frame delta: frame N is then the
	// same picture on every machine, which is what a baseline needs.
	Deterministic bool
}

// scene is what the world reports to a tool. A struct, not a map: a key spelled
// wrong in a tag is a compile error, while a key spelled wrong in a map is a
// silent zero on the agent's side.
type scene struct {
	Frame int        `json:"frame"`
	Pos   [2]float64 `json:"pos"`
	Speed float64    `json:"speed"`
}

// World is one running game.
type World struct {
	eng *engine.Engine
	rd  *renderer

	pos, vel core.Vec2
	keys     map[ebiten.Key]bool

	frame  int
	steps  int
	width  int
	auto   bool
	paused bool
}

// NewWorld builds the demo.
func NewWorld(o Options) (*World, error) {
	w := &World{keys: map[ebiten.Key]bool{}, auto: o.Auto, width: viewW}
	w.pos = core.Vec2{X: viewW / 2, Y: viewH / 2}
	w.eng = engine.New(engine.Config{
		Title:         "Fox Engine - Hello",
		Width:         viewW,
		Height:        viewH,
		WindowScale:   3,
		Deterministic: o.Deterministic,
	})
	w.rd = newRenderer()
	w.eng.Add(w, w.rd)
	return w, nil
}

// Name identifies the demo in "hello" and in error messages.
func (w *World) Name() string { return "hello" }

// Size is the logical canvas.
func (w *World) Size() (int, int) { return viewW, viewH }

// Run opens the window and blocks until it closes.
func (w *World) Run() error { return w.eng.Run() }

// Add attaches one more module (the capture module, a HUD, an overlay).
func (w *World) Add(m engine.Module) *engine.Engine { return w.eng.Add(m) }

// Advance steps the engine by dt and draws one frame. Drawing every step is the
// contract, not waste: modules push sprites during Update and the renderer
// clears its queue during Draw.
func (w *World) Advance(dt float64) (int, error) {
	steps, err := w.eng.Step(dt)
	if err != nil {
		return 0, err
	}
	w.steps += steps
	w.frame++
	w.eng.Render()
	return steps, nil
}

// Buffer is the canvas the last Advance drew into.
func (w *World) Buffer() *ebiten.Image { return w.eng.Buffer() }

// Snapshot is the scene document a tool reads.
func (w *World) Snapshot() (any, error) {
	return scene{
		Frame: w.frame,
		Pos:   [2]float64{w.pos.X, w.pos.Y},
		Speed: w.vel.Len(),
	}, nil
}

// Sprites is the last frame's draw list, for "what is on screen". Naming the
// square is what makes pick and hierarchy answer with a name instead of a rect;
// a real game returns its render queue here in the same shape.
func (w *World) Sprites() []headless.Sprite {
	const half = 8.0
	box := [4]float64{w.pos.X - half, w.pos.Y - half, w.pos.X + half, w.pos.Y + half}
	s := headless.Sprite{
		Order: 0, Name: "square", Layer: 1, SortY: w.pos.Y,
		Pos: [2]float64{w.pos.X, w.pos.Y}, Bounds: box, Screen: box,
	}
	return []headless.Sprite{s}
}

// Hierarchy implements headless.Hierarchical: the frame explained as a camera
// and an ordered node list. The camera is the identity view because this demo
// draws in canvas coordinates; a camera-based game fills in its view here.
func (w *World) Hierarchy() (headless.Hierarchy, error) {
	sprites := w.Sprites()
	nodes := make([]headless.Node, 0, len(sprites))
	drawn, culled := 0, 0
	for i, s := range sprites {
		n := headless.Node{Order: i, Name: s.Name, Layer: s.Layer, SortY: s.SortY,
			World: s.Bounds, Screen: s.Screen, Culled: s.Culled}
		if n.Culled {
			culled++
		} else {
			drawn++
		}
		nodes = append(nodes, n)
	}
	return headless.Hierarchy{
		Camera:  headless.CameraInfo{Zoom: 1, Projection: "ortho", View: [4]float64{0, 0, viewW, viewH}},
		Layers:  headless.GroupLayers(nodes),
		Nodes:   nodes,
		Sprites: len(nodes),
		Drawn:   drawn,
		Culled:  culled,
		Frame:   w.frame,
	}, nil
}

// Reset returns to the state the world started in, without rebuilding the
// engine: a reset that leaks a window is not a reset.
func (w *World) Reset() error {
	w.pos = core.Vec2{X: viewW / 2, Y: viewH / 2}
	w.vel = core.Vec2{}
	w.frame, w.steps = 0, 0
	w.paused = false
	return nil
}

// bindings is the action table: names a harness may press, and the keys a player
// would. Adding an action means one row here and nothing else.
var bindings = []struct {
	name string
	keys []ebiten.Key
}{
	{"left", []ebiten.Key{ebiten.KeyA, ebiten.KeyLeft}},
	{"right", []ebiten.Key{ebiten.KeyD, ebiten.KeyRight}},
	{"up", []ebiten.Key{ebiten.KeyW, ebiten.KeyUp}},
	{"down", []ebiten.Key{ebiten.KeyS, ebiten.KeyDown}},
}

// SetAction presses or releases one named action, as the keyboard would.
func (w *World) SetAction(name string, down bool) error {
	for _, b := range bindings {
		if b.name != name {
			continue
		}
		for _, k := range b.keys {
			w.keys[k] = down
		}
		return nil
	}
	return errUnknownAction(name)
}

// Actions lists what this demo accepts.
func (w *World) Actions() []string {
	out := make([]string, len(bindings))
	for i, b := range bindings {
		out[i] = b.name
	}
	return out
}

// Priority implements engine.Module. The world updates before the renderer.
func (w *World) Priority() int { return prioWorld }

// Update reads input and moves the square. It is one fixed step of simulation.
func (w *World) Update(ctx *engine.Ctx) {
	dir := core.Vec2{}
	if w.auto {
		// A capture has no keyboard, so the demo drives itself: a slow circle,
		// which is enough motion to tell two frames apart.
		t := float64(w.frame) * 0.02
		dir = core.Vec2{X: math.Cos(t), Y: math.Sin(t) * 0.6}
	} else {
		if w.down(ebiten.KeyA, ebiten.KeyLeft) {
			dir.X--
		}
		if w.down(ebiten.KeyD, ebiten.KeyRight) {
			dir.X++
		}
		if w.down(ebiten.KeyW, ebiten.KeyUp) {
			dir.Y--
		}
		if w.down(ebiten.KeyS, ebiten.KeyDown) {
			dir.Y++
		}
	}

	const speed = 90.0 // logical pixels per second
	w.vel = dir.Mul(speed)
	w.pos = w.pos.Add(w.vel.Mul(ctx.Clock.FixedStep))
	w.pos.X = clamp(w.pos.X, 8, viewW-8)
	w.pos.Y = clamp(w.pos.Y, 8, viewH-8)
}

// Draw paints the frame.
func (w *World) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	dst.Fill(color.RGBA{R: 28, G: 30, B: 40, A: 255})
	w.rd.push(w.pos, color.RGBA{R: 240, G: 180, B: 90, A: 255})
}

// down reports whether any of the keys is held. Keyboard state is sampled here
// and not in Draw, so a frame's picture belongs to the step it came from.
func (w *World) down(keys ...ebiten.Key) bool {
	for _, k := range keys {
		if w.keys[k] || ebiten.IsKeyPressed(k) {
			return true
		}
	}
	return false
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// errUnknownAction is the error a typo in an action name gets: an action that is
// not in the table is a caller mistake, not a silent no-op.
func errUnknownAction(name string) error {
	return fmt.Errorf("hello: unknown action %q (try Actions)", name)
}

// renderer draws the square. It is a module so it runs in Draw order, after the
// world has decided where the square is.
type renderer struct {
	quad *ebiten.Image
	pos  core.Vec2
	clr  color.RGBA
}

func newRenderer() *renderer {
	quad := ebiten.NewImage(1, 1)
	quad.Fill(color.White)
	return &renderer{quad: quad, clr: color.RGBA{R: 255, G: 255, B: 255, A: 255}}
}

func (r *renderer) Name() string  { return "hello.renderer" }
func (r *renderer) Priority() int { return prioRender }

// push records what to draw this frame. The queue is one push, not a draw call:
// the renderer batches and sorts what it is given.
func (r *renderer) push(pos core.Vec2, clr color.RGBA) {
	r.pos, r.clr = pos, clr
}

func (r *renderer) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if dst == nil {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(16, 16)
	op.GeoM.Translate(r.pos.X-8, r.pos.Y-8)
	op.ColorScale.Scale(float32(r.clr.R)/255, float32(r.clr.G)/255, float32(r.clr.B)/255, 1)
	dst.DrawImage(r.quad, op)
}
