// Command topdown is the demo of Fox Engine: depth-sorted sprites drawn through
// the engine's renderer and camera, entities in an ECS world, movement from named
// input actions, a physics space with six layers plus a sensor channel, and art
// loaded from an asset manifest that can be hot-reloaded while the game runs.
//
// Run it from the repository root:
//
//	go run ./examples/topdown
//	go run ./examples/topdown -pak dist/game.pak   # the packed build
package main

import (
	"flag"
	"log"
	"os"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank515/fox-engine/pkg/assets"
	"github.com/frank515/fox-engine/pkg/camera"
	"github.com/frank515/fox-engine/pkg/debug"
	"github.com/frank515/fox-engine/pkg/debugdraw"
	"github.com/frank515/fox-engine/pkg/engine"
	"github.com/frank515/fox-engine/pkg/input"
	"github.com/frank515/fox-engine/pkg/pak"
	"github.com/frank515/fox-engine/pkg/render"
)

// AssetsDir is where the manifest lives in a source checkout.
const AssetsDir = "examples/topdown/assets"

// viewW and viewH are the logical canvas: 480x270 scales to 1440x810 at 3x and
// to 1920x1080 at 4x with no fractional pixels.
const (
	viewW = 480
	viewH = 270
)

func main() {
	// Every flag defaults to an environment variable of the same intent. Flags win
	// when both are set. The reason is the capture path: an MCP client can only
	// pass environment, so FOX_PAK is how "render a frame of the packed build"
	// becomes possible without inventing a second binary.
	var (
		assetsDir = flag.String("assets", envString("FOX_ASSETS", AssetsDir), "asset directory holding manifest.json")
		pakPath   = flag.String("pak", envString("FOX_PAK", ""), "read assets from this .pak instead of a directory")
		noReload  = flag.Bool("no-hot", envBool("FOX_NO_HOT", false), "disable the asset hot reload")
		hotMode   = flag.String("hot", envString("FOX_HOT", "watch"), "hot reload strategy: watch (fsnotify) or poll (mtime)")
	)
	flag.Parse()

	src, closeSrc, err := openSource(*assetsDir, *pakPath)
	if err != nil {
		log.Fatalf("assets: %v", err)
	}
	defer closeSrc()

	loader, err := assets.New(src, ebitenBackend{})
	if err != nil {
		log.Fatalf("assets: %v", err)
	}
	// One scene for the whole demo. A bigger game would load per level and
	// release the previous one; the loader refcounts, so both can overlap.
	if err := loader.LoadScene("level"); err != nil {
		log.Fatalf("assets: %v", err)
	}

	// The camera, renderer and wireframe drawer are wired by hand. Nothing is
	// registered globally: a game that does not want rendering simply never
	// constructs a Renderer.
	cam := camera.New(viewW, viewH)
	rd := render.New(cam)
	dd := debugdraw.New(cam)

	// Bindings are data: WASD and the arrows both drive the same four actions,
	// and the map switches to the gamepad by itself the moment a stick moves or
	// a trigger is pressed.
	in := input.New()
	in.Bind(actUp, ebiten.KeyW, ebiten.KeyUp)
	in.Bind(actDown, ebiten.KeyS, ebiten.KeyDown)
	in.Bind(actLeft, ebiten.KeyA, ebiten.KeyLeft)
	in.Bind(actRight, ebiten.KeyD, ebiten.KeyRight)
	in.Bind(actFire, ebiten.KeySpace)
	in.BindButtons(actFire, ebiten.GamepadButton0)
	in.Bind(actReload, ebiten.KeyF5)
	in.Bind(actMute, ebiten.KeyM)

	world := newGame(cam, rd, dd, in, loader)
	// A pak is immutable, so polling it would only burn four stats per quarter
	// second to discover nothing. Hot reload is a source-checkout feature.
	world.hotReload = !*noReload && *pakPath == ""
	world.hotMode = strings.ToLower(*hotMode)
	world.startWatching()
	if world.hotReload {
		// startWatching logged how it settled; this line states the intent.
		log.Printf("assets: hot reload on (%s)", world.hotMode)
	} else if *pakPath != "" {
		log.Printf("assets: hot reload off (packed build)")
	} else {
		log.Printf("assets: hot reload off by flag")
	}

	hud := newHUD(cam, rd, world, loader)
	menu := newMenuModule(world, hud)
	eng := engine.New(engine.Config{
		Title:       "Fox Engine - phase 4 asset pipeline",
		Width:       viewW,
		Height:      viewH,
		WindowScale: 3,
		// FOX_DET=1 makes a captured frame reproducible; it is off by default
		// because a hitstop capture is more useful when it follows real time.
		Deterministic: envBool("FOX_DET", false),
	})
	// Priority order decides the phases: input is sampled first at 1, world
	// pushes sprites at 10, the renderer sorts and blits at 500, the HUD draws at
	// 700, wires at 900 and the developer overlay last at 1000.
	eng.Add(
		&inputModule{m: in},
		world,
		rd,
		hud,
		// The menu borrows hud's font in its Init, and modules init in priority
		// order, so the HUD has to be built first: it is, at 700 against 800.
		menu,
		dd,
	)

	// The developer overlay prints frame timings, which change every run, so a
	// reproducible capture turns it off: FOX_DEBUG=0.
	if !envBool("FOX_DEBUG", true) {
		// nothing to add
	} else {
		eng.Add(debug.New())
	}

	// Optional capture hook: writes frame.png + scene.json and exits, off
	// unless FOX_CAPTURE is set. This is what the MCP server drives.
	if c := newCapture(rd, cam, world, menu); c != nil {
		eng.Add(c)
	}

	if err := eng.Run(); err != nil {
		log.Fatal(err)
	}
}

// openSource picks the asset source: a directory in development, a pak in a
// build. The rest of the program cannot tell which one it got, which is the whole
// point of the Source interface.
func openSource(dir, pakPath string) (assets.Source, func(), error) {
	noop := func() {}
	if pakPath != "" {
		r, err := pak.Open(pakPath)
		if err != nil {
			return nil, noop, err
		}
		log.Printf("assets: %s (%d files, packed)", pakPath, len(r.List()))
		return r, func() { r.Close() }, nil
	}
	d, err := assets.NewDirSource(dir)
	if err != nil {
		return nil, noop, err
	}
	log.Printf("assets: %s (directory, hot reload available)", d.Root())
	return d, noop, nil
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

// inputModule just samples the map once per frame. Keeping it a module (and not a
// call inside the game) means a game that has no input never pays for it, and the
// ordering is visible where every other priority is declared.
type inputModule struct{ m *input.Map }

func (i *inputModule) Name() string       { return "input" }
func (i *inputModule) Priority() int      { return 1 }
func (i *inputModule) Update(*engine.Ctx) { i.m.Update() }
