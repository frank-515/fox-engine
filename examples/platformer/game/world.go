package game

// The platformer as a world you can drive by hand.
//
// main() and the headless host build the *same* modules through NewWorld, so a
// test that steps this world is testing the game, not a copy of it that will
// drift. The only difference is who calls Step: Ebiten's loop, or a harness.

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/debug"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/input"
	"github.com/frank-515/fox-engine/pkg/render"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// bindingDef is one action and the keys that produce it. Bindings are listed
// once, here, so the window build and the headless build cannot disagree about
// what "jump" means.
type bindingDef struct {
	name   string
	action input.Action
	keys   []ebiten.Key
}

var gameBindings = []bindingDef{
	{"move.left", actLeft, []ebiten.Key{ebiten.KeyA, ebiten.KeyLeft}},
	{"move.right", actRight, []ebiten.Key{ebiten.KeyD, ebiten.KeyRight}},
	{"jump", actJump, []ebiten.Key{ebiten.KeySpace, ebiten.KeyW, ebiten.KeyUp}},
	{"crouch", actDown, []ebiten.Key{ebiten.KeyS, ebiten.KeyDown}},
	{"interact", actTalk, []ebiten.Key{ebiten.KeyE, ebiten.KeyEnter}},
	{"pause", actPause, []ebiten.Key{ebiten.KeyEscape}},
}

// applyBindings installs a rebind without a restart. The game's own table is the
// base, so keys this demo has and the shared default does not (crouch, the second
// interact key) survive a player editing one row.
func (g *game) applyBindings(over map[string][]string) {
	tbl := input.Table{Keys: map[string][]string{}}
	for _, b := range gameBindings {
		names := make([]string, 0, len(b.keys))
		for _, k := range b.keys {
			names = append(names, k.String())
		}
		tbl.Keys[b.name] = names
	}
	g.in.ApplyTable(tbl.With(over))
}

// bindAll installs the game's bindings into a map.
func bindAll(in *input.Map) {
	for _, b := range gameBindings {
		in.Bind(b.action, b.keys...)
	}
}

// WorldOptions configures a world. The zero value is the plain game.
type WorldOptions struct {
	// Auto lets the demo drive itself (FOX_AUTO=run).
	Auto bool
	// NoSave keeps a run from inheriting the developer's save file. Headless
	// runs always set it: a test that starts in "cave" because of a file on
	// someone's disk is not a test.
	NoSave bool
	// Deterministic feeds the clock a fixed delta so frame N is always the same
	// picture. On by default for headless, off for the window.
	Deterministic bool
	// TrackSprites keeps a plain-data copy of each frame's draw list so a tool
	// can ask what is on screen. Off by default: it allocates once per frame and
	// a player never asks.
	TrackSprites bool
	// OpenStory starts that conversation on frame zero, as if the player had walked
	// up and pressed E. It exists so a screenshot can pin the dialogue box: a
	// baseline of a panel that only appears after twenty keypresses is a baseline
	// nobody regenerates. Empty means "start the way a player does".
	OpenStory string
	// Devices lets the story module read a real mouse. It is on in a window and off
	// under the headless host, where intent arrives as a protocol request instead
	// of from an OS device.
	Devices bool
	// Debug adds the F3 panel. It is built hidden, so a baseline is unaffected
	// until someone asks for it — by pressing F3 in a window, or by sending the
	// headless "overlay" command.
	Debug bool
	// DebugPanel opens the panel at full detail on the first frame, for the
	// screenshot that shows what F3 looks like.
	DebugPanel bool
	// Dissolve forces the fox's dissolve amount on every frame (0 = off, 1 = fully
	// gone). A death plays the same effect for a third of a second, which is far
	// too short to photograph reliably; this is how the shader gets a baseline.
	Dissolve float64
}

// World is one running platformer, stepped by hand.
type World struct {
	opts WorldOptions

	eng  *engine.Engine
	cam  *camera.Camera
	rd   *render.Renderer
	in   *input.Map
	keys *input.Scripted
	g    *game

	// dbg is the F3 panel, nil when the world was built without Debug.
	dbg *debug.Overlay
	// extra are modules a caller added (the capture hook, a wire drawer). They
	// are kept so Reset can rebuild the same world and not a simpler one.
	extra []engine.Module

	frames int
}

