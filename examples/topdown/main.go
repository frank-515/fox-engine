// Command topdown is the phase 1 demo of Fox Engine: a 480x270 canvas, a
// square you can drive around, an interpolated render, and the debug overlay.
//
// Run it with:
//
//	go run ./examples/topdown
package main

import (
	"fmt"
	"image/color"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank515/fox-engine/pkg/core"
	"github.com/frank515/fox-engine/pkg/debug"
	"github.com/frank515/fox-engine/pkg/engine"
)

const (
	playerSize  = 16.0
	playerSpeed = 90.0 // logical pixels per second
	dotSpacing  = 32
)

// EdgeHit is published whenever the player is pushed against a canvas border.
// It exists to prove the event bus works end to end: the publisher does not
// know who listens, and delivery happens after the frame is over.
type EdgeHit struct{ Side string }

// player is a module that owns its own state. Nothing else touches it, which
// is the point of the module contract.
type player struct {
	x, y   float64 // current position, advanced by fixed steps
	px, py float64 // previous position, used for interpolation
	hits   int
	side   string
}

func newPlayer() *player { return &player{} }

func (p *player) Name() string  { return "game.player" }
func (p *player) Priority() int { return 10 }

func (p *player) Init(c *engine.Ctx) error {
	p.x = float64(c.Screen.W)/2 - playerSize/2
	p.y = float64(c.Screen.H)/2 - playerSize/2
	p.px, p.py = p.x, p.y

	core.Subscribe(c.Events, func(e EdgeHit) {
		p.hits++
		p.side = e.Side
	})
	return nil
}

// FixedUpdate moves the player on the fixed clock, so behaviour does not
// depend on the real frame rate.
func (p *player) FixedUpdate(c *engine.Ctx, dt float64) {
	p.px, p.py = p.x, p.y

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
		// Diagonal movement must not be faster than straight movement.
		const inv = 0.7071067811865476
		dx *= inv
		dy *= inv
	}

	p.x += dx * playerSpeed * dt
	p.y += dy * playerSpeed * dt

	if p.x < 0 {
		p.x = 0
		core.Publish(c.Events, EdgeHit{Side: "left"})
	}
	if p.x > float64(c.Screen.W)-playerSize {
		p.x = float64(c.Screen.W) - playerSize
		core.Publish(c.Events, EdgeHit{Side: "right"})
	}
	if p.y < 0 {
		p.y = 0
		core.Publish(c.Events, EdgeHit{Side: "top"})
	}
	if p.y > float64(c.Screen.H)-playerSize {
		p.y = float64(c.Screen.H) - playerSize
		core.Publish(c.Events, EdgeHit{Side: "bottom"})
	}
}

// Update is intentionally empty: the player has no variable-rate logic yet.
// Phase 2 puts animation and camera work here.

// Draw interpolates between the previous and current fixed-step positions with
// the clock alpha. Without this the square would stutter on a 120Hz display.
func (p *player) Draw(c *engine.Ctx, dst *ebiten.Image) {
	if dst == nil {
		return
	}
	a := c.Clock.Alpha
	x := p.px + (p.x-p.px)*a
	y := p.py + (p.y-p.py)*a

	// A faint dot grid makes movement readable at 480x270.
	dot := color.RGBA{R: 40, G: 36, B: 48, A: 255}
	for gx := dotSpacing; gx < c.Screen.W; gx += dotSpacing {
		for gy := dotSpacing; gy < c.Screen.H; gy += dotSpacing {
			vector.DrawFilledRect(dst, float32(gx), float32(gy), 1, 1, dot, false)
		}
	}

	body := color.RGBA{R: 255, G: 140, B: 40, A: 255}
	vector.DrawFilledRect(dst, float32(x), float32(y), playerSize, playerSize, body, false)

	ebitenutil.DebugPrintAt(dst,
		fmt.Sprintf("WASD / arrows to move\nedge hits %d (%s)", p.hits, p.side),
		4, c.Screen.H-30)
}

func main() {
	eng := engine.New(engine.Config{
		Title:       "Fox Engine - phase 1 skeleton",
		Width:       480,
		Height:      270,
		WindowScale: 3,
	})
	eng.Add(newPlayer(), debug.New())

	if err := eng.Run(); err != nil {
		log.Fatal(err)
	}
}
