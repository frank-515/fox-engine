package game

// Splinter — the game itself. World owns the run state machine (title menu →
// campaign level select → run → result / over), the camera, the scene assembly
// that feeds gfx3d each frame, and the glue to the engine (input, save, audio).
// The rules live in physics.go, the corridor and campaign layout in
// level.go/levels.go, the modes in modes.go, the look in art.go, the words in
// hud.go.

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"

	foxaudio "github.com/frank-515/fox-engine/pkg/audio"
	"github.com/frank-515/fox-engine/pkg/demohost"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/gfx3d"
	"github.com/frank-515/fox-engine/pkg/settings"
	"github.com/frank-515/fox-engine/pkg/steam"
	"github.com/frank-515/fox-engine/pkg/text"
)

const (
	viewW      = 480
	viewH      = 270
	camFOV     = 1.05 // vertical, radians: ~60°, wide enough for speed, narrow enough to read glass
	runSpeed   = 7.6
	titleZ     = 3.0
	titleItems = 7
	// menu indices whose pages return the title cursor to the same entry.
	menuIdxSettings = 4
	menuIdxCredits  = 5
	menuIdxQuit     = 6
	// atmosphere
	dustCount = 44
	dustRange = 42.0
)

type state uint8

const (
	stateTitle state = iota
	stateSelect
	stateRun
	stateResult
	stateOver
	stateSettings
	stateCredits
)

// Options is everything a host may ask of the world.
type Options struct {
	FontPath      string
	Seed          uint64
	Deterministic bool
	Devices       bool // read the real mouse and keyboard
	Auto          bool // bot plays
	NoSave        bool
	NoAudio       bool
	NoTutorial    bool
	Mode          string // "campaign" (default), "endless", "daily", "zen", "select" (campaign grid), "settings" — where a host starts
	Level         int    // campaign ordinal 0..39 for -auto and manual capture starts
	DailyKey      string // YYYYMMDD; empty means today (local time)
	Style         engine.Style
	CaptureScale  int    // >1: Buffer() returns the frame upscaled by this factor (1080p store shots)
	NoHUD         bool   // draw the corridor without HUD (clean key-art frames)
	Lang          string // force an interface locale for screenshots/QA ("" = settings.json)
	SettingsTab   int    // settings tab to open when Mode=="settings" (0 video, 1 audio, 2 controls, 3 assist, 4 lang, 5 other)
	Pause         bool   // open the pause menu right away when a run mode is started by the host
	AutoHold      bool   // with Auto: the bot plays but result/over pages stay put for screenshots
	CaptureOver   bool   // finish the host-started run immediately (game-over page screenshot aid)
	Demo          bool   // demo build: chapter 1, first two endless zones, 3 achievements
	Movie         string // write raw RGBA trailer frames into this directory (-movie)
	MovieSeconds  int    // trailer length in seconds (30 teaser, 60 gameplay)
}

// TutorialOn reports whether the first level's prompts should be shown.
func (o Options) TutorialOn() bool { return !o.NoTutorial }

// meshSet holds every mesh shared across entities.
type meshSet struct {
	paneGlass      *gfx3d.Mesh
	paneFrame      *gfx3d.Mesh
	moverGlass     *gfx3d.Mesh
	moverFrame     *gfx3d.Mesh
	blockGlass     *gfx3d.Mesh
	stackGlass     *gfx3d.Mesh
	crossGlass     *gfx3d.Mesh
	hub            *gfx3d.Mesh
	pillarGlass    *gfx3d.Mesh
	pillarFrame    *gfx3d.Mesh
	gateGlass      *gfx3d.Mesh
	gateFrame      *gfx3d.Mesh
	coreGlass      *gfx3d.Mesh
	coreBlockGlass *gfx3d.Mesh
	crystal        *gfx3d.Mesh
	crystalBig     *gfx3d.Mesh
}

func newMeshes() meshSet {
	return meshSet{
		paneGlass:      gfx3d.Quad(paneW, paneH),
		paneFrame:      frameMesh(paneW, paneH, 0.075, 0.13),
		moverGlass:     gfx3d.Quad(moverW, paneH),
		moverFrame:     frameMesh(moverW, paneH, 0.075, 0.13),
		blockGlass:     gfx3d.Box(blockW, blockH, 0.95),
		stackGlass:     gfx3d.Box(blockW, stackH, 0.95),
		crossGlass:     gfx3d.Quad(crossW, crossH),
		hub:            gfx3d.Box(0.24, 0.24, 0.28),
		pillarGlass:    gfx3d.Quad(pillarW, pillarH),
		pillarFrame:    frameMesh(pillarW, pillarH, 0.055, 0.10),
		gateGlass:      gfx3d.Quad(gateW, paneH),
		gateFrame:      frameMesh(gateW, paneH, 0.10, 0.16),
		coreGlass:      gfx3d.Box(coreW, coreH, 0.95),
		coreBlockGlass: gfx3d.Box(coreBlockW, coreBlockH, 0.80),
		crystal:        octaMesh(0.46, 0.95),
		crystalBig:     octaMesh(0.62, 1.30),
	}
}

// World is the game.
type World struct {
	opts Options
	eng  *engine.Engine
	arts artSet
	mesh meshSet
	hall *gfx3d.World
	cam  gfx3d.Camera
	lvl  *level
	rng  *rand.Rand

	chunks     map[int]*chunk
	chunkStyle int

	font *text.Font
	big  *text.Font

	aud        *foxaudio.System
	audioReady bool

	frames int
	t      float64
	dt     float64

	// input (the headless protocol drives the same map the keyboard does)
	held     map[string]bool
	heldPrev map[string]bool
	pressed  map[string]bool

	// run state
	state     state
	paused    bool
	stateT    float64
	mode      gameMode
	levelIdx  int // campaign ordinal 0..39
	def       levelDef
	z         float64
	zone      int
	speed     float64
	speedMul  float64
	balls     int
	combo     int
	bestCombo int
	smashed   int
	crystals  int

	// menus
	menuIdx int
	selCh   int
	selLv   int

	// daily challenge
	dailyKey   string
	daily      dailyMod
	dailyStyle int

	// campaign level bookkeeping
	styleOverride    int // >=0: fixed style index; -1: style follows z (streaming modes)
	totalGlass       int
	ballsFired       int
	levelRatio       float64
	levelMedal       int
	levelNewMedal    bool
	levelNewBest     bool
	levelNewCosmetic string
	resultNext       int

	// tutorial
	tutStep int
	tutT    float64

	// bot bookkeeping: do not throw a second ball at a pane the first one is
	// already flying towards
	botTarget *ent
	botShotT  float64

	// camera feel
	aim           gfx3d.Vec2
	recoil        float64
	cool          float64
	dip           float64
	invuln        float64
	shake         float64
	hitFlash      float64
	whiteFlash    float64
	shieldFlash   float64
	hurt          float64
	bob           float64
	hitstop       float64 // seconds of near-frozen time on a heavy hit
	fovKick       float64 // 0..1.3, widens the lens for an instant on each shot
	hitMark       float64 // 0..1 reticle hit-marker flash on a fresh break
	dryT          float64 // 0..1 trigger-pull with an empty hand (red reticle ring)
	ballGainT     float64 // 0..1 pulse of the ball counter after a crystal pays out
	setIdx        int     // settings page cursor
	setTab        int     // settings tab (0..5)
	rebindAct     string  // action waiting for a key press, "" when idle
	setFromPause  bool    // settings opened from the pause menu (Esc returns to pause)
	resetArm      float64 // seconds left to confirm "reset progress"
	pauseIdx      int     // pause menu cursor (0..3)
	creditsScroll float64
	creditsMax    float64
	lang          string
	settings      gameSettings
	setPath       string
	runHits       int // intact-glass collisions this run (for the Untouched achievement)
	hdImage       *ebiten.Image
	captureScale  int
	movie         *movie
	st            steam.Stats

	// mouse, in logical 480x270 coordinates
	mouseX, mouseY      float64
	mouseOn, mouseMoved bool
	lastMX, lastMY      float64

	// atmosphere: drifting motes and the glow that closes the far end
	dust   []dustMote
	portal *gfx3d.Object

	// power-up
	power  powerKind
	powerT float64

	// dynamic scene
	ballsInFlight []*ball
	shards        []*shard
	bursts        []*burst
	pops          []*pop
	chains        []coreChain

	// HUD messages
	toastText  string
	toastCol   color.RGBA
	toastT     float64
	bannerMain string
	bannerSub  string
	bannerT    float64

	rec      record
	recPath  string
	progress progress
	progPath string

	// bootRec and bootProg are the on-disk state as it was when the world was
	// built. Reset restores them, so a reset world starts from the same save
	// data a fresh one would have loaded.
	bootRec  record
	bootProg progress
}

