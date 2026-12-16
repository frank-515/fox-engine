// Package game is 狐狸推箱子 (Fox Soko): a small, cozy, one-screen Sokoban built
// on Fox Engine.
//
// The rules are the classic ones — walk up to a crate, push it one cell at a
// time, never pull, and rest every crate on a rug. Around those rules the game
// adds the things that make a puzzle feel like a warm afternoon rather than a
// test: procedural pixel art with no asset files, a fox that hops between cells,
// a soft rug that lights up under a crate, undo that remembers every step, and a
// save file that remembers the best step count for each room.
//
// The whole machine is one grid of cells. Nothing moves until the fox moves, so
// the logic never needs a tick rate; the clock only drives the wobble of the
// sprites, the drifting particles and the key-repeat timer.
package game

import (
	"fmt"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/audio"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/input"
	"github.com/frank-515/fox-engine/pkg/save"
	"github.com/frank-515/fox-engine/pkg/text"
)

const (
	viewW = 480
	viewH = 270
)

// Options configure a World. The zero value is the plain window game.
type Options struct {
	// FontPath is the CJK pixel font. Empty is an error, not a silent fallback:
	// a Chinese game with no glyphs is not a game.
	FontPath string
	// StartLevel is the 1-based room to open on, for a screenshot or a player
	// who wants to jump back. Zero means "continue from the save, else room 1".
	StartLevel int
	// Deterministic feeds the clock a fixed delta so frame N is always the same
	// picture; headless runs and captures set it.
	Deterministic bool
	// Devices reads the real keyboard. The window build sets it; a headless host
	// leaves it off and drives the game through SetAction.
	Devices bool
	// NoSave keeps a run from inheriting (or writing) the player's progress file.
	// Headless runs set it: a test that starts in "garden" because of a file on
	// somebody's disk is not a test.
	NoSave bool
	// NoAudio builds the mixer with a nil backend. Captures and headless runs
	// set it so no sound card is opened for a frame nobody hears.
	NoAudio bool
}

// state is everything undo has to put back: where the fox is, where every crate
// is, and the two counters on the HUD.
type state struct {
	px, py int
	boxes  []bool
	steps  int
	pushes int
}

func (s state) clone() state {
	return state{px: s.px, py: s.py, boxes: append([]bool(nil), s.boxes...), steps: s.steps, pushes: s.pushes}
}

// binding is one action and the keys that produce it. Listed once so the window
// and the headless host can never disagree about what "undo" means.
type binding struct {
	action string
	keys   []ebiten.Key
	repeat bool // holding the key keeps firing (directions only)
}

var bindings = []binding{
	{"move.up", []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyW}, true},
	{"move.down", []ebiten.Key{ebiten.KeyArrowDown, ebiten.KeyS}, true},
	{"move.left", []ebiten.Key{ebiten.KeyArrowLeft, ebiten.KeyA}, true},
	{"move.right", []ebiten.Key{ebiten.KeyArrowRight, ebiten.KeyD}, true},
	{"undo", []ebiten.Key{ebiten.KeyZ, ebiten.KeyU, ebiten.KeyBackspace}, false},
	{"restart", []ebiten.Key{ebiten.KeyR}, false},
	{"confirm", []ebiten.Key{ebiten.KeyEnter, ebiten.KeySpace}, false},
}

// Key repeat for a held direction: wait a beat, then step at a readable pace.
const (
	repeatDelay = 0.22
	repeatRate  = 0.09
	moveDur     = 0.11 // seconds a hop takes
	clearDelay  = 0.30 // seconds before the clear card accepts Enter
)

// particle is one speck of dust, heart or sparkle. Deterministic: spawned from
// game events and stepped by the same dt as everything else.
type particle struct {
	x, y   float64
	vx, vy float64
	grav   float64
	life   float64
	max    float64
	img    *ebiten.Image
	scale  float64
	spin   float64
	rot    float64
	drift  float64
}

