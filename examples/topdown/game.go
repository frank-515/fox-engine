package main

import (
	"image/color"
	"math"
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank515/fox-engine/pkg/camera"
	"github.com/frank515/fox-engine/pkg/core"
	"github.com/frank515/fox-engine/pkg/debugdraw"
	"github.com/frank515/fox-engine/pkg/engine"
	"github.com/frank515/fox-engine/pkg/render"
)

const (
	// The level is a little larger than the 480x270 canvas, so the camera
	// scrolls and culling has something to do, while most of the 200 crates
	// still fit in one screen.
	worldW = 900.0
	worldH = 400.0

	foxSize   = 16.0
	foxSpeed  = 110.0 // world pixels per second
	crateSize = 12.0
	crates    = 200
	grid      = 32.0
)

var (
	colGround = color.RGBA{R: 26, G: 24, B: 34, A: 255}
	colGrid   = color.RGBA{R: 36, G: 33, B: 46, A: 255}
	colFur    = color.RGBA{R: 226, G: 126, B: 58, A: 255}
	colFurLow = color.RGBA{R: 150, G: 74, B: 30, A: 255}
	colCream  = color.RGBA{R: 248, G: 226, B: 188, A: 255}
	colDark   = color.RGBA{R: 52, G: 32, B: 24, A: 255}
	colCrate  = color.RGBA{R: 138, G: 92, B: 46, A: 255}
	colCrateH = color.RGBA{R: 168, G: 118, B: 64, A: 255}
	colCrateL = color.RGBA{R: 92, G: 58, B: 28, A: 255}
	colMoss   = color.RGBA{R: 38, G: 58, B: 44, A: 255}
	colWire   = color.RGBA{R: 80, G: 220, B: 160, A: 170}
)

// HitWall is published once per fixed step in which the fox is pushed against
// the level border. The camera shakes in response, which proves the event bus
// still delivers across modules now that there is a real renderer in between.
type HitWall struct{ Side string }

// crate is one static prop. Its shadow is not a separate sprite: depth sorting
// is the point of this phase, not shadows.
type crate struct {
	pos core.Vec2
}

// game owns the level, the fox and the art. It only talks to the engine through
// the module interfaces, and reaches the renderer, camera and wireframe drawer
// through fields the constructor received: explicit dependencies, no globals.
type game struct {
	cam *camera.Camera
	rd  *render.Renderer
	dd  *debugdraw.Drawer

	// Fixed-step position and the previous one, used for interpolation.
	px, py   float64
	ppx, ppy float64

	crates []crate
	moss   []core.Vec2

	foxImg, crateImg, mossImg *ebiten.Image

	hits    int
	lastHit string
	seeded  bool
}

func newGame(cam *camera.Camera, rd *render.Renderer, dd *debugdraw.Drawer) *game {
	return &game{cam: cam, rd: rd, dd: dd}
}

func (g *game) Name() string  { return "game.world" }
func (g *game) Priority() int { return 10 }

func (g *game) Init(c *engine.Ctx) error {
	g.foxImg = newFoxImage()
	g.crateImg = newCrateImage()
	g.mossImg = newMossImage()

	// A fixed seed keeps the demo reproducible: same 200 crates, same order.
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < crates; i++ {
		g.crates = append(g.crates, crate{pos: core.V(
			math.Round(24+rng.Float64()*(worldW-48)),
			math.Round(24+rng.Float64()*(worldH-48)),
		)})
	}
	for i := 0; i < 14; i++ {
		g.moss = append(g.moss, core.V(
			math.Round(rng.Float64()*worldW),
			math.Round(rng.Float64()*worldH),
		))
	}

	// Two showcase crates: one just below the fox and one just above it. The
	// first must draw in front, the second behind, which is the depth sorting
	// rule made visible in a single screenshot.
	g.crates = append(g.crates,
		crate{pos: core.V(worldW/2+2, worldH/2+10)},
		crate{pos: core.V(worldW/2+2, worldH/2-8)},
	)

	g.px, g.py = worldW/2, worldH/2
	g.ppx, g.ppy = g.px, g.py

	g.cam.Bounds = core.R(0, 0, worldW, worldH)
	g.cam.Zoom = 1
	g.cam.Follow = true
	g.cam.Snap(core.V(g.px+foxSize/2, g.py+foxSize/2))

	core.Subscribe(c.Events, func(e HitWall) {
		g.hits++
		g.lastHit = e.Side
		// A hit is the textbook use for a shake: short, small, and decaying.
		g.cam.Shake(3.5, 0.16)
	})
	g.seeded = true
	return nil
}

