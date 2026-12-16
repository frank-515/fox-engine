// Command topdown is the phase 3 demo of Fox Engine: the same 200 depth-sorted
// sprites and scrolling camera, now driven by the real subsystems. Entities live
// in an ECS world, movement comes from named input actions that switch between
// keyboard and gamepad by themselves, and a physics space with six layers plus a
// sensor channel decides what blocks the fox and which contact events fire.
//
// Run it with:
//
//	go run ./examples/topdown
package main

import (
	"log"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank515/fox-engine/pkg/camera"
	"github.com/frank515/fox-engine/pkg/debug"
	"github.com/frank515/fox-engine/pkg/debugdraw"
	"github.com/frank515/fox-engine/pkg/engine"
	"github.com/frank515/fox-engine/pkg/input"
	"github.com/frank515/fox-engine/pkg/render"
)

func main() {
	const (
		viewW = 480
		viewH = 270
	)

	// The camera, renderer and wireframe drawer are wired by hand. Nothing is
	// registered globally: a game that does not want rendering simply never
	// constructs a Renderer.
	cam := camera.New(viewW, viewH)
	rd := render.New(cam)
	dd := debugdraw.New(cam)

	// Bindings are data: WASD and the arrows both drive the same four actions,
	// and the map switches to the gamepad by itself the moment a stick moves or
	// a trigger is pressed.
	in := input.New()
	in.Bind(actUp, ebiten.KeyW, ebiten.KeyUp)
	in.Bind(actDown, ebiten.KeyS, ebiten.KeyDown)
	in.Bind(actLeft, ebiten.KeyA, ebiten.KeyLeft)
	in.Bind(actRight, ebiten.KeyD, ebiten.KeyRight)
	in.Bind(actFire, ebiten.KeySpace)
	in.BindButtons(actFire, ebiten.GamepadButton0)

	world := newGame(cam, rd, dd, in)

	eng := engine.New(engine.Config{
		Title:       "Fox Engine - phase 3 ecs, input & physics",
		Width:       viewW,
		Height:      viewH,
		WindowScale: 3,
	})
	// Priority order decides the phases: input is sampled first at 1, world
	// pushes sprites at 10, the renderer sorts and blits at 500, the HUD draws at
	// 700, wires at 900 and the developer overlay last at 1000.
	eng.Add(&inputModule{m: in}, world, rd, newHUD(cam, rd, world), dd, debug.New())

	// Optional capture hook: writes frame.png + scene.json and exits, off
	// unless FOX_CAPTURE is set. This is what the MCP server drives.
	if c := newCapture(rd, cam, world); c != nil {
		eng.Add(c)
	}

	if err := eng.Run(); err != nil {
		log.Fatal(err)
	}
}

// inputModule just samples the map once per frame. Keeping it a module (and not
// a call inside the game) means a game that has no input never pays for it, and
// the ordering is visible where every other priority is declared.
type inputModule struct{ m *input.Map }

func (i *inputModule) Name() string       { return "input" }
func (i *inputModule) Priority() int      { return 1 }
func (i *inputModule) Update(*engine.Ctx) { i.m.Update() }