// progress is the on-disk shape. Version is here so a future format change can
// tell the old file from a corrupt one instead of guessing.
type progressDoc struct {
	Version int   `json:"version"`
	Best    []int `json:"best"`
	Current int   `json:"current"`
}

const progressVersion = 1

// World is one running room, stepped by hand or by Ebiten.
type World struct {
	opts Options
	eng  *engine.Engine
	font *text.Font
	big  *text.Font
	a    *art
	bg   *ebiten.Image

	boards []*Board

	// Who and where we are. cur is the index into boards.
	cur    int
	st     state
	hist   []state
	facing int

	// Animation: purely visual, never read by the rules.
	t         float64 // seconds since boot
	levelT    float64 // seconds since this room opened
	moveT     float64 // 0..1 through the last hop; 1 means settled
	moveFromP [2]int  // the cell the fox came from
	boxFrom   int     // flat cell the pushed crate came from, -1 if none
	boxTo     int     // flat cell it landed on
	frames    int

	// Winning.
	solved bool
	solveT float64

	particles []particle
	rng       uint32

	// Keys: the scripted source is what SetAction drives; when Devices is on the
	// real keyboard is OR-ed on top by keySource, so a headless harness and a
	// player go through the same input.Map — bindings, edges and hold-repeat.
	keys    *input.Scripted
	im      *input.Map
	actions []string
	fired   []string

	// Progress.
	best      []int
	savePath  string
	lastCur   int // where the save file left off, -1 when there was none
	startCur  int
	last      string
	newRecord bool
	heartAcc  float64

	// Audio.
	au      *audio.System
	bound   bool
	audioOn bool
}

// NewWorld builds the game the way main does, minus the window. It does not
// start a loop; call Advance/Step.
func NewWorld(opts Options) (*World, error) {
	if opts.FontPath == "" {
		return nil, fmt.Errorf("sokoban: a font path is required")
	}
	font, err := text.LoadFile(opts.FontPath, 12)
	if err != nil {
		return nil, fmt.Errorf("sokoban: font: %w", err)
	}
	big, err := text.LoadFile(opts.FontPath, 24)
	if err != nil {
		return nil, fmt.Errorf("sokoban: title font: %w", err)
	}

	boards := make([]*Board, len(Levels))
	for i, l := range Levels {
		b, err := ParseLevel(l)
		if err != nil {
			return nil, fmt.Errorf("sokoban: %w", err)
		}
		boards[i] = b
	}

	w := &World{
		opts:    opts,
		font:    font,
		big:     big,
		a:       newArt(),
		bg:      background(),
		boards:  boards,
		best:    make([]int, len(boards)),
		lastCur: -1,
		facing:  dirDown,
		moveT:   1,
		boxFrom: -1,
		boxTo:   -1,
		keys:    input.NewScripted(),
		rng:     0x9E3779B9,
		audioOn: !opts.NoAudio,
	}
	w.im = input.NewWithSource(keySource{keys: w.keys, devices: opts.Devices})
	for _, b := range bindings {
		a := input.Action(b.action)
		w.im.Bind(a, b.keys...)
		if b.repeat {
			w.im.SetRepeat(a, repeatDelay, repeatRate)
		}
		w.actions = append(w.actions, b.action)
	}

	// Progress: load what the player already earned, then pick the room.
	start := 0
	if dir, err := save.Dir("fox-sokoban"); err == nil && !opts.NoSave {
		w.savePath = save.Path(dir, "progress.json")
		w.loadProgress()
		if w.lastCur >= 0 && w.lastCur < len(boards) {
			start = w.lastCur
		}
	}
	if opts.StartLevel > 0 {
		if opts.StartLevel > len(boards) {
			return nil, fmt.Errorf("sokoban: -level %d, only %d rooms exist", opts.StartLevel, len(boards))
		}
		start = opts.StartLevel - 1
	}
	w.startCur = start

	w.setupAudio()

	eng := engine.New(engine.Config{
		Title:         "Fox Engine - 小狐狸推箱子",
		Width:         viewW,
		Height:        viewH,
		WindowScale:   3,
		Deterministic: opts.Deterministic,
		NoQuitKey:     true,
	})
	eng.Add(&screenModule{w: w})
	w.eng = eng

	w.enterLevel(start, false)
	return w, nil
}

