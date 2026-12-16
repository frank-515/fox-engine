package game

// The world of the platformer: gravity, one-way platforms, a ramp, a player with
// an animation state machine, parallax background, a level transition and a save
// file. Everything here is a demo of an engine package rather than new engine
// code — that is the point: if a second, very different game needs no engine
// changes beyond a package, the abstraction held.

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"

	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/anim"
	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/debug"
	"github.com/frank-515/fox-engine/pkg/dialogue"
	"github.com/frank-515/fox-engine/pkg/edit"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/input"
	"github.com/frank-515/fox-engine/pkg/inspect"
	"github.com/frank-515/fox-engine/pkg/parallax"
	"github.com/frank-515/fox-engine/pkg/physics"
	"github.com/frank-515/fox-engine/pkg/render"
	"github.com/frank-515/fox-engine/pkg/save"
	"github.com/frank-515/fox-engine/pkg/scene"
	"github.com/frank-515/fox-engine/pkg/script"
	"github.com/frank-515/fox-engine/pkg/trigger"
	"github.com/frank-515/fox-engine/pkg/ui"
)

const (
	viewW, viewH   = 480, 270
	worldW, worldH = 1600, 270
	foxSize        = 16
	// groundCap is the thickness of the grass line along a walkable surface. The
	// terrain layer draws it on ramps, the world layer on flat ground: one value,
	// one look, so a slope and a platform edge cannot drift apart.
	groundCap = 2

	gravity   = 900.0 // world units per second squared
	runSpeed  = 110.0
	jumpSpeed = 260.0
	coyote    = 0.08 // seconds of grace after leaving a ledge
	buffer    = 0.10 // seconds a jump press stays valid before landing
)

// Action names, so the bindings and the game agree on spelled strings.
const (
	actLeft  input.Action = "move.left"
	actRight input.Action = "move.right"
	actJump  input.Action = "jump"
	actDown  input.Action = "crouch"
	actTalk  input.Action = "interact"
	actPause input.Action = "pause"
)

// block is one piece of level geometry.
type block struct {
	r      core.Rect
	oneWay bool
	slope  float64 // dy/dx of the walkable top, zero for a flat block
}

// corners returns the four points of the block's solid area, clockwise from the
// top-left. For a flat block that is just its rectangle; for a ramp it is the
// trapezoid under the walkable surface, which is the shape the collision
// describes and therefore the shape that has to be drawn.
func (b block) corners() [4]core.Vec2 {
	if b.slope == 0 {
		return [4]core.Vec2{
			{X: b.r.X, Y: b.r.Y},
			{X: b.r.Right(), Y: b.r.Y},
			{X: b.r.Right(), Y: b.r.Bottom()},
			{X: b.r.X, Y: b.r.Bottom()},
		}
	}
	body := physics.Body{Rect: b.r, Slope: b.slope}
	left := body.SurfaceAt(b.r.X)
	right := body.SurfaceAt(b.r.Right())
	return [4]core.Vec2{
		{X: b.r.X, Y: left},
		{X: b.r.Right(), Y: right},
		{X: b.r.Right(), Y: b.r.Bottom()},
		{X: b.r.X, Y: b.r.Bottom()},
	}
}

// slopeCheck reports the ramps whose surface would leave their own collider. A
// ramp needs a height of at least |slope| * width, otherwise the walkable line
// runs past the bottom of the block and a character following it walks into the
// floor — which looks exactly like clipping through the ground.
func slopeCheck(l levelDef) []string {
	var bad []string
	for i, b := range l.blocks {
		if b.slope == 0 {
			continue
		}
		body := physics.Body{Rect: b.r, Slope: b.slope}
		if rise := body.SlopeRise(); rise > b.r.H {
			bad = append(bad, fmt.Sprintf("level %s block %d: ramp rises %.1f but is only %.1f tall", l.name, i, rise, b.r.H))
		}
	}
	return bad
}

// levelDef is a whole level: its geometry, where the fox starts, where the exit
// is, and which palette it is painted in.
type levelDef struct {
	name   string
	pal    palette
	blocks []block
	spawn  core.Vec2
	exitX  float64
	// doorX is where the level's locked door stands, zero for a level without
	// one. The door is a body while the fox has no key and a sprite always, so a
	// player can see the thing that is stopping them.
	doorX float64
}

// saveFile is what persists between runs. Version 3 of the schema: the first
// shipped build wrote {"clears":…,"best_x":…} with no version at all, and those
// files still load — see saveCodec.
//
// Version 3 added the story: Flags is the world's memory (a key already found, a
// wind zone already fired) and Seen is which conversations have been opened. What
// is deliberately *not* saved is "the 12th character of the owl's third line":
// that is a rendering position, and a save that remembers it reopens mid-sentence.
type saveFile struct {
	Level       string          `json:"level"`
	ClearsTotal int             `json:"clearsTotal"`
	Deaths      int             `json:"deaths"`
	Best        float64         `json:"best"`
	Flags       map[string]bool `json:"flags"`
	Seen        []string        `json:"seen"`
}