// NewWorld builds the world and the engine that will run it.
func NewWorld(opts Options) (*World, error) {
	if opts.Seed == 0 {
		opts.Seed = 1
	}
	if opts.DailyKey == "" {
		opts.DailyKey = dailyKeyNow()
	}
	if _, err := loadLevels(); err != nil {
		return nil, err
	}
	w := &World{
		opts:          opts,
		chunks:        make(map[int]*chunk),
		chunkStyle:    -1,
		held:          make(map[string]bool),
		heldPrev:      make(map[string]bool),
		pressed:       make(map[string]bool),
		rng:           rand.New(rand.NewSource(int64(opts.Seed))),
		aim:           gfx3d.V2(viewW*0.5, viewH*0.5),
		styleOverride: 0,
		speedMul:      1.0,
		tutStep:       tutDone,
		progress:      newProgress(),
		settings:      defaultSettings(),
		captureScale:  opts.CaptureScale,
	}
	if opts.Movie != "" && opts.MovieSeconds <= 0 {
		opts.MovieSeconds = 30
		w.opts.MovieSeconds = 30
	}
	w.movie = newMovie(opts.Movie, opts.MovieSeconds)
	if w.movie != nil {
		// The trailer runs on the fixed clock with the bot at the controls and
		// no save files touched.
		opts.Deterministic = true
		opts.NoAudio = true
		opts.NoSave = true
		opts.NoTutorial = true
		opts.Auto = false
		opts.Devices = false
		w.opts = opts
	}
	artDir := resolveArtDir()
	w.arts.load(artDir)
	w.mesh = newMeshes()
	w.lvl = newLevel(w, opts.Seed)
	w.settings.normalize()
	if !opts.NoSave {
		w.recPath = recordPath()
		w.rec = loadRecord(w.recPath)
		w.progPath = progressPath()
		w.progress = loadProgress(w.progPath)
		w.setPath = settingsPath()
		w.settings, _ = loadSettingsFile(w.setPath, &w.progress)
	}
	if l := normalizeLang(opts.Lang); l != "" {
		w.settings.Lang = l
	}
	w.lang = w.settings.Lang
	w.bootRec = cloneJSON(w.rec)
	w.bootProg = cloneJSON(w.progress)
	w.st = steam.Open(0)

	fontPath := opts.FontPath
	if fontPath == "" {
		fontPath = "assets/fonts/fusion-pixel-12px-sc.ttf"
	}
	if f, err := text.LoadFile(resolveFile(fontPath), 12); err == nil {
		w.font = f
	}
	if f, err := text.LoadFile(resolveFile(fontPath), 24); err == nil {
		w.big = f
	}

	w.hall = &gfx3d.World{Filter: ebiten.FilterLinear, Sample: 2}
	w.applyRenderScale()
	w.initAtmosphere()
	w.placeCamera()
	w.toTitle()
	if opts.Mode == "select" {
		w.openSelect()
	} else if opts.Mode == "settings" {
		w.openSettings()
	} else if opts.Mode == "credits" {
		w.openCredits()
	}
	if opts.Mode == "settings" && opts.SettingsTab != 0 {
		w.setSettingsTab(clampInt(opts.SettingsTab, 0, settingsTabCount-1))
	}
	// A host that names a mode wants to be in it on frame one (captures, soak
	// runs, tests); Auto starts from init, once the audio device exists.
	if opts.Mode != "" && opts.Mode != "select" && opts.Mode != "settings" && opts.Mode != "credits" && !opts.Auto {
		m := w.autoMode()
		lv := opts.Level - 1 // Options.Level is 1-based; 0 means the first level
		if lv < 0 || lv >= campaignCount {
			lv = 0
		}
		if m != modeCampaign {
			lv = 0
		}
		w.startMode(m, lv)
	}
	if opts.Pause && w.state == stateRun {
		w.paused = true
		w.pauseIdx = 0
	}

	winScale := 3
	if w.movie != nil {
		// The trailer only needs the 480x270 logical frame: presenting a 3x
		// window in software drags the draw loop down to ~18 fps and the movie
		// would silently drop frames. At 1x the draw keeps up with 60 TPS.
		winScale = 1
	}
	eng := engine.New(engine.Config{
		Title:         "Splinter — 碎光",
		Width:         viewW,
		Height:        viewH,
		Style:         engine.StyleSmooth,
		Deterministic: opts.Deterministic || opts.Auto,
		NoQuitKey:     true,
		WindowScale:   winScale,
	})
	eng.Add(&worldModule{w: w})
	if !opts.NoHUD {
		eng.Add(&hudLayer{w: w})
	}
	w.eng = eng
	return w, nil
}

// -- lifecycle ----------------------------------------------------------------

func (w *World) Name() string           { return "splinter" }
func (w *World) Size() (int, int)       { return viewW, viewH }
func (w *World) Add(m ...engine.Module) { w.eng.Add(m...) }
func (w *World) Run() error             { return w.eng.Run() }

func (w *World) autoMode() gameMode {
	switch w.opts.Mode {
	case "endless":
		return modeEndless
	case "daily":
		return modeDaily
	case "zen":
		return modeZen
	}
	return modeCampaign
}

func (w *World) init(c *engine.Ctx) error {
	if w.opts.NoAudio {
		w.aud = foxaudio.New(nil)
	} else {
		w.aud = newAudio()
	}
	if len(w.aud.Names()) == 0 {
		loadClips(w.aud)
	}
	if !w.opts.NoAudio {
		demohost.BindAudio(w.aud)
	}
	w.audioReady = true
	w.applySettings()
	engine.FullscreenToggle = w.toggleFullscreen
	if !w.opts.NoSave {
		w.flushScores()
		w.syncSteamStats()
	}
	w.autoBoot()
	if w.opts.Pause && w.state == stateRun {
		w.paused = true
		w.pauseIdx = 0
	}
	if w.opts.CaptureOver && w.state == stateRun {
		w.balls = 0
		w.gameOver()
	}
	return nil
}

