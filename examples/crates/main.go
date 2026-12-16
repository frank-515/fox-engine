// Command crates is the Box2D sandbox: not a third demo game, but the place
// where the rigid-body backend is visible.
//
// The two demos (topdown, platformer) are built on pkg/physics.Space, an AABB
// mover with no mass. This one runs pkg/physics/box2d instead: boxes with mass,
// rotation, restitution and stacking, drawn through the same renderer and
// stroked by the same F2 wireframe. If a feature of the engine only works for
// AABB bodies, it shows up here as a gap.
//
//	go run ./examples/crates
//
// Controls: F2 toggles the wireframe, R drops the pile again.
package main

import (
	"encoding/json"
	"flag"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/debugdraw"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/physics"
	"github.com/frank-515/fox-engine/pkg/physics/box2d"
	"github.com/frank-515/fox-engine/pkg/render"
)

const viewW, viewH = 480, 270

const (
	prioWorld   = 10
	prioRender  = 500
	prioCapture = 1200
)

// crate is one piece of scenery the solver owns, plus what the renderer needs.
type crate struct {
	body  physics.Rigid
	w, h  float64 // drawn size in world units
	clr   color.RGBA
	round bool
}

// part is one piece of static scenery: the solver owns the collider, this
// keeps what the renderer needs to draw it.
type part struct {
	pos   core.Vec2
	angle float64
	w, h  float64
}

type sandbox struct {
	world  *box2d.World
	crates []*crate
	static []part
	quad   *ebiten.Image
	rd     *render.Renderer
	dd     *debugdraw.Drawer

	// prev/curr hold each crate's position at the start and end of the fixed
	// step, so a frame between two steps can be drawn in between them.
	prev []core.Vec2

	frame int
}

func main() {
	var (
		capture = flag.String("capture", envString("FOX_CAPTURE", ""), "write frame.png + scene.json here and exit")
		at      = flag.Int("capture-frame", envInt("FOX_CAPTURE_FRAME", 90), "frame to capture")
	)
	flag.Parse()

	cam := camera.New(viewW, viewH)
	// The pile lives in the lower half; centre the camera a little low so the
	// frame is not mostly empty sky.
	cam.Pos = core.Vec2{X: viewW / 2, Y: 150}

	rd := render.New(cam)
	dd := debugdraw.New(cam)
	// F2 toggles the wireframe at runtime; FOX_WIRE=1 starts it on, which is how
	// a capture shows what the solver thinks the shapes are.
	dd.Enabled = envString("FOX_WIRE", "") == "1"

	s := newSandbox(rd, dd)

	eng := engine.New(engine.Config{
		Title:       "Fox Engine - box2d sandbox",
		Width:       viewW,
		Height:      viewH,
		WindowScale: 3,
		// A capture has to show the same pile every time: the solver is
		// deterministic, but only if every step is the same length.
		Deterministic: *capture != "",
	})
	eng.Add(s, rd, dd)
	if *capture != "" {
		eng.Add(&captureModule{s: s, rd: rd, dir: *capture, at: *at})
	}

	if err := eng.Run(); err != nil {
		log.Fatal(err)
	}
}

func newSandbox(rd *render.Renderer, dd *debugdraw.Drawer) *sandbox {
	s := &sandbox{rd: rd, dd: dd, quad: solid()}
	s.reset()
	return s
}

// reset builds the scene: a floor, two walls and a pile of boxes to drop.
func (s *sandbox) reset() {
	if s.world != nil {
		s.world.Close()
	}
	s.world = box2d.New(box2d.Config{Gravity: core.Vec2{X: 0, Y: 900}})
	s.crates = nil
	s.static = nil
	s.prev = nil

	floorY := 230.0
	s.addStatic(core.Vec2{X: viewW / 2, Y: floorY + 20}, 0, viewW/2, 20)
	s.addStatic(core.Vec2{X: -10, Y: viewH / 2}, 0, 10, viewH/2)
	s.addStatic(core.Vec2{X: viewW + 10, Y: viewH / 2}, 0, 10, viewH/2)
	// A ramp, so the pile slides instead of just landing.
	s.addStatic(core.Vec2{X: 90, Y: 200}, -0.45, 70, 5)

	palette := []color.RGBA{
		{R: 232, G: 148, B: 84, A: 255},
		{R: 214, G: 108, B: 72, A: 255},
		{R: 246, G: 190, B: 110, A: 255},
		{R: 170, G: 96, B: 64, A: 255},
	}

	// Five columns of small boxes with alternating sizes and a slight tilt: a
	// stack of identical boxes would settle too neatly to be interesting.
	for i := range 20 {
		half := 5.0 + float64(i%3)*2
		s.addCrate(
			core.Vec2{X: 200 + float64(i%5)*26, Y: -20 - float64(i/5)*26},
			half, physics.BoxShape(half, half), physics.DynamicBody,
			palette[i%len(palette)], float64(i%4-2)*0.12,
		)
	}

	// Two balls: one bouncy so the restitution path is visible.
	s.addBall(core.Vec2{X: 300, Y: -60}, 7, 0.9)
	s.addBall(core.Vec2{X: 330, Y: -100}, 5, 0.4)
}