// saveCodec is the schema history of the file above. Two steps, both of which
// happened for real: the keys were renamed to match the struct, and a negative
// best (which one buggy session wrote) is clamped instead of carried forward.
//
// Without this a player who cleared the cave 30 times opens the new build and
// reads "0 clears": json.Unmarshal leaves a renamed field at its zero value and
// says nothing.
var saveCodec = save.Codec{
	Version: 3,
	Migrations: map[int]save.Migration{
		// Pre-version file -> v1: the keys the first build wrote.
		0: func(raw []byte) ([]byte, error) { return save.RenameKey(raw, "clears", "clearsTotal") },
		// v2 -> v3: the story arrives. The maps are created here, not left nil:
		// a nil map panics on the first write, and the first write is a key pickup
		// three seconds into the game.
		2: func(raw []byte) ([]byte, error) {
			return save.EditKeys(raw, func(m map[string]any) error {
				if _, ok := m["flags"]; !ok {
					m["flags"] = map[string]any{}
				}
				if _, ok := m["seen"]; !ok {
					m["seen"] = []any{}
				}
				return nil
			})
		},
		// v1 -> v2: best_x becomes best, and a nonsensical value is repaired.
		1: func(raw []byte) ([]byte, error) {
			return save.EditKeys(raw, func(m map[string]any) error {
				v, ok := m["best_x"]
				if !ok {
					return nil
				}
				delete(m, "best_x")
				f, _ := v.(float64)
				if f < 0 {
					f = 0
				}
				m["best"] = f
				return nil
			})
		},
	},
}

// game is the world module.
type game struct {
	rd *render.Renderer
	in *input.Map

	space  *physics.Space
	player physics.BodyID

	white   *ebiten.Image
	strip   *ebiten.Image
	sky     *ebiten.Image
	hill    *ebiten.Image
	tree    *ebiten.Image
	par     *parallax.System
	clips   *anim.Set
	machine *anim.Machine
	// fsmRequest is where a JSON definition would be, set before Init; fsmPath is
	// the one actually loaded and watched (empty when the built-in is running).
	// fsmErr is the last refused reload, shown in F3 rather than logged: an edit
	// that does not parse must say so where the person is looking.
	fsmRequest string
	fsmPath    string
	fsmWatch   *fsmWatcher
	fsmErr     string
	// landVy is the downward speed on the frame before the feet found ground, so
	// a hard landing can be told from a step down a kerb.
	landVy float64

	trans *scene.Transition

	// dust is spawned by an animation event, not by a timer: the run clip's foot
	// frames are where a step happens, and the clip is the only thing that knows
	// when they arrive.
	dust []dust

	// dissolve drives the fox's death effect: seconds left of the burn-away, and
	// the length of the whole effect. forceDissolve pins the amount on every frame
	// so a capture can photograph the middle of it (see WorldOptions.Dissolve).
	dissolve      float64
	dissolveDur   float64
	forceDissolve float64

	cur     levelDef
	bodies  []physics.BodyID
	facing  float64
	ground  bool
	coyoteT float64
	jumpBuf float64

	// The story: one environment both runners write, the zone watcher, the
	// conversation, and the widget that shows it.
	env    *script.Env
	zones  *trigger.Runner
	dlg    *dialogue.Runner
	ui     *ui.Scene
	box    *ui.DialogueBox
	actors []storyActor

	// docs are the editable documents (zones, dialogue, props), the three halves
	// of "level editing" that are content rather than geometry.
	// dbg is the F3 panel, when the world was built with it.
	dbg *debug.Overlay

	docs        *edit.Set
	zonesDoc    *edit.Doc
	dialogueDoc *edit.Doc
	actorsDoc   *edit.Doc

	// reg is the inspector, built once. Build-per-call would look harmless and
	// cost the undo stack: every command would get a fresh registry, so "set then
	// undo" could never work across two commands. The fields are closures over
	// g, so they stay live across level loads.
	reg *inspect.Registry

	// doorBody is the solid body a locked door adds, zero while it is open.
	doorBody physics.BodyID
	// pending is a goto a script asked for, applied when the conversation closes.
	pending string
	// openStory is the -story pose: a script to open on frame zero for captures.
	openStory string
	// note is the HUD's transient line and noteT its remaining life.
	note  string
	noteT float64
	// devices says whether this run may read a mouse and a keyboard: true in a
	// window, false under the headless host.
	devices bool
	// animEvents is what the animation fired on the last simulated frame, kept so
	// the scene document can report it. A sound cannot be photographed.
	animEvents []string

	// slots is where progress lives: an autosave plus three hand slots. savePath is
	// the pre-slot single file, kept for one reason only — an upgrading player's
	// progress is in it, and Init adopts it.
	slots    save.Slotted
	save     saveFile
	savePath string
	saveNote string

	// pause is the shared pause screen. It is nil in a bare harness that built the
	// game without one, and every method that touches it checks.
	pause *demohost.Pause

	frames int
	clears int

	// noSave makes a run reproducible: a capture must not start in whichever
	// level the developer happened to leave the save file in.
	noSave bool

	// auto drives the fox to the right and jumps on a fixed cadence, so a
	// headless capture shows the run cycle, a jump, the one-way platforms and the
	// level transition without a hand on the keyboard.
	auto bool
}