func (w *World) Close() error {
	if w.movie != nil {
		if err := w.movie.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "splinter: movie: %v\n", err)
		}
		w.movie = nil
	}
	if w.st != nil {
		if !w.opts.NoSave {
			w.flushScores()
			w.syncSteamStats()
		}
		_ = w.st.Store()
		w.st.Shutdown()
	}
	if w.aud != nil {
		demohost.UnbindAudio(w.aud)
		w.aud.StopAll()
		_ = w.aud.Close()
		w.aud = nil
	}
	return w.eng.Close()
}

func (w *World) audioPlay(name string, vol float64) {
	if w.aud == nil || vol <= 0.01 {
		return
	}
	_ = w.aud.PlayGain(name, vol)
}

// Advance steps the engine and draws one frame (the capture Source contract).
func (w *World) Advance(dt float64) (int, error) {
	steps, err := w.eng.Step(dt)
	if err != nil {
		return steps, err
	}
	if w.eng.Render() == nil {
		return steps, fmt.Errorf("splinter: render failed: %w", w.eng.Err())
	}
	w.frames++
	return steps, nil
}

// Buffer is the finished frame. With CaptureScale > 1 the logical frame is
// upscaled nearest-neighbour so -capture writes crisp pixel-art 1920x1080 shots
// from the same 480x270 canvas the game always renders.
func (w *World) Buffer() *ebiten.Image {
	src := w.eng.Buffer()
	if w.captureScale <= 1 {
		return src
	}
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dst := w.hdImage
	if dst == nil || dst.Bounds().Dx() != sw*w.captureScale || dst.Bounds().Dy() != sh*w.captureScale {
		dst = ebiten.NewImage(sw*w.captureScale, sh*w.captureScale)
		w.hdImage = dst
	}
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
	op.GeoM.Scale(float64(w.captureScale), float64(w.captureScale))
	dst.DrawImage(src, op)
	return dst
}
func (w *World) Freeze() { w.eng.Freeze() }

// Reset puts the world back to its title pose (the capture protocol's Reset).
// It has to match a freshly built world frame for frame: the headless harness
// compares "reset then N steps" against "new world then N steps". So the clock
// and the RNG go back to their starting values too — the title camera sways
// with w.t and the bot's fire cooldown is measured against w.t, and either one
// left behind makes a reset world drift away from a fresh one.
func (w *World) Reset() error {
	for k := range w.held {
		delete(w.held, k)
	}
	for k := range w.heldPrev {
		delete(w.heldPrev, k)
	}
	for k := range w.pressed {
		delete(w.pressed, k)
	}
	w.t = 0
	w.rng = rand.New(rand.NewSource(int64(w.opts.Seed)))
	w.rec = cloneJSON(w.bootRec)
	w.progress = cloneJSON(w.bootProg)
	w.botShotT = 0
	w.tutStep = tutDone // a fresh world starts with no tutorial showing
	w.tutT = 0
	w.toTitle()
	w.frames = 0
	// A fresh world with Auto (headless -auto, bot runs, captures) boots
	// straight into its mode inside init. Reset must land in that same state,
	// otherwise a replayed -auto run would spend its first 15 frames on the
	// title screen and diverge from a fresh one.
	w.autoBoot()
	return nil
}

// cloneJSON deep-copies save data through its own JSON form, so the copy owns
// its maps and slices instead of sharing them with the original.
func cloneJSON[T any](v T) T {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		return v
	}
	return out
}

// autoBoot starts the mode a headless or bot run asked for. init calls it
// once when the world comes up; Reset calls it again so a reset run begins
// exactly where a fresh one does.
func (w *World) autoBoot() {
	if (w.opts.Auto || w.opts.Mode != "") && w.opts.Mode != "select" && w.opts.Mode != "settings" && w.opts.Mode != "credits" {
		m := w.autoMode()
		if m == modeCampaign {
			lv := w.opts.Level - 1
			if lv < 0 || lv >= campaignCount {
				lv = 0
			}
			w.startMode(modeCampaign, lv)
		} else {
			w.startMode(m, 0)
		}
	}
}

// SetAction presses or releases a named action, for the headless protocol.
func (w *World) SetAction(name string, down bool) error {
	switch name {
	case "left", "right", "up", "down", "fire", "enter", "escape", "retry", "continue", "tabprev", "tabnext":
		w.held[name] = down
		return nil
	}
	return fmt.Errorf("splinter: unknown action %q", name)
}

func (w *World) Actions() []string {
	return []string{"left", "right", "up", "down", "fire", "enter", "escape", "retry", "continue"}
}

// -- state transitions --------------------------------------------------------

func (w *World) clearRun() {
	w.ballsInFlight = w.ballsInFlight[:0]
	w.shards = w.shards[:0]
	w.bursts = w.bursts[:0]
	w.pops = w.pops[:0]
	w.chains = w.chains[:0]
	w.lvl.reset()
	w.combo = 0
	w.bestCombo = 0
	w.smashed = 0
	w.crystals = 0
	w.ballsFired = 0
	w.power = powerNone
	w.powerT = 0
	w.cool = 0
	w.dip = 0
	w.invuln = 0
	w.recoil = 0
	w.hitFlash = 0
	w.whiteFlash = 0
	w.shieldFlash = 0
	w.shake = 0
	w.hurt = 0
	w.hitstop = 0
	w.fovKick = 0
	w.hitMark = 0
	w.dryT = 0
	w.ballGainT = 0
	w.runHits = 0
	w.bob = 0         // camera bob phase: a fresh world starts at zero
	w.botTarget = nil // the bot's last target is an ent from the old run
	w.levelRatio = 0
	w.resultNext = -1
	w.warpDust()
}

// resetAim centres the crosshair.
func (w *World) resetAim() { w.aim = gfx3d.V2(viewW*0.5, viewH*0.5) }

// clearScene drops the corridor's cached chunks so the next frame rebuilds
// them in the new style.
func (w *World) clearScene() {
	for k := range w.chunks {
		delete(w.chunks, k)
	}
	w.chunkStyle = -1
}

func (w *World) toTitle() {
	// z first: clearRun lays the dust motes out relative to where the camera
	// is, so it has to see the title's z, not wherever the last run ended.
	w.z = titleZ
	w.clearRun()
	w.state = stateTitle
	w.stateT = 0
	w.mode = modeCampaign
	w.paused = false
	w.styleOverride = 0
	w.speedMul = 1
	w.speed = 0
	w.z = titleZ
	w.zone = 0
	w.balls = startBalls
	w.menuIdx = 0
	w.resetAim()
	w.clearScene()
	w.lvl.configure(defaultStreamParams(w.opts.Seed, false))
	w.lvl.generate(w.z, viewAhead)
	w.lvl.animate(0, w.t)
	w.bannerT = 0
	w.toastT = 0
	w.placeCamera()
}

// openSelect shows the chapter/level grid, cursor on the next unplayed level.
func (w *World) openSelect() {
	w.clearRun()
	w.state = stateSelect
	w.stateT = 0
	w.paused = false
	next := w.progress.Unlocked - 1
	if next < 0 {
		next = 0
	}
	if next >= w.demoCampaignTotal() {
		next = w.demoCampaignTotal() - 1
	}
	w.selCh = next / levelsPerChapter
	w.selLv = next % levelsPerChapter
	w.mode = modeCampaign
	w.styleOverride = w.selCh
	w.speed = 0
	w.speedMul = 1
	w.z = titleZ
	w.resetAim()
	w.clearScene()
	w.lvl.configure(defaultStreamParams(w.opts.Seed, false))
	w.lvl.generate(w.z, viewAhead)
	w.lvl.animate(0, w.t)
	w.bannerT = 0
	w.toastT = 0
	w.placeCamera()
}

