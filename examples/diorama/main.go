// Command diorama is the engine's 3D showcase: a fox statue on a pedestal in a
// real 3D room, a crate loaded from an OBJ file, embers that always face the
// camera, a menu whose background keeps turning, and — in the same frame — a
// 3D cube and a flipping card drawn inside the widget layer.
//
// Run it from the repository root:
//
//	go run ./examples/diorama
//
// Controls: drag the view to orbit, wheel to zoom, Esc for the menu, Enter to
// walk back in.
package main

import (
	"flag"
	"log"

	"github.com/frank-515/fox-engine/examples/diorama/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

func main() {
	cap := demohost.DefineCapture(30)
	menu := flag.Bool("menu", false, "start in the menu instead of the hall")
	theme := flag.String("theme", "", "opening skin: dark, light or ember")
	exhibit := flag.String("exhibit", "", "select an exhibit at start: fox, crate or ember")
	noEmber := flag.Bool("no-embers", false, "start with the embers switched off")
	bloom := flag.Bool("bloom", demohost.EnvBool("FOX_BLOOM", false), "run the room through the bloom chain")
	lit := flag.Bool("lit", demohost.EnvBool("FOX_LIT", false), "light the room with a 2D light map and a normal map")
	flag.Parse()

	w, err := game.NewWorld(game.Options{
		FontPath:      demohost.Font,
		Deterministic: cap.Deterministic(),
		Devices:       cap.Devices(),
		StartMenu:     *menu,
		StartTheme:    *theme,
		StartItem:     *exhibit,
		NoEmbers:      *noEmber,
		Bloom:         *bloom,
		Lit:           *lit,
	})
	if err != nil {
		log.Fatalf("diorama: %v", err)
	}
	if m := cap.Module(w); m != nil {
		w.Add(m)
	}
	defer w.Close()

	if err := demohost.Run(w); err != nil {
		log.Fatal(err)
	}
}