// NewWorld builds the game the way main does, minus the window. It does not
// start a loop; call Step.
func NewWorld(opts WorldOptions) *World {
	cam := camera.New(viewW, viewH)
	rd := render.New(cam)

	keys := input.NewScripted()
	in := input.NewWithSource(keys)
	bindAll(in)

	g := newGame(rd, in)
	g.auto = opts.Auto
	g.noSave = opts.NoSave
	g.devices = opts.Devices
	g.openStory = opts.OpenStory
	g.forceDissolve = opts.Dissolve

	eng := engine.New(engine.Config{
		Title:         "Fox Engine - platformer (headless)",
		Width:         viewW,
		Height:        viewH,
		WindowScale:   3,
		Deterministic: opts.Deterministic,
		// Esc belongs to the pause screen now. Left at the default, the engine
		// would quit on Esc and the menu would never be reachable.
		NoQuitKey: true,
	})
	rd.TrackLastFrame = opts.TrackSprites

	eng.Add(
		&inputModule{m: in},
		g,
		&background{g: g},
		&terrain{g: g},
		rd,
		&overlay{g: g},
		&storyModule{g: g},
	)

	// The pause screen is a module, not an engine feature: the engine has no idea
	// what a menu is, and every demo wants a different set of rows.
	pause := demohost.NewPauseFor(eng, viewW, viewH,
		// The story box has its own modal and its own Esc. While it is open, Esc
		// belongs to the dialogue, not to the menu.
		func() bool { return g.ui == nil },
		func() demohost.Layer { return g.savePage(viewW, viewH) },
		g.applyBindings)
	eng.Add(pause)
	g.pause = pause
	// Esc is the pause action's default key, not a special case inside the pause
	// screen: it rebinds like everything else and a harness can press it by name.
	pause.SetInput(func(c *engine.Ctx) ui.Input {
		in := demohost.ReadUIInput(c)
		in.Cancel = g.in.JustPressed(actPause)
		return in
	})

	w := &World{opts: opts, eng: eng, cam: cam, rd: rd, in: in, keys: keys, g: g}
	if opts.Debug {
		w.dbg = debug.New()
		// Hidden by default: the panel is a tool, and a tool that repaints every
		// screenshot has to be asked for.
		w.dbg.Visible = opts.DebugPanel
		if opts.DebugPanel {
			w.dbg.Details = true
		}
		// A captured frame must not encode this machine's timings: the baseline
		// would go red on a faster or busier box for no reason anyone cares about.
		w.dbg.Frozen = opts.Deterministic
		eng.Add(w.dbg)
		g.dbg = w.dbg
		// The animation block comes first: it is the section that changes while you
		// watch, and a 480x270 panel shows about twelve lines before it runs off the
		// bottom. The world counters are stable and can wait below.
		w.dbg.AddSection(debug.Section{Title: "anim", Lines: g.debugAnim})
		w.dbg.AddSection(debug.Section{Title: "world", Lines: g.debugWorld})
		w.dbg.AddSection(debug.Section{Title: "zones", Lines: g.debugZones})
		w.dbg.AddSection(debug.Section{Title: "actors", Lines: g.debugActors})
		w.dbg.AddSection(debug.Section{Title: "docs", Lines: g.debugDocs})
	}
	// A live FSM file is a development convenience, so the path travels to Init,
	// which is where the clip set exists. A player's build has no file and never
	// notices.
	g.fsmRequest = fsmPathFromEnv()
	return w
}

// Add registers a module before the first frame. The capture hook and the
// wireframe drawer arrive this way, so the world is built here and extended
// there, exactly as main() used to do it inline.
func (w *World) Add(modules ...engine.Module) {
	w.eng.Add(modules...)
	w.extra = append(w.extra, modules...)
}

// Run starts the window loop. The headless host never calls it.
func (w *World) Run() error { return w.eng.Run() }

// Engine exposes the engine for tools that need the clock or the context.
func (w *World) Engine() *engine.Engine { return w.eng }

// Freeze stops the world so a capture can photograph one exact frame.
func (w *World) Freeze() { w.eng.Freeze() }

