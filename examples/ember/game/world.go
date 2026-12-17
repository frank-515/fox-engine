package game

// Ember Ring: the world, the room, the camera and the frame.
//
// The picture is a 3D room drawn by pkg/gfx3d, composited through a 2D light map
// (pkg/light) and a bloom chain (pkg/render). Every actor is a billboard standing
// in that room, so the light map multiplies them exactly like the floor — which
// is the whole trick: darkness is not a filter over the game, it is the game.

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/gfx3d"
	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/i18n"
	"github.com/frank-515/fox-engine/pkg/input"
	"github.com/frank-515/fox-engine/pkg/light"
	"github.com/frank-515/fox-engine/pkg/render"
	"github.com/frank-515/fox-engine/pkg/replay"
)

const (
	viewW = 480
	viewH = 270

	camPitch = 0.92
	camLead  = 0.55 // the camera looks a little ahead of the fox
)

// Options is what a host may ask of the arena.
type Options struct {
	FontPath      string
	Deterministic bool
	Devices       bool
	Seed          uint64
	// Auto lets the demo play itself, for captures and soak runs.
	Auto bool
	// Bot plays the run with the rule-based player instead of the keyboard.
	Bot bool
	// Replay, when set, drives the run from a recorded input log instead of any
	// live input. It also dictates the seed and the modifiers.
	Replay *replay.Replay
	// Record writes this run to the replay directory when it ends.
	Record bool
	// Daily marks the run as today's seed, so the file says so.
	Daily string
	// Arena is which room to build: an index into maps.go. A replay overrides it
	// with the room it was recorded in, because a run is a room plus an input log.
	Arena int

	// Movie, when set, is a directory: the game cuts its own 30-second trailer
	// there, one raw RGBA frame per rendered frame. See movie.go.
	Movie string

	// Style is which look the frame is presented with. The zero value is the
	// pixel style Ember Ring was built in; StyleSmooth trades the hard pixel grid
	// for a fractional scale, linear sampling and a supersampled 3D layer. It is
	// wired from FOX_STYLE so the same binary can show both without a rebuild.
	Style engine.Style

	// Form is the fire shape the run starts in: 0 pool, 1 wall. It exists so a
	// capture or a trailer can photograph the other verb without a scripted
	// input file; the player swaps it live with the form key.
	Form int
}

// World is one running arena.
type World struct {
	opts Options
	eng  *engine.Engine
	face *textFont

	hall *gfx3d.World

	// def is the room this world is in. Everything that used to be a constant —
	// the extent, the braziers, the cast — is read from here.
	def      *arenaDef
	arenaIdx int

	texFloor, texStone, texEmber, texPool          *gfx3d.Texture
	texGrime, texEmblem                            *gfx3d.Texture
	texSlash, texRing, texScorch                   *gfx3d.Texture
	texFox, texBug, texHound, texGuard, texBossTex *gfx3d.Texture
	art                                            *pack
	slashImg                                       *ebiten.Image

	room *render.Target
	lit  *render.Target
	lmap *light.Map
	post *render.Chain

	// actor slots: billboards that exist for the life of the room and are moved
	// into place each frame. Rebuilding billboards every frame would allocate a
	// few hundred objects a second for no picture at all.
	slotFox    *gfx3d.Object
	slotMobs   []*gfx3d.Object
	slotFires  []*gfx3d.Object
	slotFlames []*gfx3d.Object // one heat-field billboard per brazier
	slotCoals  []*gfx3d.Object // the glowing bed inside each bowl
	slotPools  []*gfx3d.Object
	slotShots  []*gfx3d.Object
	slotRings  []*gfx3d.Object
	slotScorch []*gfx3d.Object // the burned floor under each live fire

	p        player
	lead     core.Vec2 // smoothed camera look-ahead, in world units
	fires    []fire
	flames   []*fireField // one heat field per brazier
	shots    []shot
	mobs     []*mob
	sparks   []spark
	rings    []ring
	braziers []brazier

	rng    *lcg
	clock  float64
	wave   int
	kills  int
	state  int
	stateT float64

	emberT float64

	book    Record // the local record book, loaded once at start
	newBest bool   // this run set a personal best; the screen says so
	noted   bool   // this run is already in the book

	movie *movie // trailer director, nil except in -movie mode

	perf      perf      // frame-time sampler, on when FOX_PERF=1
	perfStart time.Time // start of the frame being measured

	hitstop float64
	flash   float64
	shake   float64
	dark    bool
	banner  string
	bannerT float64

	in     *input.Map
	pause  *demohost.Pause
	titleT float64
	camYaw float64
	camPos core.Vec2
	// cam is this frame's camera, snapped to the canvas pixel grid; sub holds the
	// fraction and carries it, so camOffX/camOffY are what Present moves the
	// finished frame by. The camera is stepped once per update, not per query:
	// stepping is cumulative and asking twice in a frame would count the same
	// motion twice.
	cam     gfx3d.Camera
	camOffX float64
	camOffY float64
	sub     gfx3d.SubPixel
	stats   gfx3d.Stats
	frames  int
	lights  int
	blooms  int
	capture bool

	held    map[string]bool
	prev    map[string]bool
	pending map[string]bool

	actions []string

	// Who is playing this frame, and what comes out of it.
	drv        driver
	seed       uint64
	mods       []mod
	tu         tune
	frame      int // ticks simulated this run, the replay's clock
	rec        *replay.Recorder
	recSaved   bool
	lastReplay string
	rp         *replay.Player
	rpDone     bool
	rpSaid     bool
	desyncs    int
	lastDesync string
	skipLights bool // batch/duel: no light map, nothing is looking
	deaths     int  // how many times this run has died and retried
}

// NewWorld builds the arena and its engine.
func NewWorld(opts Options) (*World, error) {
	if opts.FontPath == "" {
		return nil, fmt.Errorf("ember: a font path is required")
	}
	font, err := loadFont(opts.FontPath)
	if err != nil {
		return nil, fmt.Errorf("ember: font: %w", err)
	}

	w := &World{
		opts:    opts,
		face:    font,
		camYaw:  0,
		in:      input.New(),
		held:    map[string]bool{},
		prev:    map[string]bool{},
		pending: map[string]bool{},
		actions: []string{
			"move.up", "move.down", "move.left", "move.right",
			"attack", "dash", "fire", "form",
		},
	}

	if opts.tracksRecords() {
		w.book = LoadRecord()
	}
	w.perf.on = perfOn()
	w.texFloor = floorTexture()
	w.texStone = stoneTexture()
	w.texEmber = emberTexture()
	w.texPool = poolTexture()
	w.texSlash = slashTexture()
	w.texRing = ringTexture()
	w.texScorch = scorchTexture()
	w.texGrime = grimeTexture()
	w.texEmblem = emblemTexture()

	// Actors: the CC0 tiles when they are on disk, the procedural painters
	// otherwise. Both paths produce the same five textures, so nothing
	// downstream — the slots, the snapshot, the captures — knows the difference.
	w.art = loadPack()
	w.texFox, w.texBug, w.texHound, w.texGuard, w.texBossTex =
		foxTexture(), bugTexture(), houndTexture(), guardTexture(), bossTexture()
	if w.art.dir != "" {
		w.texFox, w.texBug, w.texHound = w.art.fox, w.art.bug, w.art.hound
		w.texGuard, w.texBossTex = w.art.guard, w.art.boss
	}
	w.slashImg = ebiten.NewImageFromImage(imageOf(w.texSlash))

	w.seed = opts.Seed
	if w.seed == 0 {
		w.seed = 1
	}
	if opts.Replay != nil {
		// A replay brings its own world: the seed and the modifiers are part of
		// the file, not of the command line.
		w.seed = opts.Replay.Seed
		if ids, ok := opts.Replay.Meta["mods"]; ok {
			w.mods, _ = modsByID(ids)
		}
		w.rp = replay.NewPlayer(opts.Replay)
	} else {
		w.mods = pickMods(w.seed, 3)
	}
	switch {
	case w.rp != nil:
		w.drv = &replayDriver{p: w.rp}
	case opts.Bot:
		w.drv = &botDriver{}
	case opts.Movie != "":
		// The director presses the buttons itself; no driver and no keyboard.
		w.drv = nil
	case opts.Auto:
		w.drv = autoDriver{}
	default:
		w.drv = deviceDriver{}
	}

	w.bindInput()
	// Replays carry their room; a fresh run starts wherever the command line or the
	// title screen says.
	arena := opts.Arena
	if opts.Replay != nil {
		if v := opts.Replay.Meta["arena"]; v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				arena = n
			}
		}
	}
	w.setArena(arena)
	if opts.Movie != "" {
		w.movie = newMovie(opts.Movie)
	}

	w.lit = render.NewTarget(viewW, viewH)
	w.room = render.NewTarget(viewW, viewH)
	w.lmap = light.NewMap(viewW/2, viewH/2, viewW, viewH)
	// Bloom for the fires, then a vignette: the corners of a dark room should be
	// darker than its middle, and this one line buys most of the mood.
	w.post = render.Bloom(0.55, 3.0)
	w.post.Add(render.Full("vignette", map[string]any{"Strength": 0.78, "Radius": 0.52}))

	w.resetRun()

	// A recording and a playback both need a fixed step, or frame N is a
	// different amount of time on a 144 Hz monitor than in the file. Captures
	// asked for the same thing for the same reason.
	det := opts.Deterministic || opts.Record || opts.Replay != nil || opts.Movie != ""
	eng := engine.New(engine.Config{
		Title:         "Fox Engine - Ember Ring",
		Width:         viewW,
		Height:        viewH,
		Style:         opts.Style,
		Deterministic: det,
		NoQuitKey:     true,
	})
	eng.Add(&screenModule{w: w})
	if !opts.Deterministic && opts.Replay == nil && !opts.Bot && opts.Movie == "" {
		// The pause screen every demo shares: Escape, settings, controls, exit.
		// A capture run does not get one, because it must not read the keyboard.
		w.pause = demohost.NewPauseFor(eng, viewW, viewH, nil, nil, w.applyBindings)
		eng.Add(w.pause)
	}
	w.eng = eng
	return w, nil
}

