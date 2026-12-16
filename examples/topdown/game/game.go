package game

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/yohamta/donburi"

	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/assets"
	"github.com/frank-515/fox-engine/pkg/attr"
	"github.com/frank-515/fox-engine/pkg/audio"
	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/debug"
	"github.com/frank-515/fox-engine/pkg/debugdraw"
	"github.com/frank-515/fox-engine/pkg/ecs"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/feedback"
	"github.com/frank-515/fox-engine/pkg/input"
	"github.com/frank-515/fox-engine/pkg/particles"
	"github.com/frank-515/fox-engine/pkg/physics"
	"github.com/frank-515/fox-engine/pkg/prefab"
	"github.com/frank-515/fox-engine/pkg/render"
)

const (
	// The level is a little larger than the 480x270 canvas, so the camera
	// scrolls and culling has something to do, while most of the 200 crates
	// still fit in one screen.
	worldW = 900.0
	worldH = 400.0

	foxSize   = 16.0
	foxSpeed  = 110.0 // world pixels per second
	crateSize = 12.0
	crates    = 200
	grid      = 32.0

	bulletSize  = 4.0
	bulletSpeed = 240.0
	bulletLife  = 1.6 // seconds before a stray shot is recycled

	// pollInterval is how often the hot reload checks mtimes. Four times a second
	// costs one stat per asset, which is invisible next to a frame, and it reacts
	// faster than a human can alt-tab back after saving a png.
	pollInterval = 0.25

	// Feel. These four numbers are the whole tuning surface of the impact: freeze
	// the world for a moment, flash the victim white, shake a little, and let the
	// sparks carry the direction. Short on purpose — a 50ms stop is felt, a 150ms
	// stop feels like a stutter.
	hitFlashSeconds   = 0.09
	hitFreezeSeconds  = 0.05
	killFreezeSeconds = 0.09
)

// Asset paths live in one place: they are the manifest's keys, and a typo here is
// the failure the loader reports by name.
const (
	assetFox   = "images/fox.png"
	assetSheet = "atlas/actors.png"
	assetAtlas = "atlas/actors.json"
	assetFont  = "fonts/fusion-pixel-12px-sc.ttf"
	assetScene = "level"

	assetShot    = "audio/shot.wav"
	assetHit     = "audio/hit.wav"
	assetBreak   = "audio/break.wav"
	assetBGM     = "audio/bgm.ogg"
	assetPrefabs = "prefabs.json"
)

// Clip names are the game's vocabulary; the paths above are the manifest's. The
// map matters because a hot reload reports a path and the mixer wants a name.
const (
	clipShot  = "shot"
	clipHit   = "hit"
	clipBreak = "break"
	clipBGM   = "bgm"
)

// prefabNames are the templates the spawn code asks for. The JSON override file
// may only touch numbers and tags these declare, so a typo fails at load.
const (
	pfCrate  = "crate"
	pfFox    = "fox"
	pfBullet = "bullet"
)

// Actions are names, not keys: the same gameplay code runs on a keyboard, a pad
// or anything else that feeds the input map.
const (
	actUp     input.Action = "move.up"
	actDown   input.Action = "move.down"
	actLeft   input.Action = "move.left"
	actRight  input.Action = "move.right"
	actFire   input.Action = "fire"
	actReload input.Action = "assets.reload"
	actMute   input.Action = "audio.mute"
	// actVoice is a stand-in for a character line: the demo has no recorded voice
	// track, so V plays the break clip on the voice bus. It exists because ducking
	// is otherwise unobservable — the music has to be seen to drop.
	actVoice input.Action = "audio.voice"
	// Pause is an action, not a hard-coded key: it shows up in the rebinding page
	// like every other control, and a headless harness can press it by name
	// (`press pause`) instead of synthesising an OS keystroke.
	actPause input.Action = "pause"
)

var (
	colGround = color.RGBA{R: 26, G: 24, B: 34, A: 255}
	colGrid   = color.RGBA{R: 36, G: 33, B: 46, A: 255}
	colWire   = color.RGBA{R: 80, G: 220, B: 160, A: 170}
	colShot   = color.RGBA{R: 120, G: 170, B: 255, A: 140}
)

// HitWall is published once per fixed step in which the fox is pushed against
// something solid. The camera shakes in response, which proves the event bus
// still delivers across modules now that physics is the one raising the alarm.
type HitWall struct{ Side string }

// HitCrate is published when a bullet destroys a crate, so the HUD and the scene
// dump can prove the contact loop actually ran.
type HitCrate struct{ Name string }

// Died is published when an attribute set reports hit points at or below zero.
// It carries the entry because the listener's job is to remove it, and looking
// the entity up again by name would be a second source of truth.
//
// The path matters: the attribute system does not know what death means, and the
// spawn code does not know how to remove anything. Each side does its one job.
type Died struct {
	Kind  string
	Entry *donburi.Entry
}

// damageColor is the floating number tint: hot, so it reads against the dark
// ground and the brown crates alike.
var colDamage = color.RGBA{R: 255, G: 236, B: 190, A: 255}

// Sprite is the demo's view of an image. The engine renderer knows nothing about
// it: components live in the game, which is what keeps the ECS generic.
type Sprite struct {
	Image  *ebiten.Image
	Src    image.Rectangle // frame inside the sheet; zero means the whole image
	Origin core.Vec2       // pivot inside the frame; zero means its top-left
	Layer  int             // -1 ground decals, 0 entities
	Feet   float64         // distance from the top edge to the depth-sorting line
}

// Collider links an entity to its physics body.
type Collider struct{ ID physics.BodyID }

// Prev keeps the fixed-step position from the previous tick so Draw can
// interpolate between two ticks instead of snapping to the newest one.
type Prev struct{ core.Vec2 }

