package game

// Capture for the platformer: one finished frame as a PNG plus a small scene dump.
//
// The top-down demo's dump is the MCP contract and carries everything the shooter
// tracks. This one is deliberately shorter — it exists so visual regression has
// something to compare and so a tool can see where the fox is — but it keeps the
// same top-level field names for the parts both games share (frame, screen,
// camera, renderer, world), because "two demos, two dialects" is how a contract
// rots.

import (
	"encoding/json"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/render"
)

type capture struct {
	dir   string
	at    int
	frame int

	rd    *render.Renderer
	cam   *camera.Camera
	world *game
}

// settleSeconds keeps a capture from reporting nonsense: Ebiten's measured FPS is
// meaningless in the first few frames.
const settleSeconds = 0.6

func NewCapture(rd *render.Renderer, cam *camera.Camera, g *game, dir string, at int) *capture {
	rd.TrackLastFrame = true
	return &capture{dir: dir, at: at, rd: rd, cam: cam, world: g}
}

func (c *capture) Name() string  { return "dev.capture" }
func (c *capture) Priority() int { return prioCapture }

func (c *capture) Update(*engine.Ctx) { c.frame++ }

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

// platformScene is the machine-readable half. Field names shared with the top-down
// dump are the same on purpose.
type platformScene struct {
	Frame  int `json:"frame"`
	Screen struct {
		W, H, Scale int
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
		FPS     float64 `json:"fps"`
		FixedMS float64 `json:"fixedMs"`
	} `json:"stats"`
	World struct {
		Level     string     `json:"level"`
		Player    [2]float64 `json:"player"`
		Grounded  bool       `json:"grounded"`
		Ground    int        `json:"bodies"`
		Clears    int        `json:"clears"`
		SaveNote  string     `json:"save"`
		Anim      string     `json:"anim"`
		AnimFrame int        `json:"anim_frame"`
		Fade      float64    `json:"fade"`
	} `json:"world"`
}

func (c *capture) writeScene(ctx *engine.Ctx) error {
	d := platformSceneOf(c.frame, ctx, c.rd, c.cam, c.world)
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.dir, "scene.json"), append(data, '\n'), 0o644)
}

// platformSceneOf is the one place a platformer scene document is built. The
// capture module writes it to disk and the headless world returns it as the
// "state" of a step, so a screenshot and the numbers that describe it can never
// disagree about what frame they are from.
func platformSceneOf(frame int, ctx *engine.Ctx, rd *render.Renderer, cam *camera.Camera, g *game) platformScene {
	var d platformScene
	d.Frame = frame
	d.Screen.W, d.Screen.H = viewW, viewH
	d.Screen.Scale = ctx.Config.WindowScale
	d.Camera.Pos = [2]float64{cam.Pos.X, cam.Pos.Y}
	d.Camera.Zoom = cam.Zoom
	v := cam.ViewRect()
	d.Camera.View = [4]float64{v.X, v.Y, v.W, v.H}
	d.Renderer.Queued = rd.Queued
	d.Renderer.Drawn = rd.Drawn
	d.Renderer.Culled = rd.Culled
	d.Stats.FPS = ctx.Frame.FPS
	d.Stats.FixedMS = ctx.Frame.FixedMS

	if body := g.space.Body(g.player); body != nil {
		d.World.Player = [2]float64{body.X, body.Y}
	}
	d.World.Level = g.cur.name
	d.World.Grounded = g.ground
	d.World.Ground = g.space.Len()
	d.World.Clears = g.clears
	d.World.SaveNote = g.saveNote
	d.World.Anim = g.state.Clip()
	d.World.AnimFrame = g.state.Index()
	d.World.Fade = g.trans.Alpha()

	return d
}
