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
	"os"
	"strconv"
	"strings"

	"github.com/frank-515/fox-engine/examples/enchant/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

// fontPath is the same pixel font the other demos use: the layout is designed
// against a 12px face, and a different face would change every row height.
const fontPath = "examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf"

func main() {
	var (
		capture = flag.String("capture", envString("FOX_CAPTURE", ""), "write frame.png + scene.json here and exit")
		frame   = flag.Int("capture-frame", envInt("FOX_CAPTURE_FRAME", 30), "frame to capture")
		bag     = flag.Bool("bag", false, "start with the bag window open")
		set     = flag.Bool("set", false, "start with the settings window open")
		theme   = flag.String("theme", "", "opening skin: dark, light or ember")
	)
	flag.Parse()

	w, err := game.NewWorld(game.Options{
		FontPath: fontPath,
		// A capture must be comparable: same frame number, same picture.
		Deterministic: *capture != "" || envString("FOX_DET", "") == "1",
		// Only the window build reads the mouse and keyboard.
		Devices:       *capture == "",
		StartBag:      *bag,
		StartSettings: *set,
		StartTheme:    *theme,
	})
	if err != nil {
		log.Fatalf("enchant: %v", err)
	}
	defer w.Close()

	if *capture != "" {
		w.Add(demohost.NewCapture(w, *capture, *frame))
	}
	if err := w.Run(); err != nil {
		log.Fatal(err)
	}
}

// envInt is the same for numbers: the capture tooling passes the frame through
// the environment, the flag is for a human.
func envInt(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envString(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