func newGame(rd *render.Renderer, in *input.Map) *game {
	return &game{rd: rd, in: in}
}

func (g *game) Name() string  { return "game.world" }
func (g *game) Priority() int { return 10 }

func (g *game) Init(*engine.Ctx) error {
	g.space = physics.NewSpace()
	g.white = solid()

	p := dayPalette
	g.sky = gradient(viewW, viewH, p.Sky, p.SkyLow)
	g.hill = hills(viewW, 90, p.Hill, 3, 0)
	g.tree = hills(viewW, 70, p.Tree, 5, 2)

	// Sky does not move, the far hills crawl, the near trees move at half speed:
	// three factors are enough to sell depth without bookkeeping.
	g.par = parallax.New().
		Add(parallax.Layer{Image: g.sky, Factor: 0, Y: 0}).
		Add(parallax.Layer{Image: g.hill, Factor: 0.2, Y: float64(viewH) - 140, RepeatX: true}).
		Add(parallax.Layer{Image: g.tree, Factor: 0.5, Y: float64(viewH) - 90, RepeatX: true})

	g.strip = foxStrip(p)
	idle, run := animClips()
	g.clips = anim.NewSet()
	// The run cycle is four frames; the contact frames are 1 and 3, so a foot
	// lands twice per cycle. The dust is the event's product: nothing polls
	// "which frame is it".
	fsmClips(idle, run, g.clips)
	m, err := newMachine(g.clips)
	if err != nil {
		return err
	}
	g.machine = m

	// Progress: an autosave slot, three hand slots, and the single file older
	// builds wrote. The old file is adopted into the first empty slot rather than
	// read in place, so "my progress is gone" is not the upgrade note.
	if dir, err := save.Dir("fox-platformer"); err == nil && !g.noSave {
		g.slots = save.Slotted{Dir: dir, Codec: saveCodec, Count: 3}
		g.savePath = save.Path(dir, "progress.json")
		if !save.Exists(g.slots.Path(save.Auto)) && save.Exists(g.savePath) {
			if slot, err := g.slots.Adopt(g.savePath, save.Meta{}); err == nil {
				g.saveNote = fmt.Sprintf("save: 旧存档迁入槽位 %d", slot)
			}
		}
		switch _, err := g.slots.Load(save.Auto, &g.save); {
		case err == nil:
			g.saveNote = fmt.Sprintf("save: 自动存档 %d clears", g.save.ClearsTotal)
		case save.ErrNotExist == err:
			// No autosave yet: a first run. A capture must not create one either,
			// which is what noSave already guaranteed.
			g.saveNote = "save: 新游戏"
		default:
			g.saveNote = "save: 自动存档损坏，已忽略"
		}
	}
	// A save from an older schema, or a first run, arrives with no flags map: the
	// migration creates one, but the zero value of saveFile does not, and the
	// first write is a key pickup.
	if g.save.Flags == nil {
		g.save.Flags = map[string]bool{}
	}
	g.clears = g.save.ClearsTotal

	g.trans = scene.New(0.28, 0.28)
	g.trans.SetLoader(levelLoader{})
	g.trans.OnSwap(g.enterLevel)

	start := "hills"
	if g.save.Level == "cave" {
		start = "cave"
	}
	g.enterLevel(start)
	g.trans.SetCurrent(start)

	// Follow has to be switched on: the default camera is a free one, which is
	// what a level editor or a cutscene wants.
	if cam, ok := g.rd.Camera().(*camera.Camera); ok {
		cam.Follow = true
		cam.Bounds = core.R(0, 0, worldW, worldH)
		cam.Snap(core.Vec2{X: g.cur.spawn.X, Y: g.cur.spawn.Y})
	}

	if err := g.initStory(); err != nil {
		return err
	}
	if err := g.initEdits(); err != nil {
		return err
	}

	g.player = g.space.Add(physics.Body{
		Rect:  core.R(g.cur.spawn.X, g.cur.spawn.Y, foxSize, foxSize),
		Layer: physics.Player,
		Mask:  physics.Bit(physics.Solid),
		// Six units: three quarters of the fox, so a ramp meeting a ledge or a
		// kerb is walked over rather than hit. Taller than that and the fox could
		// climb walls; shorter and the ramp tops still feel like a wall.
		StepUp: 6,
	})
	g.refreshDoor()
	if g.openStory != "" {
		// Skip, not just Start: the baseline wants the whole line, and a typewriter
		// frozen twelve characters in would make the picture depend on the frame
		// number a capture happened to land on.
		if err := g.dlg.Start(g.openStory); err != nil {
			return fmt.Errorf("platformer: -story %q: %w", g.openStory, err)
		}
		g.dlg.Skip()
		g.syncBox()
	}
	// The machine exists by now, so the file (if the developer has one) can
	// replace the built-in table and start being watched.
	g.openFSM(g.fsmRequest)
	return nil
}