func (s *sandbox) addStatic(pos core.Vec2, angle, hw, hh float64) {
	s.world.Add(physics.RigidDef{
		Type:  physics.StaticBody,
		Pos:   pos,
		Angle: angle,
		Shape: physics.BoxShape(hw, hh),
		Layer: physics.Solid,
		Mask:  physics.Bit(physics.Debris) | physics.Bit(physics.Player),
	})
	s.static = append(s.static, part{pos: pos, angle: angle, w: hw * 2, h: hh * 2})
}

func (s *sandbox) addCrate(pos core.Vec2, half float64, shape physics.Shape, typ physics.RigidType, clr color.RGBA, angle float64) {
	body := s.world.Add(physics.RigidDef{
		Type:        typ,
		Pos:         pos,
		Angle:       angle,
		Shape:       shape,
		Density:     0.6,
		Friction:    0.5,
		Restitution: 0.1,
		Layer:       physics.Debris,
		Mask:        physics.Bit(physics.Solid) | physics.Bit(physics.Debris) | physics.Bit(physics.Player),
	})
	s.crates = append(s.crates, &crate{body: body, w: half * 2, h: half * 2, clr: clr})
}

func (s *sandbox) addBall(pos core.Vec2, r float64, restitution float64) {
	body := s.world.Add(physics.RigidDef{
		Type:        physics.DynamicBody,
		Pos:         pos,
		Shape:       physics.CircleShape(r),
		Density:     0.8,
		Friction:    0.3,
		Restitution: restitution,
		Layer:       physics.Debris,
		Mask:        physics.Bit(physics.Solid) | physics.Bit(physics.Debris) | physics.Bit(physics.Player),
	})
	s.crates = append(s.crates, &crate{
		body: body, w: r * 2, h: r * 2, round: true,
		clr: color.RGBA{R: 120, G: 200, B: 220, A: 255},
	})
}

func (s *sandbox) Name() string  { return "sandbox" }
func (s *sandbox) Priority() int { return prioWorld }

func (s *sandbox) Update(ctx *engine.Ctx) {
	s.frame++

	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		s.reset()
		return
	}

	// One fixed step per Update: the engine already decoupled the simulation
	// rate from the frame rate, and the solver wants a constant dt.
	s.prev = s.prev[:0]
	for _, c := range s.crates {
		s.prev = append(s.prev, c.body.Position())
	}
	s.world.Step(ctx.Clock.FixedStep)

	// The wireframe is queued in world space here and stroked by the drawer at
	// priority 900, after the sprites.
	s.world.DebugDraw(s.dd, color.RGBA{R: 90, G: 220, B: 140, A: 255})
}

func (s *sandbox) Draw(ctx *engine.Ctx, _ *ebiten.Image) {
	alpha := ctx.Clock.Alpha

	for i, c := range s.crates {
		pos := c.body.Position()
		if i < len(s.prev) {
			// Interpolate between the last two solver states, so a 60 Hz
			// simulation on a 120 Hz display does not stutter.
			pos.X = s.prev[i].X + (pos.X-s.prev[i].X)*alpha
			pos.Y = s.prev[i].Y + (pos.Y-s.prev[i].Y)*alpha
		}
		if c.round {
			s.pushBall(pos, c.body.Angle(), c.w/2, c.clr)
			continue
		}
		s.rd.Push(render.Sprite{
			Name:     "crate",
			Image:    s.quad,
			Pos:      pos,
			Origin:   core.Vec2{X: 0.5, Y: 0.5},
			Scale:    core.Vec2{X: c.w, Y: c.h},
			Rotation: c.body.Angle(),
			Color:    tint(c.clr),
		})
	}

	// The static scenery: floor, walls and ramp, drawn as flat slabs.
	for _, p := range s.static {
		s.rd.Push(render.Sprite{
			Name:     "solid",
			Image:    s.quad,
			Pos:      p.pos,
			Origin:   core.Vec2{X: 0.5, Y: 0.5},
			Scale:    core.Vec2{X: p.w, Y: p.h},
			Rotation: p.angle,
			Color:    tint(color.RGBA{R: 70, G: 78, B: 96, A: 255}),
		})
	}
}