// buildRoom places everything that never moves: the floor, the walls, the
// pillars and the four standing braziers.
// setArena swaps the room under the world. The title screen calls this when the
// player cycles rooms, so the room behind the menu is the room the run happens
// in: choosing a room you cannot see is a worse question than one you can.
//
// It rebuilds the scene graph, which is a handful of milliseconds and only ever
// happens on the title screen — never mid-fight, where a hitch would be felt as a
// dropped input.
func (w *World) setArena(i int) {
	n := len(arenas)
	w.arenaIdx = ((i % n) + n) % n
	w.def = arenaFor(w.arenaIdx)
	// A new room means a new camera; the pending sub-pixel offset was measured
	// against the old one.
	w.sub.Reset()

	// One heat field per brazier of *this* room: six in the Ring, eight in the
	// Hall, four in the Tomb. They must not animate in lockstep, so each gets its
	// own field rather than one shared texture painted at different offsets.
	w.flames = make([]*fireField, len(w.def.braziers))
	for k := range w.flames {
		w.flames[k] = newFireField()
	}

	// The slots belong to the old room. Clearing them before the rebuild is what
	// makes this reversible; without it the second room's fox is drawn by the
	// first room's billboard and the old walls stay in the scene graph forever.
	w.slotFox = nil
	w.slotMobs = nil
	w.slotFires = nil
	w.slotFlames = nil
	w.slotCoals = nil
	w.slotPools = nil
	w.slotShots = nil
	w.slotRings = nil
	w.slotScorch = nil
	w.buildRoom()
}