// Player marks the fox; Bullet carries the remaining lifetime of a shot.
type Player struct{}
type Bullet struct{ Life float64 }

// Vitals is the entity's attribute set. A pointer, because attr.Set owns maps and
// a subscriber list: copying it into the ECS storage would silently give every
// copy its own subscribers.
type Vitals struct{ Set *attr.Set }

var (
	CTVitals = donburi.NewComponentType[Vitals]()
	CTFlash  = donburi.NewComponentType[feedback.Flash]()
	CTSprite = donburi.NewComponentType[Sprite]()
	CTBody   = donburi.NewComponentType[Collider]()
	CTPrev   = donburi.NewComponentType[Prev]()
	CTPlayer = donburi.NewComponentType[Player]()
	CTBullet = donburi.NewComponentType[Bullet]()
)

// game owns the world, the bodies and the art. It only talks to the engine
// through the module interfaces, and reaches the renderer, camera, wireframe
// drawer, input map and asset loader through fields the constructor received:
// explicit dependencies, no globals.
type game struct {
	cam *camera.Camera
	rd  *render.Renderer
	dd  *debugdraw.Drawer
	in  *input.Map
	as  *assets.Loader

	world *ecs.World
	space *physics.Space

	// dbg is the F1/F3 overlay, nil when the demo runs with Debug off. It is held
	// so the F3 sections can read the live game and so scene.json can carry what
	// the panel is showing.
	dbg *debug.Overlay
	// post is the offscreen chain the world goes through, nil when the demo runs
	// straight to the screen. The renderer's Target points at the same image.
	post *postModule

	player *donburi.Entry

	// Textures live as long as the game does. A hot reload writes new pixels into
	// the same *ebiten.Image, so these pointers stay valid across a reload and no
	// entity has to be rebuilt.
	foxImg *ebiten.Image
	sheet  *ebiten.Image

	// Frames inside the sheet, re-read when the atlas file changes.
	crateSrc, mossSrc, bulletSrc image.Rectangle

	// paused freezes the world while a menu is up. The engine keeps running its
	// three phases; only this game's simulation stops, which is what the UI has
	// to be able to ask for.
	// pause is the shared pause screen. The sim asks it instead of keeping a flag,
	// so "is a menu up" has one answer rather than two that can disagree.
	pause *demohost.Pause
	// eng is kept for the one thing a widget callback cannot do: ask the loop to
	// stop without skipping Close.
	eng *engine.Engine

	hotReload bool
	watch     *assets.Watcher // nil when watching is off or unavailable
	hotMode   string          // "watch" or "poll", for the HUD and the log
	pollAcc   float64
	lastPoll  string // last asset change, for the HUD

	// Phase 5: feel. The particle system and the floating numbers are plain
	// values; the hitstop is a timer that writes the clock's time scale.
	fx       *particles.System
	nums     *feedback.Numbers
	hitstop  feedback.Hitstop
	au       *audio.System
	prefabs  *prefab.Registry
	baseDefs []prefab.Def // code-built templates, before the JSON overrides

	// bus is the engine's event bus, kept so the attribute subscriber can publish
	// without threading a Ctx through a callback that is not part of the frame.
	bus *core.Bus

	// clipPaths maps an asset path to its clip name, so a hot reload that reports
	// "audio/hit.wav" knows which name the mixer should replace.
	clipPaths map[string]string
	audioWarn bool
	// voiceT is the seconds left before the held voice key may re-fire.
	voiceT float64

	// noAudio keeps a capture, a CI run or a headless host silent without
	// changing the code path: the mixer is built with a nil backend, so every
	// Play is exercised and reported instead of skipped.
	noAudio bool
	deaths  int

	// white is a 1x1 texture used for everything the game draws that is not art:
	// particle squares and the white flash over a hurt crate. One texture means
	// they all batch together with nothing else.
	white *ebiten.Image

	facing  core.Vec2 // last non-zero movement direction, for shooting
	alpha   float64   // render interpolation factor, set in Update
	lastHit string
	cratesN int // live crates, kept as a counter so the HUD needs no walk
	// What the Lua runtime is doing, mirrored here so the scene document can
	// include it without the dumper having to know about the script module.
	scriptModules int
	scriptCalls   int
	scriptEmits   int
	wallHits      int     // player-vs-wall contacts
	broken        int     // crates whose hp reached zero
	damageDealt   float64 // total damage dealt, so "hp 2 means two hits" is measurable
	bulletsN      int
	contacts      int // pairs reported by the last physics step
	seeded        bool

	// auto drives the fox without a hand on the keyboard when FOX_AUTO is set.
	// Headless captures need motion, and a scripted driver is one line of truth
	// instead of a fake input device pretending to be a player.
	auto       bool
	autoFire   bool
	ticks      int
	injectFire bool

	// bot drives the fox itself when FOX_PLAYTEST is set, and reports what
	// happened when it is done (see bot.go).
	bot *bot
}

func newGame(cam *camera.Camera, rd *render.Renderer, dd *debugdraw.Drawer, in *input.Map, as *assets.Loader) *game {
	// FOX_AUTO=run walks and shoots, FOX_AUTO=walk only walks. Two modes, because
	// a frame that proves "the wall stops the fox" cannot also be a frame where
	// bullets have already cleared the path.
	mode := os.Getenv("FOX_AUTO")
	return &game{
		cam: cam, rd: rd, dd: dd, in: in, as: as,
		auto: mode != "", autoFire: mode == "run",
		bot: newBot(),
	}
}

func (g *game) Name() string  { return "game.world" }
func (g *game) Priority() int { return 10 }

