package main

import (
	"image/color"
	"math"
	"math/rand"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/yohamta/donburi"

	"github.com/frank515/fox-engine/pkg/camera"
	"github.com/frank515/fox-engine/pkg/core"
	"github.com/frank515/fox-engine/pkg/debugdraw"
	"github.com/frank515/fox-engine/pkg/ecs"
	"github.com/frank515/fox-engine/pkg/engine"
	"github.com/frank515/fox-engine/pkg/input"
	"github.com/frank515/fox-engine/pkg/physics"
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

	bulletSize  = 4.0
	bulletSpeed = 240.0
	bulletLife  = 1.6 // seconds before a stray shot is recycled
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
	colBullet = color.RGBA{R: 255, G: 226, B: 130, A: 255}
	colWire   = color.RGBA{R: 80, G: 220, B: 160, A: 170}
	colShot   = color.RGBA{R: 120, G: 170, B: 255, A: 140}
)

// Actions are names, not keys: the same gameplay code runs on a keyboard, a pad
// or anything else that feeds the input map.
const (
	actUp    input.Action = "move.up"
	actDown  input.Action = "move.down"
	actLeft  input.Action = "move.left"
	actRight input.Action = "move.right"
	actFire  input.Action = "fire"
)

// HitWall is published once per fixed step in which the fox is pushed against
// something solid. The camera shakes in response, which proves the event bus
// still delivers across modules now that physics is the one raising the alarm.
type HitWall struct{ Side string }

// HitCrate is published when a bullet destroys a crate, so the HUD and the
// scene dump can prove the contact loop actually ran.
type HitCrate struct{ Name string }

// Sprite is the demo's view of an image. The engine renderer knows nothing about
// it: components live in the game, which is what keeps the ECS generic.
type Sprite struct {
	Image  *ebiten.Image
	Origin core.Vec2 // pivot inside the image; zero means top-left
	Layer  int       // -1 ground decals, 0 entities
	Feet   float64   // distance from the top edge to the depth-sorting line
}

// Collider links an entity to its physics body.
type Collider struct{ ID physics.BodyID }

// Prev keeps the fixed-step position from the previous tick so Draw can
// interpolate between two ticks instead of snapping to the newest one.
type Prev struct{ core.Vec2 }

// Player marks the fox; Bullet carries the remaining lifetime of a shot.
type Player struct{}
type Bullet struct{ Life float64 }

var (
	CTSprite = donburi.NewComponentType[Sprite]()
	CTBody   = donburi.NewComponentType[Collider]()
	CTPrev   = donburi.NewComponentType[Prev]()
	CTPlayer = donburi.NewComponentType[Player]()
	CTBullet = donburi.NewComponentType[Bullet]()
)

// game owns the world, the bodies and the art. It only talks to the engine
// through the module interfaces, and reaches the renderer, camera, wireframe
// drawer and input map through fields the constructor received: explicit
// dependencies, no globals.
type game struct {
	cam *camera.Camera
	rd  *render.Renderer
	dd  *debugdraw.Drawer
	in  *input.Map

	world *ecs.World
	space *physics.Space

	player *donburi.Entry

	foxImg, crateImg, mossImg, bulletImg *ebiten.Image

	facing   core.Vec2 // last non-zero movement direction, for shooting
	alpha    float64   // render interpolation factor, set in Update
	hits     int
	lastHit  string
	cratesN  int // live crates, kept as a counter so the HUD needs no walk
	bulletsN int
	shots    int // bullets that hit a crate
	contacts int // pairs reported by the last physics step
	seeded   bool

	// auto drives the fox without a hand on the keyboard when FOX_AUTO is set.
	// Headless captures need motion, and a scripted driver is one line of truth
	// instead of a fake input device pretending to be a player.
	auto       bool
	autoFire   bool
	ticks      int
	injectFire bool
}

func newGame(cam *camera.Camera, rd *render.Renderer, dd *debugdraw.Drawer, in *input.Map) *game {
	// FOX_AUTO=run walks and shoots, FOX_AUTO=walk only walks. Two modes, because
	// a frame that proves "the wall stops the fox" cannot also be a frame where
	// bullets have already cleared the path.
	mode := os.Getenv("FOX_AUTO")
	return &game{cam: cam, rd: rd, dd: dd, in: in, auto: mode != "", autoFire: mode == "run"}
}

func (g *game) Name() string  { return "game.world" }
func (g *game) Priority() int { return 10 }