// FixedUpdate owns gameplay: input, movement and collision, all on the fixed
// clock so behaviour does not change with the frame rate.
func (g *game) FixedUpdate(c *engine.Ctx, dt float64) {
	g.ppx, g.ppy = g.px, g.py

	var dx, dy float64
	if ebiten.IsKeyPressed(ebiten.KeyA) || ebiten.IsKeyPressed(ebiten.KeyLeft) {
		dx--
	}
	if ebiten.IsKeyPressed(ebiten.KeyD) || ebiten.IsKeyPressed(ebiten.KeyRight) {
		dx++
	}
	if ebiten.IsKeyPressed(ebiten.KeyW) || ebiten.IsKeyPressed(ebiten.KeyUp) {
		dy--
	}
	if ebiten.IsKeyPressed(ebiten.KeyS) || ebiten.IsKeyPressed(ebiten.KeyDown) {
		dy++
	}
	if dx != 0 && dy != 0 {
		const inv = 0.7071067811865476
		dx *= inv
		dy *= inv
	}

	g.px += dx * foxSpeed * dt
	g.py += dy * foxSpeed * dt

	// Level border, one axis at a time, so a diagonal hit still reports the
	// side that actually stopped the fox.
	if g.px < 0 {
		g.px = 0
		core.Publish(c.Events, HitWall{Side: "左"})
	} else if g.px > worldW-foxSize {
		g.px = worldW - foxSize
		core.Publish(c.Events, HitWall{Side: "右"})
	}
	if g.py < 0 {
		g.py = 0
		core.Publish(c.Events, HitWall{Side: "上"})
	} else if g.py > worldH-foxSize {
		g.py = worldH - foxSize
		core.Publish(c.Events, HitWall{Side: "下"})
	}
}

// Update advances the camera only. Variable-rate work, as promised by the
// three-phase loop.
func (g *game) Update(c *engine.Ctx) {
	if !g.seeded {
		return
	}
	a := c.Clock.Alpha
	g.cam.Target = core.V(
		g.ppx+(g.px-g.ppx)*a+foxSize/2,
		g.ppy+(g.py-g.ppy)*a+foxSize/2,
	)
	g.cam.Update(c.Clock.DeltaTime)
}

// Draw fills the queue: ground first (direct vector drawing), then decals on
// layer -1, then every entity on layer 0 sorted by their feet.
func (g *game) Draw(c *engine.Ctx, dst *ebiten.Image) {
	if dst == nil {
		return
	}
	g.drawGround(dst)

	// Layer -1: ground decals never occlude anything, whatever their y.
	for _, p := range g.moss {
		g.rd.Push(render.Sprite{
			Name:   "moss",
			Image:  g.mossImg,
			Pos:    p,
			Origin: core.V(8, 4),
			Layer:  -1,
		})
	}

	for i := range g.crates {
		p := g.crates[i].pos
		g.rd.Push(render.Sprite{
			Name:  "crate",
			Image: g.crateImg,
			Pos:   p,
			// The feet, not the top edge: that is what makes a sprite lower on
			// screen draw in front of one higher up.
			SortY: p.Y + crateSize,
		})
	}

	a := c.Clock.Alpha
	// Snap to whole pixels after interpolating, otherwise a pixel-art sprite
	// shimmers as it slides across texels.
	fx := math.Round(g.ppx + (g.px-g.ppx)*a)
	fy := math.Round(g.ppy + (g.py-g.ppy)*a)
	g.rd.Push(render.Sprite{
		Name:  "fox",
		Image: g.foxImg,
		Pos:   core.V(fx, fy),
		SortY: fy + foxSize,
	})

	g.drawWires(core.V(fx, fy))
}

