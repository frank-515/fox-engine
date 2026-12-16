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
	"os"
	"strconv"
	"strings"

	"github.com/frank-515/fox-engine/examples/diorama/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

// fontPath is the same pixel font the other demos use: the layout is designed
// against a 12px face, and a different face would change every row height.
const fontPath = "examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf"

func main() {
	var (
		capture = flag.String("capture", envString("FOX_CAPTURE", ""), "write frame.png + scene.json here and exit")
		frame   = flag.Int("capture-frame", envInt("FOX_CAPTURE_FRAME", 30), "frame to capture")
		menu    = flag.Bool("menu", false, "start in the menu instead of the hall")
		theme   = flag.String("theme", "", "opening skin: dark, light or ember")
		exhibit = flag.String("exhibit", "", "select an exhibit at start: fox, crate or ember")
		noEmber = flag.Bool("no-embers", false, "start with the embers switched off")
	)
	flag.Parse()

	w, err := game.NewWorld(game.Options{
		FontPath: fontPath,
		// A capture must be comparable: same frame number, same picture.
		Deterministic: *capture != "" || envString("FOX_DET", "") == "1",
		// Only the window build reads the mouse and keyboard.
		Devices:    *capture == "",
		StartMenu:  *menu,
		StartTheme: *theme,
		StartItem:  *exhibit,
		NoEmbers:   *noEmber,
	})
	if err != nil {
		log.Fatalf("diorama: %v", err)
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