// Close releases what the game opened outside the module lifecycle: the hot
// reload watcher and the audio voices. It makes *game an engine.Closer, so a
// normal shutdown reaches it through Engine.Close.
func (g *game) Close() error {
	if g.watch != nil {
		if err := g.watch.Close(); err != nil {
			return err
		}
		g.watch = nil
		g.hotMode = "poll"
	}
	if g.au != nil {
		return g.au.Close()
	}
	return nil
}

func (g *game) Init(c *engine.Ctx) error {
	var err error
	g.bus = c.Events
	if g.foxImg, err = texture(g.as, assetFox); err != nil {
		return err
	}
	if g.sheet, err = texture(g.as, assetSheet); err != nil {
		return err
	}
	if err := g.refreshFrames(); err != nil {
		return err
	}

	g.world = ecs.New()
	g.space = physics.NewSpace()

	// A 1x1 white image: tinting it gives every solid colour the game needs.
	g.white = ebiten.NewImage(1, 1)
	g.white.Fill(color.White)

	g.fx = particles.New(11)
	g.fx.SetWorld(340, 1.2) // sparks fall and slow; tuned by eye at 480x270
	g.nums = feedback.NewNumbers()
	g.setupPrefabs()
	g.setupAudio()

	// A fixed seed keeps the demo reproducible: same 200 crates, same order.
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < crates; i++ {
		g.spawnCrate(core.V(
			math.Round(24+rng.Float64()*(worldW-48)),
			math.Round(24+rng.Float64()*(worldH-48)),
		))
	}
	for i := 0; i < 14; i++ {
		g.spawnMoss(core.V(
			math.Round(rng.Float64()*worldW),
			math.Round(rng.Float64()*worldH),
		))
	}

	// Two showcase crates: one just below the fox and one just above it. The
	// first must draw in front, the second behind, which is the depth sorting
	// rule made visible in a single screenshot. They sit one body-width to the
	// right of the spawn point, not on top of it: a crate inside the fox would
	// push it out on the first step and look like a physics bug.
	g.spawnCrate(core.V(worldW/2+24, worldH/2+8))
	g.spawnCrate(core.V(worldW/2+24, worldH/2-18))

	g.spawnPlayer(core.V(worldW/2, worldH/2))

	g.cam.Bounds = core.R(0, 0, worldW, worldH)
	g.cam.Zoom = 1
	g.cam.Follow = true
	g.cam.Snap(g.playerPos().Add(core.V(foxSize/2, foxSize/2)))

	core.Subscribe(c.Events, func(e HitWall) {
		g.wallHits++
		g.lastHit = e.Side
		// A hit is the textbook use for a shake: short, small, and decaying.
		g.cam.Shake(3.5, 0.16)
	})
	core.Subscribe(c.Events, func(e Died) {
		g.onDied(e)
	})
	core.Subscribe(c.Events, func(e HitCrate) {
		g.broken++
	})

	g.seeded = true
	return nil
}

// texture unwraps a loaded asset to the concrete Ebiten image the renderer takes.
func texture(as *assets.Loader, path string) (*ebiten.Image, error) {
	tex, err := as.Image(path)
	if err != nil {
		return nil, err
	}
	img, ok := tex.Native().(*ebiten.Image)
	if !ok {
		return nil, fmt.Errorf("asset %s is not an ebiten image", path)
	}
	return img, nil
}

// refreshFrames re-reads the atlas frame table. It runs at startup and again
// whenever the atlas file is reloaded, so an editor can re-pack frames without a
// restart.
func (g *game) refreshFrames() error {
	a, err := g.as.Atlas(assetAtlas)
	if err != nil {
		return err
	}
	get := func(name string) (image.Rectangle, error) {
		f, ok := a.Frame(name)
		if !ok {
			return image.Rectangle{}, fmt.Errorf("%s has no frame %q", assetAtlas, name)
		}
		return f.R(), nil
	}
	if g.crateSrc, err = get("crate"); err != nil {
		return err
	}
	if g.mossSrc, err = get("moss"); err != nil {
		return err
	}
	if g.bulletSrc, err = get("bullet"); err != nil {
		return err
	}
	return nil
}

// FixedUpdate owns gameplay: input, movement, shooting and the physics step, all
// on the fixed clock so behaviour does not change with the frame rate.
func (g *game) FixedUpdate(c *engine.Ctx, dt float64) {
	if !g.seeded || g.paused() {
		return
	}
	stepStart := time.Now()
	if g.in.JustPressed(actReload) {
		g.reloadAll()
	}
	donburi.Get[Prev](g.player, CTPrev).Vec2 = g.playerPos()

	// Input is already intent, not keys: Vector prefers the stick and falls back
	// to whatever keys are bound to the four action names.
	v := g.in.Vector(actUp, actDown, actLeft, actRight)
	if g.auto {
		// Walk right into the showcase crate first, so a capture at frame 70
		// shows the fox stopped against a wall, then a slow zig-zag.
		g.ticks++
		v = core.V(1, math.Sin(float64(g.ticks)/9)*0.35)
		if g.autoFire && g.ticks%12 == 0 {
			g.injectFire = true
		}
	}
	fire := false
	if g.bot != nil {
		var pull bool
		v, pull = g.bot.input(g.bot.frame)
		if pull {
			fire = true
		}
	}
	if v.X != 0 || v.Y != 0 {
		g.facing = v.Normalized()
	}

	// Move resolves the axis-separated slide against every solid neighbour and
	// writes the resolved position back into the body.
	id := g.bodyOf(g.player)
	g.space.Move(id, v.Mul(foxSpeed*dt))
	g.clampPlayer(c, g.space.Body(id))

	if g.in.JustPressed(actFire) || g.injectFire || fire {
		g.injectFire = false
		g.fire()
		if g.bot != nil {
			g.bot.shots++
		}
	}

	contacts := g.space.Step(dt)
	g.contacts = len(contacts)

	// Physics owns the truth after Step, so push it back into the ECS before
	// anything reads a position again.
	g.syncBodies()
	g.handleContacts(c, contacts)
	g.reapBullets(dt)

	// Deferred destruction: entities stay valid for the whole step and vanish at
	// the end of it, which keeps the loops above simple.
	g.world.Flush()

	if g.bot != nil {
		g.bot.after(g, time.Since(stepStart))
	}
}