func (w *World) Name() string { return "platformer" }

// OverlayState reports the F3 panel's two switches, for the headless "overlay"
// command. A world built without Debug says so rather than pretending to be
// hidden.
func (w *World) OverlayState() (bool, bool) {
	if w.dbg == nil {
		return false, false
	}
	return w.dbg.Visible, w.dbg.Details
}

// SetOverlay is F1 and F3 without a keyboard.
func (w *World) SetOverlay(visible, details bool) error {
	if w.dbg == nil {
		return fmt.Errorf("platformer: built without the debug overlay (use Debug)")
	}
	w.dbg.Visible = visible
	w.dbg.Details = details
	return nil
}

// OverlayLines is what the panel is showing, so a tool reads the numbers a player
// would see instead of OCR-ing a screenshot.
func (w *World) OverlayLines() []string {
	if w.dbg == nil {
		return nil
	}
	return w.dbg.Dump()
}

// Step advances one frame and draws it. dt <= 0 means one fixed step, which is
// what a deterministic harness wants.
//

// Render draws the current frame into the logical canvas again. Used after a
// Reset, and by tools that want the picture without stepping.
func (w *World) Render() *ebiten.Image { return w.eng.Render() }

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

// Sprites is the draw list of the last step.
func (w *World) Sprites() []headless.Sprite { return headlessSprites(w.rd.Snapshot()) }

// Snapshot draws the current frame first: the renderer counters in a scene
// document describe a draw, so reporting them for a frame that was never drawn
// would be a lie told in numbers. Both calls are cheap next to a step.
func (w *World) Snapshot() (any, error) {
	if err := w.eng.Prepare(); err != nil {
		return nil, err
	}
	return platformSceneOf(w.frames, w.eng.Ctx(), w.rd, w.cam, w.g), nil
}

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
	return fmt.Errorf("platformer: unknown action %q", name)
}

func (w *World) Actions() []string {
	out := make([]string, len(gameBindings))
	for i, b := range gameBindings {
		out[i] = b.name
	}
	return out
}

// Reset rebuilds the world from scratch, which is the only honest reset: the
// game's state lives in Init (level, bodies, save, parallax), so re-running it is
// what "start over" means. A fresh engine also guarantees no stale image or
// event survives the reset.
func (w *World) Reset() error {
	_ = w.Close()
	fresh := NewWorld(w.opts)
	if len(w.extra) > 0 {
		fresh.Add(w.extra...)
	}
	*w = *fresh
	return nil
}

// Close releases what the world opened: every module, in reverse Init order, and
// the FSM watcher, which owns a goroutine and an OS watch that outlive the game.
func (w *World) Close() error {
	if w.g != nil && w.g.fsmWatch != nil {
		w.g.fsmWatch.Close()
		w.g.fsmWatch = nil
	}
	return w.eng.Close()
}

// Size is the logical canvas; the headless protocol reports it without drawing.
func (w *World) Size() (int, int) {
	cfg := w.eng.Config()
	return cfg.Width, cfg.Height
}

func (w *World) FrameNumber() int { return w.frames }
func (w *World) TotalSteps() int  { return int(w.eng.Ctx().Frame.TotalSteps) }

// Renderer, Camera and World expose the pieces the capture hook needs. They are
// accessors rather than fields because the fields are private: a demo may look,
// not reach in and rearrange the modules.
func (w *World) Renderer() *render.Renderer { return w.rd }
func (w *World) Camera() *camera.Camera     { return w.cam }
func (w *World) World() *game               { return w.g }

// Module priorities. Same numbers as the other demo on purpose: a game that needs
// a different order should be able to see the difference at a glance.
const (
	prioInput   = 0 // sample before anything reads the map, pause screen included
	prioWorld   = 10
	prioBG      = 400
	prioRender  = 500
	prioOverlay = 600
	prioCapture = 1200
)

// inputModule samples the map once per frame, before anything reads it.
type inputModule struct{ m *input.Map }

func (i *inputModule) Name() string       { return "input" }
func (i *inputModule) Priority() int      { return prioInput }
func (i *inputModule) Update(*engine.Ctx) { i.m.Update() }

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