// openSettings shows the settings card over the title corridor.
func (w *World) openSettings() {
	w.setFromPause = w.state == stateRun && w.paused
	if !w.setFromPause {
		w.paused = false
	}
	w.state = stateSettings
	w.stateT = 0
	w.speed = 0
	w.setIdx = 0
	w.setTab = 0
	w.rebindAct = ""
	w.resetArm = 0
	w.resetAim()
}

// currentStyle is the zone style (0..4) the camera is inside right now.
func (w *World) currentStyle() int {
	if w.styleOverride >= 0 {
		return styleOf(w.styleOverride)
	}
	z := w.z
	if w.state == stateTitle || w.state == stateSelect || w.state == stateResult || w.state == stateOver || w.state == stateSettings || w.state == stateCredits {
		z = titleZ
		if w.state == stateResult {
			z = w.def.Length - 4
		}
	}
	return styleOf(int(z / zoneLen))
}

func (w *World) style() *zoneStyle { return &zoneStyles[w.currentStyle()] }

func (w *World) zoneGlass() color.RGBA {
	return mixColor(w.style().glass, color.RGBA{255, 255, 255, 255}, 0.35)
}

// startRun begins an endless run at the first row of a zone: 0 for a fresh
// run, the saved checkpoint for a continue.
func (w *World) startRun(zoneFrom int) {
	if zoneFrom < 0 {
		zoneFrom = 0
	}
	w.clearRun()
	w.state = stateRun
	w.stateT = 0
	w.paused = false
	w.mode = modeEndless
	w.styleOverride = -1
	w.speedMul = 1
	w.levelIdx = 0
	w.def = levelDef{}
	w.totalGlass = 0
	w.zone = zoneFrom
	w.z = float64(zoneFrom)*zoneLen + 0.4
	if zoneFrom == 0 {
		w.balls = startBalls
	} else {
		w.balls = w.rec.ContinueBalls
		if w.balls < 10 {
			w.balls = 10
		}
	}
	w.clearScene()
	w.lvl.configure(genParams{
		seed: w.opts.Seed, specials: []string{"mover", "cross"}, power: powerCycleFor(0),
	})
	w.lvl.generate(w.z, viewAhead)
	w.speed = 3.0
	w.invuln = 1.0
	w.resetAim()
	w.lvl.animate(0, w.t)
	w.banner(w.tr("banner.zone", zoneFrom+1, w.zoneName(zoneFrom)), w.style().latin)
	w.audioPlay(sndStart, 0.8)
}

// startMode begins one of the four ways to play.
func (w *World) startMode(m gameMode, level int) {
	w.clearRun()
	w.state = stateRun
	w.stateT = 0
	w.paused = false
	w.mode = m
	w.levelIdx = 0
	w.def = levelDef{}
	w.totalGlass = 0
	w.speedMul = 1
	w.styleOverride = -1
	w.zone = 0
	w.z = 0.4
	w.resultNext = -1
	w.clearScene()
	w.resetAim()

	switch m {
	case modeCampaign:
		d, ok := levelByOrdinal(level)
		if !ok || w.demoLevelLocked(level) {
			d, _ = levelByOrdinal(0)
			level = 0
		}
		w.def = d
		w.levelIdx = level
		w.styleOverride = d.Chapter
		w.balls = startBalls
		w.tutStep = tutDone
		w.tutT = 0
		if d.Tutorial && w.opts.TutorialOn() {
			w.tutStep = 0
		}
		w.lvl.configure(genParams{
			single: true, seed: d.Seed, style: d.Chapter, length: d.Length,
			spacing: d.Spacing, blocked: d.Blocked, specials: d.Specials,
			specialChance: d.SpecialChance, setpiece: d.Setpiece, power: powerCycleFor(d.Power),
			crystalChance: d.crystalChance(), bigChance: d.bigChance(), powerRows: d.powerRows(),
		})
		w.lvl.generate(w.z, viewAhead)
		w.totalGlass = w.lvl.spawned
		w.banner(w.tr("banner.chapter", d.Chapter+1, w.zoneName(d.Chapter)),
			d.ID+" · "+w.levelName(d))
	case modeEndless:
		w.balls = startBalls
		w.lvl.configure(genParams{seed: w.opts.Seed, specials: []string{"mover", "cross"}, power: powerCycleFor(0)})
		w.lvl.generate(w.z, viewAhead)
		w.banner(w.modeName(modeEndless), w.tr("banner.endless.sub"))
	case modeDaily:
		key := w.opts.DailyKey
		if key == "" {
			key = dailyKeyNow()
		}
		seed, style, mod := dailyFor(key)
		w.dailyKey, w.daily, w.dailyStyle = key, mod, style
		w.styleOverride = style
		w.balls = mod.StartBalls
		if w.balls <= 0 {
			w.balls = startBalls
		}
		w.speedMul = mod.SpeedMul
		if w.speedMul <= 0 {
			w.speedMul = 1
		}
		w.lvl.configure(genParams{seed: seed, specials: []string{"mover", "cross", "pendulum"}, specialChance: 0.30, power: mod.Powers})
		w.lvl.generate(w.z, viewAhead)
		w.banner(w.tr("banner.daily", key), w.dailyName(mod)+" · "+w.dailyDesc(mod))
	case modeZen:
		w.balls = maxBalls
		w.lvl.configure(genParams{seed: w.opts.Seed, specials: []string{"mover", "cross", "pendulum", "pillar"}, specialChance: 0.28, power: powerCycleFor(0)})
		w.lvl.generate(w.z, viewAhead)
		w.banner(w.modeName(modeZen), w.tr("banner.zen.sub"))
	}
	w.speed = 3.0
	w.invuln = 1.0
	w.lvl.animate(0, w.t)
	w.audioPlay(sndStart, 0.8)
}

func (w *World) continueZone() int {
	if w.rec.BestZone < 0 {
		return 0
	}
	return w.rec.BestZone
}

