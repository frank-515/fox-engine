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
	"os"
	"strconv"
	"strings"

	"github.com/frank-515/fox-engine/examples/uilab/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

// fontPath is the same pixel font the other demos use: the layout is designed
// against a 12px face, and a different face would change every row height.
const fontPath = "examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf"

func main() {
	var (
		capture = flag.String("capture", envString("FOX_CAPTURE", ""), "write frame.png + scene.json here and exit")
		frame   = flag.Int("capture-frame", envInt("FOX_CAPTURE_FRAME", 30), "frame to capture")
		tab     = flag.Int("tab", 0, "start on this page: 0 音频, 1 图像, 2 按键")
		modal   = flag.Bool("modal", false, "start with the confirm dialog open")
	)
	flag.Parse()

	w, err := game.NewWorld(game.Options{
		FontPath: fontPath,
		// A capture must be comparable: same frame number, same picture.
		Deterministic: *capture != "" || envString("FOX_DET", "") == "1",
		// Only the window build reads the mouse and keyboard; a capture or a
		// headless host drives the scene through its own input path.
		Devices:    *capture == "",
		StartTab:   *tab,
		StartModal: *modal,
	})
	if err != nil {
		log.Fatalf("uilab: %v", err)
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