// levelLoader adapts this game to scene.Loader: the "assets" of a procedural
// game are its level definitions, and the contract is the same two methods.
type levelLoader struct{}

func (levelLoader) LoadScene(string) error    { return nil }
func (levelLoader) ReleaseScene(string) error { return nil }

// enterLevel rebuilds the world for a level: clear the old geometry, build the
// new, drop the fox at the spawn, and refill the parallax palette.
func (g *game) enterLevel(name string) {
	for _, id := range g.bodies {
		g.space.Remove(id)
	}
	g.bodies = g.bodies[:0]

	g.cur = levelFor(name)
	for _, problem := range slopeCheck(g.cur) {
		fmt.Fprintf(os.Stderr, "level: %s\n", problem)
	}
	p := g.cur.pal
	g.sky = gradient(viewW, viewH, p.Sky, p.SkyLow)
	g.hill = hills(viewW, 90, p.Hill, 3, 0)
	g.tree = hills(viewW, 70, p.Tree, 5, 2)
	g.par = parallax.New().
		Add(parallax.Layer{Image: g.sky, Factor: 0, Y: 0}).
		Add(parallax.Layer{Image: g.hill, Factor: 0.2, Y: float64(viewH) - 140, RepeatX: true}).
		Add(parallax.Layer{Image: g.tree, Factor: 0.5, Y: float64(viewH) - 90, RepeatX: true})

	for _, b := range g.cur.blocks {
		id := g.space.Add(physics.Body{
			Rect:   b.r,
			Layer:  physics.Solid,
			Mask:   physics.Bit(physics.Player),
			OneWay: b.oneWay,
			Slope:  b.slope,
		})
		g.bodies = append(g.bodies, id)
	}

	if body := g.space.Body(g.player); body != nil {
		body.X, body.Y = g.cur.spawn.X, g.cur.spawn.Y
		body.Vel = core.Vec2{}
	}
	if g.doorBody != 0 {
		g.space.Remove(g.doorBody)
		g.doorBody = 0
	}
	if g.zones != nil {
		// Zone edges are about this level: "you are standing in the wind" must not
		// survive a transition, or the gust fires the moment you come back.
		g.zones.Forget()
	}
	if g.actorsDoc != nil {
		// A level change re-reads the document, so a prop moved in one level is
		// still where it was put after a round trip through the cave.
		if list, err := actorsFromTree(g.actorsDoc.Root, g.cur.name); err == nil {
			g.actors = list
		}
	} else {
		g.actors = actorsFor(g.cur.name)
	}
	g.refreshDoor()
}