// Update advances the camera and polls the asset files. Variable-rate work, as
// promised by the three-phase loop.
func (g *game) Update(c *engine.Ctx) {
	if !g.seeded || g.paused() {
		return
	}
	g.alpha = c.Clock.Alpha
	g.cam.Target = g.drawPos().Add(core.V(foxSize/2, foxSize/2))
	g.cam.Update(c.Clock.DeltaTime)
	g.updateFeel(c)

	if !g.hotReload {
		return
	}
	// Watching: the kernel already knows a file changed, so the batch arrives
	// the frame after the save instead of up to a poll interval later.
	if g.watch != nil {
		select {
		case changes := <-g.watch.Changes():
			for _, ch := range changes {
				g.applyChange(ch)
			}
		default:
		}
		return
	}

	// Polling: the fallback for platforms or sources where no watcher exists.
	g.pollAcc += c.Clock.DeltaTime
	if g.pollAcc < pollInterval {
		return
	}
	g.pollAcc = 0
	for _, ch := range g.as.Poll() {
		g.applyChange(ch)
	}
}

// startWatching turns on fsnotify, and says so. A packed build or FOX_HOT=poll
// falls back to the mtime loop; a watcher that fails to start does too, because
// "hot reload silently stopped working" is the worst possible outcome.
func (g *game) startWatching() {
	if !g.hotReload || g.hotMode == "poll" {
		g.hotMode = "poll"
		return
	}
	w, err := g.as.Watch()
	if err != nil {
		log.Printf("assets: watch unavailable (%v), polling every %.2fs", err, pollInterval)
		g.hotMode = "poll"
		return
	}
	g.watch = w
	g.hotMode = "watch"
	log.Printf("assets: watching %s with fsnotify", g.as.Root())
}

// reloadAll is the F5 path: re-read the manifest and every loaded asset, whether
// or not its mtime moved. After a git checkout mtimes can look unchanged, and a
// forced reload is the only thing a developer can trust.
func (g *game) reloadAll() {
	changes := g.as.ReloadAll()
	log.Printf("assets: forced reload, %d change(s)", len(changes))
	for _, ch := range changes {
		g.applyChange(ch)
	}
}

func (g *game) applyChange(ch assets.Change) {
	if ch.Err != nil {
		g.lastPoll = ch.String()
		log.Printf("assets: reload failed: %v", ch.Err)
		return
	}
	g.lastPoll = ch.String()
	log.Printf("assets: reloaded %s", ch.Path)
	switch {
	// A new frame table means the game's cached rects are stale. Textures need no
	// work at all: their pixels were replaced in place.
	case ch.Kind == assets.KindAtlas || ch.Path == assetAtlas:
		if err := g.refreshFrames(); err != nil {
			log.Printf("assets: %v", err)
		}
	// A wav cannot be re-decoded into a playing voice, so the mixer gets a new
	// clip under the same name; music already playing keeps its old buffer until
	// it is restarted.
	case ch.Kind == assets.KindAudio:
		g.reloadClip(ch.Path)
	// Game data is plain JSON, so a reload is a rebuild of the prefab registry.
	case ch.Path == assetPrefabs:
		g.rebuildPrefabs()
	}
}

// reloadClip re-decodes one wav into the mixer.
func (g *game) reloadClip(path string) {
	name, ok := g.clipPaths[path]
	if !ok {
		return
	}
	data, err := g.as.Audio(path)
	if err != nil {
		log.Printf("audio: %v", err)
		return
	}
	f, err := g.au.LoadClip(name, data)
	if err != nil {
		log.Printf("audio: %s: %v", path, err)
		return
	}
	log.Printf("audio: clip %q reloaded (%s, %d bytes)", name, f, len(data))
}

// Draw fills the queue: ground first (direct vector drawing), then decals on
// layer -1, then every entity on layer 0 sorted by their feet.
func (g *game) Draw(c *engine.Ctx, dst *ebiten.Image) {
	if dst == nil || !g.seeded {
		return
	}
	// With a post chain the world is drawn into its target and composited later;
	// without one this is the old direct-to-screen path, unchanged.
	out := dst
	if g.post != nil {
		if img := g.post.Image(); img != nil {
			out = img
		}
	}
	g.drawGround(out)

	// One walk over the ECS feeds the renderer. The fox is the only entity that
	// needs interpolation, because it is the only one moved by hand every step;
	// bullets use the same clock and are too small to shimmer.
	fp := g.drawPos()
	ecs.Each(g.world.World, func(e *donburi.Entry) {
		sp := donburi.Get[Sprite](e, CTSprite)
		p := ecs.Pos(e)
		if e == g.player {
			p = fp
		}
		g.rd.Push(render.Sprite{
			Name:   ecs.NameOf(e),
			Image:  sp.Image,
			Src:    sp.Src,
			Pos:    p,
			Origin: sp.Origin,
			Layer:  sp.Layer,
			// The feet, not the top edge: that is what makes a sprite lower on
			// screen draw in front of one higher up.
			SortY: p.Y + sp.Feet,
		})
	}, ecs.CTPosition, CTSprite)

	g.drawFlashes()
	g.drawParticles()
	g.drawWires(fp)
}

