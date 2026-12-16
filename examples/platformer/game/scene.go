package game

// The scene document. It used to live in capture.go, next to the writer; the
// writer is shared now (internal/demohost), so the document stays where it is
// read: beside the world that fills it.
//
// Field names are part of the protocol (docs/HEADLESS.md): tools read them, so
// renaming one is a breaking change.

import (
	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/render"
)

// SnapshotKeys is the promise this document makes to tools, sorted, with nested
// objects flattened into dotted paths. schema_test.go compares it to the struct.
var SnapshotKeys = []string{
	"camera.pos", "camera.view", "camera.zoom", "frame", "renderer.culled",
	"renderer.drawn", "renderer.queued", "screen.h", "screen.scale", "screen.w",
	"stats.fixedMs", "stats.fps", "world.anim", "world.anim_frame",
	"world.bodies", "world.clears", "world.dust", "world.fade", "world.grounded", "world.level",
	"world.player", "world.save",
}

// platformScene is the machine-readable half. Field names shared with the top-down
// dump are the same on purpose.
type platformScene struct {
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
		Dust      int        `json:"dust"`
	} `json:"world"`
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
	d.World.Dust = len(g.dust)

	return d
}