// lastCur is where the save file said the player was, -1 when there was none.
// Kept beside the World rather than in the public struct because nothing outside
// the constructor reads it.
func (w *World) loadProgress() {
	var doc progressDoc
	if err := save.Load(w.savePath, &doc); err != nil {
		// Missing is a first run; a damaged file is ignored the same way — the
		// player loses their stars, never their game.
		w.lastCur = -1
		return
	}
	if doc.Version != progressVersion {
		w.lastCur = -1
		return
	}
	for i, v := range doc.Best {
		if i < len(w.best) && v > 0 {
			w.best[i] = v
		}
	}
	w.lastCur = doc.Current
}

func (w *World) saveProgress() {
	if w.savePath == "" {
		return
	}
	doc := progressDoc{Version: progressVersion, Best: w.best, Current: w.cur}
	_ = save.Write(w.savePath, doc)
}

// setupAudio builds the mixer and synthesises every sound from sine waves, so
// the game still ships no asset files. Under NoAudio the mixer has no backend:
// Play returns ErrNoBackend and nothing crashes.
func (w *World) setupAudio() {
	var be audio.Backend
	if w.audioOn {
		be = newEbitenAudio()
	}
	w.au = audio.New(be)
	clips := map[string]*audio.PCM{
		clipStep:  tone(0.045, 420, 360, 0.16, 70),
		clipPush:  tone(0.11, 190, 120, 0.26, 26),
		clipBump:  tone(0.06, 110, 80, 0.14, 40),
		clipUndo:  tones([]note{{0, 520, 420, 0.08, 0.14, 0.08}, {0.055, 420, 340, 0.08, 0.12, 0.10}}),
		clipDing:  tones([]note{{0, 880, 880, 0.16, 0.16, 0.10}, {0.05, 1320, 1320, 0.16, 0.14, 0.12}}),
		clipClear: tones([]note{{0, 523, 523, 0.16, 0.16, 0.16}, {0.09, 659, 659, 0.16, 0.16, 0.16}, {0.18, 784, 784, 0.16, 0.16, 0.16}, {0.27, 1047, 1047, 0.20, 0.20, 0.10}}),
	}
	for name, pcm := range clips {
		w.au.Load(name, pcm)
	}
	if w.opts.Devices {
		// In a real window the volume follows the player's settings. A headless
		// host never loaded them, and binding a zero-valued settings struct would
		// mute the mixer; NoAudio has no device anyway.
		demohost.BindAudio(w.au)
		w.bound = true
	}
}

const (
	clipStep  = "step"
	clipPush  = "push"
	clipBump  = "bump"
	clipUndo  = "undo"
	clipDing  = "ding"
	clipClear = "clear"
)

func (w *World) play(name string) {
	if w.au == nil {
		return
	}
	_ = w.au.Play(name)
}

// enterLevel resets the fox, crates and history to the room's starting picture.
func (w *World) enterLevel(i int, keepLevelT bool) {
	if i < 0 {
		i = 0
	}
	if i >= len(w.boards) {
		i = len(w.boards) - 1
	}
	w.cur = i
	b := w.boards[i]
	w.st = state{px: b.startPX, py: b.startPY, boxes: append([]bool(nil), b.startBoxes...)}
	w.hist = w.hist[:0]
	w.facing = dirDown
	w.solved = false
	w.solveT = 0
	w.moveT = 1
	w.boxFrom, w.boxTo = -1, -1
	w.moveFromP = [2]int{w.st.px, w.st.py}
	w.particles = w.particles[:0]
	w.newRecord = false
	if !keepLevelT {
		w.levelT = 0
	}
	w.last = "进入 " + b.Name
}

