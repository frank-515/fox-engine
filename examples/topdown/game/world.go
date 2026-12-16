package game

// The shooter as a world you can drive by hand: assets from a directory or a pak,
// ECS entities, physics, particles, HUD, menu — the whole stack, with no window.
//
// main() and the headless host both build their world through NewWorld, so what a
// harness steps is what a player plays.

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/assets"
	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/debug"
	"github.com/frank-515/fox-engine/pkg/debugdraw"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/input"
	"github.com/frank-515/fox-engine/pkg/lua"
	"github.com/frank-515/fox-engine/pkg/pak"
	"github.com/frank-515/fox-engine/pkg/render"
	"github.com/frank-515/fox-engine/pkg/ui"

	"github.com/frank-515/fox-engine/internal/demohost"
)

// AssetsDir is where the manifest lives in a source checkout.
const AssetsDir = "examples/topdown/assets"

// ModulesDir is where the Lua modules live in a source checkout.
const ModulesDir = "examples/topdown/modules"

// viewW and viewH are the logical canvas: 480x270 scales to 1440x810 at 3x and
// to 1920x1080 at 4x with no fractional pixels.
const (
	viewW = 480
	viewH = 270
)

// WorldOptions configures a world. The zero value is a quiet, deterministic
// shooter with the HUD on and no menu — the shape a test wants.
type WorldOptions struct {
	// AssetsDir and PakPath choose the asset source. A pak wins when set.
	AssetsDir string
	PakPath   string
	// HotReload watches the asset directory. A pak is immutable, so passing one
	// turns this off.
	HotReload bool
	// HotMode is "watch" (fsnotify) or "poll" (mtime).
	HotMode string
	// NoAudio builds the mixer with a nil backend: every Play is still called and
	// counted, nothing reaches a speaker.
	NoAudio bool
	// Menu opens the pause menu at frame zero, for a screenshot of the UI layer.
	Menu bool
	// Settings opens the pause menu and the settings page at frame zero, for a
	// baseline of the settings screen in either language.
	Settings bool
	// HUD draws the Chinese readout panel. The zero value of the options means
	// "no panel": guessing true here would override a caller that asked for a
	// clean frame, which is exactly what a vision model wants.
	HUD bool
	// Debug adds the developer overlay (frame timings, which vary per run).
	Debug bool
	// Auto is "", "walk" or "run": the demo's own pilot.
	Auto string
	// Vision runs the world through the post chain: a radial field-of-view mask
	// on the fox plus a light vignette. Off by default so the old baseline is
	// the old picture to the pixel (D-368).
	Vision bool
	// Lights multiplies the world by a 2D light map with a lamp on the fox. Off
	// by default for the same reason (D-376).
	Lights bool
	// Lua loads the Lua modules in ModulesDir and lets them talk to the game
	// through the emit table. Off by default so a baseline capture keeps
	// measuring the picture that has no script-spawned crates in it.
	Lua bool
	// ModulesDir is the module root. Empty means ModulesDir above.
	ModulesDir string
	// TrackSprites keeps each frame's draw list for tools.
	TrackSprites bool
	// Deterministic feeds the clock a fixed delta: frame N is always the same
	// picture. A headless host always sets it.
	Deterministic bool
}

// World is one running shooter, stepped by hand.
type World struct {
	opts WorldOptions

	eng  *engine.Engine
	cam  *camera.Camera
	rd   *render.Renderer
	in   *input.Map
	keys *input.Scripted
	g    *game
	hud  *hud
	menu *menuModule
	// closeSrc releases the asset source (a pak holds a file handle).
	closeSrc func()

	// extra are modules a caller added (the capture hook). Kept so Reset rebuilds
	// the same world and not a simpler one.
	extra []engine.Module

	// lua is the script runtime, nil when WorldOptions.Lua is off.
	lua *luaModule

	frames int
}

