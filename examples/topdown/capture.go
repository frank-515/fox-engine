package main

import (
	"encoding/json"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank515/fox-engine/pkg/camera"
	"github.com/frank515/fox-engine/pkg/engine"
	"github.com/frank515/fox-engine/pkg/render"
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
	frame int

	rd    *render.Renderer
	cam   *camera.Camera
	world *game
}

// newCapture returns nil when capturing is not requested.
func newCapture(rd *render.Renderer, cam *camera.Camera, g *game) *capture {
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
	return &capture{dir: dir, at: at, rd: rd, cam: cam, world: g}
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
	} `json:"world"`
	Sprites []render.SpriteInfo `json:"sprites"`
}

func (c *capture) writeScene(ctx *engine.Ctx) error {
	var d sceneDump
	d.Frame = c.frame
	d.Screen.W, d.Screen.H = ctx.Screen.W, ctx.Screen.H
	d.Screen.Scale = ctx.Screen.Scale

	d.Camera.Pos = [2]float64{c.cam.Pos.X, c.cam.Pos.Y}
	d.Camera.Zoom = c.cam.ZoomOrOne()
	v := c.cam.ViewRect()
	d.Camera.View = [4]float64{v.X, v.Y, v.W, v.H}

	d.Renderer.Queued, d.Renderer.Drawn, d.Renderer.Culled = c.rd.Queued, c.rd.Drawn, c.rd.Culled
	d.Stats.FPS = ctx.Frame.FPS
	d.Stats.FixedMS = ctx.Frame.FixedMS
	d.Stats.UpdateMS = ctx.Frame.UpdateMS
	d.Stats.DrawMS = ctx.Frame.DrawMS
	d.Stats.PresentMS = ctx.Frame.PresentMS
	d.Stats.Steps = ctx.Frame.Steps
	d.Clock.Alpha = ctx.Clock.Alpha
	d.Clock.Elapsed = ctx.Clock.Elapsed

	p := c.world.playerPos()
	d.World.Player = [2]float64{p.X, p.Y}
	d.World.Crates = c.world.cratesN
	d.World.Hits = c.world.hits
	d.World.Entities = c.world.world.Len()
	d.World.Bodies = c.world.space.Len()
	d.World.Bullets = c.world.bulletsN
	d.World.Contacts = c.world.contacts
	d.World.Destroyed = c.world.shots
	d.World.Assets = c.world.as.Count()
	d.World.Reloads = c.world.as.Reloads
	d.Sprites = c.rd.Snapshot()

	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.dir, "scene.json"), data, 0o644)
}