// drawWires queues the debug geometry: the fox box, a cross on its pivot, and
// the boxes of the crates the camera can actually see.
func (g *game) drawWires(foxPos core.Vec2) {
	foxBox := core.R(foxPos.X, foxPos.Y, foxSize, foxSize)
	g.dd.Rect(foxBox, colWire)
	g.dd.Cross(core.V(foxPos.X+foxSize/2, foxPos.Y+foxSize), 3, colWire)

	view := g.cam.ViewRect()
	for i := range g.crates {
		p := g.crates[i].pos
		box := core.R(p.X, p.Y, crateSize, crateSize)
		if !box.Intersects(view) {
			continue
		}
		g.dd.Rect(box, colWire)
	}
}

func (g *game) drawGround(dst *ebiten.Image) {
	dst.Fill(colGround)

	view := g.cam.ViewRect()
	_, sh := g.cam.ViewSize()

	// Vertical lines, projected through the camera so they shake with the world.
	z := g.cam.ZoomOrOne()
	x0 := math.Floor(view.X/grid) * grid
	for x := x0; x <= view.Right(); x += grid {
		p := g.cam.WorldToScreen(core.V(x, view.Y))
		vector.DrawFilledRect(dst, float32(math.Round(p.X)), float32(math.Round(p.Y)), float32(z), float32(sh*z), colGrid, false)
	}
	y0 := math.Floor(view.Y/grid) * grid
	for y := y0; y <= view.Bottom(); y += grid {
		p := g.cam.WorldToScreen(core.V(view.X, y))
		vector.DrawFilledRect(dst, float32(math.Round(p.X)), float32(math.Round(p.Y)), float32(g.cam.ViewW), float32(z), colGrid, false)
	}
}

// newFoxImage draws the player sprite procedurally: 16x16, ears up, cream
// muzzle. No external art in this phase, so the demo stays self-contained.
func newFoxImage() *ebiten.Image {
	const s = foxSize
	img := ebiten.NewImage(int(s), int(s))

	// Ears.
	vector.DrawFilledRect(img, 2, 0, 4, 4, colFurLow, false)
	vector.DrawFilledRect(img, 10, 0, 4, 4, colFurLow, false)
	// Body.
	vector.DrawFilledRect(img, 1, 3, 14, 12, colFur, false)
	// Belly and muzzle.
	vector.DrawFilledRect(img, 4, 9, 8, 5, colCream, false)
	// Eyes.
	vector.DrawFilledRect(img, 4, 5, 2, 2, colDark, false)
	vector.DrawFilledRect(img, 10, 5, 2, 2, colDark, false)
	// Tail tip.
	vector.DrawFilledRect(img, 13, 11, 3, 3, colCream, false)
	return img
}

func newCrateImage() *ebiten.Image {
	const s = crateSize
	img := ebiten.NewImage(int(s), int(s))
	vector.DrawFilledRect(img, 0, 0, s, s, colCrate, false)
	// One light edge on top and one dark on the bottom read as a bevel at 12px.
	vector.DrawFilledRect(img, 0, 0, s, 1, colCrateH, false)
	vector.DrawFilledRect(img, 0, 0, 1, s, colCrateH, false)
	vector.DrawFilledRect(img, 0, s-1, s, 1, colCrateL, false)
	vector.DrawFilledRect(img, s-1, 0, 1, s, colCrateL, false)
	return img
}

func newMossImage() *ebiten.Image {
	img := ebiten.NewImage(16, 8)
	vector.DrawFilledCircle(img, 8, 4, 4, colMoss, false)
	return img
}
