package game

import (
	"encoding/json"
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/render"
)

// capture dumps one finished frame and then quits. It exists so a tool (or an
// AI agent) can see what the game actually looks like without a human watching
// a window:
//
//	FOX_CAPTURE=/tmp/frame FOX_CAPTURE_FRAME=45 go run ./examples/topdown
//
// writes /tmp/frame/frame.png and /tmp/frame/scene.json. Off unless
// FOX_CAPTURE is set, so a normal run pays nothing.
type capture struct {
	dir   string
	at    int
	on    string
	frame int

	// overdue stops the "wait for the right frame" loop from hanging forever.
	overdue bool

	rd    *render.Renderer
	cam   *camera.Camera
	world *game
	menu  *menuModule
}

// NewCapture returns nil when capturing is not requested.
func NewCapture(rd *render.Renderer, cam *camera.Camera, g *game, menu *menuModule) *capture {
	dir := os.Getenv("FOX_CAPTURE")
	if dir == "" {
		return nil
	}
	at, err := strconv.Atoi(os.Getenv("FOX_CAPTURE_FRAME"))
	if err != nil || at <= 0 {
		at = 45 // long enough for the camera to settle and glyphs to be cached
	}
	// The snapshot is what makes scene.json worth reading, and it costs one
	// allocation per frame, so it is enabled only here.
	rd.TrackLastFrame = true
	return &capture{
		dir:   dir,
		at:    at,
		on:    os.Getenv("FOX_CAPTURE_ON"),
		rd:    rd,
		cam:   cam,
		world: g,
		menu:  menu,
	}
}

func (c *capture) Name() string  { return "dev.capture" }
func (c *capture) Priority() int { return 1200 }

func (c *capture) Update(_ *engine.Ctx) { c.frame++ }

// settleSeconds keeps a capture from reporting nonsense: Ebiten's measured FPS
// is meaningless in the first few frames, so a capture waits both for the
// requested frame count and for one second of game clock.
const settleSeconds = 1.0

// Draw runs after every other module, so both artefacts describe a finished frame.
func (c *capture) Draw(ctx *engine.Ctx, dst *ebiten.Image) {
	if dst == nil || c.frame < c.at || ctx.Clock.Elapsed < settleSeconds {
		return
	}
	if !c.want() {
		return
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		log.Fatalf("capture: %v", err)
	}
	if err := c.writePNG(dst); err != nil {
		log.Fatalf("capture: png: %v", err)
	}
	if err := c.writeScene(ctx); err != nil {
		log.Fatalf("capture: scene: %v", err)
	}
	log.Printf("capture: wrote %s after %d frames (%.2fs)", c.dir, c.frame, ctx.Clock.Elapsed)
	os.Exit(0)
}

// want reports whether this is the frame to keep.
//
// FOX_CAPTURE_ON=impact holds the shutter until a frame with a live freeze, a
// spark and a floating number. Captures run against real time and a hitstop
// slows the world down, so "frame 118" is not the same moment on every machine;
// asking for the moment instead of the frame number is the only way to get a
// picture of an impact twice in a row.
func (c *capture) want() bool {
	if c.on != "impact" {
		return true
	}
	if c.world.hitstop.Active() && c.world.fx.Len() > 0 && c.world.nums.Len() > 0 {
		return true
	}
	if c.frame > c.at*4 {
		if !c.overdue {
			c.overdue = true
			log.Printf("capture: no impact by frame %d, dumping anyway", c.frame)
		}
		return true
	}
	return false
}

// audioLine summarises the mixer in one field: a scene dump is read by a tool, so
// it gets a string it can print, not a nested object it has to walk.
func audioLine(g *game) string {
	st := g.au.Stats()
	if st.NoBackend {
		return "silent"
	}
	if st.Muted {
		return "muted"
	}
	if st.Music == "" {
		return fmt.Sprintf("master %d%% sfx %d live", int(st.Master*100), st.SfxLive)
	}
	return fmt.Sprintf("music %s %d%% sfx %d live", st.Music, int(st.MusicVol*100), st.SfxLive)
}

func (c *capture) writePNG(dst *ebiten.Image) error {
	f, err := os.Create(filepath.Join(c.dir, "frame.png"))
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, dst)
}