// levelComplete ends a campaign level: the ratio of smashed glass to the
// level's total decides the medal; progress is saved and the result card shown.
func (w *World) levelComplete() {
	if w.state != stateRun {
		return
	}
	total := w.totalGlass
	if total <= 0 {
		total = maxInt(1, w.smashed)
	}
	ratio := clamp01(float64(w.smashed) / float64(total))
	medal := medalFor(w.def, ratio)
	w.levelRatio = ratio
	w.levelMedal = medal
	w.state = stateResult
	w.stateT = 0
	w.speed = 0
	w.power = powerNone
	w.powerT = 0
	before := unlockedCosmetics(w.progress.medalPoints())
	w.levelNewMedal, w.levelNewBest = w.progress.award(w.levelIdx, medal, w.score())
	w.levelNewCosmetic = ""
	after := unlockedCosmetics(w.progress.medalPoints())
	if after > before {
		w.levelNewCosmetic = w.cosmeticName(after - 1)
	}
	w.progress.Runs++
	w.progress.Smashed += w.smashed
	w.progress.Crystals += w.crystals
	// Achievements first, then one save and one Steam flush.
	w.unlockAch(achFirstClear)
	ch := w.levelIdx / levelsPerChapter
	chDone := true
	for lv := 0; lv < levelsPerChapter; lv++ {
		if w.progress.Medals[ch*levelsPerChapter+lv] == 0 {
			chDone = false
		}
	}
	if chDone {
		w.unlockAch(achChapterClear[ch])
	}
	if w.countCleared() >= campaignCount {
		w.unlockAch(achCampaignClear)
	}
	allGold := true
	for _, m := range w.progress.Medals {
		if m != 3 {
			allGold = false
		}
	}
	if allGold {
		w.unlockAch(achGoldAll)
	}
	if w.runHits == 0 {
		w.unlockAch(achNoHitLevel)
	}
	if ratio >= 0.999 {
		w.unlockAch(achFullClear)
	}
	if after >= 5 {
		w.unlockAch(achCosmetics5)
	}
	if after >= len(cosmetics) {
		w.unlockAch(achCosmeticsAll)
	}
	saveProgress(w.progPath, w.progress)
	if !w.opts.NoSave {
		w.flushScores()
		w.syncSteamStats()
	}
	if w.levelIdx+1 < campaignCount && !w.demoLevelLocked(w.levelIdx+1) {
		w.resultNext = w.levelIdx + 1
	}
	w.audioPlay(sndLevelClear, 0.85)
	w.whiteFlash = math.Min(1, w.whiteFlash+0.3)
	w.spawnBurst(gfx3d.V3(pathX(w.z+6), eyeY, w.z+6), 0.6, 5.0, 0.5, colorOf(255, 236, 180, 255))
}

func (w *World) gameOver() {
	if w.state == stateOver || w.mode == modeZen {
		return
	}
	w.state = stateOver
	w.stateT = 0
	w.speed = 0
	w.power = powerNone
	w.powerT = 0
	if w.score() > w.rec.Best {
		w.rec.Best = w.score()
	}
	w.rec.Runs++
	w.rec.Smashed += w.smashed
	w.rec.Crystals += w.crystals
	saveRecord(w.recPath, w.rec)
	w.progress.Runs++
	w.progress.Smashed += w.smashed
	w.progress.Crystals += w.crystals
	if w.mode == modeDaily {
		if w.dailyKey == "" {
			w.dailyKey = w.opts.DailyKey
		}
		if w.score() > w.progress.DailyBest[w.dailyKey] {
			w.progress.DailyBest[w.dailyKey] = w.score()
		}
		w.unlockAch(achDailyDone)
		w.queueScore("daily_"+w.dailyKey, w.score())
	}
	if w.mode == modeEndless {
		w.queueScore("endless", w.score())
	}
	saveProgress(w.progPath, w.progress)
	if !w.opts.NoSave {
		w.flushScores()
		w.syncSteamStats()
	}
}

func (w *World) onCheckpoint(zone int) {
	w.zone = zone
	if zone > w.rec.BestZone {
		w.rec.BestZone = zone
		w.rec.ContinueBalls = maxInt(w.balls, 10)
		saveRecord(w.recPath, w.rec)
	}
	st := w.style()
	w.banner(w.tr("banner.checkpoint", zone+1), w.zoneName(zone)+"  "+st.latin)
	w.whiteFlash = math.Min(1, w.whiteFlash+0.32)
	w.audioPlay(sndCheck, 0.9)
}

func (w *World) banner(main, sub string) {
	w.bannerMain, w.bannerSub = main, sub
	w.bannerT = 3.0
}

func (w *World) toast(text string) {
	w.toastText = text
	w.toastT = 1.2
}

func (w *World) score() int { return int(w.z) }

// -- per-frame update ---------------------------------------------------------

func (w *World) update(c *engine.Ctx) {
	dt := c.Clock.DeltaTime
	if dt <= 0 {
		dt = c.Clock.FixedStep
	}
	if dt > 0.05 {
		dt = 0.05
	}
	rawDt := dt
	w.dt = dt

	w.readInput()

	if w.aud != nil {
		w.aud.Update(rawDt)
		w.syncMusic()
	}

	// Edge detection: an action counts as pressed on the frame it goes down,
	// whichever source (keyboard, gamepad, mouse or headless protocol) put it
	// in `held`.
	for _, n := range heldNames {
		if w.held[n] && !w.heldPrev[n] {
			w.pressed[n] = true
		}
	}

	if w.paused && w.state == stateRun {
		w.updatePause(dt)
		w.updateDust(dt)
		w.updateFX(dt)
		w.finishInput()
		return
	}

	// Hit-stop: a heavy break or a crash freezes the world for a few dozen
	// milliseconds so the eye registers the impact before the corridor resumes.
	if w.hitstop > 0 {
		w.hitstop = decF(w.hitstop, rawDt)
		dt = rawDt * 0.10
	}
	w.dt = dt

	w.t += dt
	w.stateT += dt
	if w.movie != nil {
		w.movieDirect(rawDt)
	}

	// Timers that run in every state.
	w.cool = decF(w.cool, dt)
	w.fovKick = decF(w.fovKick, dt*4.6)
	w.recoil = decF(w.recoil, dt*6)
	w.hitMark = decF(w.hitMark, dt*7.5)
	w.dryT = decF(w.dryT, dt*5)
	w.ballGainT = decF(w.ballGainT, dt*3.5)
	w.shake = decF(w.shake, dt*2.8)
	w.hitFlash = decF(w.hitFlash, dt*2.6)
	w.whiteFlash = decF(w.whiteFlash, dt*3.4)
	w.shieldFlash = decF(w.shieldFlash, dt*3.0)
	w.hurt = decF(w.hurt, dt*2.4)
	w.bannerT = decF(w.bannerT, dt)
	w.toastT = decF(w.toastT, dt)
	if w.invuln > 0 {
		w.invuln = decF(w.invuln, dt)
	}

	switch w.state {
	case stateTitle:
		w.updateTitle(dt)
	case stateSelect:
		w.updateSelect(dt)
	case stateRun:
		w.updateRun(dt, c)
	case stateResult:
		w.updateResult(dt)
	case stateOver:
		w.updateOver(dt)
	case stateSettings:
		w.updateSettings(dt)
	case stateCredits:
		w.updateCredits(dt)
	}
	w.updateDust(dt)
	w.updateFX(dt)
	w.finishInput()
}

// syncMusic keeps one loop playing that matches the state and the chapter.
func (w *World) syncMusic() {
	want := sndMenu
	switch w.state {
	case stateRun, stateResult, stateOver:
		want = musicForStyle(w.currentStyle())
	}
	if want == "" {
		return
	}
	if w.aud.MusicName() != want {
		_ = w.aud.PlayMusic(want, 0.8)
	}
}

func (w *World) finishInput() {
	for n, v := range w.held {
		w.heldPrev[n] = v
	}
	for n := range w.pressed {
		delete(w.pressed, n)
	}
}

// moveAim applies keyboard, stick and mouse aiming inside a run.
func (w *World) moveAim(c *engine.Ctx, dt float64) {
	if !w.opts.Devices {
		return
	}
	if w.mouseMoved && w.mouseOn {
		w.aim = gfx3d.V2(clampF(w.mouseX, 0, viewW), clampF(w.mouseY, 0, viewH))
	}
	w.aimKeys(dt)
	w.moveAimPad(dt)
	w.aim.X = clampF(w.aim.X, 4, viewW-4)
	w.aim.Y = clampF(w.aim.Y, 4, viewH-4)
}