func (g *game) Init(c *engine.Ctx) error {
	g.foxImg = newFoxImage()
	g.crateImg = newCrateImage()
	g.mossImg = newMossImage()
	g.bulletImg = newBulletImage()

	g.world = ecs.New()
	g.space = physics.NewSpace()

	// A fixed seed keeps the demo reproducible: same 200 crates, same order.
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < crates; i++ {
		g.spawnCrate(core.V(
			math.Round(24+rng.Float64()*(worldW-48)),
			math.Round(24+rng.Float64()*(worldH-48)),
		))
	}
	for i := 0; i < 14; i++ {
		g.spawnMoss(core.V(
			math.Round(rng.Float64()*worldW),
			math.Round(rng.Float64()*worldH),
		))
	}

	// Two showcase crates: one just below the fox and one just above it. The
	// first must draw in front, the second behind, which is the depth sorting
	// rule made visible in a single screenshot.
	// They sit one body-width to the right of the spawn point, not on top of it:
	// a crate inside the fox would push it out on the first step and look like a
	// physics bug.
	g.spawnCrate(core.V(worldW/2+24, worldH/2+8))
	g.spawnCrate(core.V(worldW/2+24, worldH/2-18))

	g.spawnPlayer(core.V(worldW/2, worldH/2))

	g.cam.Bounds = core.R(0, 0, worldW, worldH)
	g.cam.Zoom = 1
	g.cam.Follow = true
	g.cam.Snap(g.playerPos().Add(core.V(foxSize/2, foxSize/2)))

	core.Subscribe(c.Events, func(e HitWall) {
		g.hits++
		g.lastHit = e.Side
		// A hit is the textbook use for a shake: short, small, and decaying.
		g.cam.Shake(3.5, 0.16)
	})
	core.Subscribe(c.Events, func(e HitCrate) {
		g.cratesN--
		g.shots++
	})

	g.seeded = true
	return nil
}

// FixedUpdate owns gameplay: input, movement, shooting and the physics step,
// all on the fixed clock so behaviour does not change with the frame rate.
func (g *game) FixedUpdate(c *engine.Ctx, dt float64) {
	if !g.seeded {
		return
	}
	donburi.Get[Prev](g.player, CTPrev).Vec2 = g.playerPos()

	// Input is already intent, not keys: Vector prefers the stick and falls back
	// to whatever keys are bound to the four action names.
	v := g.in.Vector(actUp, actDown, actLeft, actRight)
	if g.auto {
		// Walk right along a zig-zag and shoot every 12 steps: enough to hit a
		// crate within the first second, which is what a capture frame needs.
		g.ticks++
		// Straight right into the showcase crate first, so a capture at frame 70
		// shows the fox stopped against a wall, then a slow zig-zag.
		v = core.V(1, math.Sin(float64(g.ticks)/9)*0.35)
		if g.autoFire && g.ticks%12 == 0 {
			g.injectFire = true
		}
	}
	if v.X != 0 || v.Y != 0 {
		g.facing = v.Normalized()
	}

	// Move resolves the axis-separated slide against every solid neighbour and
	// writes the resolved position back into the body.
	id := g.bodyOf(g.player)
	g.space.Move(id, v.Mul(foxSpeed*dt))
	g.clampPlayer(c, g.space.Body(id))

	if g.in.JustPressed(actFire) || g.injectFire {
		g.injectFire = false
		g.fire()
	}

	contacts := g.space.Step(dt)
	g.contacts = len(contacts)

	// Physics owns the truth after Step, so push it back into the ECS before
	// anything reads a position again.
	g.syncBodies()
	g.handleContacts(c, contacts)
	g.reapBullets(dt)

	// Deferred destruction: entities stay valid for the whole step and vanish at
	// the end of it, which keeps the loops above simple.
	g.world.Flush()
}

// Update advances the camera only. Variable-rate work, as promised by the
// three-phase loop.
func (g *game) Update(c *engine.Ctx) {
	if !g.seeded {
		return
	}
	g.alpha = c.Clock.Alpha
	g.cam.Target = g.drawPos().Add(core.V(foxSize/2, foxSize/2))
	g.cam.Update(c.Clock.DeltaTime)
}

// Draw fills the queue: ground first (direct vector drawing), then decals on
// layer -1, then every entity on layer 0 sorted by their feet.
func (g *game) Draw(c *engine.Ctx, dst *ebiten.Image) {
	if dst == nil || !g.seeded {
		return
	}
	g.drawGround(dst)

	// One walk over the ECS feeds the renderer. The fox is the only entity that
	// needs interpolation, because it is the only one moved by hand every step;
	// bullets use the same clock and are too small to shimmer.
	fp := g.drawPos()
	ecs.Each(g.world.World, func(e *donburi.Entry) {
		sp := donburi.Get[Sprite](e, CTSprite)
		p := ecs.Pos(e)
		if e == g.player {
			p = fp
		}
		g.rd.Push(render.Sprite{
			Name:   ecs.NameOf(e),
			Image:  sp.Image,
			Pos:    p,
			Origin: sp.Origin,
			Layer:  sp.Layer,
			// The feet, not the top edge: that is what makes a sprite lower on
			// screen draw in front of one higher up.
			SortY: p.Y + sp.Feet,
		})
	}, ecs.CTPosition, CTSprite)

	g.drawWires(fp)
}

