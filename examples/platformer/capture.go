package main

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

	"github.com/frank515/fox-engine/pkg/camera"
	"github.com/frank515/fox-engine/pkg/engine"
	"github.com/frank515/fox-engine/pkg/render"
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

func newCapture(rd *render.Renderer, cam *camera.Camera, g *game, dir string, at int) *capture {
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
	var d platformScene
	d.Frame = c.frame
	d.Screen.W, d.Screen.H = viewW, viewH
	d.Screen.Scale = ctx.Config.WindowScale
	d.Camera.Pos = [2]float64{c.cam.Pos.X, c.cam.Pos.Y}
	d.Camera.Zoom = c.cam.Zoom
	v := c.cam.ViewRect()
	d.Camera.View = [4]float64{v.X, v.Y, v.W, v.H}
	d.Renderer.Queued = c.rd.Queued
	d.Renderer.Drawn = c.rd.Drawn
	d.Renderer.Culled = c.rd.Culled
	d.Stats.FPS = ctx.Frame.FPS
	d.Stats.FixedMS = ctx.Frame.FixedMS

	body := c.world.space.Body(c.world.player)
	if body != nil {
		d.World.Player = [2]float64{body.X, body.Y}
	}
	d.World.Level = c.world.cur.name
	d.World.Grounded = c.world.ground
	d.World.Ground = c.world.space.Len()
	d.World.Clears = c.world.clears
	d.World.SaveNote = c.world.saveNote
	d.World.Anim = c.world.state.Clip()
	d.World.AnimFrame = c.world.state.Index()
	d.World.Fade = c.world.trans.Alpha()

	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.dir, "scene.json"), append(data, '\n'), 0o644)
}
