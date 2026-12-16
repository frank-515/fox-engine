package game

// The scene document. It used to live in capture.go, next to the writer; the
// writer is shared now (internal/demohost), so the document stays where it is
// read: beside the world that fills it.
//
// Field names are part of the protocol (docs/HEADLESS.md): tools read them, so
// renaming one is a breaking change.

import (
	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/render"
)

// SnapshotKeys is the promise this document makes to tools, sorted, with nested
// objects flattened into dotted paths. schema_test.go compares it to the struct.
var SnapshotKeys = []string{
	"camera.pos", "camera.view", "camera.zoom", "frame", "renderer.culled",
	"renderer.drawn", "renderer.queued", "screen.h", "screen.scale", "screen.w",
	"stats.fixedMs", "stats.fps", "world.anim", "world.anim_events",
	"world.anim_frame", "world.anim_state", "world.bodies", "world.clears", "world.dlg.choices",
	"world.dlg.node", "world.dlg.open", "world.dlg.script", "world.dlg.speaker",
	"world.dlg.text", "world.dlg.typing", "world.dust", "world.fade",
	"world.grounded", "world.level", "world.player", "world.save",
	"world.ui", "world.uiNodes", "world.zones.fired", "world.zones.near",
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
		AnimState string     `json:"anim_state"`
		Fade      float64    `json:"fade"`
		Dust      int        `json:"dust"`
		// AnimEvents is what the animation fired this frame: "step", or "step@left"
		// when the event carried an argument. A tool that wants to know whether the
		// footstep sound played has to be able to see it, and a screenshot cannot
		// show a sound.
		AnimEvents []string `json:"anim_events"`
		Zones      struct {
			Near  []string `json:"near"`
			Fired []string `json:"fired"`
		} `json:"zones"`
		Dlg struct {
			Open    bool     `json:"open"`
			Script  string   `json:"script"`
			Node    string   `json:"node"`
			Speaker string   `json:"speaker"`
			Text    string   `json:"text"`
			Typing  bool     `json:"typing"`
			Choices []string `json:"choices"`
		} `json:"dlg"`
		// UI is "open"/"closed"/"none" for the pause screen, and UINodes is that
		// screen as widgets with absolute rects — the same document the top-down
		// demo publishes, so one tool reads both.
		UI      string            `json:"ui"`
		UINodes []demohost.UINode `json:"uiNodes"`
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
	d.World.Anim = g.machine.Clip()
	d.World.AnimFrame = g.machine.Index()
	d.World.AnimState = g.machine.State()
	d.World.Fade = g.trans.Alpha()
	d.World.Dust = len(g.dust)
	d.World.AnimEvents = g.animEvents
	if g.zones != nil {
		d.World.Zones.Near = g.zones.Inside()
		d.World.Zones.Fired = g.zones.FiredZone()
	}
	if g.dlg != nil && g.dlg.Open() {
		d.World.Dlg.Open = true
		d.World.Dlg.Script = g.dlg.Script()
		d.World.Dlg.Node = g.dlg.NodeID()
		d.World.Dlg.Speaker = g.dlg.Speaker()
		d.World.Dlg.Text = g.dlg.Text()
		d.World.Dlg.Typing = g.dlg.Typing()
		for _, c := range g.dlg.Choices() {
			d.World.Dlg.Choices = append(d.World.Dlg.Choices, c.Text)
		}
	}

	if g.pause != nil {
		d.World.UI = "open"
		if !g.pause.Paused() {
			d.World.UI = "closed"
		}
		d.World.UINodes = demohost.UITree(g.pause.Scene())
	} else {
		d.World.UI = "none"
	}

	return d
}