// ---------------------------------------------------------------------------
// rules

func (w *World) board() *Board { return w.boards[w.cur] }

// pushHist snapshots the state before a move changes it.
func (w *World) pushHist() {
	w.hist = append(w.hist, w.st.clone())
	if len(w.hist) > 512 {
		w.hist = w.hist[1:]
	}
}

// tryMove is the one rule of Sokoban: step into a crate and it slides one cell
// if the cell behind it is free; never pull.
func (w *World) tryMove(dx, dy, dir int) {
	b := w.board()
	w.facing = dir
	nx, ny := w.st.px+dx, w.st.py+dy
	if !b.Floor(nx, ny) {
		w.last = "是一堵墙"
		w.bump(nx, ny)
		w.play(clipBump)
		return
	}
	ni := b.At(nx, ny)
	if w.st.boxes[ni] {
		bx, by := nx+dx, ny+dy
		if !b.Floor(bx, by) || w.st.boxes[b.At(bx, by)] {
			w.last = "箱子推不动"
			w.bump(nx, ny)
			w.play(clipBump)
			return
		}
		bi := b.At(bx, by)
		w.pushHist()
		w.st.boxes[ni] = false
		w.st.boxes[bi] = true
		w.st.pushes++
		w.st.steps++
		w.boxFrom, w.boxTo = ni, bi
		w.moveFromP = [2]int{w.st.px, w.st.py}
		w.st.px, w.st.py = nx, ny
		w.moveT = 0
		if b.Goal(bx, by) {
			w.last = "箱子上了地毯"
			w.play(clipDing)
			w.spawnSparkles(bx, by)
		} else {
			w.last = "推了一下箱子"
			w.play(clipPush)
		}
	} else {
		w.pushHist()
		w.st.steps++
		w.boxFrom, w.boxTo = -1, -1
		w.moveFromP = [2]int{w.st.px, w.st.py}
		w.st.px, w.st.py = nx, ny
		w.moveT = 0
		w.last = "走了一步"
		w.play(clipStep)
	}
	w.checkSolved()
}

// bump nudges the fox one pixel toward a wall that said no, so the refusal is
// visible even with the sound off. It uses the hop timer with a short bounce.
func (w *World) bump(cx, cy int) {
	// Draw nothing extra: moving toward a wall does not start a hop, but the
	// facing already changed, so the fox turns to look at what blocked it.
	_ = cx
	_ = cy
}

// checkSolved reports whether every crate is on a rug, and on the first true
// answer records the best step count and starts the celebration.
func (w *World) checkSolved() {
	if w.solved {
		return
	}
	b := w.board()
	for i, on := range w.st.boxes {
		if on && !b.goals[i] {
			return
		}
	}
	w.solved = true
	w.solveT = 0
	w.levelT = 0
	w.last = "过关！"
	if w.best[w.cur] == 0 || w.st.steps < w.best[w.cur] {
		w.best[w.cur] = w.st.steps
		w.newRecord = true
	}
	w.play(clipClear)
	w.spawnHearts()
	w.saveProgress()
}

// undo puts the last snapshot back. Steps are undone too, so "best" stays an
// honest count of the moves that actually finished the room.
func (w *World) undo() {
	if len(w.hist) == 0 {
		w.last = "没有可以撤销的步骤"
		w.play(clipBump)
		return
	}
	last := len(w.hist) - 1
	w.st = w.hist[last]
	w.hist = w.hist[:last]
	w.solved = false
	w.solveT = 0
	w.moveT = 1
	w.boxFrom, w.boxTo = -1, -1
	w.moveFromP = [2]int{w.st.px, w.st.py}
	w.last = "撤销了一步"
	w.play(clipUndo)
}

