package game

// The scene document. It used to live in capture.go, next to the writer; the
// writer is shared now (internal/demohost), so the document stays where it is
// read: beside the world that fills it.
//
// Field names are part of the MCP contract (docs/MCP.md): tools parse them, so
// renaming one is a breaking change.

import (
	"fmt"

	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/camera"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/render"
)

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

// SnapshotKeys is the promise this document makes to tools, sorted, with nested
// objects flattened into dotted paths. schema_test.go compares it to the struct.
var SnapshotKeys = []string{
	"camera.pos", "camera.view", "camera.zoom", "clock.alpha", "clock.elapsed",
	"debug", "frame", "renderer.culled", "renderer.drawn", "renderer.queued", "screen.h",
	"screen.scale", "screen.w", "sprites", "stats.drawMs", "stats.fixedMs",
	"stats.fps", "stats.presentMs", "stats.steps", "stats.updateMs",
	"world.assets", "world.audio", "world.bodies", "world.bullets",
	"world.contacts", "world.crates", "world.damage", "world.deaths",
	"world.destroyed", "world.entities", "world.hits", "world.hitstopMs",
	"world.numbers", "world.particles", "world.player", "world.reloads",
	"world.scriptCalls", "world.scriptEmits", "world.scripts",
	"world.ui", "world.uiNodes",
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
		// UINodes is the pause menu as widgets, absolute rects included: an agent
		// that wants to press "设置" aims at a rect instead of guessing pixels.
		UINodes []demohost.UINode `json:"uiNodes"`
		// The script layer: how many modules loaded, how many times they were
		// called, and how many times they asked the game to do something. Zero
		// when WorldOptions.Lua is off, which is the default.
		Scripts     int `json:"scripts"`
		ScriptCalls int `json:"scriptCalls"`
		ScriptEmits int `json:"scriptEmits"`
	} `json:"world"`
	Sprites []render.SpriteInfo `json:"sprites"`
	// Debug is the F3 panel, line for line. A headless run can ask for it and read
	// it as text, which is cheaper and steadier than a screenshot of 12px letters.
	// Empty means the overlay is off; the key is always there so a tool never
	// confuses "not collected" with "not drawn".
	Debug []string `json:"debug"`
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
	d.World.Scripts = world.scriptModules
	d.World.ScriptCalls = world.scriptCalls
	d.World.ScriptEmits = world.scriptEmits
	if menu != nil {
		d.World.UI = menu.menuLine()
		d.World.UINodes = demohost.UITree(menu.Scene())
	} else {
		d.World.UI = "none"
	}
	d.Sprites = rd.Snapshot()
	if lines := world.dbg.Dump(); lines != nil {
		d.Debug = lines
	} else {
		d.Debug = []string{}
	}
	return d
}