// drawParticles turns the particle pool into queued sprites. They go through the
// renderer instead of drawing directly for three reasons: they sort with
// everything else, they are culled like everything else, and they cost one
// texture (the 1x1 white) no matter how many of them there are.
func (g *game) drawParticles() {
	for _, p := range g.fx.Particles() {
		a := p.Alpha()
		if a <= 0 {
			continue
		}
		var cs ebiten.ColorScale
		// Ebiten's colour scale is float32; the alpha also carries the fade.
		cs.Scale(
			float32(p.Color.R)/255,
			float32(p.Color.G)/255,
			float32(p.Color.B)/255,
			float32(a*float64(p.Color.A)/255),
		)
		g.rd.Push(render.Sprite{
			Name:  "spark",
			Image: g.white,
			Pos:   p.Pos,
			Scale: core.V(p.Size, p.Size),
			Color: cs,
			Layer: 1, // above entities: a spark in front of a crate, never behind
			SortY: p.Pos.Y,
		})
	}
}

// drawFlashes paints a white quad over anything mid-flash. A tint would be
// cheaper, but "hit" reads as a brightness change, and Ebiten's colour scale can
// only darken what is already drawn.
func (g *game) drawFlashes() {
	ecs.Each(g.world.World, func(e *donburi.Entry) {
		amt := donburi.Get[feedback.Flash](e, CTFlash).Amount()
		if amt <= 0 {
			return
		}
		sp := donburi.Get[Sprite](e, CTSprite)
		w, h := crateSize, crateSize
		if !sp.Src.Empty() {
			w, h = float64(sp.Src.Dx()), float64(sp.Src.Dy())
		}
		var cs ebiten.ColorScale
		cs.Scale(1, 1, 1, float32(amt*0.75))
		g.rd.Push(render.Sprite{
			Name:  "flash",
			Image: g.white,
			Pos:   ecs.Pos(e),
			Scale: core.V(w, h),
			Color: cs,
			Layer: 1,
			SortY: ecs.Pos(e).Y + 1,
		})
	}, ecs.CTPosition, CTSprite, CTFlash)
}

// updateFeel advances everything that makes a hit readable. It runs on real
// time, not scaled time: a hitstop freezes the world, and the sparks freezing
// with it would hide the very thing the freeze is meant to emphasise.
func (g *game) updateFeel(c *engine.Ctx) {
	raw := c.Clock.RawDeltaTime
	g.fx.Update(raw)
	g.nums.Update(raw)
	g.au.Update(raw)

	ecs.Each(g.world.World, func(e *donburi.Entry) {
		donburi.Get[feedback.Flash](e, CTFlash).Update(raw)
	}, CTFlash)

	// The clock reads this before its next Tick, so the freeze starts on the next
	// frame — 16ms late, which nobody can see, and much simpler than reaching into
	// the clock mid-frame.
	c.Clock.TimeScale = g.hitstop.Update(raw)

	if g.in.JustPressed(actMute) {
		log.Printf("audio: muted %v", g.au.ToggleMute())
	}

	// A held key keeps the voice bus busy, which is what makes the music stay down:
	// one-shot lines would let it spring back before anyone could hear the dip.
	// Re-firing every 0.4s is the cheapest way to be "still talking" without a
	// ten-second clip the repo does not have.
	g.voiceT = max(0, g.voiceT-1.0/60)
	if g.in.Pressed(actVoice) && g.voiceT <= 0 {
		g.voiceT = 0.4
		g.au.PlayOnWith(audio.BusVoice, clipBreak, audio.PriorityVoice)
	}
}

// setupPrefabs builds the code templates once. The JSON file then overrides
// numbers on top; if it is missing or wrong the code values stand.
func (g *game) setupPrefabs() {
	g.baseDefs = []prefab.Def{
		prefab.New(pfCrate).Num("hp", 2).Tag("sprite", "crate").Build(),
		prefab.New(pfFox).Num("hp", 5).Num("speed", foxSpeed).Tag("sprite", "fox").Build(),
		prefab.New(pfBullet).
			Num("damage", 1).Num("speed", bulletSpeed).Num("life", bulletLife).
			Tag("sprite", "bullet").Build(),
	}
	g.rebuildPrefabs()
}

// rebuildPrefabs re-applies the JSON on top of a fresh copy of the code
// templates. Rebuilding instead of patching in place is what makes a hot reload
// idempotent: the second reload sees the same base as the first.
func (g *game) rebuildPrefabs() {
	r := prefab.NewRegistry()
	for _, d := range g.baseDefs {
		if err := r.Define(d); err != nil {
			log.Printf("prefab: %v", err)
		}
	}
	data, err := g.as.Data(assetPrefabs)
	switch {
	case err != nil:
		log.Printf("prefab: %v (using the code values)", err)
	case r.Override(data) != nil:
		log.Printf("prefab: %v (using the code values)", r.Override(data))
	default:
		log.Printf("prefab: %d templates from code + %s", r.Len(), assetPrefabs)
	}
	g.prefabs = r
}

// prefabNum reads a number with a fallback, so gameplay never divides by a
// missing template.
func (g *game) prefabNum(template, key string, def float64) float64 {
	if g.prefabs == nil {
		return def
	}
	d, ok := g.prefabs.Get(template)
	if !ok {
		return def
	}
	if v := d.Num(key); v != 0 {
		return v
	}
	return def
}

