// Command enchant is the engine's UI showcase: a floating, draggable window with
// two input slots and three priced options — the shape Minecraft's enchantment
// table has — over a live scene, plus a scrolled bag window, a settings window
// with live theme swapping, drag and drop between slots, tooltips and a toast.
//
// Run it from the repository root:
//
//	go run ./examples/enchant
//
// Controls: mouse (drag a title bar to move a window, drag an item between slots,
// wheel to scroll the bag), or ↑↓ to move the focus, ←→ to adjust, Enter to
// confirm, Esc to quit.
package main

import (
	"flag"
	"log"

	"github.com/frank-515/fox-engine/examples/enchant/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

func main() {
	cap := demohost.DefineCapture(30)
	bag := flag.Bool("bag", false, "start with the bag window open")
	set := flag.Bool("set", false, "start with the settings window open")
	theme := flag.String("theme", "", "opening skin: dark, light or ember")
	flag.Parse()

	w, err := game.NewWorld(game.Options{
		FontPath:      demohost.Font,
		Deterministic: cap.Deterministic(),
		Devices:       cap.Devices(),
		StartBag:      *bag,
		StartSettings: *set,
		StartTheme:    *theme,
	})
	if err != nil {
		log.Fatalf("enchant: %v", err)
	}
	if m := cap.Module(w); m != nil {
		w.Add(m)
	}
	defer w.Close()

	if err := demohost.Run(w); err != nil {
		log.Fatal(err)
	}
}