// resetLevel restarts the room without touching the best score.
func (w *World) resetLevel() {
	w.enterLevel(w.cur, false)
	w.play(clipUndo)
}

// nextLevel moves on after a clear, wrapping round the journey when the last
// room is done.
func (w *World) nextLevel() {
	w.enterLevel((w.cur+1)%len(w.boards), false)
	w.saveProgress()
}

// ---------------------------------------------------------------------------
// per-frame step

// tick advances timers, samples keys, applies actions, moves particles and the
// mixer. It runs once per frame from the engine module.
func (w *World) tick(dt float64) {
	if dt <= 0 {
		dt = 1.0 / 60.0
	}
	if dt > 0.1 {
		dt = 0.1
	}
	w.t += dt
	w.levelT += dt
	if w.moveT < 1 {
		w.moveT += dt / moveDur
		if w.moveT > 1 {
			w.moveT = 1
		}
	}
	if w.solved {
		w.solveT += dt
	}

	// Sample the keyboard once, then apply what it said. Edges are computed
	// here so a held direction repeats at a calm pace instead of once per frame.
	fired := w.poll(dt)
	for _, name := range fired {
		w.apply(name)
	}

	// Particles.
	for i := len(w.particles) - 1; i >= 0; i-- {
		p := &w.particles[i]
		p.life -= dt
		if p.life <= 0 {
			w.particles = append(w.particles[:i], w.particles[i+1:]...)
			continue
		}
		p.vy += p.grav * dt
		p.x += (p.vx + math.Sin(p.life*6+p.drift)*6) * dt
		p.y += p.vy * dt
		p.rot += p.spin * dt
	}
	// The clear card keeps raining hearts for a moment.
	if w.solved && w.solveT < 1.1 {
		w.heartRain(dt)
	}

	if w.au != nil {
		w.au.Update(dt)
	}
}

// poll steps the input map and returns the actions that fired this frame: a
// fresh press, or a repeat tick for a held direction.
func (w *World) poll(dt float64) []string {
	w.im.UpdateAfter(dt)
	fired := w.fired[:0]
	for _, name := range w.actions {
		if w.im.JustPressed(input.Action(name)) {
			fired = append(fired, name)
		}
	}
	return fired
}

// keySource feeds input.Map from two places: the scripted keys SetAction
// drives, and (when Devices is on) the real keyboard. A headless harness and a
// player therefore share every binding decision made below the source.
type keySource struct {
	keys    *input.Scripted
	devices bool
}

func (s keySource) KeyPressed(k ebiten.Key) bool {
	return s.keys.Down(k) || (s.devices && ebiten.IsKeyPressed(k))
}

func (keySource) ButtonPressed(ebiten.GamepadID, ebiten.GamepadButton) bool { return false }
func (keySource) Axis(ebiten.GamepadID, int) float64                        { return 0 }
func (keySource) Gamepads() []ebiten.GamepadID                              { return nil }

// apply performs one action. While the clear card is up the only things that
// work are "next" and "replay", and only after a short beat so a key mashed at
// the moment of victory cannot skip the card before it is read.
func (w *World) apply(name string) {
	if w.solved {
		// Undo stays available on the clear card: a step taken by accident on
		// the winning push is still a step the player may want to take back.
		// Confirm and restart wait a beat so a key mashed at the moment of
		// victory cannot skip past the card before it is read.
		if name == "undo" {
			w.undo()
			return
		}
		if w.solveT < clearDelay {
			return
		}
		switch name {
		case "confirm":
			w.nextLevel()
		case "restart":
			w.resetLevel()
		}
		return
	}
	switch name {
	case "move.up":
		w.tryMove(0, -1, dirUp)
	case "move.down":
		w.tryMove(0, 1, dirDown)
	case "move.left":
		w.tryMove(-1, 0, dirLeft)
	case "move.right":
		w.tryMove(1, 0, dirRight)
	case "undo":
		w.undo()
	case "restart":
		w.resetLevel()
	}
}