// levelFor returns the level definition. Two levels is the smallest number that
// makes a transition meaningful.
func levelFor(name string) levelDef {
	if name == "cave" {
		return levelDef{
			name:  "cave",
			pal:   cavePalette,
			spawn: core.Vec2{X: 24, Y: 150},
			exitX: 1200,
			doorX: 1180,
			blocks: []block{
				{r: core.R(0, 240, 140, 30)},                // floor
				{r: core.R(180, 220, 80, 50), slope: -0.25}, // ramp up, 20 units of climb
				{r: core.R(260, 222, 80, 48)},               // ledge, two units below the ramp top
				{r: core.R(300, 176, 70, 8), oneWay: true},  // platform above the ledge
				{r: core.R(360, 240, 140, 30)},              // floor again
				{r: core.R(400, 200, 70, 8), oneWay: true},
				{r: core.R(540, 240, 120, 30)},
				{r: core.R(700, 232, 90, 38), slope: 0.25}, // ramp down into the dip
				{r: core.R(790, 254, 210, 16)},             // the dip
				{r: core.R(820, 210, 80, 8), oneWay: true},
				{r: core.R(1040, 240, 260, 30)}, // final floor, the exit is here
			},
		}
	}
	return levelDef{
		name:  "hills",
		pal:   dayPalette,
		spawn: core.Vec2{X: 24, Y: 120},
		exitX: 1360,
		doorX: 1340,
		// A ramp's height is part of its geometry, not a decoration: the surface
		// climbs across the block's width, so the block has to be tall enough to
		// contain that climb. See slopeCheck.
		blocks: []block{
			{r: core.R(0, 240, 180, 30)},               // ground
			{r: core.R(220, 240, 120, 30)},             // across the pit at 180..220
			{r: core.R(240, 200, 80, 8), oneWay: true}, // platform to jump through
			{r: core.R(340, 212, 70, 58), slope: -0.4}, // ramp up to the plateau
			{r: core.R(410, 212, 90, 58)},              // plateau
			{r: core.R(440, 172, 60, 8), oneWay: true}, // shelf above it
			{r: core.R(520, 240, 140, 30)},             // back down on the grass
			{r: core.R(540, 205, 70, 8), oneWay: true},
			{r: core.R(680, 240, 200, 30)}, // long ground
			{r: core.R(700, 190, 80, 8), oneWay: true},
			{r: core.R(900, 240, 160, 30)},
			{r: core.R(940, 200, 70, 8), oneWay: true},
			{r: core.R(1080, 240, 280, 30)}, // final stretch
		},
	}
}

// FixedUpdate is the simulation: input to velocity, gravity, one physics step.
func (g *game) FixedUpdate(c *engine.Ctx, dt float64) {
	// The simulation is what stops. Update keeps running so the frame still has
	// its sprites behind the menu — a paused game that turns into an empty canvas
	// looks like a crash.
	if g.pause != nil && g.pause.Paused() {
		return
	}
	if g.trans.Active() {
		g.trans.Update(dt)
		return
	}
	g.frames++

	body := g.space.Body(g.player)
	if body == nil {
		return
	}

	// A conversation owns the world: the fox stops, gravity waits, and the only
	// input that counts is the one that advances the line. Freezing the clock
	// rather than the body is what stops a fox from sliding off a ledge while the
	// owl is talking.
	if g.dlg != nil && g.dlg.Open() {
		body.Vel = core.Vec2{}
		g.updateStory(dt)
		return
	}

	// Horizontal control is instant on the ground and slightly floaty in the air,
	// which is the cheapest way to make a jump feel like it has momentum.
	dir := 0.0
	if g.in.Pressed(actLeft) {
		dir -= 1
	}
	if g.in.Pressed(actRight) {
		dir += 1
	}
	jumpPressed := g.in.JustPressed(actJump)
	dropPressed := g.in.Pressed(actDown)
	if g.in.JustPressed(actTalk) {
		if err := g.talk(); err != nil {
			g.say(err.Error())
		}
	}
	if g.auto {
		dir = 1
		// Jump when the ground ahead runs out, which is what a player does: probe
		// one body-width in front of the feet and hop if nothing is there. Still
		// deterministic, but it gets across the level instead of into the first pit.
		ahead := core.Rect{X: body.X + body.W + 2, Y: body.Bottom() + 1, W: 6, H: 4}
		if g.ground && len(g.space.Overlap(ahead, physics.Bit(physics.Solid))) == 0 {
			jumpPressed = true
		}
	}
	if dir != 0 {
		g.facing = dir
	}
	accel := 1.0
	if !g.ground {
		accel = 0.6
	}
	body.Vel.X += (dir*runSpeed - body.Vel.X) * accel * 12 * dt

	// Jump buffering and coyote time: both are tiny timers, both are the
	// difference between "responsive" and "my inputs get eaten".
	if jumpPressed {
		g.jumpBuf = buffer
	}
	if g.ground {
		g.coyoteT = coyote
	} else {
		g.coyoteT -= dt
	}
	g.jumpBuf -= dt

	if g.jumpBuf > 0 && g.coyoteT > 0 {
		if dropPressed {
			// Dropping through: the body ignores one-way platforms for a moment.
			body.DropThrough = 0.18
		} else {
			body.Vel.Y = -jumpSpeed
		}
		g.jumpBuf, g.coyoteT = 0, 0
	}

	body.Vel.Y += gravity * dt
	if body.Vel.Y > 420 {
		body.Vel.Y = 420 // terminal velocity, so a long fall stays visible
	}

	g.space.Step(dt)

	// Grounded is a probe, not a flag physics writes: one thin box under the feet
	// against the solid layer.
	probe := core.Rect{X: body.X + 1, Y: body.Bottom(), W: body.W - 2, H: 2}
	g.ground = len(g.space.Overlap(probe, physics.Bit(physics.Solid))) > 0 && body.Vel.Y >= 0

	// Falling out of the world is a death, not a soft lock.
	if body.Y > float64(worldH)+40 {
		g.save.Deaths++
		g.die()
		return
	}

	// The exit is a column of world X: touching it starts the transition.
	if body.X > g.cur.exitX && !g.trans.Active() {
		next := "cave"
		if g.cur.name == "cave" {
			next = "hills"
		}
		g.save.Level = next
		g.save.ClearsTotal++
		// A save from an older schema, or a first run, arrives with no flags map: the
		// migration creates one, but the zero value of saveFile does not, and the
		// first write is a key pickup.
		if g.save.Flags == nil {
			g.save.Flags = map[string]bool{}
		}
		g.clears = g.save.ClearsTotal
		g.persist()
		g.trans.Go(next)
	}

	if body.X > g.save.Best {
		g.save.Best = body.X
	}

	// The animation is a state machine now: the game writes facts (speed, the air,
	// the fall that just ended) and the machine decides which clip that means. The
	// if-else that used to live here could not express jump, fall or hurt without
	// growing a fourth and fifth branch that every other demo copied badly.
	if g.ground && g.landVy > landHard {
		_ = g.machine.Fire("hurt")
	}
	g.landVy = 0
	if !g.ground {
		g.landVy = body.Vel.Y
	}
	_ = g.machine.SetFloat("speed", abs(body.Vel.X))
	_ = g.machine.SetFloat("vy", body.Vel.Y)
	_ = g.machine.SetBool("ground", g.ground)
	g.drainFSM()

	g.animEvents = g.animEvents[:0]
	for _, ev := range g.machine.Update(dt) {
		line := ev.Name
		if ev.Arg != "" {
			line += "@" + ev.Arg
		}
		g.animEvents = append(g.animEvents, line)
		if ev.Name == "step" && g.ground {
			g.puff()
		}
	}
	g.updateDust(dt)
	g.updateStory(dt)

	// Walking into a locked door gets one line, not one per frame: the door is a
	// wall, and the wall says why once. The flag is cleared when the fox backs
	// off, so leaving and trying again is a new conversation, not a silent room.
	if g.cur.doorX > 0 && !g.env.Flag("hasKey") && !g.trans.Active() && !g.dlg.Open() {
		right := body.Rect.Right()
		switch {
		case right > g.cur.doorX-10 && right < g.cur.doorX+2:
			if !g.env.Flag("doorTold") {
				g.env.SetFlag("doorTold", true)
				if err := g.dlg.Start("door"); err != nil {
					g.say(err.Error())
				}
				g.syncBox()
			}
		case right < g.cur.doorX-30:
			g.env.SetFlag("doorTold", false)
		}
	}
}