// aimKeys moves the reticle from the direction actions at the player's
// sensitivity setting (50 = the original 300 logical px/s).
func (w *World) aimKeys(dt float64) {
	sens := float64(clampInt(w.settings.Sensitivity, 10, 100)) / 50
	sp := 300.0 * sens * dt
	if w.held["left"] {
		w.aim.X -= sp
	}
	if w.held["right"] {
		w.aim.X += sp
	}
	if w.held["up"] {
		w.aim.Y -= sp
	}
	if w.held["down"] {
		w.aim.Y += sp
	}
}

// Menu state machines (title, level select, settings, credits, pause, result,
// game over) live in menu.go.

// -- the run -----------------------------------------------------------------

func (w *World) updateRun(dt float64, c *engine.Ctx) {
	if w.settings.SlowMode {
		dt *= 0.8
		w.dt = dt
	}
	// Losing window focus pauses the run: nobody should come back to a hallway
	// they already flew through.
	if w.opts.Devices && !ebiten.IsFocused() {
		w.paused = true
		w.pauseIdx = 0
		return
	}
	if !w.opts.Devices {
		w.aimKeys(dt)
		w.aim.X = clampF(w.aim.X, 4, viewW-4)
		w.aim.Y = clampF(w.aim.Y, 4, viewH-4)
	}

	if w.pressed["escape"] {
		w.paused = true
		w.pauseIdx = 0
		w.audioPlay(sndBounce, 0.45)
		return
	}

	// Speed: the ease-in at the start, the dip after a crash, the slow power,
	// and the daily twist.
	target := runSpeed * w.speedMul
	if w.power == powerSlow {
		target *= slowFactor
	}
	if w.dip > 0 {
		target *= 1 - 0.58*w.dip
	}
	w.speed += (target - w.speed) * math.Min(1, dt*6)
	w.dip = decF(w.dip, dt*1.15)

	// Power countdown.
	if w.power != powerNone {
		w.powerT -= dt
		if w.powerT <= 0 {
			w.power = powerNone
			w.powerT = 0
		}
	}

	prevZ := w.z
	dz := w.speed * dt
	w.z += dz
	w.zone = int(w.z / zoneLen)
	if w.demo() && w.mode == modeEndless && w.zone >= demoEndlessZones {
		w.zone = demoEndlessZones - 1
		w.gameOver()
		return
	}
	w.bob += dz * 1.25

	// Ensure the corridor ahead exists, then let it move.
	w.lvl.generate(w.z, viewAhead)
	w.lvl.animate(dt, w.t)

	// What the player flew past without breaking: a missed crystal ends the
	// streak, a missed power-up simply goes.
	for _, e := range w.lvl.ents {
		if !e.alive || e.z > w.z-0.35 {
			continue
		}
		if e.kind == entCrystal && w.combo > 0 {
			w.combo = 0
		}
		e.alive = false
	}
	w.lvl.cull(w.z - viewBehind)

	w.bob = math.Mod(w.bob, 2*math.Pi*1024)
	w.placeCamera()

	// Player meets glass.
	if w.invuln <= 0 {
		if e := w.lvl.touchedAt(prevZ, w.z); e != nil {
			w.collide(e)
			if w.state != stateRun {
				return
			}
		}
	}

	// Steel balls in flight. Slow-mo stretches their arc along with the hall.
	bd := dt
	if w.power == powerSlow {
		bd = dt * slowFactor
	}
	w.updateBalls(bd)
	w.updateChains(dt)
	w.tutAdvance(dt)

	// Campaign: the end of the authored level is the finish line.
	if w.mode == modeCampaign && w.z >= w.def.Length {
		w.levelComplete()
		return
	}

	// Zone boundary reached in endless: a checkpoint.
	if w.mode == modeEndless && dz > 0 && math.Floor(prevZ/zoneLen) != math.Floor(w.z/zoneLen) {
		zi := int(math.Floor(w.z / zoneLen))
		if zi > 0 {
			w.onCheckpoint(zi)
		}
	}

	// Aim & fire.
	w.moveAimActive(dt, c)
	if w.opts.Auto || w.movie != nil {
		w.botThink(dt)
	}
	if w.pressed["fire"] {
		w.shoot()
	} else if w.settings.AutoFire && w.held["fire"] && w.cool <= 0 {
		w.shoot()
	}

	// Distance / count milestones.
	if w.mode == modeEndless {
		switch sc := w.score(); {
		case sc >= 1500:
			w.unlockAch(achEndless1500)
			w.unlockAch(achEndless500)
		case sc >= 500:
			w.unlockAch(achEndless500)
		}
	}
	if w.mode == modeZen && w.smashed >= 300 {
		w.unlockAch(achZen300)
	}
}

func (w *World) moveAimActive(dt float64, c *engine.Ctx) {
	if w.opts.Devices {
		w.moveAim(c, dt)
		w.aim.X = clampF(w.aim.X, 4, viewW-4)
		w.aim.Y = clampF(w.aim.Y, 4, viewH-4)
	}
}

// placeCamera computes the frame's eye and target from the run state.
func (w *World) placeCamera() {
	cx := pathX(w.z)
	bx, by := 0.0, 0.0
	if w.state == stateRun {
		bx = math.Sin(w.bob) * 0.018
		by = math.Sin(w.bob*2.0) * 0.022
	}
	shakeK := float64(clampInt(w.settings.Shake, 0, 100)) / 100
	if w.shake > 0 && shakeK > 0 {
		s := w.shake * w.shake * shakeK
		bx += math.Sin(w.t*73) * 0.075 * s
		by += math.Cos(w.t*91) * 0.055 * s
	}
	eye := gfx3d.V3(cx+bx, eyeY+by, w.z)
	lookX := pathX(w.z + 6.0)
	lookY := eyeY + 0.02
	fov := camFOV + 0.05*w.fovKick
	up := gfx3d.V3(0, -1, 0)
	switch w.state {
	case stateTitle, stateSelect, stateSettings, stateCredits:
		sway := math.Sin(w.t * 0.22)
		eye = gfx3d.V3(cx+sway*0.40, eyeY-0.10+math.Sin(w.t*0.31)*0.04, w.z)
		lookX = pathX(w.z+6.0) + sway*1.25
		lookY = eyeY - 0.36
	case stateOver:
		lookY = eyeY + 0.30
	case stateRun:
		// Bank into the corridor's bends, like a rider leaning through a turn;
		// the slow-up power pulls the lens in for a tighter focus.
		if w.power == powerSlow {
			fov *= 0.93
		}
		roll := clampF(-pathDX(w.z+4.5)*1.2, -0.05, 0.05)
		if w.shake > 0 && shakeK > 0 {
			roll += math.Sin(w.t*57) * w.shake * w.shake * 0.022 * shakeK
		}
		fwd := gfx3d.V3(lookX-eye.X, lookY-eye.Y, 6.0).Normalize()
		right := fwd.Cross(gfx3d.V3(0, -1, 0)).Normalize()
		up = gfx3d.V3(0, -1, 0).Scale(math.Cos(roll)).Add(right.Scale(math.Sin(roll))).Normalize()
	}
	w.cam = gfx3d.Camera{
		Pos:    eye,
		Target: gfx3d.V3(lookX, lookY, w.z+6.0),
		Up:     up,
		FOV:    fov,
		Near:   0.08,
		Far:    viewAhead + 40,
	}
}

