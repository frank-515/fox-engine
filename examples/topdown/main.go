// Command topdown is the demo of Fox Engine: depth-sorted sprites drawn through
// the engine's renderer and camera, entities in an ECS world, movement from named
// input actions, a physics space with six layers plus a sensor channel, and art
// loaded from an asset manifest that can be hot-reloaded while the game runs.
//
// Run it from the repository root:
//
//	go run ./examples/topdown
//	go run ./examples/topdown -pak dist/game.pak   # the packed build
//
// This file is only the entry point: flags, environment, and the optional capture
// hook. The game lives in examples/topdown/game, which the headless host imports,
// so a harness steps the same modules a player does.
package main

import (
	"flag"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/frank-515/fox-engine/examples/topdown/game"
	"github.com/frank-515/fox-engine/internal/demohost"
)

func main() {
	// Every flag defaults to an environment variable of the same intent. Flags win
	// when both are set. The reason is the capture path: an MCP client can only
	// pass environment, so FOX_PAK is how "render a frame of the packed build"
	// becomes possible without inventing a second binary.
	var (
		assetsDir = flag.String("assets", envString("FOX_ASSETS", game.AssetsDir), "asset directory holding manifest.json")
		pakPath   = flag.String("pak", envString("FOX_PAK", ""), "read assets from this .pak instead of a directory")
		noReload  = flag.Bool("no-hot", envBool("FOX_NO_HOT", false), "disable the asset hot reload")
		hotMode   = flag.String("hot", envString("FOX_HOT", "watch"), "hot reload strategy: watch (fsnotify) or poll (mtime)")
	)
	flag.Parse()

	w, err := game.NewWorld(game.WorldOptions{
		AssetsDir: *assetsDir,
		PakPath:   *pakPath,
		HotReload: !*noReload,
		HotMode:   *hotMode,
		// FOX_NO_AUDIO keeps a capture or a CI run silent without changing the
		// code path; FOX_HUD=0 hides the panel a vision model would rather not see.
		NoAudio: envBool("FOX_NO_AUDIO", false),
		Menu:    envBool("FOX_MENU", false),
		HUD:     envString("FOX_HUD", "1") != "0",
		Debug:   envBool("FOX_DEBUG", true),
		Auto:    envString("FOX_AUTO", ""),
		// FOX_DET=1 makes a captured frame reproducible; it is off by default
		// because a hitstop capture is more useful when it follows real time.
		Deterministic: envBool("FOX_DET", false),
	})
	if err != nil {
		log.Fatalf("%v", err)
	}
	defer w.Close()

	// Optional capture hook: writes frame.png + scene.json and exits, off unless
	// FOX_CAPTURE is set. This is what the MCP server drives. The hook itself is
	// shared (internal/demohost); a demo only chooses when its shutter opens.
	if dir := envString("FOX_CAPTURE", ""); dir != "" {
		w.Renderer().TrackLastFrame = true
		opts := []demohost.Option{demohost.WithSettle(topdownSettle)}
		if envString("FOX_CAPTURE_ON", "") == "impact" {
			opts = append(opts, demohost.WithShutter(w.Impact))
		}
		w.Add(demohost.NewCapture(w, dir, envInt("FOX_CAPTURE_FRAME", 45), opts...))
	}

	if err := w.Run(); err != nil {
		log.Fatal(err)
	}
}

// topdownSettle waits a second of game clock: the audio and renderer counters in
// a scene dump are meaningless before that.
const topdownSettle = 1.0

// envInt is envString for numbers: a capture frame is passed through the
// environment by tooling and through a flag by a human.
func envInt(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// envString reads an environment variable, falling back to def when it is unset
// or empty. Empty is treated as unset so FOX_PAK= (an unset-looking shell
// variable) does not turn into "open a pak named empty".
func envString(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// envBool accepts the spellings people actually type in a Makefile or a CI
// environment. Anything unrecognised is def, not an error: a typo in an
// environment variable should not stop a demo from starting.
func envBool(key string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}