// ---------------------------------------------------------------------------
// particles

// nextRand is a tiny deterministic generator (xorshift): the same clear always
// throws the same confetti, which keeps captures reproducible.
func (w *World) nextRand() float64 {
	x := w.rng
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	w.rng = x
	return float64(x%10000) / 10000
}

// cellCenter is the canvas point a cell's centre will land on. It needs the
// same origin the renderer uses, kept in one function so animation and layout
// cannot drift.
func (w *World) cellCenter(cx, cy int) (float64, float64) {
	ox, oy := w.boardOrigin()
	return float64(ox) + (float64(cx)+0.5)*tile, float64(oy) + (float64(cy)+0.5)*tile
}

func (w *World) boardOrigin() (int, int) {
	b := w.board()
	bw, bh := b.W*tile, b.H*tile
	ox := (viewW - bw) / 2
	const areaTop, areaBottom = 32, 246
	oy := areaTop + (areaBottom-areaTop-bh)/2
	return ox, oy
}

func (w *World) spawnSparkles(cx, cy int) {
	px, py := w.cellCenter(cx, cy)
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6 * 2 * math.Pi
		spd := 26 + w.nextRand()*20
		w.particles = append(w.particles, particle{
			x: px, y: py,
			vx: math.Cos(ang) * spd, vy: math.Sin(ang)*spd - 12,
			grav: 40, life: 0.45, max: 0.45, img: w.a.spark, scale: 1,
			spin: 2, drift: float64(i),
		})
	}
}

func (w *World) spawnHearts() {
	for i := 0; i < 10; i++ {
		w.particles = append(w.particles, particle{
			x: 60 + w.nextRand()*360, y: 40 + w.nextRand()*70,
			vx: (w.nextRand() - 0.5) * 20, vy: -20 - w.nextRand()*30,
			grav: 14, life: 0.9 + w.nextRand()*0.5, max: 1.4, img: w.a.heart,
			scale: 1, spin: (w.nextRand() - 0.5) * 3, drift: w.nextRand() * 6,
		})
	}
}

// heartRain spawns confetti from the top of the screen while the clear card is
// fresh. dt is unused directly: the spawn rate is a fraction carried by rng, so
// a different frame rate gives a different pattern but never a different game.
func (w *World) heartRain(dt float64) {
	w.heartAcc += dt
	for w.heartAcc >= 0.045 {
		w.heartAcc -= 0.045
		img := w.a.heart
		sc := 1.0
		if w.nextRand() < 0.45 {
			img = w.a.spark
		}
		if w.nextRand() < 0.25 {
			sc = 2
		}
		w.particles = append(w.particles, particle{
			x: 30 + w.nextRand()*(viewW-60), y: -8 - w.nextRand()*20,
			vx: (w.nextRand() - 0.5) * 16, vy: 46 + w.nextRand()*40,
			grav: 10, life: 2.2 + w.nextRand(), max: 3.2, img: img,
			scale: sc, spin: (w.nextRand() - 0.5) * 4, drift: w.nextRand() * 6,
		})
	}
}

// ---------------------------------------------------------------------------
// demohost.Game / headless protocol

func (w *World) Name() string          { return "sokoban" }
func (w *World) Size() (int, int)      { return viewW, viewH }
func (w *World) Buffer() *ebiten.Image { return w.eng.Buffer() }
func (w *World) Freeze()               { w.eng.Freeze() }
func (w *World) Close() error {
	if w.bound && w.au != nil {
		demohost.UnbindAudio(w.au)
		w.bound = false
	}
	if w.au != nil {
		_ = w.au.Close()
		w.au = nil
	}
	return w.eng.Close()
}

// SetAction presses or releases every key bound to an action name. The edge is
// detected on the next Advance, like a real key: press, step, release, step.
func (w *World) SetAction(name string, down bool) error {
	for _, b := range bindings {
		if b.action != name {
			continue
		}
		for _, k := range b.keys {
			w.keys.Set(k, down)
		}
		return nil
	}
	return fmt.Errorf("sokoban: unknown action %q", name)
}