func (w *World) buildRoom() {
	hall := gfx3d.New()
	if w.opts.Style == engine.StyleSmooth {
		// Twice the samples, linear landing: the room stops being a grid of
		// hard pixels. Cost is four fills of the 3D rectangle, which is why the
		// pixel style does not pay it.
		hall.Sample = 2
		hall.Filter = ebiten.FilterLinear
	}
	w.hall = hall
	def := w.def
	// Low ambient: the room is dark on purpose. The lights below are the picture.
	hall.Ambient = def.ambient
	// Ambient that arrives from above: the floor collects all of it, the walls
	// half. Without this every surface in the room is the same flat value and the
	// room reads as a texture rather than a space.
	hall.Hemisphere = 0.45
	hall.Light = gfx3d.V3(-0.35, -0.9, -0.5).Normalize()

	hall.Add(&gfx3d.Object{
		Name: "floor",
		// Ten segments across nineteen units: the floor is where the mip LOD is
		// chosen, and a 3-unit triangle picks one mip over a huge area, which is
		// what made the far tiles crawl. Two triangles per stone is enough for the
		// LOD to track the perspective, and the texture repeats 4.75 times across
		// the room so a stone is about a metre — the fox is one and a half.
		Mesh: gfx3d.Plane(def.wallHalf*2, def.wallHalf*2, def.floorTiles, 10),
		Mat:  gfx3d.Material{Texture: w.texFloor, Color: def.floorTint},
	})

	// Walls: four slabs, high enough to catch a light and low enough to see over.
	// The stone texture is authored for a 3.6-world-unit tile (four 32px blocks a
	// side): a box face maps 0..1, so a 19-unit wall needs UVScale 5.3 across and
	// 1.5 up, or one block is smeared over four and a half metres of wall.
	wallMat := gfx3d.Material{Texture: w.texStone, Color: def.stoneTint, UVScale: def.wallUV}
	// A pillar is 1.1 wide and 3.2 tall, so it wants the same block size, not the
	// same repeat count.
	pillarMat := gfx3d.Material{Texture: w.texStone, Color: def.stoneTint, UVScale: def.pillarUV}
	half := def.wallHalf
	hall.Add(&gfx3d.Object{Name: "wall.n", Mesh: gfx3d.Box(half*2+1, 5.0, 0.6), Mat: wallMat, Pos: gfx3d.V3(0, -0.8, -half)})
	hall.Add(&gfx3d.Object{Name: "wall.s", Mesh: gfx3d.Box(half*2+1, 5.0, 0.6), Mat: wallMat, Pos: gfx3d.V3(0, -0.8, half)})
	hall.Add(&gfx3d.Object{Name: "wall.w", Mesh: gfx3d.Box(0.6, 5.0, half*2+1), Mat: wallMat, Pos: gfx3d.V3(-half, -0.8, 0)})
	hall.Add(&gfx3d.Object{Name: "wall.e", Mesh: gfx3d.Box(0.6, 5.0, half*2+1), Mat: wallMat, Pos: gfx3d.V3(half, -0.8, 0)})

	// The dirt on the floor and the ring cut into it. Both are alpha quads laid
	// flat, and both exist to break the one thing a big tiled plane always reads
	// as: wallpaper. The grime is at a completely different scale from the tiles
	// (one texture across the whole room), so the eye stops finding the grid.
	flat := func(name string, texture *gfx3d.Texture, size float64, y float64, c color.RGBA) {
		hall.Add(&gfx3d.Object{
			Name: name,
			Mesh: gfx3d.Quad(size, size),
			Mat: gfx3d.Material{Texture: texture, Color: c, Unlit: true, Blend: gfx3d.BlendAlpha,
				Smooth: true, DoubleSided: true},
			Pos:   gfx3d.V3(0, y, 0),
			Rot:   gfx3d.V3(math.Pi/2, 0, 0),
			Scale: gfx3d.V3(1, 1, 1),
		})
	}
	flat("floor.grime", w.texGrime, half*2+0.8, -0.020, color.RGBA{255, 255, 255, 255})
	// The ring is additive, not alpha: the light map multiplies the finished room,
	// so a decal that only repaints the floor goes black in the dark with it. Add
	// light to the scene *before* that multiply and the ring survives the dark
	// where it is near a fire, which is also the moment it should.
	hall.Add(&gfx3d.Object{
		Name: "floor.emblem",
		Mesh: gfx3d.Quad(6.6, 6.6),
		Mat: gfx3d.Material{Texture: w.texEmblem, Color: color.RGBA{148, 100, 74, 255},
			Unlit: true, Blend: gfx3d.BlendAdd, Smooth: true, DoubleSided: true},
		Pos:   gfx3d.V3(0, -0.038, 0),
		Rot:   gfx3d.V3(math.Pi/2, 0, 0),
		Scale: gfx3d.V3(1, 1, 1),
	})

	// Coping: the slab that caps each wall. Without it a wall is a flat rectangle
	// whose top edge is the top of the frame, and the room has no silhouette.
	copingMat := gfx3d.Material{Texture: w.texStone, Color: def.stoneTint, UVScale: gfx3d.V2(def.wallUV.X, 0.35)}
	for _, c := range []struct {
		name string
		box  *gfx3d.Mesh
		pos  gfx3d.Vec3
	}{
		{"coping.n", gfx3d.Box(half*2+1.6, 0.5, 1.0), gfx3d.V3(0, -3.55, -half)},
		{"coping.s", gfx3d.Box(half*2+1.6, 0.5, 1.0), gfx3d.V3(0, -3.55, half)},
		{"coping.w", gfx3d.Box(1.0, 0.5, half*2+1.6), gfx3d.V3(-half, -3.55, 0)},
		{"coping.e", gfx3d.Box(1.0, 0.5, half*2+1.6), gfx3d.V3(half, -3.55, 0)},
	} {
		hall.Add(&gfx3d.Object{Name: c.name, Mesh: c.box, Mat: copingMat, Pos: c.pos})
	}

	// Rubble: fallen stone, not collision, not gameplay. A room where the only
	// things with height are the braziers has nothing to parallax against, so the
	// camera moving looks like a picture sliding; sixteen low blocks that the
	// point lights pick up from different sides are enough to fix that, and they
	// are one draw each.
	//
	// Its own generator, seeded by the room: buildRoom must not touch w.rng, or
	// the same seed would produce a different fight because of the scenery.
	rr := newLCG(uint64(1700 + w.arenaIdx*37))
	stoneMat := gfx3d.Material{Texture: w.texStone, Color: def.stoneTint, UVScale: gfx3d.V2(0.5, 0.5),
		Unlit: true}
	for i := 0; i < 16; i++ {
		px := rr.rangeF(-half+0.9, half-0.9)
		pz := rr.rangeF(-half+0.9, half-0.9)
		bw := rr.rangeF(0.30, 0.72)
		bh := rr.rangeF(0.12, 0.30)
		bd := rr.rangeF(0.28, 0.66)
		yaw := rr.rangeF(0, math.Pi*2)
		tilt := rr.rangeF(-0.18, 0.18)
		k := rr.rangeF(0.62, 0.92)
		if math.Hypot(px, pz) < 2.2 {
			continue // the ring stays clear
		}
		mat := stoneMat
		mat.Color = color.RGBA{
			uint8(float64(def.stoneTint.R) * k),
			uint8(float64(def.stoneTint.G) * k),
			uint8(float64(def.stoneTint.B) * k), 255,
		}
		// A truncated pyramid, not a cube: a box on a floor is a box on a floor, and
		// four of them read as crates. The taper gives every stone a lit face and a
		// shadowed one, which is what makes the point lights do the work.
		hall.Add(&gfx3d.Object{
			Name: fmt.Sprintf("rubble.%d", i),
			Mesh: gfx3d.Taper(bw, bd, bw*0.62, bd*0.62, bh*2),
			Mat:  mat,
			Pos:  gfx3d.V3(px, 0.02-bh, pz),
			Rot:  gfx3d.V3(tilt, yaw, tilt*0.6),
		})
		// Its shadow, and the reason it sits on the floor instead of hovering over
		// it: the pipeline has no shadow pass, so a dark alpha quad is the shadow.
		hall.Add(&gfx3d.Object{
			Name: fmt.Sprintf("rubble.shadow.%d", i),
			Mesh: gfx3d.Quad(bw*1.5, bd*1.5),
			Mat: gfx3d.Material{Texture: w.texScorch, Color: color.RGBA{70, 64, 60, 255},
				Unlit: true, Blend: gfx3d.BlendAlpha, Smooth: true},
			Pos: gfx3d.V3(px, -0.008, pz),
			Rot: gfx3d.V3(math.Pi/2, 0, yaw),
		})
	}

	// Pillars, tapered so the silhouette is not a stack of identical boxes. The
	// Hall's are stumps (short and wide): a full column in a room that big would
	// fill the frame with stone.
	for i, p := range def.pillars {
		hall.Add(&gfx3d.Object{
			Name: fmt.Sprintf("pillar.%d", i),
			Mesh: gfx3d.Taper(def.pillarBase, def.pillarBase, def.pillarTop, def.pillarTop, def.pillarH),
			Mat:  pillarMat,
			Pos:  gfx3d.V3(p.X, -def.pillarH/2, p.Y),
		})
	}

	// Brazier stands: a squat box and a bowl, both stone. The flame is a billboard
	// slot, because a brazier can be put out.
	//
	// Both are unlit and tinted warm. Lit, they are only ever as bright as the
	// ambient term (the fire's own light lands above them), so they came out as
	// black slabs floating under a bright flame. An unlit warm tint is the honest
	// cheat: they are stone that has been sitting next to a fire all night.
	for i, p := range def.braziers {
		hall.Add(&gfx3d.Object{
			Name: fmt.Sprintf("brazier.%d", i),
			Mesh: gfx3d.Box(0.5, 0.6, 0.5),
			Mat: gfx3d.Material{Texture: w.texStone,
				Color: color.RGBA{180, 144, 118, 255}, UVScale: gfx3d.V2(1, 1)},
			Pos: gfx3d.V3(p.X, -0.30, p.Y),
		})
		hall.Add(&gfx3d.Object{
			Name: fmt.Sprintf("brazier.bowl.%d", i),
			Mesh: gfx3d.Taper(1.06, 1.06, 0.62, 0.62, 0.42),
			Mat:  gfx3d.Material{Texture: w.texStone, Color: color.RGBA{214, 176, 148, 255}, UVScale: gfx3d.V2(1, 1)},
			// A brazier bowl flares towards the floor. It used to get that shape
			// by being scaled -1 on Y, which mirrors the winding too: the bowl was
			// drawing its own inside faces. Same silhouette now, from a taper
			// that is wide at the bottom, centred like every other solid, at half
			// its height below the floor line.
			Pos: gfx3d.V3(p.X, -0.37, p.Y),
		})
	}

	// Actor slots. Hidden ones sit under the floor, out of the camera's way.
	hide := gfx3d.V3(0, -40, 0)
	w.slotFox = hall.AddBillboard("actor.fox", w.texFox, hide, gfx3d.V2(1.45, 1.45),
		gfx3d.Material{Unlit: true, Blend: gfx3d.BlendAlpha})
	for i := 0; i < 16; i++ {
		w.slotMobs = append(w.slotMobs, hall.AddBillboard(
			fmt.Sprintf("actor.mob.%d", i), w.texBug, hide, gfx3d.V2(1, 1),
			gfx3d.Material{Unlit: true, Blend: gfx3d.BlendAlpha}))
	}
	// Pools are indexed by fire first and brazier second, so there must be one per
	// thrown fire *and* one per brazier: with eight slots the last two braziers
	// lost their light pool the moment two fireballs were in the air.
	for i := 0; i < maxFires+len(def.braziers); i++ {
		if i < maxFires {
			w.slotFires = append(w.slotFires, hall.AddBillboard(
				fmt.Sprintf("fx.fire.%d", i), w.texEmber, hide, gfx3d.V2(1.6, 1.6),
				gfx3d.Material{Unlit: true, Blend: gfx3d.BlendAdd, Smooth: true}))
		}
		w.slotPools = append(w.slotPools, w.addPool(fmt.Sprintf("fx.pool.%d", i)))
	}
	// One burned patch per fire slot. It is an alpha-blended dark quad, which is
	// the only quad this pipeline can use to darken a floor: the pools next to it
	// add light, this takes it away.
	for i := 0; i < maxFires; i++ {
		w.slotScorch = append(w.slotScorch, w.addFloorQuad(
			fmt.Sprintf("fx.scorch.%d", i), w.texScorch, 1.0,
			gfx3d.Material{Unlit: true, Blend: gfx3d.BlendAlpha, DoubleSided: true, Smooth: true}))
	}

	// Sixteen, not eight: a phase-2 ash ring is twelve embers at once, and with
	// eight slots four of them would be invisible — the boss would look like it
	// whiffed while the player takes damage from nothing.
	for i := 0; i < 16; i++ {
		w.slotShots = append(w.slotShots, hall.AddBillboard(
			fmt.Sprintf("fx.shot.%d", i), w.texEmber, hide, gfx3d.V2(0.7, 0.7),
			gfx3d.Material{Unlit: true, Blend: gfx3d.BlendAdd}))
	}
	// One billboard per brazier, drawn from that brazier's live heat field. A
	// second, wider "body" layer was tried and cut: its bottom edge is a bright
	// horizontal line exactly as wide as the card, which reads as a glowing shelf
	// under the fire. The heat field already has a wedge for a silhouette.
	// Smooth is on so the 28x42 grid bilinears instead of showing its cells.
	for i := range def.braziers {
		w.slotFlames = append(w.slotFlames, hall.AddBillboard(
			fmt.Sprintf("fx.flame.%d", i), w.flames[i].tex, hide,
			gfx3d.V2(1.25, 1.70),
			gfx3d.Material{Unlit: true, Blend: gfx3d.BlendAdd, Smooth: true}))
	}
	// One coal bed per brazier, lying flat inside its bowl mouth.
	for i := range def.braziers {
		w.slotCoals = append(w.slotCoals, w.addFloorQuad(
			fmt.Sprintf("fx.coals.%d", i), w.texEmber, 1.0,
			gfx3d.Material{Unlit: true, Blend: gfx3d.BlendAdd, DoubleSided: true, Smooth: true}))
	}
	// Coal beds: an additive quad lying inside each bowl's mouth. This is what
	// sells "brazier" at this camera distance. Without it the bowl is a dark
	// stone silhouette and the flame appears to grow out of a crate; with it the
	// bowl has a lit interior and the flame has a source.
	for i := range w.braziers {
		b := w.braziers[i]
		if i >= len(w.slotCoals) {
			break
		}
		if b.lit {
			g := w.flames[i].glow
			k := 0.62 + 0.14*g
			w.slotCoals[i].Scale = gfx3d.V3(k, k, k)
			a := uint8(math.Round(96 + 70*g))
			w.slotCoals[i].Mat.Color = color.RGBA{255, 128, 40, a}
			place(w.slotCoals[i], b.pos, -1.015, true)
		} else {
			place(w.slotCoals[i], core.Vec2{}, 0, false)
		}
	}

	// Impact rings: flat on the floor, so they are quads and not billboards.
	for i := 0; i < 12; i++ {
		w.slotRings = append(w.slotRings, w.addFloorQuad(
			fmt.Sprintf("fx.ring.%d", i), w.texRing, 4.0,
			gfx3d.Material{Texture: w.texRing, Unlit: true, Blend: gfx3d.BlendAdd, DoubleSided: true, Smooth: true}))
	}

	// Every slot starts hidden. A fire has not been lit yet, a shot is not in the
	// air, and the room has no scorch: the only thing that used to say so was a
	// position forty units under the floor, which the renderer still walked and
	// which made "is this prop in the room?" unanswerable. place() clears the flag
	// the first time a slot is actually used, so nothing changes on screen.
	for _, o := range hall.Objects {
		if strings.HasPrefix(o.Name, "fx.") || strings.HasPrefix(o.Name, "actor.") {
			o.Hidden = true
		}
	}
}