// ---- spawning ---------------------------------------------------------

func (g *game) spawnCrate(p core.Vec2) *donburi.Entry {
	id := g.space.Add(physics.Body{
		Rect:  core.R(p.X, p.Y, crateSize, crateSize),
		Layer: physics.Solid,
		// Solid things care about the player and about bullets. The pair rule is
		// "either side's mask may match", so one direction is enough.
		Mask: physics.Bit(physics.Player) | physics.Bit(physics.Bullet),
	})
	e := g.world.Spawn(ecs.CTPosition, ecs.CTName, CTSprite, CTBody)
	ecs.SetPos(e, p)
	donburi.Get[ecs.Name](e, ecs.CTName).Value = "crate"
	donburi.Get[Collider](e, CTBody).ID = id
	donburi.Get[Sprite](e, CTSprite).Image = g.crateImg
	donburi.Get[Sprite](e, CTSprite).Feet = crateSize
	g.space.Body(id).Data = e
	g.cratesN++
	return e
}

func (g *game) spawnMoss(p core.Vec2) *donburi.Entry {
	// Ground decor has no body at all: not being in the physics world is the
	// cheapest way to say "this never collides".
	e := g.world.Spawn(ecs.CTPosition, ecs.CTName, CTSprite)
	ecs.SetPos(e, p)
	donburi.Get[ecs.Name](e, ecs.CTName).Value = "moss"
	sp := donburi.Get[Sprite](e, CTSprite)
	sp.Image = g.mossImg
	sp.Origin = core.V(8, 4)
	sp.Layer = -1
	return e
}

func (g *game) spawnPlayer(p core.Vec2) *donburi.Entry {
	id := g.space.Add(physics.Body{
		Rect:  core.R(p.X, p.Y, foxSize, foxSize),
		Layer: physics.Player,
		Mask:  physics.Bit(physics.Solid),
	})
	e := g.world.Spawn(ecs.CTPosition, ecs.CTName, CTSprite, CTBody, CTPrev, CTPlayer)
	ecs.SetPos(e, p)
	donburi.Get[ecs.Name](e, ecs.CTName).Value = "fox"
	donburi.Get[Collider](e, CTBody).ID = id
	donburi.Get[Sprite](e, CTSprite).Image = g.foxImg
	donburi.Get[Sprite](e, CTSprite).Feet = foxSize
	donburi.Get[Prev](e, CTPrev).Vec2 = p
	g.space.Body(id).Data = e
	g.player = e
	return e
}

func (g *game) fire() {
	dir := g.facing
	if dir.X == 0 && dir.Y == 0 {
		dir = core.V(1, 0)
	}
	// Spawn from the middle of the fox, not its corner, or shots look like they
	// come out of one shoulder.
	p := g.playerPos().Add(core.V(foxSize/2-bulletSize/2, foxSize/2-bulletSize/2))

	id := g.space.Add(physics.Body{
		Rect:   core.R(p.X, p.Y, bulletSize, bulletSize),
		Vel:    dir.Mul(bulletSpeed),
		Layer:  physics.Bullet,
		Mask:   physics.Bit(physics.Solid) | physics.Bit(physics.Enemy),
		Sensor: true, // it reports the hit; it is not stopped by it
	})

	e := g.world.Spawn(ecs.CTPosition, ecs.CTName, CTSprite, CTBody, CTBullet)
	ecs.SetPos(e, p)
	donburi.Get[ecs.Name](e, ecs.CTName).Value = "bullet"
	donburi.Get[Collider](e, CTBody).ID = id
	donburi.Get[Sprite](e, CTSprite).Image = g.bulletImg
	donburi.Get[Sprite](e, CTSprite).Feet = bulletSize
	donburi.Get[Bullet](e, CTBullet).Life = bulletLife
	g.space.Body(id).Data = e
	g.bulletsN++
}

// ---- helpers ----------------------------------------------------------

func (g *game) bodyOf(e *donburi.Entry) physics.BodyID {
	return donburi.Get[Collider](e, CTBody).ID
}

func (g *game) playerPos() core.Vec2 { return ecs.Pos(g.player) }

// drawPos interpolates between the last two fixed steps using the engine's
// leftover-time alpha. On a 120Hz display this is what stops the picture from
// juddering, because renders outnumber steps.
func (g *game) drawPos() core.Vec2 {
	cur := g.playerPos()
	prev := donburi.Get[Prev](g.player, CTPrev).Vec2
	// Snap to whole pixels after interpolating, otherwise a pixel-art sprite
	// shimmers as it slides across texels.
	return core.V(
		math.Round(prev.X+(cur.X-prev.X)*g.alpha),
		math.Round(prev.Y+(cur.Y-prev.Y)*g.alpha),
	)
}