// dust is one puff: a pixel that drifts up and out.
type dust struct {
	pos  core.Vec2
	vel  core.Vec2
	life float64
}

// puff puts three specks at the fox's feet, staggered so a step reads as a step
// and not as a sprite appearing.
func (g *game) puff() {
	body := g.space.Body(g.player)
	if body == nil {
		return
	}
	feet := core.Vec2{X: body.Center().X, Y: body.Bottom()}
	for i := range 3 {
		g.dust = append(g.dust, dust{
			pos:  core.Vec2{X: feet.X + float64(i-1)*2, Y: feet.Y - 1},
			vel:  core.Vec2{X: float64(i-1) * 8 * -g.facingOr(), Y: -14 - float64(i)*3},
			life: 0.22,
		})
	}
}

// facingOr is the sign of facing, defaulting to right when standing still.
func (g *game) facingOr() float64 {
	if g.facing < 0 {
		return -1
	}
	return 1
}

// updateDust ages the puffs and drops the dead ones. A capped list keeps a long
// run from growing it without bound: 24 specks is more than the eye resolves.
func (g *game) updateDust(dt float64) {
	if len(g.dust) == 0 {
		return
	}
	kept := g.dust[:0]
	for _, d := range g.dust {
		d.life -= dt
		if d.life <= 0 {
			continue
		}
		d.pos = d.pos.Add(d.vel.Mul(dt))
		d.vel.Y += 60 * dt
		kept = append(kept, d)
	}
	if n := len(kept); n > 24 {
		kept = kept[n-24:]
	}
	g.dust = kept
}

// die respawns the fox at the level's spawn point.
// die starts the death effect. The teleport happens when the burn-away finishes:
// a fox that snaps back to the spawn point in the same frame it touches a spike
// reads as a bug, and the 0.35s also hides the camera jump.
func (g *game) die() {
	body := g.space.Body(g.player)
	if body == nil || g.dissolve > 0 {
		return
	}
	g.dissolve = dissolveDur
	g.dissolveDur = dissolveDur
	g.persist()
}