// addPool puts a flat additive quad on the floor: the warm ellipse under a fire.
// It is the cheapest light in the game and most of the look.
func (w *World) addPool(name string) *gfx3d.Object {
	return w.addFloorQuad(name, w.texPool, 4.8,
		gfx3d.Material{Texture: w.texPool, Unlit: true, Blend: gfx3d.BlendAdd, DoubleSided: true, Smooth: true})
}

// addFloorQuad puts a unit-square quad flat on the floor: a light pool, a
// shock ring. Its scale is the quad's size in world units, so scaling it per
// frame is one assignment.
func (w *World) addFloorQuad(name string, texture *gfx3d.Texture, size float64, mat gfx3d.Material) *gfx3d.Object {
	mat.Texture = texture
	return w.hall.Add(&gfx3d.Object{
		Name:  name,
		Mesh:  gfx3d.Quad(size, size),
		Mat:   mat,
		Pos:   gfx3d.V3(0, -40, 0),
		Scale: gfx3d.V3(1, 1, 1),
		// A quad is built in the XY plane: rotate it down onto the floor.
		Rot: gfx3d.V3(math.Pi/2, 0, 0),
	})
}

// camera is derived every frame from the player and the shake, so a replay of the
// same frames has the same camera and the same picture.
//
// It is split in two because the picture is 480x270: stepCamera decides where the
// camera is and how much of a pixel it is between two canvas pixels, camera is
// the read-only view of that answer. The remainder goes to Present, which moves
// the finished frame by it — without that, walking at 1.4 pixels a frame makes
// the frame advance 1, 1, 2, 1, 2 and the room reads as a bitmap being dragged.
func (w *World) stepCamera() {
	target := core.Vec2{
		X: w.p.pos.X + w.lead.X, // look-ahead, lagged by stepLead
		Y: w.p.pos.Y + w.lead.Y,
	}
	// Shake is applied to the target, not the eye, so the parallax stays honest.
	sh := w.shake
	target.X += math.Sin(w.clock*61) * sh * 0.14
	target.Y += math.Cos(w.clock*47) * sh * 0.12
	cam := gfx3d.Orbit(gfx3d.V3(target.X, -0.2, target.Y), w.camYaw, camPitch, w.def.camDist)
	w.cam, w.camOffX, w.camOffY = w.sub.Step(cam, viewH)
}

// camera is this frame's camera: snapped to the pixel grid, with the fraction
// handed to Present.
func (w *World) camera() gfx3d.Camera { return w.cam }

