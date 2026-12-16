// Command ember is Ember Ring: a fox, a dagger and four fires in a dark 3D room.
//
// Run it from the repository root:
//
//	go run ./examples/ember
//
// Controls: WASD / arrows to move, J to swing, K to dash, L to throw a fire.
// The room is dark on purpose. A fire you throw lands and lights a pool; a hound
// you cannot see will find you first.
package main

import (
	"flag"
	"log"

	"github.com/frank-515/fox-engine/examples/ember/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

func main() {
	cap := demohost.DefineCapture(240)
	auto := flag.Bool("auto", demohost.EnvBool("FOX_AUTO_BOOL", false), "let the demo play itself")
	seed := flag.Uint64("seed", 1, "run seed: the same seed and inputs give the same run")
	flag.Parse()

	w, err := game.NewWorld(game.Options{
		FontPath:      demohost.Font,
		Deterministic: cap.Deterministic(),
		Devices:       cap.Devices(),
		Seed:          *seed,
		Auto:          *auto,
	})
	if err != nil {
		log.Fatalf("ember: %v", err)
	}
	if m := cap.Module(w); m != nil {
		w.Add(m)
	}
	defer w.Close()

	if err := demohost.Run(w); err != nil {
		log.Fatal(err)
	}
}