// dissolveDur is how long the fox takes to burn away on death, in seconds.
const dissolveDur = 0.35

// respawnNow is the teleport half of die.
func (g *game) respawnNow() {
	body := g.space.Body(g.player)
	if body == nil {
		return
	}
	body.X, body.Y = g.cur.spawn.X, g.cur.spawn.Y
	body.Vel = core.Vec2{}
}

// dissolveAmount is what the sprite shader gets: 0 untouched, 1 gone.
func (g *game) dissolveAmount() float64 {
	if g.forceDissolve > 0 {
		return g.forceDissolve
	}
	if g.dissolve <= 0 || g.dissolveDur <= 0 {
		return 0
	}
	return 1 - g.dissolve/g.dissolveDur
}

// Update pushes this frame's sprites and follows the player with the camera.
func (g *game) Update(c *engine.Ctx) {
	body := g.space.Body(g.player)
	if body == nil {
		return
	}
	// The death timer runs before physics so the frame the burn-away ends the fox
	// is already at the spawn point instead of falling one more step.
	if g.dissolve > 0 {
		g.dissolve -= c.Clock.DeltaTime
		if g.dissolve <= 0 {
			g.dissolve = 0
			g.respawnNow()
		}
	}
	cam := g.rd.Camera().(*camera.Camera)
	cam.Bounds = core.R(0, 0, worldW, worldH)
	cam.Target = core.Vec2{X: body.Center().X, Y: body.Center().Y - 10}
	cam.Update(c.Clock.DeltaTime)

	// Geometry as sprites: a ground block is the 1x1 white texture scaled up, so
	// it sorts against the fox by its bottom edge like any other sprite.
	for _, b := range g.cur.blocks {
		if b.slope != 0 {
			continue // the terrain layer fills ramps: a quad cannot be a trapezoid
		}
		if b.oneWay || b.r.H <= groundCap {
			s := render.Sprite{
				Name:  "block",
				Image: g.white,
				Pos:   core.Vec2{X: b.r.X, Y: b.r.Y},
				Scale: core.Vec2{X: b.r.W, Y: b.r.H},
				SortY: b.r.Bottom(),
			}
			if b.oneWay {
				s.Layer = -1 // platforms draw behind the actors that stand on them
			}
			g.rd.Push(tinted(s, g.cur.pal))
			continue
		}
		// Thick ground: body plus a two unit grass cap, the same cap the ramps
		// get from the terrain layer, so every walkable edge in the level looks
		// the same whether it is flat or sloped.
		g.rd.Push(tinted(render.Sprite{
			Name:  "ground",
			Image: g.white,
			Pos:   core.Vec2{X: b.r.X, Y: b.r.Y + groundCap},
			Scale: core.Vec2{X: b.r.W, Y: b.r.H - groundCap},
			SortY: b.r.Bottom(),
		}, g.cur.pal))
		g.rd.Push(tinted(render.Sprite{
			Name:  "ground-cap",
			Image: g.white,
			Pos:   core.Vec2{X: b.r.X, Y: b.r.Y},
			Scale: core.Vec2{X: b.r.W, Y: groundCap},
			SortY: b.r.Bottom(),
		}, g.cur.pal))
	}

	for _, d := range g.dust {
		g.rd.Push(render.Sprite{
			Name:  "dust",
			Image: g.white,
			Pos:   core.Vec2{X: d.pos.X, Y: d.pos.Y},
			Scale: core.Vec2{X: 1, Y: 1},
			SortY: d.pos.Y,
		})
	}

	g.drawActors()

	// A blended state draws more than one sprite. Weight goes into the colour
	// scale's alpha rather than into a second draw mode: at a 0.08s fade the fox is
	// two half-transparent poses for five frames, which is what a crossfade means
	// on pixel art when the poses differ.
	hurt := g.machine.State() == "hurt"
	for _, sm := range g.machine.Sample() {
		sp := render.Sprite{
			Name:  "fox",
			Image: g.strip,
			Src:   sm.Rect,
			Pos:   core.Vec2{X: body.X, Y: body.Y},
			SortY: body.Bottom(),
			FlipX: g.facing < 0,
		}
		if sm.Weight < 1 {
			sp.Color.ScaleAlpha(float32(sm.Weight))
		}
		if hurt {
			// The flinch reads as a hit, not as a slow frame: red, and only the
			// body that was hit.
			sp.Color.Scale(1, 0.55, 0.55, 1)
		}
		if amt := g.dissolveAmount(); amt > 0 {
			// The shader replaces the plain blit for this sprite only. Every other
			// sprite in the demo still takes the pre-R5 path, which is why the old
			// baselines do not move.
			sp.Shader = "dissolve"
			sp.Uniforms = map[string]any{"Amount": float32(amt)}
		}
		g.rd.Push(sp)
	}
}

