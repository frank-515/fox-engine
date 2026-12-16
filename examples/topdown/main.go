// Command topdown is the phase 2 demo of Fox Engine: 200 depth-sorted sprites
// in a scrolling level, an orthogonal camera that follows with smoothing and
// shakes on impact, a Chinese pixel-font HUD, and a toggleable wireframe layer.
//
// Run it with:
//
//	go run ./examples/topdown
package main

import (
	"log"

	"github.com/frank515/fox-engine/pkg/camera"
	"github.com/frank515/fox-engine/pkg/debug"
	"github.com/frank515/fox-engine/pkg/debugdraw"
	"github.com/frank515/fox-engine/pkg/engine"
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

	world := newGame(cam, rd, dd)

	eng := engine.New(engine.Config{
		Title:       "Fox Engine - phase 2 render & camera",
		Width:       viewW,
		Height:      viewH,
		WindowScale: 3,
	})
	// Priority order decides the phases: world pushes sprites at 10, the
	// renderer sorts and blits at 500, the HUD draws at 700, wires at 900 and
	// the developer overlay last at 1000.
	eng.Add(world, rd, newHUD(cam, rd, world), dd, debug.New())

	// Optional capture hook: writes frame.png + scene.json and exits, off
	// unless FOX_CAPTURE is set. This is what the MCP server drives.
	if c := newCapture(rd, cam, world); c != nil {
		eng.Add(c)
	}

	if err := eng.Run(); err != nil {
		log.Fatal(err)
	}
}