// update runs one frame: input edges, then the simulation, then the lights.
func (w *World) update(dt float64) {
	if dt <= 0 {
		dt = 1.0 / 60.0
	}
	if w.pause != nil && w.pause.Paused() {
		return
	}
	if w.drv != nil {
		w.drv.Pump(w, dt)
	}
	if w.movie != nil {
		if w.movie.done {
			w.eng.Quit()
			return
		}
		w.direct()
		if w.state == statePlay {
			w.movieInput(dt)
		}
	}
	if w.rpDone {
		// The recording ended: hold the last frame instead of running on with no
		// input, which would look like the player gave up. If the checksums did not
		// all agree, say so once: a replay that diverged is a game that is not
		// deterministic, and the player should hear it from the screen, not the log.
		if !w.rpSaid {
			w.rpSaid = true
			if w.desyncs > 0 {
				w.say(i18n.T("ember.replay.bad"), 4)
			}
		}
		w.stepCamera()
		w.lightFrame()
		return
	}
	w.frame++
	// Fires advance on the frame counter, not on dt: a flame is decoration, and
	// decoration that reads the clock would drift between two runs of the same
	// seed. Six fields of 28x42 cells is six thousand subtractions a frame.
	for i := range w.flames {
		lit := i < len(w.braziers) && w.braziers[i].lit
		if lit {
			w.flames[i].step(int64(w.frame), 1)
		}
	}
	w.RecordTick(heldMask(w))
	if w.rp != nil {
		if err := w.rp.Verify(w.frame, w.Checksum()); err != nil {
			w.desyncs++
			if w.lastDesync == "" {
				w.lastDesync = err.Error()
				log.Printf("ember: %v", err)
			}
		}
	}

	// Hitstop: the simulation slows to a crawl for a few frames, the effects keep
	// running. This is the single cheapest thing that makes a hit feel like a hit.
	scale := 1.0
	if w.hitstop > 0 {
		w.hitstop -= dt
		scale = 0.12
	}
	if w.state == stateTitle {
		// The title is a gate, not a screen: the room is already built behind it,
		// so pressing start drops the player into the arena with no load.
		w.titleT += dt
		// Left/right picks the room. It is on the title only: mid-run the arena is
		// part of the run, and a run that can change its walls is not replayable.
		if w.pressed("move.left") {
			w.setArena(w.arenaIdx - 1)
			w.resetRun()
			return
		}
		if w.pressed("move.right") {
			w.setArena(w.arenaIdx + 1)
			w.resetRun()
			return
		}
		if w.pressed("start") || w.pressed("attack") || w.pressed("fire") {
			w.state = statePlay
			w.stateT = 0
			w.clock = 0
			w.say(i18n.T("ember.controls"), 4.0)
		}
	} else {
		w.stepSim(dt * scale)
	}

	// Edges are consumed by exactly one frame.
	for k := range w.pending {
		w.pending[k] = false
	}
	w.prev = make(map[string]bool, len(w.held))
	for k, v := range w.held {
		w.prev[k] = v
	}
	if w.wantsReplay() {
		w.playLast()
	}
	// One camera step per frame, before the light map that projects through it.
	w.stepCamera()
	if !w.skipLights {
		w.lightFrame()
	}
}

// emberTable is this game's bindings. It starts from the shared table so the
// movement rows are the same four actions every demo uses, then names the three
// keys the arena needs and the pad buttons that mirror them.
func emberTable() input.Table {
	t := input.DefaultTable()
	t.Keys["attack"] = []string{"J", "Z"}
	t.Keys["dash"] = []string{"K", "X"}
	t.Keys["fire"] = []string{"L", "Space"}
	t.Keys["form"] = []string{"R"}
	t.Buttons["attack"] = []string{"X"}
	t.Buttons["dash"] = []string{"B"}
	t.Buttons["fire"] = []string{"A"}
	t.Buttons["form"] = []string{"Y"}
	return t
}

// tracksRecords is true only for a human playing a fresh run. Captures, the
// bot, duels and replays all finish runs too, and none of them should write a
// high score into the book the player reads.
func (o Options) tracksRecords() bool {
	return o.Devices && !o.Auto && !o.Bot && o.Replay == nil
}

// bindInput installs the player's saved bindings over the defaults.
func (w *World) bindInput() { w.applyBindings(demohost.Live().Bindings) }

// applyBindings is what the controls page calls when a key changes.
func (w *World) applyBindings(m map[string][]string) { w.in.ApplyTable(emberTable().With(m)) }

// pressed reports a key that went down this frame; down reports a held key.
func (w *World) pressed(a string) bool { return w.held[a] && !w.prev[a] }
func (w *World) down(a string) bool    { return w.held[a] }

// wantsReplay is V on the death screen: watch the run that just ended. It reads
// the devices directly instead of going through the action table, because it
// must not be rebindable into a replay — a key that changes what the file means
// is not a key, it is a second save format.
//
// The pad's Y is the same request. On the death screen `form` has nothing left
// to switch, so the two can share a button without either losing a press.
func (w *World) wantsReplay() bool {
	if w.opts.Replay != nil || w.opts.Bot || !w.opts.Devices {
		return false
	}
	if w.state != stateDead && w.state != stateWon {
		return false
	}
	return w.lastReplay != "" &&
		(inpututil.IsKeyJustPressed(ebiten.KeyV) || padJustPressed(ebiten.StandardGamepadButtonRightTop))
}

// padJustPressed asks every connected pad whether one standard button went down
// this frame. Everything else in the repo binds the standard-layout buttons
// (pkg/ui/input.go), so a controller that reports the standard mapping needs no
// per-device table — and one that does not is not claimed to work.
func padJustPressed(b ebiten.StandardGamepadButton) bool {
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		if inpututil.IsStandardGamepadButtonJustPressed(id, b) {
			return true
		}
	}
	return false
}

// playLast swaps the live run for its own recording.
func (w *World) playLast() {
	r, _, err := LoadReplay(w.lastReplay)
	if err != nil {
		log.Printf("ember: replay %s: %v", w.lastReplay, err)
		return
	}
	w.opts.Record = false
	w.opts.Daily = ""
	w.StartPlayback(r)
	w.say(i18n.T("ember.replay.playing"), 3)
}

// autoPlay is the capture/soak driver: it walks to the nearest mob, throws fire
// when it is dark and swings when it is close. Not an AI worth shipping — just a
// player that never stops, so a 3000-frame soak is a real fight.
func (w *World) autoPlay(dt float64) {
	w.held["attack"] = false
	var target *mob
	best := 1e9
	for _, m := range w.mobs {
		if m.dead {
			continue
		}
		if d := dist(m.pos, w.p.pos); d < best {
			best, target = d, m
		}
	}
	dir := core.Vec2{X: 0, Y: 1}
	if target != nil {
		dir = norm(sub(target.pos, w.p.pos))
	}
	w.held["move.left"] = dir.X < -0.35
	w.held["move.right"] = dir.X > 0.35
	// Same convention as the keyboard: -Y is up the room.
	w.held["move.up"] = dir.Y < -0.35
	w.held["move.down"] = dir.Y > 0.35
	if target != nil && best > 2.2 && w.lightAt(w.p.pos) < 0.2 && w.clock > 0.4 {
		// Throw toward the target, not where we are facing, roughly every second.
		if math.Mod(w.clock, 1.0) < dt*1.2 {
			w.p.face = dir
			w.held["fire"] = true
		} else {
			w.held["fire"] = false
		}
	} else {
		w.held["fire"] = false
	}
	w.held["attack"] = target != nil && best < 1.9
	w.held["dash"] = false
}

// lightFrame rebuilds both light systems for this frame: the 3D point lights that
// the rasteriser shades with, and the 2D map that multiplies the finished frame.
func (w *World) lightFrame() {
	cam := w.camera()
	aspect := float64(viewW) / float64(viewH)
	vp := cam.ViewProj(aspect)
	toScreen := func(p core.Vec2) (float64, float64) {
		v := vp.MulPoint(gfx3d.V3(p.X, 0, p.Y))
		if v.W == 0 {
			return -1, -1
		}
		nx, ny := v.X/v.W, v.Y/v.W
		return (nx + 1) * 0.5 * viewW, (1 - ny) * 0.5 * viewH
	}

	w.lmap.Clear()

	// The player carries a small, cold light: enough to see your own feet, not
	// enough to fight by.
	sx, sy := toScreen(w.p.pos)
	w.lmap.Add(light.Light{
		Kind: light.Point, X: sx, Y: sy, Radius: 80, Intensity: 0.82,
		Color: [3]float32{0.80, 0.82, 0.96},
	})

	// 3D lights, rebuilt from scratch: a brazier that goes out takes its light
	// with it, and a fire in the air lights nothing until it lands.
	lights := make([]gfx3d.PointLight, 0, 8)
	for i, b := range w.braziers {
		if !b.lit {
			continue
		}
		// The fire's own brightness drives its light, so a flare in the flame is a
		// flare on the wall a frame later. Without this the flame animates and the
		// room does not, and the eye reads the fire as a decal.
		glow := 0.5
		if i < len(w.flames) {
			glow = 0.62 + 0.55*w.flames[i].glow
		}
		lights = append(lights, gfx3d.PointLight{
			Pos:    gfx3d.V3(b.pos.X, -1.1, b.pos.Y),
			Color:  color.RGBA{255, 168, 96, 255},
			Radius: 8.6, Intensity: 0.70 * glow * w.def.lightScale,
		})
		bx, by := toScreen(b.pos)
		w.lmap.Add(light.Light{
			Kind: light.Point, X: bx, Y: by, Radius: 150, Intensity: float32(0.46 * glow * w.def.lightScale),
			Color: [3]float32{1.0, 0.60, 0.30},
		})
	}
	for _, f := range w.fires {
		if f.life <= 0 {
			continue
		}
		// A fire flickers: the phase is a function of its age, so a replay agrees.
		flick := 1.0 + 0.10*math.Sin(f.age*17.0)
		lights = append(lights, gfx3d.PointLight{
			Pos:    gfx3d.V3(f.pos.X, -0.7, f.pos.Y),
			Color:  color.RGBA{255, 140, 60, 255},
			Radius: 7.4, Intensity: 1.05 * flick,
		})
		fx, fy := toScreen(f.pos)
		w.lmap.Add(light.Light{
			Kind: light.Point, X: fx, Y: fy, Radius: 148 * flick, Intensity: 0.86,
			Color: [3]float32{1.0, 0.56, 0.24},
		})
	}
	w.hall.Lights = lights
	w.lights = len(lights)

	if err := w.lmap.Draw(); err != nil {
		log.Printf("ember: light map: %v", err)
	}
}