// NewWorld builds the shooter the way main does, minus the window. It does not
// start a loop: call Step.
func NewWorld(opts WorldOptions) (*World, error) {
	if opts.AssetsDir == "" {
		opts.AssetsDir = AssetsDir
	}
	if opts.HotMode == "" {
		opts.HotMode = "watch"
	}
	if opts.ModulesDir == "" {
		opts.ModulesDir = ModulesDir
	}
	if opts.PakPath != "" {
		opts.HotReload = false
	}

	src, closeSrc, err := openSource(opts.AssetsDir, opts.PakPath)
	if err != nil {
		return nil, fmt.Errorf("assets: %w", err)
	}

	loader, err := assets.New(src, ebitenBackend{})
	if err != nil {
		closeSrc()
		return nil, fmt.Errorf("assets: %w", err)
	}
	// One scene for the whole demo. A bigger game would load per level and
	// release the previous one; the loader refcounts, so both can overlap.
	if err := loader.LoadScene("level"); err != nil {
		closeSrc()
		return nil, fmt.Errorf("assets: %w", err)
	}

	cam := camera.New(viewW, viewH)
	rd := render.New(cam)
	dd := debugdraw.New(cam)

	keys := input.NewScripted()
	in := input.NewWithSource(keys)
	bindAll(in)

	g := newGame(cam, rd, dd, in, loader)
	g.auto, g.autoFire = autoMode(opts.Auto)
	g.noAudio = opts.NoAudio
	g.hotReload = opts.HotReload && opts.PakPath == ""
	g.hotMode = strings.ToLower(opts.HotMode)
	g.startWatching()

	rd.TrackLastFrame = opts.TrackSprites

	h := newHUD(cam, rd, g, loader, opts.HUD)

	eng := engine.New(engine.Config{
		Title:         "Fox Engine - topdown (headless)",
		Width:         viewW,
		Height:        viewH,
		WindowScale:   3,
		Deterministic: opts.Deterministic,
		// Esc opens the pause screen. The engine's own Esc would quit the program
		// on the keystroke a player uses to pause.
		NoQuitKey: true,
	})
	g.eng = eng
	menu := newMenuModule(g, opts.Menu, opts.Settings)
	g.pause = menu.Pause
	// Esc arrives through the game's own bindable action, so it can be rebound and
	// so `press pause` works headlessly; everything else the pause screen reads is
	// the same device adapter as before.
	menu.Pause.SetInput(func(c *engine.Ctx) ui.Input {
		in := demohost.ReadUIInput(c)
		// Assigned, not OR-ed: once pause is an action, Escape is only special
		// because it is that action's default key. A player who rebinds pause to P
		// must not find Escape still working behind their back.
		in.Cancel = g.in.JustPressed(actPause)
		return in
	})
	eng.Add(
		&inputModule{m: in},
		g,
		rd,
		h,
		// The menu borrows the HUD's font in its Init, and modules init in
		// priority order, so the HUD has to be built first.
		menu,
		dd,
	)
	// The overlay is kept, not just added: F3 sections need the live game, and a
	// tool asking "what does the panel say" needs the same object the window
	// draws.
	var dbg *debug.Overlay
	if opts.Debug {
		dbg = debug.New()
		eng.Add(dbg)
		g.dbg = dbg
		dbg.AddSection(debug.Section{Title: "world", Lines: g.debugWorld})
		dbg.AddSection(debug.Section{Title: "audio", Lines: func() []string {
			return demohost.AudioLines(g.au)
		}})
		dbg.AddSection(debug.Section{Title: "assets", Lines: func() []string {
			return []string{fmt.Sprintf("loaded %d, reloads %d", loader.Count(), loader.Reloads)}
		}})
	}

	var lm *luaModule
	if opts.Lua {
		m, err := newLuaModule(g, opts.ModulesDir)
		if err != nil {
			return nil, err
		}
		// Registered after the game so a script that emits during its own Init
		// still finds the world built; the priority keeps it behind input and the
		// game in every frame.
		lm = m
		eng.Add(lm)
		if dbg != nil {
			dbg.AddSection(debug.Section{Title: "lua", Lines: lm.Lines})
		}
	}

	if opts.Vision || opts.Lights {
		p := newPost(g, viewW, viewH, opts.Vision, opts.Lights)
		g.post = p
		// The renderer writes into the same target the ground fills, so one
		// composite covers both. Setting Target also means the sprite counts in
		// the F3 panel keep describing the world layer only.
		rd.Target = p.Image()
		eng.Add(p)
		if dbg != nil {
			dbg.AddSection(debug.Section{Title: "post", Lines: p.Lines})
			if opts.Lights {
				dbg.AddSection(debug.Section{Title: "light", Lines: p.LightLines})
			}
		}
	}

	return &World{
		opts: opts, eng: eng, cam: cam, rd: rd, in: in, keys: keys,
		g: g, hud: h, menu: menu, closeSrc: closeSrc, lua: lm,
	}, nil
}