// pushBall fakes a circle with a square scaled to its bounding box: at this
// resolution a 14px ball reads as a ball anyway, and the sandbox is about the
// solver, not about art.
func (s *sandbox) pushBall(pos core.Vec2, angle, r float64, clr color.RGBA) {
	_ = angle
	s.rd.Push(render.Sprite{
		Name:   "ball",
		Image:  s.quad,
		Pos:    pos,
		Origin: core.Vec2{X: 0.5, Y: 0.5},
		Scale:  core.Vec2{X: r * 2, Y: r * 2},
		Color:  tint(clr),
	})
}

// solid makes a 1x1 white texture: every sprite in the sandbox is that texture
// scaled and tinted, which is also the cheapest possible batch.
// tint turns a colour into the renderer's tint: sprites are drawn from a white
// texture, so a scale of (r, g, b, a) is exactly that colour.
func tint(c color.RGBA) ebiten.ColorScale {
	var cs ebiten.ColorScale
	cs.Scale(float32(c.R)/255, float32(c.G)/255, float32(c.B)/255, float32(c.A)/255)
	return cs
}

func solid() *ebiten.Image {
	img := ebiten.NewImage(1, 1)
	img.Fill(color.White)
	return img
}

func envString(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return def
		}
		n = n*10 + int(r-'0')
	}
	if n == 0 {
		return def
	}
	return n
}

// captureModule writes one frame and the solver's counters, then exits. Same
// contract as the two demos so a tool can drive all three.
type captureModule struct {
	s   *sandbox
	rd  *render.Renderer
	dir string
	at  int
}

func (c *captureModule) Name() string       { return "dev.capture" }
func (c *captureModule) Priority() int      { return prioCapture }
func (c *captureModule) Update(*engine.Ctx) {}

func (c *captureModule) Draw(ctx *engine.Ctx, dst *ebiten.Image) {
	if dst == nil || c.s.frame < c.at || ctx.Clock.Elapsed < 0.6 {
		return
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		log.Fatalf("capture: %v", err)
	}
	f, err := os.Create(filepath.Join(c.dir, "frame.png"))
	if err != nil {
		log.Fatalf("capture: %v", err)
	}
	if err := png.Encode(f, dst); err != nil {
		f.Close()
		log.Fatalf("capture: png: %v", err)
	}
	f.Close()

	stats := c.s.world.Stats()
	scene := map[string]any{
		"frame":    c.s.frame,
		"solver":   "box2d",
		"bodies":   stats.Bodies,
		"shapes":   stats.Shapes,
		"contacts": stats.Contacts,
		"islands":  stats.Islands,
		"drawn":    c.rd.Drawn,
		"crates":   len(c.s.crates),
		"energy":   math.Round(kinetic(c.s)*100) / 100,
	}
	blob, err := json.MarshalIndent(scene, "", "  ")
	if err != nil {
		log.Fatalf("capture: scene: %v", err)
	}
	if err := os.WriteFile(filepath.Join(c.dir, "scene.json"), blob, 0o644); err != nil {
		log.Fatalf("capture: scene: %v", err)
	}

	log.Printf("capture: wrote %s at frame %d (%d bodies settled)", c.dir, c.s.frame, stats.Bodies)
	os.Exit(0)
}

// kinetic sums the squared speed of every crate: a settled pile reads near zero,
// which is how a test can tell "it came to rest" from "it is still falling".
func kinetic(s *sandbox) float64 {
	var sum float64
	for _, c := range s.crates {
		v := c.body.Velocity()
		sum += v.X*v.X + v.Y*v.Y
	}
	return sum
}