// place moves a billboard into the world, or hides it under the floor.
func place(o *gfx3d.Object, p core.Vec2, y float64, visible bool) {
	if !visible {
		// Parked *and* marked hidden: the position alone used to be the only thing
		// keeping an unused slot out of the frame, which means the renderer still
		// walked sixteen quads every frame and any audit of the room saw actors
		// forty units under the floor.
		o.Pos = gfx3d.V3(0, -40, 0)
		o.Hidden = true
		return
	}
	o.Hidden = false
	o.Pos = gfx3d.V3(p.X, y, p.Y)
}

// syncActors pushes the simulation into the billboard slots.
func (w *World) syncActors() {
	// A cut-out is painted facing one way and the player walks both ways, so the
	// slot mirrors with the facing. The bob is a two-pixel lift while dashing:
	// on a 32px sprite that is enough to read as a lunge.
	bob := 0.0
	if w.p.dashT > 0 {
		bob = 0.10
	} else if w.p.atkT > 0 {
		bob = 0.04
	}
	place(w.slotFox, w.p.pos, -0.62+bob, true)
	w.slotFox.Mat.FlipX = w.p.face.X > 0.15

	for i, s := range w.slotMobs {
		if i < len(w.mobs) && w.mobs[i].dead && w.mobs[i].fade <= 0 {
			place(s, core.Vec2{}, 0, false)
			continue
		}
		if i < len(w.mobs) && w.mobs[i].dead {
			// The dissolve: the body swells a little, lifts off the floor and fades
			// out. It costs one quad that was already there. A mob that vanishes on
			// the frame its hp hits zero is the cheapest-looking thing a fight can
			// do — the player reads "did that die, or did it phase out?".
			m := w.mobs[i]
			k := m.fade / mobFade // 1 at the kill, 0 once gone
			grow := 1 + 0.45*(1-k)
			size := mobSize(m.kind) * grow
			s.Mat.Texture = w.mobTexture(m.kind)
			s.Mat.FlipX = w.p.pos.X > m.pos.X
			s.Scale = gfx3d.V3(size, size, 1)
			s.Mat.Color = color.RGBA{255, 226, 198, uint8(math.Round(255 * k * k))}
			place(s, m.pos, -0.55+0.5*(1-k), true)
		} else if i < len(w.mobs) {
			m := w.mobs[i]
			size := mobSize(m.kind)
			s.Mat.Texture = w.mobTexture(m.kind)
			// A hop is drawn up off the floor; a wind-up swells the shape. These
			// are the two tells the player has to read in the dark.
			y := -0.55
			if m.charge > 0 {
				y = -1.05
				size *= 1.1
			} else if m.tele > 0 {
				size *= 1.0 + 0.18*(1-m.tele/0.4)
			}
			s.Scale = gfx3d.V3(size, size, 1)
			// Face the fox: two of the five tiles are painted side-on.
			s.Mat.FlipX = w.p.pos.X > m.pos.X
			// A hit flashes the actor white for a few frames. The tint is the whole
			// damage feedback on the model side; the sparks are the other half.
			if m.flash > 0 || m.tele > 0 {
				s.Mat.Color = color.RGBA{255, 240, 220, 255}
			} else {
				s.Mat.Color = color.RGBA{255, 255, 255, 255}
			}
			place(s, m.pos, y, true)
		} else {
			place(s, core.Vec2{}, 0, false)
		}
	}

	for i, s := range w.slotFires {
		if i < len(w.fires) {
			f := w.fires[i]
			// The last second of a fire's life is it shrinking, not blinking.
			k := math.Min(1, f.life/1.0)
			size := (1.5 + 0.25*math.Sin(f.age*9)) * (0.55 + 0.45*k)
			// A wall patch is smaller than a pool; the flame card follows the radius
			// so the picture agrees with the damage cone.
			if f.r > 0 {
				size *= 0.55 + 0.45*(f.r/fireRadius)
			}
			s.Scale = gfx3d.V3(size, size, 1)
			place(s, f.pos, -0.62, true)
			// The floor it has burned: it darkens over the first second and lifts just
			// before the fire dies, so the last frame of a fire is not a clean flagstone
			// with a flame resting on it.
			if i < len(w.slotScorch) {
				d := f.r * 1.95
				sc := w.slotScorch[i]
				sc.Scale = gfx3d.V3(d, d, d)
				a := math.Min(1, f.age/1.1) * math.Min(1, f.life/1.4)
				sc.Mat.Color = color.RGBA{255, 255, 255, uint8(math.Round(210 * a))}
				place(sc, f.pos, -0.055, true)
			}
			place(w.slotPools[i], f.pos, -0.06, true)
		} else {
			place(s, core.Vec2{}, 0, false)
			place(w.slotPools[i], core.Vec2{}, 0, false)
			if i < len(w.slotScorch) {
				place(w.slotScorch[i], core.Vec2{}, 0, false)
			}
		}
	}
	// Braziers: one flame each, painted from its own heat field this frame. The
	// size still breathes on slow sines — the heat field gives internal detail,
	// not overall height — but the field is what makes the tongue wander.
	for i := range w.braziers {
		b := w.braziers[i]
		if i >= len(w.slotFlames) {
			break
		}
		flame := w.slotFlames[i]
		if b.lit {
			t := w.clock*7.3 + float64(i)*1.7
			breath := 1.0 + 0.05*math.Sin(t) + 0.03*math.Sin(t*2.3+1.1)
			// The card is anchored so its bottom edge lands just inside the bowl's
			// rim: the heat field's hottest row is the coal bed, and a bed floating
			// 20 cm above the floor paints a bright line across the flagstones.
			flame.Scale = gfx3d.V3(1.25*breath, 1.70*breath, 1)
			flame.Mat.Color = color.RGBA{255, 255, 255, 255}
			place(flame, b.pos, -1.66, true)
		} else {
			place(flame, core.Vec2{}, 0, false)
		}
	}

	// Light pools for braziers: sized to the fire and hidden when it is out.
	for i := range w.braziers {
		slot := len(w.fires) + i
		if slot >= len(w.slotPools) {
			break
		}
		b := w.braziers[i]
		if b.lit {
			// The pool is a 4.8-unit additive quad of warm light on the floor. In a
			// room with eight braziers, eight of them tile the whole floor in orange
			// and the room reads as overexposed. poolScale keeps the sum in check
			// without touching the flame's own brightness.
			k := w.def.poolScale
			if k <= 0 {
				k = 1
			}
			w.slotPools[slot].Scale = gfx3d.V3(k, k, k)
			place(w.slotPools[slot], b.pos, -0.06, true)
		} else {
			place(w.slotPools[slot], core.Vec2{}, 0, false)
		}
	}
	// Impact rings: flat on the floor, widening and fading.
	for i, o := range w.slotRings {
		if i < len(w.rings) {
			r := w.rings[i]
			k := 1 - r.life/r.max // 0 at birth, 1 at death
			size := r.size * (0.35 + 0.9*k)
			o.Scale = gfx3d.V3(size, size, size)
			a := uint8(math.Round(255 * math.Pow(1-k, 1.6)))
			o.Mat.Color = color.RGBA{r.col.R, r.col.G, r.col.B, a}
			place(o, r.pos, -0.05, true)
		} else {
			place(o, core.Vec2{}, 0, false)
		}
	}

	for i, s := range w.slotShots {
		if i < len(w.shots) {
			sh := w.shots[i]
			col := color.RGBA{255, 255, 255, 255}
			if sh.hostile {
				col = color.RGBA{170, 210, 255, 255}
			}
			s.Mat.Color = col
			place(s, sh.pos, -0.75, true)
		} else {
			place(s, core.Vec2{}, 0, false)
		}
	}
}