// clampPlayer keeps the fox inside the level. The border is not a body: a clamp
// plus an event is cheaper and reports the side that stopped it.
func (g *game) clampPlayer(c *engine.Ctx, b *physics.Body) {
	var side string
	if b.X < 0 {
		b.X, side = 0, "左"
	} else if b.X > worldW-foxSize {
		b.X, side = worldW-foxSize, "右"
	}
	if b.Y < 0 {
		b.Y, side = 0, "上"
	} else if b.Y > worldH-foxSize {
		b.Y, side = worldH-foxSize, "下"
	}
	if side != "" {
		ecs.SetPos(g.player, core.V(b.X, b.Y))
		core.Publish(c.Events, HitWall{Side: side})
	}
}

// syncBodies copies physics results back into the ECS.
func (g *game) syncBodies() {
	ecs.Each(g.world.World, func(e *donburi.Entry) {
		c := donburi.Get[Collider](e, CTBody)
		if b := g.space.Body(c.ID); b != nil {
			ecs.SetPos(e, core.V(b.X, b.Y))
		}
	}, ecs.CTPosition, CTBody)
}

// handleContacts turns raw pairs into gameplay: a wall hit shakes the camera, a
// bullet hitting a crate destroys both.
func (g *game) handleContacts(c *engine.Ctx, contacts []physics.Contact) {
	for _, ct := range contacts {
		if ct.Kind != physics.Enter {
			continue
		}
		ba, bb := g.space.Body(ct.A), g.space.Body(ct.B)
		if ba == nil || bb == nil {
			continue
		}
		switch {
		case isPlayer(ba) && bb.Layer == physics.Solid:
			core.Publish(c.Events, HitWall{Side: "墙"})
		case isPlayer(bb) && ba.Layer == physics.Solid:
			core.Publish(c.Events, HitWall{Side: "墙"})
		case ba.Layer == physics.Bullet && bb.Layer == physics.Solid:
			g.hit(ba, bb, c)
		case bb.Layer == physics.Bullet && ba.Layer == physics.Solid:
			g.hit(bb, ba, c)
		}
	}
}

// hit destroys the crate and the bullet that struck it.
func (g *game) hit(bullet, crate *physics.Body, c *engine.Ctx) {
	be, _ := bullet.Data.(*donburi.Entry)
	ce, _ := crate.Data.(*donburi.Entry)
	if be != nil {
		g.despawn(be)
	}
	if ce != nil {
		name := ecs.NameOf(ce)
		g.despawn(ce)
		core.Publish(c.Events, HitCrate{Name: name})
	}
}

// despawn removes an entity and its body. The entity removal is deferred by the
// world; the body removal is immediate, because a body that is gone must stop
// reporting contacts this very step.
func (g *game) despawn(e *donburi.Entry) {
	if e.HasComponent(CTBody) {
		c := donburi.Get[Collider](e, CTBody)
		if g.space.Body(c.ID) != nil {
			if e.HasComponent(CTBullet) && g.bulletsN > 0 {
				g.bulletsN--
			}
			g.space.Remove(c.ID)
		}
	}
	g.world.Destroy(e)
}

// reapBullets retires shots that lived too long or left the level.
func (g *game) reapBullets(dt float64) {
	ecs.Each(g.world.World, func(e *donburi.Entry) {
		b := donburi.Get[Bullet](e, CTBullet)
		b.Life -= dt
		p := ecs.Pos(e)
		out := p.X < -bulletSize || p.Y < -bulletSize || p.X > worldW || p.Y > worldH
		if b.Life <= 0 || out {
			g.despawn(e)
		}
	}, ecs.CTPosition, CTBullet)
}

func isPlayer(b *physics.Body) bool { return b.Layer == physics.Player }

// drawWires queues the debug geometry: body boxes and the fox pivot cross.
func (g *game) drawWires(foxPos core.Vec2) {
	g.dd.Rect(core.R(foxPos.X, foxPos.Y, foxSize, foxSize), colWire)
	g.dd.Cross(core.V(foxPos.X+foxSize/2, foxPos.Y+foxSize), 3, colWire)

	view := g.cam.ViewRect()
	g.space.Each(func(_ physics.BodyID, b *physics.Body) {
		if !b.Rect.Intersects(view) {
			return
		}
		switch b.Layer {
		case physics.Solid:
			g.dd.Rect(b.Rect, colWire)
		case physics.Player:
			// drawn above with the interpolated position
		default:
			g.dd.Rect(b.Rect, colShot)
		}
	})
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

func newBulletImage() *ebiten.Image {
	img := ebiten.NewImage(int(bulletSize), int(bulletSize))
	vector.DrawFilledRect(img, 0, 0, bulletSize, bulletSize, colBullet, false)
	return img
}
