// Command platformer is the engine's second demo, and the reason "general" is a
// claim instead of a hope: a side-view game with gravity, one-way platforms, a
// ramp, a two-level transition, a save file and a parallax background, built out
// of the same packages the top-down shooter uses and with no engine changes to
// make room for it.
//
// Run it from the repository root:
//
//	go run ./examples/platformer
//
// Controls: A/D or the arrows to run, Space to jump, S to fall through a platform,
// and R to forget the save.
//
// This file is only the entry point: flags, environment, and the two switches a
// developer flips (capture, auto-pilot). The game itself lives in
// examples/platformer/game, which the headless host imports, so a test steps the
// same modules a player does.
package main

import (
	"flag"
	"log"
	"os"
	"strings"

	"github.com/frank-515/fox-engine/examples/platformer/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

func main() {
	// platformerSettle keeps a capture from reporting nonsense: Ebiten's measured FPS
	// is meaningless in the first frames, so a capture waits for a settled clock.
	const platformerSettle = 0.6

	var (
		capture = flag.String("capture", envString("FOX_CAPTURE", ""), "write frame.png + scene.json here and exit")
		frame   = flag.Int("capture-frame", envInt("FOX_CAPTURE_FRAME", 60), "frame to capture")
	)
	flag.Parse()

	w := game.NewWorld(game.WorldOptions{
		Auto: envString("FOX_AUTO", "") == "run",
		// A capture (or FOX_NO_SAVE=1) starts from a clean slate, so the same
		// frame number always shows the same level.
		NoSave: *capture != "" || envString("FOX_NO_SAVE", "") == "1",
		// Captures must be comparable: same frame number, same picture.
		Deterministic: *capture != "" || envString("FOX_DET", "") == "1",
	})
	if *capture != "" {
		w.Renderer().TrackLastFrame = true
		w.Add(demohost.NewCapture(w, *capture, *frame, demohost.WithSettle(platformerSettle)))
	}
	defer w.Close()
	if err := w.Run(); err != nil {
		log.Fatal(err)
	}
}

func envString(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return def
		}
		n = n*10 + int(r-'0')
	}
	if n == 0 {
		return def
	}
	return n
}