// tinted paints a geometry sprite in the level palette, with the top row of a
// ground block lighter so a platform edge is readable.
func tinted(s render.Sprite, p palette) render.Sprite {
	c := p.Ground
	if s.Scale.Y <= 10 {
		c = p.GroundTop
	}
	// Sprite.Color is an Ebiten colour scale, which multiplies the texture: the
	// texture is white, so the scale *is* the colour.
	s.Color.Scale(float32(c.R)/255, float32(c.G)/255, float32(c.B)/255, 1)
	return s
}

// persist writes progress, ignoring failures: a save that cannot be written is
// worth a log line, not a crash in the middle of a jump.
func (g *game) persist() {
	if g.slots.Dir == "" {
		return
	}
	// The autosave is written at checkpoints — a level change — not every frame:
	// a save per frame is a disk write per frame, and a player who wants a moment
	// kept uses a hand slot for it.
	meta := save.Meta{Scene: g.cur.name, Play: float64(g.frames) / 60}
	if err := g.slots.Save(save.Auto, meta, g.save); err != nil {
		fmt.Fprintf(os.Stderr, "save: %v\n", err)
		return
	}
	g.saveNote = fmt.Sprintf("save: %d clears", g.save.ClearsTotal)
}

// applySave puts a loaded save back into the world: the counters, then the level,
// because the level is what the player is looking at.
func (g *game) applySave(sf saveFile) error {
	if sf.Flags == nil {
		sf.Flags = map[string]bool{}
	}
	g.save = sf
	g.clears = sf.ClearsTotal
	start := "hills"
	if sf.Level == "cave" {
		start = "cave"
	}
	g.enterLevel(start)
	g.trans.SetCurrent(start)
	g.saveNote = fmt.Sprintf("save: 已读取 %d clears", sf.ClearsTotal)
	return nil
}

// savePage builds the save screen for this game: snapshots are the saveFile, and
// reading one re-enters the level it was taken in.
func (g *game) savePage(w, h int) demohost.Layer {
	if g.slots.Dir == "" {
		return nil
	}
	return demohost.NewSavePage(w, h, nil, demohost.ThemeFor(demohost.Live().Theme), g.slots, demohost.SaveHooks{
		Capture: func() (any, error) { return g.save, nil },
		New:     func() any { return &saveFile{} },
		Restore: func(v any) error {
			sf, ok := v.(*saveFile)
			if !ok {
				return fmt.Errorf("platformer: 槽位里不是本游戏的存档")
			}
			return g.applySave(*sf)
		},
		Scene: func() string { return g.cur.name },
		Play:  func() float64 { return float64(g.frames) / 60 },
		After: func(msg string) { g.saveNote = msg },
	})
}

// DrawOverlay paints the fade and the HUD. Terrain and the fox go through the
// renderer at priority 500, so this sits after it.
type overlay struct{ g *game }

func (o *overlay) Name() string  { return "game.overlay" }
func (o *overlay) Priority() int { return 600 }

func (o *overlay) Draw(c *engine.Ctx, dst *ebiten.Image) {
	g := o.g
	// The fade is a black rectangle over everything the world drew.
	if a := g.trans.Alpha(); a > 0 {
		fillRect(dst, 0, 0, viewW, viewH, color.RGBA{0, 0, 0, uint8(a * 255)})
	}
	ebitenutil.DebugPrintAt(dst, fmt.Sprintf("%s  x=%.0f", g.cur.name, g.space.Body(g.player).X), 4, 4)
	ebitenutil.DebugPrintAt(dst, g.saveNote, 4, 16)
	if line := g.noteOrHint(); line != "" && !g.box.Visible() {
		ebitenutil.DebugPrintAt(dst, line, 4, viewH-24)
	}
}

// background draws the parallax stack before the world sprites.
type background struct{ g *game }

func (b *background) Name() string  { return "game.bg" }
func (b *background) Priority() int { return 400 }

func (b *background) Draw(c *engine.Ctx, dst *ebiten.Image) {
	cam := b.g.rd.Camera().(*camera.Camera)
	b.g.par.Draw(dst, cam.Pos.X, cam.Pos.Y, viewW, viewH)
}

// fillRect is the HUD's only drawing primitive.
func fillRect(dst *ebiten.Image, x, y, w, h int, c color.RGBA) {
	img := ebiten.NewImage(w, h)
	img.Fill(c)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(x), float64(y))
	dst.DrawImage(img, op)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// saveDir is where progress lives, exposed so the capture path can print it.
func saveDir() string {
	dir, err := save.Dir("fox-platformer")
	if err != nil {
		return ""
	}
	return filepath.Clean(dir)
}
