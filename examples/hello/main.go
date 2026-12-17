// Command hello is a Fox Engine demo: one square, four ways to drive it.
//
//	go run ./examples/hello                      # window
//	go run ./examples/hello -capture out -capture-frame 60   # one still + scene.json
//	go run ./cmd/fox-headless -game hello          # headless, over stdin
//
// Arrow keys move the square. Nothing here is specific to this demo: the entry
// point is the same shape every game branch uses, which is why the headless
// host and the MCP tools work on it without a line of glue.
package main

import (
	"flag"
	"log"

	"github.com/frank-515/fox-engine/examples/hello/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

func main() {
	cap := demohost.DefineCapture(30)
	flag.Parse()

	w, err := game.NewWorld(game.Options{
		Deterministic: cap.Deterministic(),
		Auto:          demohost.EnvBool("FOX_AUTO_BOOL", false),
	})
	if err != nil {
		log.Fatal(err)
	}
	// The capture module photographs this world at the asked frame. A capture
	// settles for a moment first so a simulation has moved before the shutter.
	// FOX_AUTO_BOOL is the one auto-play spelling every demo and tool shares.
	if m := cap.Module(w, demohost.WithSettle(0.2)); m != nil {
		w.Add(m)
	}
	if err := w.Run(); err != nil {
		log.Fatal(err)
	}
}