// sceneDump is the machine-readable half of a capture. Field names are part of
// the MCP contract (see docs/MCP.md): tools parse them, so renaming one is a
// breaking change.
type sceneDump struct {
	Frame  int `json:"frame"`
	Screen struct {
		W     int `json:"w"`
		H     int `json:"h"`
		Scale int `json:"scale"`
	} `json:"screen"`
	Camera struct {
		Pos  [2]float64 `json:"pos"`
		Zoom float64    `json:"zoom"`
		View [4]float64 `json:"view"`
	} `json:"camera"`
	Renderer struct {
		Queued int `json:"queued"`
		Drawn  int `json:"drawn"`
		Culled int `json:"culled"`
	} `json:"renderer"`
	Stats struct {
		FPS       float64 `json:"fps"`
		FixedMS   float64 `json:"fixedMs"`
		UpdateMS  float64 `json:"updateMs"`
		DrawMS    float64 `json:"drawMs"`
		PresentMS float64 `json:"presentMs"`
		Steps     int     `json:"steps"`
	} `json:"stats"`
	Clock struct {
		Alpha   float64 `json:"alpha"`
		Elapsed float64 `json:"elapsed"`
	} `json:"clock"`
	World struct {
		Player [2]float64 `json:"player"`
		Crates int        `json:"crates"`
		Hits   int        `json:"hits"`
		// Added in phase 3. Extra fields are additive on purpose: the MCP
		// server decodes a subset and must keep working across engine phases.
		Entities  int `json:"entities"`
		Bodies    int `json:"bodies"`
		Bullets   int `json:"bullets"`
		Contacts  int `json:"contacts"`
		Destroyed int `json:"destroyed"`
		// Phase 4: what the asset pipeline is holding, and how many hot reloads
		// it has performed. Both are 0 when the demo runs from a pak.
		Assets  int `json:"assets"`
		Reloads int `json:"reloads"`
		// Phase 5: what the feedback layer is doing right now.
		Particles int     `json:"particles"`
		Damage    float64 `json:"damage"`
		Numbers   int     `json:"numbers"`
		HitstopMs float64 `json:"hitstopMs"`
		Deaths    int     `json:"deaths"`
		Audio     string  `json:"audio"`
		UI        string  `json:"ui"`
	} `json:"world"`
	Sprites []render.SpriteInfo `json:"sprites"`
}

func (c *capture) writeScene(ctx *engine.Ctx) error {
	d := sceneDumpOf(c.frame, ctx, c.rd, c.cam, c.world, c.menu)
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.dir, "scene.json"), data, 0o644)
}

// sceneDumpOf is the one place a shooter scene document is built. The capture
// hook writes it to disk and the headless world returns it as the state of a
// step, so the picture and the numbers describing it always come from the same
// frame.
func sceneDumpOf(frame int, ctx *engine.Ctx, rd *render.Renderer, cam *camera.Camera, world *game, menu *menuModule) sceneDump {
	var d sceneDump
	d.Frame = frame
	d.Screen.W, d.Screen.H = ctx.Screen.W, ctx.Screen.H
	d.Screen.Scale = ctx.Screen.Scale

	d.Camera.Pos = [2]float64{cam.Pos.X, cam.Pos.Y}
	d.Camera.Zoom = cam.ZoomOrOne()
	v := cam.ViewRect()
	d.Camera.View = [4]float64{v.X, v.Y, v.W, v.H}

	d.Renderer.Queued, d.Renderer.Drawn, d.Renderer.Culled = rd.Queued, rd.Drawn, rd.Culled
	d.Stats.FPS = ctx.Frame.FPS
	d.Stats.FixedMS = ctx.Frame.FixedMS
	d.Stats.UpdateMS = ctx.Frame.UpdateMS
	d.Stats.DrawMS = ctx.Frame.DrawMS
	d.Stats.PresentMS = ctx.Frame.PresentMS
	d.Stats.Steps = int(ctx.Frame.Steps)
	d.Clock.Alpha = ctx.Clock.Alpha
	d.Clock.Elapsed = ctx.Clock.Elapsed

	p := world.playerPos()
	d.World.Player = [2]float64{p.X, p.Y}
	d.World.Crates = world.cratesN
	d.World.Hits = world.wallHits
	d.World.Entities = world.world.Len()
	d.World.Bodies = world.space.Len()
	d.World.Bullets = world.bulletsN
	d.World.Contacts = world.contacts
	d.World.Destroyed = world.broken
	d.World.Assets = world.as.Count()
	d.World.Reloads = world.as.Reloads
	d.World.Damage = world.damageDealt
	d.World.Particles = world.fx.Len()
	d.World.Numbers = world.nums.Len()
	d.World.HitstopMs = world.hitstop.Left() * 1000
	d.World.Deaths = world.deaths
	d.World.Audio = audioLine(world)
	if menu != nil {
		d.World.UI = menu.menuLine()
	} else {
		d.World.UI = "none"
	}
	d.Sprites = rd.Snapshot()
	return d
}
