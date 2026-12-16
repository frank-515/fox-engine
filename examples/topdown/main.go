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
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/frank-515/fox-engine/examples/topdown/game"
	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/appdir"
	"github.com/frank-515/fox-engine/pkg/buildinfo"
)

// topdownSettle waits a second of game clock: the audio and renderer counters in
// a scene dump are meaningless before that.
const topdownSettle = 1.0

// pickDir and pickFile answer "the packaged copy if it is there, the source tree
// otherwise". They are two functions instead of one because "exists" means a
// directory in one case and a file in the other, and a directory named game.pak
// should not fool the check.
func pickDir(packaged, source string) string {
	if packaged != "" {
		if st, err := os.Stat(packaged); err == nil && st.IsDir() {
			return packaged
		}
	}
	return source
}

func pickFile(packaged, source string) string {
	if packaged != "" {
		if st, err := os.Stat(packaged); err == nil && !st.IsDir() {
			return packaged
		}
	}
	return source
}

func main() {
	// Every flag defaults to an environment variable of the same intent. Flags win
	// when both are set. The reason is the capture path: an MCP client can only
	// pass environment, so FOX_PAK is how "render a frame of the packed build"
	// becomes possible without inventing a second binary.
	showVersion := flag.Bool("version", false, "print the version line and exit")
	cap := demohost.DefineCapture(45)
	// A bundle carries its assets in Contents/Resources next to the executable, and
	// a double-clicked app has cwd "/" — so a path relative to the working
	// directory is a path that only works from a terminal (D-387). The packaged
	// copy is preferred when it exists, the source tree otherwise.
	res := appdir.Resources()
	assetsDir := flag.String("assets", demohost.EnvString("FOX_ASSETS", pickDir(filepath.Join(res, "assets"), game.AssetsDir)), "asset directory holding manifest.json")
	pakPath := flag.String("pak", demohost.EnvString("FOX_PAK", pickFile(filepath.Join(res, "game.pak"), "")), "read assets from this .pak instead of a directory")
	noReload := flag.Bool("no-hot", demohost.EnvBool("FOX_NO_HOT", false), "disable the asset hot reload")
	hotMode := flag.String("hot", demohost.EnvString("FOX_HOT", "watch"), "hot reload strategy: watch (fsnotify) or poll (mtime)")
	modulesDir := flag.String("modules", demohost.EnvString("FOX_MODULES", pickDir(filepath.Join(res, "modules"), game.ModulesDir)), "directory of Lua modules")
	useLua := flag.Bool("lua", demohost.EnvBool("FOX_LUA", false), "run the Lua modules in -modules")
	flag.Parse()
	if *showVersion {
		fmt.Println(buildinfo.String())
		return
	}

	w, err := game.NewWorld(game.WorldOptions{
		AssetsDir: *assetsDir,
		PakPath:   *pakPath,
		HotReload: !*noReload,
		HotMode:   *hotMode,
		// FOX_NO_AUDIO keeps a capture or a CI run silent without changing the
		// code path; FOX_HUD=0 hides the panel a vision model would rather not see.
		NoAudio:  demohost.EnvBool("FOX_NO_AUDIO", false),
		Menu:     demohost.EnvBool("FOX_MENU", false),
		Settings: demohost.EnvBool("FOX_SETTINGS", false),
		HUD:      demohost.EnvString("FOX_HUD", "1") != "0",
		Debug:    demohost.EnvBool("FOX_DEBUG", true),
		Auto:     demohost.EnvString("FOX_AUTO", ""),
		// FOX_VISION=1 puts the whole world through the post chain (radial
		// field-of-view on the fox + vignette). Off by default: it changes the
		// picture, so only the vision baseline turns it on.
		Vision: demohost.EnvBool("FOX_VISION", false),
		// FOX_LIGHTS=1 turns the 2D lighting on: a warm lamp on the fox and a cold
		// fill in the corner, multiplied over the world. Off by default so the
		// topdown baseline still measures the pre-R6 picture (D-376).
		Lights: demohost.EnvBool("FOX_LIGHTS", false),
		// Off by default: a module can spawn crates, so leaving scripts on would
		// change the picture every existing baseline was measured on.
		Lua:        *useLua,
		ModulesDir: *modulesDir,
		// FOX_DET=1 makes a captured frame reproducible; it is off by default
		// because a hitstop capture is more useful when it follows real time.
		Deterministic: cap.Deterministic(),
	})
	if err != nil {
		log.Fatalf("%v", err)
	}
	defer w.Close()

	// Optional capture hook: writes frame.png + scene.json and exits, off unless
	// FOX_CAPTURE is set. This is what the MCP server drives. The hook itself is
	// shared (internal/demohost); a demo only chooses when its shutter opens —
	// here, by default, at the settle point, or on the first impact.
	if cap.Asked() {
		w.Renderer().TrackLastFrame = true
		opts := []demohost.Option{demohost.WithSettle(topdownSettle)}
		if demohost.EnvString("FOX_CAPTURE_ON", "") == "impact" {
			opts = append(opts, demohost.WithShutter(w.Impact))
		}
		if m := cap.Module(w, opts...); m != nil {
			w.Add(m)
		}
	}

	if err := demohost.Run(w); err != nil {
		log.Fatal(err)
	}
}