// dustMote is one drifting speck of light in the corridor's air.
type dustMote struct {
	obj    *gfx3d.Object
	ox, oy float64
	z      float64
	sz, ph float64
}

// initAtmosphere creates the far-end portal glow and the pool of dust motes.
// They are visual only: nothing here can touch the game's rng, so replays and
// the bot stay exactly as deterministic as before.
func (w *World) initAtmosphere() {
	w.portal = &gfx3d.Object{Name: "portal", Billboard: true, Mat: w.arts.mats[0].portal}
	w.dust = make([]dustMote, dustCount)
	for i := range w.dust {
		w.dust[i].obj = &gfx3d.Object{Name: "dust", Billboard: true, Mat: w.arts.dustMat}
	}
}

// warpDust lays the motes out ahead of the camera in a golden-ratio spread so
// they never bunch up or line up.
func (w *World) warpDust() {
	for i := range w.dust {
		d := &w.dust[i]
		fx := math.Mod(float64(i)*0.6180339887, 1.0)
		fy := math.Mod(float64(i)*0.7548776662, 1.0)
		fz := math.Mod(float64(i)*0.5698402909, 1.0)
		d.ox = (fx*2 - 1) * (halfW - 0.38)
		d.oy = ceilY + 0.45 + fy*2.5
		d.z = w.z + 2.0 + fz*dustRange
		d.sz = 0.028 + 0.045*math.Abs(math.Sin(float64(i)*2.3+0.7))
		d.ph = fx * 6.2831853
	}
}

// updateDust recycles motes the camera has flown past.
func (w *World) updateDust(dt float64) {
	for i := range w.dust {
		d := &w.dust[i]
		if d.z < w.z-1.5 {
			d.z += dustRange
		}
	}
}

// -- scene assembly -----------------------------------------------------------

func (w *World) draw(dst *ebiten.Image) {
	w.syncScene()
	st := w.style()
	dst.Fill(st.sky)
	w.hall.Draw(dst, image.Rect(0, 0, viewW, viewH), w.cam)
}

func (w *World) syncScene() {
	hall := w.hall

	stIdx := w.currentStyle()
	if stIdx != w.chunkStyle {
		for k := range w.chunks {
			delete(w.chunks, k)
		}
		w.chunkStyle = stIdx
	}

	// Recycle corridor chunks around the camera.
	c0 := int(math.Floor((w.z - chunkLen) / chunkLen))
	c1 := int(math.Floor((w.z + viewAhead) / chunkLen))
	for i := range w.chunks {
		if i < c0 || i > c1 {
			delete(w.chunks, i)
		}
	}
	for i := c0; i <= c1; i++ {
		if i < -1 {
			continue
		}
		if _, ok := w.chunks[i]; !ok {
			w.chunks[i] = buildChunk(i, &w.arts, stIdx)
		}
	}

	objs := hall.Objects[:0]
	for i := c0; i <= c1; i++ {
		if ch, ok := w.chunks[i]; ok {
			objs = append(objs, ch.objs...)
		}
	}

	// Far-end portal glow and drifting dust, both unlit additive and owned by
	// the current zone's palette.
	stNow := w.style()
	w.portal.Mat = w.arts.mats[stIdx].portal
	w.portal.Pos = gfx3d.V3(pathX(w.z+74), eyeY, w.z+74)
	w.portal.Scale = gfx3d.V3(30, 20, 0)
	objs = append(objs, w.portal)

	// Entities.
	t := w.t
	for i := range w.dust {
		d := &w.dust[i]
		sway := math.Sin(t*0.23+d.ph) * 0.22
		lift := math.Sin(t*0.31+d.ph*1.7) * 0.16
		d.obj.Pos = gfx3d.V3(pathX(d.z)+d.ox+sway, d.oy+lift, d.z)
		sc := d.sz * (0.72 + 0.28*math.Sin(t*1.2+d.ph*2.1))
		d.obj.Scale = gfx3d.V3(sc, sc, 0)
		objs = append(objs, d.obj)
	}
	lk := w.look()
	haloMul := 1 + 0.22*float64(lk.halo)
	for _, e := range w.lvl.ents {
		if !e.alive {
			continue
		}
		switch e.kind {
		case entPane:
			pos := gfx3d.V3(pathX(e.z)+e.curOff, e.cy, e.z)
			e.obj.Pos, e.hub.Pos = pos, pos
			objs = append(objs, e.obj, e.hub)
		case entPillar:
			pos := gfx3d.V3(pathX(e.z)+e.curOff, e.cy, e.z)
			e.obj.Pos, e.hub.Pos = pos, pos
			objs = append(objs, e.obj, e.hub)
		case entBlock, entStack, entCoreBlock:
			e.obj.Pos = gfx3d.V3(pathX(e.z)+e.curOff, e.cy, e.z)
			objs = append(objs, e.obj)
		case entCore:
			pos := gfx3d.V3(pathX(e.z)+e.curOff, e.cy, e.z)
			e.obj.Pos, e.aux.Pos = pos, pos
			hs := (0.9 + 0.55*float64(maxInt(e.hp, 1))) * haloMul
			hs *= 1 + 0.07*math.Sin(t*6)
			// A cracked core shrinks; the block itself is scaled to match the
			// damage so the player can read the hits left at a glance.
			k := 1 + 0.14*float64(e.hp-coreStartHP)
			e.obj.Scale = gfx3d.V3(k, k, 1)
			e.aux.Scale = gfx3d.V3(hs, hs, 0)
			objs = append(objs, e.obj, e.aux)
		case entCross:
			pos := gfx3d.V3(pathX(e.z)+e.curOff, e.cy, e.z)
			e.obj.Pos, e.aux.Pos, e.hub.Pos = pos, pos, pos
			e.obj.Rot = gfx3d.V3(0, 0, e.rot)
			e.aux.Rot = gfx3d.V3(0, 0, e.rot+math.Pi*0.5)
			e.hub.Rot = gfx3d.V3(0, 0, e.rot)
			objs = append(objs, e.obj, e.aux, e.hub)
		case entMover, entPendulum:
			pos := gfx3d.V3(pathX(e.z)+e.curOff, e.cy, e.z)
			e.obj.Pos, e.hub.Pos = pos, pos
			objs = append(objs, e.obj, e.hub)
		case entGate:
			pos := gfx3d.V3(pathX(e.z)+e.curOff, e.cy, e.z)
			e.obj.Pos, e.hub.Pos = pos, pos
			e.obj.Hidden, e.hub.Hidden = e.ghost, e.ghost
			objs = append(objs, e.obj, e.hub)
		case entCrystal:
			bob := math.Sin(t*1.8+e.bob) * 0.11
			pos := gfx3d.V3(pathX(e.z)+e.curOff, e.cy+bob, e.z)
			e.obj.Pos = pos
			e.obj.Rot = gfx3d.V3(0, t*1.3+e.bob, 0.22*math.Sin(t*1.1+e.bob))
			e.aux.Pos = pos
			sz := 1.35 + 0.22*math.Sin(t*3.0+e.bob)
			if e.big {
				sz *= 1.35
			}
			sz *= haloMul
			e.aux.Scale = gfx3d.V3(sz, sz, 0)
			objs = append(objs, e.obj, e.aux)
		case entPower:
			bob := math.Sin(t*2.2+e.bob) * 0.10
			pos := gfx3d.V3(pathX(e.z)+e.curOff, e.cy+bob, e.z)
			e.obj.Pos, e.aux.Pos = pos, pos
			sz := 0.92 + 0.10*math.Sin(t*4.0+e.bob)
			e.obj.Scale = gfx3d.V3(sz, sz, 0)
			hs := (2.0 + 0.3*math.Sin(t*3.0+e.bob)) * haloMul
			e.aux.Scale = gfx3d.V3(hs, hs, 0)
			objs = append(objs, e.obj, e.aux)
		}
	}

	// Balls and their fading ghosts.
	for _, b := range w.ballsInFlight {
		b.obj.Pos = b.pos
		b.ghost.Pos = b.prev.Lerp(b.pos, 0.5)
		b.ghost2.Pos = b.prev
		objs = append(objs, b.obj, b.ghost, b.ghost2)
	}
	for _, s := range w.shards {
		objs = append(objs, s.obj)
	}
	for _, b := range w.bursts {
		objs = append(objs, b.obj)
	}
	hall.Objects = objs

	// Light and post: the zone decides the mood; the camera's position decides
	// where the two travelling lamps are.
	st := w.style()
	hall.Ambient = st.ambient
	hall.Hemisphere = st.hemi
	hall.Wrap = 0.44
	hall.Light = gfx3d.V3(0.30, -0.82, -0.48)
	hall.Lights = hall.Lights[:0]
	hall.Lights = append(hall.Lights,
		gfx3d.PointLight{Pos: gfx3d.V3(pathX(w.z+7), -2.75, w.z+7), Color: st.glow, Radius: 16, Intensity: 1.0},
		gfx3d.PointLight{Pos: gfx3d.V3(pathX(w.z+22), -2.75, w.z+22), Color: st.glow, Radius: 18, Intensity: 0.8},
		gfx3d.PointLight{Pos: gfx3d.V3(pathX(w.z+40), -2.9, w.z+40), Color: stNow.glow, Radius: 22, Intensity: 0.55},
	)
	// Speed-reactive grade: the faster the hall streams past, the tighter the
	// vignette and the hotter the bloom, so the last stretch of a level reads
	// as a rush without touching a single gameplay value.
	spd := 0.0
	if w.state == stateRun && w.speed > 5.0 {
		spd = clamp01((w.speed - 5.0) / 3.6)
	}
	hall.Post = gfx3d.Post{
		Vignette:   0.46 + 0.10*spd,
		Bloom:      0.50 + 0.14*spd,
		Threshold:  0.70,
		Contrast:   1.10 + 0.03*spd,
		Saturation: 1.16 + 0.05*spd,
		Dither:     0.5,
	}
}

