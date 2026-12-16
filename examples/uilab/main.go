// Command uilab is the engine's UI demo and its proof that "usable UI" is a
// feature of the engine, not of one game: a settings screen with tabs, sliders,
// toggles, option rows, a confirmation dialog, a toast and tooltips — every part
// of it pickable by name and clickable by coordinate, from a window or from a
// headless host.
//
// Run it from the repository root:
//
//	go run ./examples/uilab
//
// Controls: mouse, or ↑↓ to move, ←→ to adjust, Enter to confirm, Esc to close a
// dialog.
package main

import (
	"flag"
	"log"

	"github.com/frank-515/fox-engine/examples/uilab/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

func main() {
	cap := demohost.DefineCapture(30)
	tab := flag.Int("tab", 0, "start on this page: 0 音频, 1 图像, 2 按键")
	modal := flag.Bool("modal", false, "start with the confirm dialog open")
	flag.Parse()

	w, err := game.NewWorld(game.Options{
		FontPath: demohost.Font,
		// A capture must be comparable: same frame number, same picture.
		Deterministic: cap.Deterministic(),
		// Only the window build reads the mouse and keyboard; a capture or a
		// headless host drives the scene through its own input path.
		Devices:    cap.Devices(),
		StartTab:   *tab,
		StartModal: *modal,
	})
	if err != nil {
		log.Fatalf("uilab: %v", err)
	}
	if m := cap.Module(w); m != nil {
		w.Add(m)
	}
	defer w.Close()

	if err := demohost.Run(w); err != nil {
		log.Fatal(err)
	}
}