// mobSize is how tall each kind is drawn, in world units: the fox is 1.45, so a
// guard at 1.75 stands a head above it and the boss is not quite twice.
func mobSize(kind int) float64 {
	switch kind {
	case kindHound:
		return 1.55
	case kindGuard:
		return 1.75
	case kindBoss:
		return 2.7
	}
	return 1.15
}

func (w *World) mobTexture(kind int) *gfx3d.Texture {
	switch kind {
	case kindHound:
		return w.texHound
	case kindGuard:
		return w.texGuard
	case kindBoss:
		return w.texBossTex
	}
	return w.texBug
}

// Name identifies the demo in the protocol.
func (w *World) Name() string { return "ember" }

// Size is the logical canvas.
func (w *World) Size() (int, int) { return viewW, viewH }

// Advance steps the engine and draws one frame.
func (w *World) Advance(dt float64) (int, error) {
	steps, err := w.eng.Step(dt)
	if err != nil {
		return steps, err
	}
	if w.eng.Render() == nil {
		return steps, fmt.Errorf("ember: render failed: %w", w.eng.Err())
	}
	w.frames++
	return steps, nil
}

// Buffer is the canvas the last Advance drew into.
func (w *World) Buffer() *ebiten.Image { return w.eng.Buffer() }

// Close releases the engine.
func (w *World) Close() error {
	// The budget line goes to the terminal, not the log: it is read by whoever
	// took the measurement, and on a capture that is the only output there is.
	if line := w.perf.report(); line != "" {
		fmt.Println(line)
	}
	if w.movie != nil {
		if err := w.movie.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "ember: movie: %v\n", err)
		}
	}
	return w.eng.Close()
}

// Freeze stops the world for a capture.
func (w *World) Freeze() { w.eng.Freeze() }

// Mods is this run's modifiers, for a host that wants to print them.
func (w *World) Mods() []mod { return w.mods }

// LastReplay is the file this run wrote when it ended, or "".
func (w *World) LastReplay() string { return w.lastReplay }

// StartMatch begins a fresh run at a seed, with that seed's modifiers.
func (w *World) StartMatch(seed uint64) {
	w.seed = seed
	w.mods = pickMods(seed, 3)
	w.deaths = 0
	if d, ok := w.drv.(*botDriver); ok {
		// A fresh mind per match: the duel must not inherit a bad mood from the
		// run before it.
		d.b = botBrain{}
	}
	w.resetRun()
	w.frames = 0
}

// StartPlayback drives the world from a recording. The seed, the modifiers and
// the input all come from the file: a replay is not "my run", it is "the run".
func (w *World) StartPlayback(r *replay.Replay) {
	w.rec = nil // playback never records; a live recorder would append under the player
	w.recSaved = true
	w.rpSaid = false
	w.rp = replay.NewPlayer(r)
	w.drv = &replayDriver{p: w.rp}
	w.seed = r.Seed
	if ids, ok := r.Meta["mods"]; ok {
		w.mods, _ = modsByID(ids)
	} else {
		w.mods = nil
	}
	w.deaths = 0
	if v := r.Meta["arena"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n != w.arenaIdx {
			w.setArena(n)
		}
	}
	w.resetRun()
	w.frames = 0
}

// Reset puts the run back to the first frame.
func (w *World) Reset() error {
	w.resetRun()
	w.frames = 0
	return nil
}

// Run opens the window.
func (w *World) Run() error { return w.eng.Run() }

// Add registers extra modules (capture hooks, the keys page).
func (w *World) Add(modules ...engine.Module) { w.eng.Add(modules...) }

// SetAction presses or releases one action, for the headless protocol.
func (w *World) SetAction(name string, down bool) error {
	for _, a := range w.actions {
		if a == name {
			w.held[a] = down
			return nil
		}
	}
	return fmt.Errorf("ember: unknown action %q (have %v)", name, w.actions)
}

// Actions lists what SetAction accepts.
func (w *World) Actions() []string { return append([]string(nil), w.actions...) }

// Sprites is the actor list for tools: position on the floor, in world units.
func (w *World) Sprites() []headless.Sprite {
	out := make([]headless.Sprite, 0, len(w.mobs)+1)
	add := func(name string, p core.Vec2, layer int) {
		out = append(out, headless.Sprite{Name: name, Layer: layer, Pos: [2]float64{p.X, p.Y},
			Bounds: [4]float64{p.X - 0.5, p.Y - 0.5, p.X + 0.5, p.Y + 0.5}})
	}
	add("fox", w.p.pos, 1)
	for i, m := range w.mobs {
		if m.dead {
			continue
		}
		add(fmt.Sprintf("mob.%d", i), m.pos, 1)
	}
	return out
}

// SnapshotDoc is the scene document tools read. Field names are a promise; the
// schema test next to this file pins them.
type SnapshotDoc struct {
	State   string  `json:"state"`
	Wave    int     `json:"wave"`
	WaveAt  float64 `json:"waveAt"`
	HP      int     `json:"hp"`
	Charges int     `json:"charges"`
	Fires   int     `json:"fires"`
	Mobs    int     `json:"mobs"`
	Kills   int     `json:"kills"`
	Clock   float64 `json:"clock"`
	PlayerX float64 `json:"px"`
	PlayerZ float64 `json:"pz"`
	Objects int     `json:"objects"`
	Tris    int     `json:"tris"`
	Drawn   int     `json:"drawn"`
	Lights  int     `json:"lights"`
	Frame   int     `json:"frame"`
	Dark    bool    `json:"dark"`
	Banner  string  `json:"banner"`
}

// SnapshotKeys is the promise, sorted.
var SnapshotKeys = []string{
	"banner", "charges", "clock", "dark", "drawn", "fires", "frame", "hp",
	"kills", "lights", "mobs", "objects", "px", "pz", "state", "tris", "wave",
	"waveAt",
}