// setupAudio creates the mixer, loads the clips from the asset loader and starts
// the loop. FOX_NO_AUDIO keeps a capture or a CI run silent without changing the
// code path.
func (g *game) setupAudio() {
	var be audio.Backend
	if !g.noAudio {
		be = newEbitenAudio()
	}
	g.au = audio.New(be)
	g.clipPaths = map[string]string{
		clipShot:  assetShot,
		clipHit:   assetHit,
		clipBreak: assetBreak,
		clipBGM:   assetBGM,
	}
	for name, path := range g.clipPaths {
		data, err := g.as.Audio(path)
		if err != nil {
			log.Printf("audio: %v", err)
			continue
		}
		// LoadClip sniffs the container, so wav effects and an ogg track live in
		// the same folder with nothing to remember about extensions.
		f, err := g.au.LoadClip(name, data)
		if err != nil {
			log.Printf("audio: %s: %v", path, err)
			continue
		}
		log.Printf("audio: %s -> %s", path, f)
	}
	// Volumes come from the player's settings, not from a constant: the knob in
	// the settings screen has to be the knob that changes what you hear.
	demohost.BindAudio(g.au)
	demohost.ApplyAudio(demohost.Live())
	if err := g.au.PlayMusic(clipBGM, 2.5); err != nil {
		log.Printf("audio: music: %v", err)
	}
	st := g.au.Stats()
	log.Printf("audio: %d clips, music %q, backend %v", st.Clips, st.Music, !st.NoBackend)
}

// play fires a one-shot at effect priority: a hit, a break, a footstep.
func (g *game) play(name string) { g.playPri(name, audio.PriorityEffect) }

// playPri is play with a stated priority. A missing clip is logged once: a game
// that forgot a wav should not spam a log line 60 times a second.
func (g *game) playPri(name string, pri audio.Priority) {
	err := g.au.PlayWith(name, pri)
	if err == nil || errors.Is(err, audio.ErrNoBackend) {
		return
	}
	if !g.audioWarn {
		g.audioWarn = true
		log.Printf("audio: %v", err)
	}
}

// ---- spawning ---------------------------------------------------------

func (g *game) spawnCrate(p core.Vec2) *donburi.Entry {
	id := g.space.Add(physics.Body{
		Rect:  core.R(p.X, p.Y, crateSize, crateSize),
		Layer: physics.Solid,
		// Solid things care about the player and about bullets. The pair rule is
		// "either side's mask may match", so one direction is enough.
		Mask: physics.Bit(physics.Player) | physics.Bit(physics.Bullet),
	})
	e := g.world.Spawn(ecs.CTPosition, ecs.CTName, CTSprite, CTBody, CTVitals, CTFlash)
	ecs.SetPos(e, p)
	donburi.Get[ecs.Name](e, ecs.CTName).Value = "crate"
	donburi.Get[Collider](e, CTBody).ID = id
	sp := donburi.Get[Sprite](e, CTSprite)
	sp.Image = g.sheet
	sp.Src = g.crateSrc
	sp.Feet = crateSize

	// Hit points come from the prefab, which the JSON file may have changed. The
	// subscription is the whole point of attr: when hp reaches zero the entity
	// publishes Died and never checks again.
	hp := g.prefabNum(pfCrate, "hp", 1)
	set := attr.New(map[attr.Name]float64{"hp": hp})
	donburi.Get[Vitals](e, CTVitals).Set = set
	entry := e
	set.Subscribe(func(ch attr.Change) {
		if ch.Name == "hp" && ch.New <= 0 {
			core.Publish(g.bus, Died{Kind: pfCrate, Entry: entry})
		}
	})
	g.space.Body(id).Data = e
	g.cratesN++
	return e
}

func (g *game) spawnMoss(p core.Vec2) *donburi.Entry {
	// Ground decor has no body at all: not being in the physics world is the
	// cheapest way to say "this never collides".
	e := g.world.Spawn(ecs.CTPosition, ecs.CTName, CTSprite)
	ecs.SetPos(e, p)
	donburi.Get[ecs.Name](e, ecs.CTName).Value = "moss"
	sp := donburi.Get[Sprite](e, CTSprite)
	sp.Image = g.sheet
	sp.Src = g.mossSrc
	sp.Origin = core.V(8, 4) // the moss frame is drawn from its middle
	sp.Layer = -1
	return e
}

func (g *game) spawnPlayer(p core.Vec2) *donburi.Entry {
	id := g.space.Add(physics.Body{
		Rect:  core.R(p.X, p.Y, foxSize, foxSize),
		Layer: physics.Player,
		Mask:  physics.Bit(physics.Solid),
	})
	e := g.world.Spawn(ecs.CTPosition, ecs.CTName, CTSprite, CTBody, CTPrev, CTPlayer)
	ecs.SetPos(e, p)
	donburi.Get[ecs.Name](e, ecs.CTName).Value = "fox"
	donburi.Get[Collider](e, CTBody).ID = id
	sp := donburi.Get[Sprite](e, CTSprite)
	sp.Image = g.foxImg
	sp.Feet = foxSize
	donburi.Get[Prev](e, CTPrev).Vec2 = p
	g.space.Body(id).Data = e
	g.player = e
	return e
}

func (g *game) fire() {
	dir := g.facing
	if dir.X == 0 && dir.Y == 0 {
		dir = core.V(1, 0)
	}
	// Spawn from the middle of the fox, not its corner, or shots look like they
	// come out of one shoulder.
	p := g.playerPos().Add(core.V(foxSize/2-bulletSize/2, foxSize/2-bulletSize/2))

	id := g.space.Add(physics.Body{
		Rect:   core.R(p.X, p.Y, bulletSize, bulletSize),
		Vel:    dir.Mul(bulletSpeed),
		Layer:  physics.Bullet,
		Mask:   physics.Bit(physics.Solid) | physics.Bit(physics.Enemy),
		Sensor: true, // it reports the hit; it is not stopped by it
	})

	e := g.world.Spawn(ecs.CTPosition, ecs.CTName, CTSprite, CTBody, CTBullet)
	ecs.SetPos(e, p)
	donburi.Get[ecs.Name](e, ecs.CTName).Value = "bullet"
	donburi.Get[Collider](e, CTBody).ID = id
	sp := donburi.Get[Sprite](e, CTSprite)
	sp.Image = g.sheet
	sp.Src = g.bulletSrc
	sp.Feet = bulletSize
	donburi.Get[Bullet](e, CTBullet).Life = bulletLife
	g.space.Body(id).Data = e
	g.bulletsN++
	// The weapon outranks the impacts it causes: a burst of thirty bullets must
	// not bury the shot under its own hits (pkg/audio steals by priority).
	g.playPri(clipShot, audio.PriorityWeapon)
}