// Add registers a module before the first frame. The capture hook arrives this
// way, so the world is built here and extended there.
func (w *World) Add(modules ...engine.Module) {
	w.eng.Add(modules...)
	w.extra = append(w.extra, modules...)
}

// Run starts the window loop. The headless host never calls it.
func (w *World) Run() error { return w.eng.Run() }

// Scripts is the loaded Lua module list, empty when the runtime is off. The
// headless check reads it to prove a module loaded and ran.
func (w *World) Scripts() []lua.Info {
	if w.lua == nil || w.lua.r == nil {
		return nil
	}
	return w.lua.r.Infos()
}

// ScriptLines is the F3 "lua" section as text.
func (w *World) ScriptLines() []string {
	if w.lua == nil {
		return []string{"script runtime off"}
	}
	return w.lua.Lines()
}

// Engine exposes the engine for tools that need the clock or the context.
func (w *World) Engine() *engine.Engine { return w.eng }

// Freeze stops the world so a capture can photograph one exact frame.
func (w *World) Freeze() { w.eng.Freeze() }

// autoMode maps the demo's FOX_AUTO spellings to the two flags the game reads.
func autoMode(mode string) (auto, fire bool) {
	switch mode {
	case "run":
		return true, true
	case "walk":
		return true, false
	default:
		return false, false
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

func (w *World) Name() string { return "topdown" }

// Render draws the current frame again, for a caller that wants the picture
// without stepping.
func (w *World) Render() *ebiten.Image { return w.eng.Render() }

// Snapshot is the scene document: the same one the capture hook writes, so a
// harness sees exactly what a screenshot is made of.
func (w *World) Snapshot() (any, error) {
	if err := w.eng.Prepare(); err != nil {
		return nil, err
	}
	return sceneDumpOf(w.frames, w.eng.Ctx(), w.rd, w.cam, w.g, w.menu), nil
}

// Advance steps the engine and draws one frame.
//
// Drawing every step is the contract, not wasted work: modules push sprites
// during Update and the renderer clears the queue during Draw, so a step without
// a draw would leave this frame's sprites to be drawn again with the next one.
func (w *World) Advance(dt float64) (int, error) {
	steps, err := w.eng.Step(dt)
	if err != nil {
		return 0, err
	}
	w.frames++
	w.eng.Render()
	return steps, nil
}

// Buffer is the canvas the last Advance drew into.
func (w *World) Buffer() *ebiten.Image { return w.eng.Buffer() }

// Impact reports whether this frame is worth keeping as "a hit": a live freeze,
// a spark and a floating number at once. A capture asks for the moment, not the
// frame number, because a hitstop makes frame N a different moment per machine.
func (w *World) Impact() bool {
	return w.g.hitstop.Active() && w.g.fx.Len() > 0 && w.g.nums.Len() > 0
}

func (w *World) Sprites() []headless.Sprite { return headlessSprites(w.rd.Snapshot()) }

// SetAction presses or releases every key bound to an action name.
func (w *World) SetAction(name string, down bool) error {
	for _, b := range gameBindings {
		if b.name != name {
			continue
		}
		for _, k := range b.keys {
			w.keys.Set(k, down)
		}
		return nil
	}
	return fmt.Errorf("topdown: unknown action %q", name)
}

// OverlayState reports the debug panel's two switches, for the headless
// "overlay" command. A world built with Debug off has no panel: the panel asks
// for itself rather than pretending to be hidden, so a harness is told plainly
// that it does not exist.
func (w *World) OverlayState() (bool, bool) {
	if w.g.dbg == nil {
		return false, false
	}
	return w.g.dbg.Visible, w.g.dbg.Details
}

// SetOverlay is F1 and F3 without a keyboard.
func (w *World) SetOverlay(visible, details bool) error {
	if w.g.dbg == nil {
		return fmt.Errorf("topdown: built without the debug overlay (use Debug)")
	}
	w.g.dbg.Visible = visible
	w.g.dbg.Details = details
	return nil
}

// OverlayLines is what the panel is showing, so a tool can read the numbers the
// player sees without a screenshot.
func (w *World) OverlayLines() []string { return w.g.dbg.Dump() }

func (w *World) Actions() []string {
	out := make([]string, len(gameBindings))
	for i, b := range gameBindings {
		out[i] = b.name
	}
	return out
}

// Reset rebuilds the whole world: new asset loader, new ECS world, new physics
// space, frame zero. Re-running construction is the only reset that cannot leave
// a bullet or a stale sprite behind.
func (w *World) Reset() error {
	// Release first: a reset that leaks the watcher goroutine and the audio
	// players turns "restart the level" into a slow leak, and a test host that
	// resets in a loop notices.
	_ = w.Close()

	fresh, err := NewWorld(w.opts)
	if err != nil {
		return err
	}
	if len(w.extra) > 0 {
		fresh.Add(w.extra...)
	}
	if w.closeSrc != nil {
		w.closeSrc()
	}
	*w = *fresh
	return nil
}

// Size is the logical canvas; the headless protocol reports it without drawing.
func (w *World) Size() (int, int) {
	cfg := w.eng.Config()
	return cfg.Width, cfg.Height
}

func (w *World) FrameNumber() int { return w.frames }
func (w *World) TotalSteps() int  { return int(w.eng.Ctx().Frame.TotalSteps) }

// Renderer, Camera, Game and Menu are for the capture hook, which needs to look
// at the world rather than drive it.
func (w *World) Renderer() *render.Renderer { return w.rd }
func (w *World) Camera() *camera.Camera     { return w.cam }
func (w *World) Game() *game                { return w.g }
func (w *World) Menu() *menuModule          { return w.menu }

// Close releases the asset source. The headless host calls it on the way out; a
// pak keeps a file open.
// Close releases everything a world owns: the engine's modules (in reverse Init
// order), the game's watcher and mixer, and the asset source.
//
// The engine only knows modules that ran Init. Hot reload starts in newGame, not
// in Init, so a world that was built and never stepped still owns a watcher — it
// has to be closed here rather than left to the module list.
func (w *World) Close() error {
	if w.lua != nil {
		w.lua.close()
		w.lua = nil
	}
	err := w.eng.Close()
	if w.g != nil {
		if gErr := w.g.Close(); gErr != nil && err == nil {
			err = gErr
		}
	}
	if w.closeSrc != nil {
		w.closeSrc()
		w.closeSrc = nil
	}
	return err
}

// bindingDef is one action and the keys that produce it, listed once so the
// window build, the headless build and the HUD's hints cannot drift apart.
type bindingDef struct {
	name   string
	action input.Action
	keys   []ebiten.Key
}

var gameBindings = []bindingDef{
	{"move.up", actUp, []ebiten.Key{ebiten.KeyW, ebiten.KeyUp}},
	{"move.down", actDown, []ebiten.Key{ebiten.KeyS, ebiten.KeyDown}},
	{"move.left", actLeft, []ebiten.Key{ebiten.KeyA, ebiten.KeyLeft}},
	{"move.right", actRight, []ebiten.Key{ebiten.KeyD, ebiten.KeyRight}},
	{"fire", actFire, []ebiten.Key{ebiten.KeySpace}},
	{"assets.reload", actReload, []ebiten.Key{ebiten.KeyF5}},
	{"audio.mute", actMute, []ebiten.Key{ebiten.KeyM}},
	{"audio.voice", actVoice, []ebiten.Key{ebiten.KeyV}},
	{"pause", actPause, []ebiten.Key{ebiten.KeyEscape}},
}

// bindAll installs the game's bindings into a map. The one gamepad binding stays
// here so the keyboard-only headless path exercises the same map the player uses.
func bindAll(in *input.Map) {
	for _, b := range gameBindings {
		in.Bind(b.action, b.keys...)
	}
	in.BindButtons(actFire, ebiten.GamepadButton0)
	// X on a pad talks, so a controller player can hear the ducking too.
	in.BindButtons(actVoice, ebiten.GamepadButton2)
}

// inputModule just samples the map once per frame. Keeping it a module (and not a
// call inside the game) means a game that has no input never pays for it, and the
// ordering is visible where every other priority is declared.
type inputModule struct{ m *input.Map }

func (i *inputModule) Name() string { return "input" }

// Priority 0, before everything: a module that reads the map in Update (the pause
// screen does, for its bindable Escape) must see this frame's keys, not last
// frame's. Sampling is the cheapest thing in the frame and nothing depends on it
// running late.
func (i *inputModule) Priority() int      { return 0 }
func (i *inputModule) Update(*engine.Ctx) { i.m.Update() }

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

// headlessSprites converts the renderer's draw list into the protocol's plain
// data. The two types are identical on purpose; the copy is the price of the rule
// that engine subsystems do not import each other.
func headlessSprites(in []render.SpriteInfo) []headless.Sprite {
	out := make([]headless.Sprite, len(in))
	for i, s := range in {
		out[i] = headless.Sprite{
			// Order is the slice index: the renderer records in draw order, so
			// position in the snapshot *is* paint order.
			Order: i,
			Name:  s.Name, Layer: s.Layer, SortY: s.SortY,
			Pos: s.Pos, Bounds: s.Bounds, Screen: s.Screen, Culled: s.Culled,
		}
	}
	return out
}

// Hierarchy implements headless.Hierarchical: the frame as a stack of layers and
// ordered nodes, each with the world rect it was drawn from and the canvas rect
// it covered.
//
// The two rects are the whole point. A tool can ask "what is under the mouse at
// (240, 160)" and get names, and it can ask "where is the fox" and get a world
// position it can compare with the game's own state.
func (w *World) Hierarchy() (headless.Hierarchy, error) {
	sprites := headlessSprites(w.rd.Snapshot())
	nodes := make([]headless.Node, len(sprites))
	for i, s := range sprites {
		nodes[i] = headless.Node{
			Order: s.Order, Name: s.Name, Layer: s.Layer, SortY: s.SortY,
			World: s.Bounds, Screen: s.Screen, Culled: s.Culled,
		}
	}

	cam := headless.CameraInfo{}
	if w.cam != nil {
		v := w.cam.ViewRect()
		cam = headless.CameraInfo{
			Pos:        [2]float64{w.cam.Pos.X, w.cam.Pos.Y},
			Zoom:       w.cam.ZoomOrOne(),
			Rotation:   w.cam.Rotation,
			Projection: w.cam.Projection.String(),
			View:       [4]float64{v.X, v.Y, v.W, v.H},
		}
	}

	return headless.Hierarchy{
		Camera:  cam,
		Layers:  headless.GroupLayers(nodes),
		Nodes:   nodes,
		Sprites: len(nodes),
		Drawn:   w.rd.Drawn,
		Culled:  w.rd.Culled,
		Frame:   w.frames,
	}, nil
}