// Snapshot returns the frame's state.
func (w *World) Snapshot() (any, error) {
	state := "playing"
	switch w.state {
	case stateDead:
		state = "dead"
	case stateWon:
		state = "won"
	}
	waveAt := 0.0
	if w.wave >= 0 && w.wave < len(waves) {
		waveAt = waves[w.wave].at
	}
	live := 0
	for _, m := range w.mobs {
		if !m.dead {
			live++
		}
	}
	return SnapshotDoc{
		State: state, Wave: w.wave, WaveAt: round3(waveAt),
		HP: w.p.hp, Charges: w.p.charges, Fires: len(w.fires), Mobs: live,
		Kills: w.kills, Clock: round3(w.clock),
		PlayerX: round3(w.p.pos.X), PlayerZ: round3(w.p.pos.Y),
		Objects: w.hall.Count(), Tris: w.stats.Tris, Drawn: w.stats.Drawn,
		Lights: w.lights, Frame: w.frames, Dark: w.dark, Banner: w.banner,
	}, nil
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// ---------------------------------------------------------------------------
// engine module

type screenModule struct{ w *World }

func (m *screenModule) Name() string  { return "ember.screen" }
func (m *screenModule) Priority() int { return 0 }

func (m *screenModule) Init(*engine.Ctx) error { return nil }

func (m *screenModule) Update(c *engine.Ctx) {
	w := m.w
	// One timestamp per frame, closed at the end of Draw: the number this game is
	// accountable for is update + room + light + post + HUD, which is one frame of
	// its own work.
	if w.perf.on {
		w.perfStart = time.Now()
	}
	dt := c.Clock.DeltaTime
	if dt <= 0 {
		dt = c.Clock.FixedStep
	}
	w.update(dt)
}

// readDevices maps the real keyboard onto the action names once, so the window
// path and the headless path drive the same map.
func (w *World) readDevices() {
	// One map, not seven key checks: the pad, the dead zone and the player's
	// rebinding all live in pkg/input, and this game only reads actions.
	w.in.Update()
	for _, a := range []string{"move.up", "move.down", "move.left", "move.right", "attack", "dash", "fire", "form"} {
		w.held[a] = w.in.Pressed(input.Action(a))
	}
	// "Start" is not one of the table's actions: it belongs to the title, and a
	// rebindable row for it would show up in every other demo's controls page.
	w.held["start"] = inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
		inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) ||
		w.in.JustPressed("attack")
}

func (m *screenModule) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	w := m.w
	if w.perf.on && !w.perfStart.IsZero() {
		defer func() {
			w.perf.mark(time.Since(w.perfStart))
			w.perfStart = time.Time{}
			// A capture exits without unwinding to Close, so the budget has to be
			// printed while the frames are still happening: every ten seconds of
			// measured frames is a line, and the last one is the summary.
			if w.perf.frames%600 == 0 {
				fmt.Println(w.perf.report())
			}
		}()
	}
	// Two canvases, and which one a thing goes on is not a style choice:
	//
	//   world — the room, its lights, the sparks, the dagger's arc. It slides by
	//           a fraction of a pixel with the camera, because a picture that
	//           only moves in whole pixels steps.
	//   ui    — the HUD, the title, the hit flash. It must not slide: text that
	//           shifts by a device pixel every time the camera crosses a
	//           boundary reads as a shiver, and no amount of nicer glyphs fixes
	//           a letter that moved.
	//
	// The bloom pass sits between them for the same reason a vignette does: it
	// is a property of the picture, not of the numbers printed over it.
	world, ui := dst, w.interfaceLayer()
	if ui == nil {
		ui = world
	}

	world.Fill(color.RGBA{10, 9, 12, 255})

	w.syncActors()
	w.stats = w.hall.Draw(w.room.Image(), image.Rect(0, 0, viewW, viewH), w.camera())
	// The camera kept the whole pixels; the frame moves by the rest. This is the
	// one line that turns a 480x270 picture from stepping to gliding.
	if sc := w.eng.Screen(); sc != nil {
		sc.OffX, sc.OffY = w.camOffX, w.camOffY
	}

	// Composite: the room, multiplied by the light map, then the bloom pass. The
	// composite writes a second image because the shader reads the room (D-372).
	ambient := float32(0.38)
	if w.dark {
		ambient = 0.10
	}
	src := w.room.Image()
	if err := light.Composite(w.lit.Image(), src, w.lmap.Image(), ambient); err == nil {
		src = w.lit.Image()
	}
	world.DrawImage(src, nil)
	w.post.Apply(world, src, viewW, viewH)
	w.blooms++

	w.drawSparks(world)
	w.drawSlash(world)
	w.drawHUD(ui)
	if w.movie != nil {
		// A movie frame is the finished picture, so it is the two layers
		// flattened — the same image a capture writes and a player sees.
		w.movie.writeFrame(w.eng.Buffer())
	}
	if w.state == stateTitle {
		w.drawTitle(ui)
	}

	if w.flash > 0 {
		// vector, not Fill: Image.Fill ignores alpha and would replace the frame.
		//
		// The colour has to be premultiplied, which is Ebiten's convention for a
		// vertex colour: passing {200, 40, 30, 22} is read as "200 red at 22/255
		// coverage" and paints a *fully saturated* red — a hit used to turn the
		// whole screen pink. Multiply the channels by the alpha and it is a flash.
		a := math.Min(1, w.flash) * 0.20
		vector.DrawFilledRect(ui, 0, 0, viewW, viewH, color.RGBA{
			uint8(200 * a), uint8(40 * a), uint8(30 * a), uint8(255 * a),
		}, false)
	}
}

// interfaceLayer is the canvas the HUD belongs on. The engine owns it and clears
// it to transparent every frame; the fallback exists because a World built
// without an engine (a unit test poking at the HUD) should not panic, it should
// just draw onto the one canvas it has.
func (w *World) interfaceLayer() *ebiten.Image {
	if w.eng == nil {
		return nil
	}
	if sc := w.eng.Screen(); sc != nil {
		if img := sc.Interface(); img != nil {
			return img
		}
	}
	return w.eng.Buffer()
}

// drawSlash is the dagger's arc, drawn in screen space rather than in the room.
// A billboard cannot spin about the view axis, and an arc that does not line up
// with the swing reads as a smear somewhere near the player. Projecting the
// facing once and rotating the overlay is two lines and always correct.
func (w *World) drawSlash(dst *ebiten.Image) {
	if w.p.atkT <= 0 || w.p.atkT > atkActive || w.slashImg == nil {
		return
	}
	// 0 at the start of the active window, 1 at its end: the arc swells and goes.
	k := 1 - w.p.atkT/atkActive
	alpha := math.Sin(k * math.Pi)
	if alpha <= 0.01 {
		return
	}
	vp := w.camera().ViewProj(float64(viewW) / float64(viewH))
	project := func(p core.Vec2, y float64) (float64, float64) {
		v := vp.MulPoint(gfx3d.V3(p.X, y, p.Y))
		if v.W == 0 {
			return -1e9, -1e9
		}
		return (v.X/v.W + 1) * 0.5 * viewW, (1 - v.Y/v.W) * 0.5 * viewH
	}
	px, py := project(w.p.pos, -0.55)
	fx, fy := project(add(w.p.pos, mul(w.p.face, 0.8)), -0.55)
	// Screen y grows down, so the texture's up-facing arc needs +90°.
	ang := math.Atan2(fy-py, fx-px) + math.Pi/2
	const size = 1.12
	op := &ebiten.DrawImageOptions{Blend: ebiten.BlendLighter}
	op.GeoM.Translate(-64, -64)
	op.GeoM.Scale(size, size)
	op.GeoM.Rotate(ang)
	op.GeoM.Translate(px, py)
	op.ColorScale.ScaleAlpha(float32(alpha))
	dst.DrawImage(w.slashImg, op)
}

// drawSparks projects each spark and draws it as a dot. A spark is two pixels and
// half a frame of life; a sprite per spark would cost more than the whole room.
func (w *World) drawSparks(dst *ebiten.Image) {
	if len(w.sparks) == 0 {
		return
	}
	cam := w.camera()
	vp := cam.ViewProj(float64(viewW) / float64(viewH))
	for _, s := range w.sparks {
		y := -0.5
		if s.rise > 0 {
			gone := 1 - s.life/s.max
			y -= s.rise * gone * gone
		}
		v := vp.MulPoint(gfx3d.V3(s.pos.X, y, s.pos.Y))
		if v.W == 0 {
			continue
		}
		x := (v.X/v.W + 1) * 0.5 * viewW
		sy := (1 - v.Y/v.W) * 0.5 * viewH
		a := s.life / s.max
		c := s.col
		c.A = uint8(255 * math.Min(1, a))
		r := s.size * (0.6 + 0.8*a)
		drawDot(dst, x, sy, r, c)
	}
}