// ---- helpers ----------------------------------------------------------

func (g *game) bodyOf(e *donburi.Entry) physics.BodyID {
	return donburi.Get[Collider](e, CTBody).ID
}

func (g *game) playerPos() core.Vec2 { return ecs.Pos(g.player) }

// drawPos interpolates between the last two fixed steps using the engine's
// leftover-time alpha. On a 120Hz display this is what stops the picture from
// juddering, because renders outnumber steps.
func (g *game) drawPos() core.Vec2 {
	cur := g.playerPos()
	prev := donburi.Get[Prev](g.player, CTPrev).Vec2
	// Snap to whole pixels after interpolating, otherwise a pixel-art sprite
	// shimmers as it slides across texels.
	return core.V(
		math.Round(prev.X+(cur.X-prev.X)*g.alpha),
		math.Round(prev.Y+(cur.Y-prev.Y)*g.alpha),
	)
}

// clampPlayer keeps the fox inside the level. The border is not a body: a clamp
// plus an event is cheaper and reports the side that stopped it.
func (g *game) clampPlayer(c *engine.Ctx, b *physics.Body) {
	var side string
	if b.X < 0 {
		b.X, side = 0, "左"
	} else if b.X > worldW-foxSize {
		b.X, side = worldW-foxSize, "右"
	}
	if b.Y < 0 {
		b.Y, side = 0, "上"
	} else if b.Y > worldH-foxSize {
		b.Y, side = worldH-foxSize, "下"
	}
	if side != "" {
		ecs.SetPos(g.player, core.V(b.X, b.Y))
		core.Publish(c.Events, HitWall{Side: side})
	}
}

// syncBodies copies physics results back into the ECS.
func (g *game) syncBodies() {
	ecs.Each(g.world.World, func(e *donburi.Entry) {
		c := donburi.Get[Collider](e, CTBody)
		if b := g.space.Body(c.ID); b != nil {
			ecs.SetPos(e, core.V(b.X, b.Y))
		}
	}, ecs.CTPosition, CTBody)
}

// handleContacts turns raw pairs into gameplay: a wall hit shakes the camera, a
// bullet hitting a crate destroys both.
func (g *game) handleContacts(c *engine.Ctx, contacts []physics.Contact) {
	for _, ct := range contacts {
		if ct.Kind != physics.Enter {
			continue
		}
		ba, bb := g.space.Body(ct.A), g.space.Body(ct.B)
		if ba == nil || bb == nil {
			continue
		}
		switch {
		case isPlayer(ba) && bb.Layer == physics.Solid:
			core.Publish(c.Events, HitWall{Side: "墙"})
		case isPlayer(bb) && ba.Layer == physics.Solid:
			core.Publish(c.Events, HitWall{Side: "墙"})
		case ba.Layer == physics.Bullet && bb.Layer == physics.Solid:
			g.hit(ba, bb, c)
		case bb.Layer == physics.Bullet && ba.Layer == physics.Solid:
			g.hit(bb, ba, c)
		}
	}
}

// hit applies damage and always consumes the bullet. Destruction is not decided
// here: the crate's attribute set reports hp<=0, and the Died listener below does
// the removing. Splitting it that way is what makes "hp ran out" reusable for a
// door, a boss or a crate without touching this function.
func (g *game) hit(bullet, crate *physics.Body, _ *engine.Ctx) {
	be, _ := bullet.Data.(*donburi.Entry)
	ce, _ := crate.Data.(*donburi.Entry)
	if ce != nil {
		g.damage(ce, g.prefabNum(pfBullet, "damage", 1))
	}
	if be != nil {
		g.despawn(be)
	}
}

// damage subtracts hit points and fires the whole feedback kit at the victim.
func (g *game) damage(e *donburi.Entry, amount float64) {
	if amount <= 0 || !e.HasComponent(CTVitals) {
		return
	}
	v := donburi.Get[Vitals](e, CTVitals)
	v.Set.Add("hp", -amount) // subscribers (including death) run right here
	g.damageDealt += amount

	pos := g.spriteCentre(e)
	g.fx.Burst(particles.Emitter{
		Count:  7,
		Pos:    pos,
		Speed:  [2]float64{30, 95},
		Angle:  [2]float64{-math.Pi, math.Pi},
		Life:   [2]float64{0.12, 0.3},
		Size:   [2]float64{1, 2},
		Colors: []color.RGBA{{R: 255, G: 226, B: 150, A: 255}, {R: 255, G: 160, B: 90, A: 255}},
	})
	g.nums.Add(pos.Add(core.V(0, -7)), fmt.Sprintf("-%g", amount), colDamage)
	if e.HasComponent(CTFlash) {
		donburi.Get[feedback.Flash](e, CTFlash).Trigger(hitFlashSeconds)
	}
	g.hitstop.Trigger(hitFreezeSeconds)
	g.cam.Shake(2.0, 0.10)
	g.play(clipHit)
}

