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

	"github.com/frank-515/fox-engine/examples/platformer/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

// platformerSettle keeps a capture from reporting nonsense: Ebiten's measured FPS
// is meaningless in the first frames, so a capture waits for a settled clock.
const platformerSettle = 0.6

func main() {
	cap := demohost.DefineCapture(60)
	story := flag.String("story", "", `open this conversation on frame zero (a pose for screenshots: "owl")`)
	f3 := flag.Bool("f3", false, "open the F3 debug panel on frame zero (a pose for screenshots)")
	flag.Parse()

	w := game.NewWorld(game.WorldOptions{
		Auto: demohost.EnvString("FOX_AUTO", "") == "run",
		// FOX_DISSOLVE pins the death dissolve at a fixed amount (0..1) so a
		// baseline can photograph the middle of it; the real effect lasts 0.35s.
		Dissolve: demohost.EnvFloat("FOX_DISSOLVE", 0),
		// A capture (or FOX_NO_SAVE=1) starts from a clean slate, so the same
		// frame number always shows the same level.
		NoSave:        cap.Asked() || demohost.EnvBool("FOX_NO_SAVE", false),
		Deterministic: cap.Deterministic(),
		// A window has a mouse; the dialogue box wants it.
		Devices: true,
		// F3 panel: built hidden, so a plain run looks like a plain run.
		Debug:      true,
		DebugPanel: *f3,
		// A pose only makes sense for a capture; a player who asked for -story by
		// hand gets the same thing, which is why it is a flag and not an env var.
		OpenStory: *story,
	})
	if cap.Asked() {
		w.Renderer().TrackLastFrame = true
	}
	if m := cap.Module(w, demohost.WithSettle(platformerSettle)); m != nil {
		w.Add(m)
	}
	defer w.Close()

	if err := demohost.Run(w); err != nil {
		log.Fatal(err)
	}
}