// applySettings pushes every player setting to its live system: audio buses,
// display mode / vsync / frame limit and the 3D render scale.
func (w *World) applySettings() {
	if w.aud != nil {
		w.aud.SetMaster(clampF(float64(w.settings.MasterVol)/100, 0, 1))
		w.aud.SetMusicVolume(clampF(float64(w.settings.MusicVol)/100, 0, 1))
		w.aud.SetSfxVolume(clampF(float64(w.settings.SfxVol)/100, 0, 1))
		w.aud.Mute(w.settings.Muted)
	}
	w.applyRenderScale()
	w.applyDisplay()
}

// applyRenderScale maps the render-scale setting onto gfx3d's supersampling:
// 100% uses 2x supersampling, lower scales drop to native to save fill rate.
func (w *World) applyRenderScale() {
	if w.hall == nil {
		return
	}
	if w.settings.RenderScale >= 100 {
		w.hall.Sample = 2
	} else {
		w.hall.Sample = 1
	}
}

// applyDisplay applies window settings only when a real window is attached;
// headless tests never touch the ebiten window.
func (w *World) applyDisplay() {
	if w.eng == nil || !w.opts.Devices {
		return
	}
	s := w.settings
	switch s.Mode {
	case settings.Fullscreen:
		ebiten.SetWindowDecorated(true)
		ebiten.SetFullscreen(true)
	case settings.Borderless:
		ebiten.SetFullscreen(true)
		ebiten.SetWindowDecorated(false)
	default:
		ebiten.SetFullscreen(false)
		ebiten.SetWindowDecorated(true)
		ebiten.SetWindowSize(s.Width, s.Height)
	}
	ebiten.SetVsyncEnabled(s.VSync)
	switch s.FPSLimit {
	case 60:
		ebiten.SetTPS(60)
	case 120:
		ebiten.SetTPS(120)
	default:
		ebiten.SetTPS(240)
	}
}

// toggleFullscreen is the engine's F11 action: flip windowed <-> fullscreen
// and persist the choice so the next launch remembers it.
func (w *World) toggleFullscreen() {
	if w.settings.Mode == settings.Windowed {
		w.settings.Mode = settings.Fullscreen
	} else {
		w.settings.Mode = settings.Windowed
	}
	w.commitSettings()
}

// commitSettings normalizes, applies and persists the current settings.
func (w *World) commitSettings() {
	w.settings.normalize()
	if l := normalizeLang(w.settings.Lang); l != "" {
		w.settings.Lang = l
		w.lang = l
	}
	w.applySettings()
	if w.opts.NoSave || w.setPath == "" {
		return
	}
	_ = saveSettingsFile(w.setPath, &w.settings)
}

// -- small helpers ------------------------------------------------------------

func colorOf(r, g, b, a uint8) color.RGBA { return color.RGBA{r, g, b, a} }
func itoa(i int) string                   { return strconv.Itoa(i) }

func decF(v, d float64) float64 {
	v -= d
	if v < 0 {
		return 0
	}
	return v
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func resolveArtDir() string {
	cands := []string{"examples/smash/assets", "assets"}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		cands = append(cands, filepath.Join(d, "assets"), filepath.Join(d, "..", "Resources", "assets"))
	}
	for _, c := range cands {
		if _, err := os.Stat(filepath.Join(c, "tex", "marble.png")); err == nil {
			return c
		}
	}
	return "examples/smash/assets"
}

func resolveFile(rel string) string {
	cands := []string{rel, filepath.Join("examples/smash", rel)}
	// Running tests or a built binary from a subdirectory (examples/smash/game,
	// dist/…): walk up a few levels so assets/ next to the repo root is found.
	if wd, err := os.Getwd(); err == nil {
		cur := wd
		for i := 0; i < 5; i++ {
			cands = append(cands, filepath.Join(cur, rel))
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		cands = append(cands,
			filepath.Join(d, rel),
			filepath.Join(d, filepath.Base(rel)),
			filepath.Join(d, "..", "Resources", rel),
			filepath.Join(d, "..", "Resources", filepath.Base(rel)))
	}
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return rel
}

// -- engine modules -----------------------------------------------------------

type worldModule struct{ w *World }

func (m *worldModule) Name() string                          { return "splinter.world" }
func (m *worldModule) Priority() int                         { return 10 }
func (m *worldModule) Init(c *engine.Ctx) error              { return m.w.init(c) }
func (m *worldModule) Update(c *engine.Ctx)                  { m.w.update(c) }
func (m *worldModule) Draw(c *engine.Ctx, dst *ebiten.Image) { m.w.draw(dst) }

type hudLayer struct{ w *World }

func (l *hudLayer) Name() string                          { return "splinter.hud" }
func (l *hudLayer) Priority() int                         { return 20 }
func (l *hudLayer) OnInterface() bool                     { return true }
func (l *hudLayer) Draw(c *engine.Ctx, dst *ebiten.Image) { l.w.drawHUD(dst) }