// onDied is the other half of the split: the attribute system said zero, this
// removes the thing and makes the removal feel like something.
func (g *game) onDied(e Died) {
	if e.Entry == nil || !e.Entry.Valid() {
		return
	}
	pos := g.spriteCentre(e.Entry)

	g.fx.Burst(particles.Emitter{
		Count:  22,
		Pos:    pos,
		Speed:  [2]float64{40, 170},
		Angle:  [2]float64{-math.Pi, math.Pi},
		Life:   [2]float64{0.2, 0.55},
		Size:   [2]float64{1, 3},
		Colors: []color.RGBA{{R: 255, G: 210, B: 130, A: 255}, {R: 226, G: 126, B: 58, A: 255}, {R: 150, G: 74, B: 30, A: 255}},
	})
	g.play(clipBreak)
	g.hitstop.Trigger(killFreezeSeconds)
	g.cam.Shake(4.0, 0.22)
	g.despawn(e.Entry)
	g.deaths++

	if e.Kind == pfCrate {
		if g.cratesN > 0 {
			g.cratesN--
		}
		core.Publish(g.bus, HitCrate{Name: ecs.NameOf(e.Entry)})
	}
}

// spriteCentre is the middle of the sprite's frame, which is where a burst and a
// damage number belong.
func (g *game) spriteCentre(e *donburi.Entry) core.Vec2 {
	p := ecs.Pos(e)
	w, h := crateSize, crateSize
	if sp := donburi.Get[Sprite](e, CTSprite); !sp.Src.Empty() {
		w, h = float64(sp.Src.Dx()), float64(sp.Src.Dy())
	}
	return p.Add(core.V(w/2, h/2))
}

// despawn removes an entity and its body. The entity removal is deferred by the
// world; the body removal is immediate, because a body that is gone must stop
// reporting contacts this very step.
func (g *game) despawn(e *donburi.Entry) {
	if e.HasComponent(CTBody) {
		c := donburi.Get[Collider](e, CTBody)
		if g.space.Body(c.ID) != nil {
			if e.HasComponent(CTBullet) && g.bulletsN > 0 {
				g.bulletsN--
			}
			g.space.Remove(c.ID)
		}
	}
	g.world.Destroy(e)
}

// reapBullets retires shots that lived too long or left the level.
func (g *game) reapBullets(dt float64) {
	ecs.Each(g.world.World, func(e *donburi.Entry) {
		b := donburi.Get[Bullet](e, CTBullet)
		b.Life -= dt
		p := ecs.Pos(e)
		out := p.X < -bulletSize || p.Y < -bulletSize || p.X > worldW || p.Y > worldH
		if b.Life <= 0 || out {
			g.despawn(e)
		}
	}, ecs.CTPosition, CTBullet)
}

func isPlayer(b *physics.Body) bool { return b.Layer == physics.Player }

// debugWorld is the F3 "world" section: what is alive right now, in the order a
// person debug an entity leak would ask for it.
func (g *game) debugWorld() []string {
	byName := make(map[string]int, 8)
	ecs.Each(g.world.World, func(e *donburi.Entry) {
		byName[ecs.NameOf(e)]++
	}, ecs.CTPosition, CTSprite)
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, fmt.Sprintf("%s %d", n, byName[n]))
	}
	return []string{
		fmt.Sprintf("entities %d, bodies %d, contacts %d", g.world.Len(), g.space.Len(), g.contacts),
		fmt.Sprintf("crates %d, bullets %d, hits %d, broken %d", g.cratesN, g.bulletsN, g.wallHits, g.broken),
		"types: " + strings.Join(parts, " "),
		fmt.Sprintf("particles %d, numbers %d, hitstop %.0fms", g.fx.Len(), g.nums.Len(), g.hitstop.Left()*1000),
	}
}

// drawWires queues the debug geometry: body boxes and the fox pivot cross.
func (g *game) drawWires(foxPos core.Vec2) {
	g.dd.Rect(core.R(foxPos.X, foxPos.Y, foxSize, foxSize), colWire)
	g.dd.Cross(core.V(foxPos.X+foxSize/2, foxPos.Y+foxSize), 3, colWire)

	view := g.cam.ViewRect()
	g.space.Each(func(_ physics.BodyID, b *physics.Body) {
		if !b.Rect.Intersects(view) {
			return
		}
		switch b.Layer {
		case physics.Solid:
			g.dd.Rect(b.Rect, colWire)
		case physics.Player:
			// drawn above with the interpolated position
		default:
			g.dd.Rect(b.Rect, colShot)
		}
	})
}

func (g *game) drawGround(dst *ebiten.Image) {
	dst.Fill(colGround)

	view := g.cam.ViewRect()
	_, sh := g.cam.ViewSize()

	// Vertical lines, projected through the camera so they shake with the world.
	z := g.cam.ZoomOrOne()
	x0 := math.Floor(view.X/grid) * grid
	for x := x0; x <= view.Right(); x += grid {
		p := g.cam.WorldToScreen(core.V(x, view.Y))
		vector.DrawFilledRect(dst, float32(math.Round(p.X)), float32(math.Round(p.Y)), float32(z), float32(sh*z), colGrid, false)
	}
	y0 := math.Floor(view.Y/grid) * grid
	for y := y0; y <= view.Bottom(); y += grid {
		p := g.cam.WorldToScreen(core.V(view.X, y))
		vector.DrawFilledRect(dst, float32(math.Round(p.X)), float32(math.Round(p.Y)), float32(g.cam.ViewW), float32(z), colGrid, false)
	}
}

// paused is one question asked from two places (the sim and the module gate):
// is a menu over the field.
func (g *game) paused() bool { return g.pause != nil && g.pause.Paused() }

// engine is the engine the pause screen quits through. It is nil only inside the
// constructors, before the world has one.
func (g *game) engine() *engine.Engine { return g.eng }

// applyBindings installs a rebind into the live map, with this game's own table as
// the base so keys the shared default does not know (fire, reload, mute) survive.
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