func (w *World) Actions() []string { return append([]string(nil), w.actions...) }

// Advance steps the engine and draws one frame.
func (w *World) Advance(dt float64) (int, error) {
	steps, err := w.eng.Step(dt)
	if err != nil {
		return steps, err
	}
	if w.eng.Render() == nil {
		return steps, fmt.Errorf("sokoban: render failed: %w", w.eng.Err())
	}
	w.frames++
	return steps, nil
}

// Reset returns the world to the room the run started in.
func (w *World) Reset() error {
	w.keys.Clear()
	w.im.Reset()
	w.enterLevel(w.startCur, false)
	return nil
}

// Add registers extra modules (the capture hook, the debug overlay).
func (w *World) Add(modules ...engine.Module) { w.eng.Add(modules...) }

// Run opens the window and blocks.
func (w *World) Run() error { return w.eng.Run() }

// Engine exposes the engine for tools that need its clock.
func (w *World) Engine() *engine.Engine { return w.eng }

// SnapshotDoc is the scene document an agent reads after a step.
type SnapshotDoc struct {
	Level     int      `json:"level"` // 1-based
	LevelName string   `json:"levelName"`
	Levels    int      `json:"levels"`
	Steps     int      `json:"steps"`
	Pushes    int      `json:"pushes"`
	Best      int      `json:"best"`
	Solved    bool     `json:"solved"`
	CanUndo   bool     `json:"canUndo"`
	Player    [2]int   `json:"player"`
	Boxes     [][2]int `json:"boxes"`
	OnGoal    int      `json:"onGoal"`
	Facing    string   `json:"facing"`
	Last      string   `json:"last"`
	Frame     int      `json:"frame"`
}

// SnapshotKeys is the promise the document makes to tools, sorted.
var SnapshotKeys = []string{
	"best", "boxes", "canUndo", "facing", "frame", "last", "level", "levelName",
	"levels", "onGoal", "player", "pushes", "solved", "steps",
}

func (w *World) Snapshot() (any, error) { return w.snapshotDoc(), nil }

func (w *World) snapshotDoc() SnapshotDoc {
	b := w.board()
	doc := SnapshotDoc{
		Level:     w.cur + 1,
		LevelName: b.Name,
		Levels:    len(w.boards),
		Steps:     w.st.steps,
		Pushes:    w.st.pushes,
		Best:      w.best[w.cur],
		Solved:    w.solved,
		CanUndo:   len(w.hist) > 0,
		Player:    [2]int{w.st.px, w.st.py},
		Facing:    facingName(w.facing),
		Last:      w.last,
		Frame:     w.frames,
	}
	for i, has := range w.st.boxes {
		if !has {
			continue
		}
		x, y := i%b.W, i/b.W
		doc.Boxes = append(doc.Boxes, [2]int{x, y})
		if b.goals[i] {
			doc.OnGoal++
		}
	}
	return doc
}

func facingName(d int) string {
	switch d {
	case dirUp:
		return "up"
	case dirLeft:
		return "left"
	case dirRight:
		return "right"
	default:
		return "down"
	}
}

// ---------------------------------------------------------------------------
// engine module

// screenModule turns the engine's Update and Draw into the game's tick and paint.
type screenModule struct{ w *World }

func (m *screenModule) Name() string           { return "sokoban.screen" }
func (m *screenModule) Priority() int          { return 0 }
func (m *screenModule) Init(*engine.Ctx) error { return nil }

func (m *screenModule) Update(c *engine.Ctx) {
	dt := 1.0 / 60.0
	if c != nil && c.Clock != nil {
		dt = c.Clock.DeltaTime
	}
	m.w.tick(dt)
}

func (m *screenModule) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if dst != nil {
		m.w.draw(dst)
	}
}
